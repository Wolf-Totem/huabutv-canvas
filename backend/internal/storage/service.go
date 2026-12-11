package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/outbound"
)

type Asset struct {
	ID            string    `json:"id"`
	UserID        string    `json:"userId"`
	Folder        string    `json:"folder"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"` // image | video | audio | file
	MimeType      string    `json:"mimeType"`
	SizeBytes     int64     `json:"sizeBytes"`
	StorageDriver string    `json:"storageDriver"`
	StorageKey    string    `json:"storageKey"`
	PublicURL     string    `json:"publicUrl"`
	SHA256        string    `json:"sha256"`
	Width         int       `json:"width"`
	Height        int       `json:"height"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Service struct {
	db       *database.DB
	config   *configcenter.Center
	outbound *outbound.Manager
	dataDir  string
	locks    *kernel.KeyedLocker
}

func NewService(db *database.DB, cfg *configcenter.Center, ob *outbound.Manager, dataDir string) *Service {
	return &Service{
		db:       db,
		config:   cfg,
		outbound: ob,
		dataDir:  dataDir,
		locks:    kernel.NewKeyedLocker(),
	}
}

func (s *Service) localRoot() string {
	return filepath.Join(s.dataDir, "assets")
}

func classifyKind(mimeType string) string {
	lower := strings.ToLower(strings.TrimSpace(mimeType))
	switch {
	case strings.HasPrefix(lower, "image/"):
		return "image"
	case strings.HasPrefix(lower, "video/"):
		return "video"
	case strings.HasPrefix(lower, "audio/"):
		return "audio"
	default:
		return "file"
	}
}

func isAllowedRemoteMediaMIME(mimeType string) bool {
	k := classifyKind(mimeType)
	return k == "image" || k == "video" || k == "audio"
}

func (s *Service) UserUsedBytes(ctx context.Context, userID string) (int64, error) {
	var total sql.NullInt64
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM assets WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return 0, err
	}
	return total.Int64, nil
}

func (s *Service) SaveStream(ctx context.Context, userID, folder, filename, mimeType string, r io.Reader) (*Asset, error) {
	snap, err := s.config.Snapshot(ctx)
	if err != nil {
		return nil, kernel.Internal("读取存储配置失败", err)
	}
	maxSingle := int64(snap.Limits.ResourceUploadMB) << 20
	maxTotal := int64(snap.Limits.StoredFileGB) << 30

	// Per-user lock prevents cross-user stalls while guaranteeing per-user quota accuracy.
	unlock := s.locks.Lock(userID)
	defer unlock()

	used, err := s.UserUsedBytes(ctx, userID)
	if err != nil {
		return nil, kernel.Internal("统计账号已用容量失败", err)
	}
	if maxTotal > 0 && used >= maxTotal {
		return nil, kernel.BadRequest("storage_quota_exceeded", "账号存储空间已满，请先清理无用素材")
	}

	if err := os.MkdirAll(s.localRoot(), 0o700); err != nil {
		return nil, kernel.Internal("创建存储目录失败", err)
	}
	tmpFile, err := os.CreateTemp(s.localRoot(), "upload-*.tmp")
	if err != nil {
		return nil, kernel.Internal("创建临时文件失败", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	limited := io.LimitReader(r, maxSingle+1)
	written, err := io.Copy(io.MultiWriter(tmpFile, hasher), limited)
	if err != nil {
		cleanupTmp()
		return nil, kernel.BadRequest("upload_read_failed", "读取上传文件失败")
	}
	if written == 0 {
		cleanupTmp()
		return nil, kernel.BadRequest("empty_file", "上传文件不能为空")
	}
	if written > maxSingle {
		cleanupTmp()
		return nil, kernel.BadRequest("file_too_large", fmt.Sprintf("单文件不能超过 %dMB", snap.Limits.ResourceUploadMB))
	}
	if maxTotal > 0 && used+written > maxTotal {
		cleanupTmp()
		return nil, kernel.BadRequest("storage_quota_exceeded", "剩余存储空间不足，请先清理部分素材")
	}

	// Sniff MIME if absent or generic.
	if mimeType == "" || mimeType == "application/octet-stream" {
		head := make([]byte, 512)
		if _, seekErr := tmpFile.Seek(0, io.SeekStart); seekErr == nil {
			n, _ := tmpFile.Read(head)
			if n > 0 {
				mimeType = http.DetectContentType(head[:n])
			}
		}
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, kernel.Internal("落盘临时文件失败", err)
	}

	sumHex := hex.EncodeToString(hasher.Sum(nil))
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" || len(ext) > 10 {
		if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
			ext = exts[0]
		}
	}
	id := kernel.NewID("ast")
	if folder == "" {
		folder = "default"
	}
	if filename == "" {
		filename = id + ext
	}
	datePart := time.Now().UTC().Format("2006/01/02")
	prefix := strings.Trim(snap.Storage.PathPrefix, "/")
	if prefix == "" {
		prefix = "uploads"
	}
	storageKey := fmt.Sprintf("%s/%s/%s/%s%s", prefix, userID, datePart, id, ext)
	driver := "local"
	publicURL := "/api/v1/assets/" + id + "/file"

	if snap.Storage.Driver == "s3" && snap.Storage.Endpoint != "" && snap.Storage.Bucket != "" && snap.Storage.AccessKeyID != "" && snap.Storage.SecretAccessKey != "" {
		data, readErr := os.ReadFile(tmpPath)
		if readErr != nil {
			_ = os.Remove(tmpPath)
			return nil, kernel.Internal("读取临时文件失败", readErr)
		}
		if putErr := s.putS3Object(ctx, snap.Storage, storageKey, mimeType, data); putErr != nil {
			_ = os.Remove(tmpPath)
			return nil, kernel.Internal("上传对象存储失败", putErr)
		}
		_ = os.Remove(tmpPath)
		driver = "s3"
		if base := strings.TrimRight(snap.Storage.PublicBaseURL, "/"); base != "" {
			publicURL = base + "/" + storageKey
		}
	} else {
		finalPath := filepath.Join(s.localRoot(), filepath.FromSlash(storageKey))
		if err := os.MkdirAll(filepath.Dir(finalPath), 0o700); err != nil {
			_ = os.Remove(tmpPath)
			return nil, kernel.Internal("创建本地目录失败", err)
		}
		if err := os.Rename(tmpPath, finalPath); err != nil {
			_ = os.Remove(tmpPath)
			return nil, kernel.Internal("保存本地文件失败", err)
		}
	}

	asset := &Asset{
		ID:            id,
		UserID:        userID,
		Folder:        folder,
		Name:          filepath.Base(filename),
		Kind:          classifyKind(mimeType),
		MimeType:      mimeType,
		SizeBytes:     written,
		StorageDriver: driver,
		StorageKey:    storageKey,
		PublicURL:     publicURL,
		SHA256:        sumHex,
		CreatedAt:     time.Now().UTC(),
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO assets(id, user_id, folder, name, kind, mime_type, size_bytes, storage_driver, storage_key, public_url, sha256, width, height, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)
	`, asset.ID, asset.UserID, asset.Folder, asset.Name, asset.Kind, asset.MimeType, asset.SizeBytes, asset.StorageDriver, asset.StorageKey, asset.PublicURL, asset.SHA256, asset.CreatedAt)
	if err != nil {
		return nil, kernel.Internal("写入资产记录失败", err)
	}
	return asset, nil
}

// ImportRemoteURL downloads a remote media file with strict SSRF and media-only MIME validation.
func (s *Service) ImportRemoteURL(ctx context.Context, userID, folder, rawURL string) (*Asset, error) {
	parsed, err := s.outbound.ValidateURL(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	client, err := s.outbound.Client("", 60*time.Second)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, kernel.BadRequest("invalid_url", "构建下载请求失败")
	}
	req.Header.Set("User-Agent", s.outbound.UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return nil, kernel.BadRequest("remote_fetch_failed", "拉取远程媒体失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, kernel.BadRequest("remote_fetch_status", fmt.Sprintf("远程媒体返回异常状态码 %d", resp.StatusCode))
	}
	ct := resp.Header.Get("Content-Type")
	if mediaType, _, parseErr := mime.ParseMediaType(ct); parseErr == nil {
		ct = mediaType
	}
	if !isAllowedRemoteMediaMIME(ct) {
		return nil, kernel.BadRequest("unsupported_remote_media", "仅允许导入图片、视频或音频格式的远程媒体")
	}
	name := filepath.Base(parsed.Path)
	if name == "" || name == "." || name == "/" {
		name = "imported"
	}
	return s.SaveStream(ctx, userID, folder, name, ct, resp.Body)
}

func (s *Service) Get(ctx context.Context, userID, assetID string) (*Asset, error) {
	var a Asset
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, folder, name, kind, mime_type, size_bytes, storage_driver, storage_key, public_url, sha256, width, height, created_at
		FROM assets WHERE id = ? AND user_id = ?
	`, assetID, userID).Scan(
		&a.ID, &a.UserID, &a.Folder, &a.Name, &a.Kind, &a.MimeType,
		&a.SizeBytes, &a.StorageDriver, &a.StorageKey, &a.PublicURL,
		&a.SHA256, &a.Width, &a.Height, &a.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("asset_not_found", "素材不存在或无权访问")
	}
	if err != nil {
		return nil, kernel.Internal("查询素材失败", err)
	}
	return &a, nil
}

func (s *Service) LocalFilePath(a *Asset) string {
	return filepath.Join(s.localRoot(), filepath.FromSlash(a.StorageKey))
}

func (s *Service) List(ctx context.Context, userID, kind, folder string, limit, offset int) ([]Asset, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	if offset < 0 {
		offset = 0
	}
	where := `WHERE user_id = ?`
	args := []any{userID}
	if kind != "" && kind != "all" {
		where += ` AND kind = ?`
		args = append(args, kind)
	}
	if folder != "" && folder != "all" {
		where += ` AND folder = ?`
		args = append(args, folder)
	}
	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM assets `+where, args...).Scan(&total); err != nil {
		return nil, 0, kernel.Internal("统计素材失败", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, folder, name, kind, mime_type, size_bytes, storage_driver, storage_key, public_url, sha256, width, height, created_at
		FROM assets `+where+` ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, kernel.Internal("查询素材列表失败", err)
	}
	defer rows.Close()
	var list []Asset
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.UserID, &a.Folder, &a.Name, &a.Kind, &a.MimeType, &a.SizeBytes, &a.StorageDriver, &a.StorageKey, &a.PublicURL, &a.SHA256, &a.Width, &a.Height, &a.CreatedAt); err != nil {
			return nil, 0, kernel.Internal("读取素材失败", err)
		}
		list = append(list, a)
	}
	return list, total, nil
}

// Delete checks canvas references first, deletes physical object before removing DB row.
func (s *Service) Delete(ctx context.Context, userID, assetID string) error {
	a, err := s.Get(ctx, userID, assetID)
	if err != nil {
		return err
	}
	var refCount int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM canvas_projects WHERE user_id = ? AND snapshot_json LIKE ?`, userID, "%"+assetID+"%").Scan(&refCount); err != nil {
		return kernel.Internal("检查素材引用失败", err)
	}
	if refCount > 0 {
		return kernel.Conflict("asset_in_use", fmt.Sprintf("该素材正被 %d 个画布引用，请先从画布中移除后再删除", refCount))
	}

	if a.StorageDriver == "local" {
		fp := s.LocalFilePath(a)
		if err := os.Remove(fp); err != nil && !os.IsNotExist(err) {
			return kernel.Internal("删除物理文件失败，已保留素材记录", err)
		}
	} else if a.StorageDriver == "s3" {
		snap, _ := s.config.Snapshot(ctx)
		if err := s.deleteS3Object(ctx, snap.Storage, a.StorageKey); err != nil {
			return kernel.Internal("删除对象存储文件失败，已保留素材记录", err)
		}
	}
	_, err = s.db.Exec(ctx, `DELETE FROM assets WHERE id = ? AND user_id = ?`, assetID, userID)
	return err
}

// Pure-Go AWS SigV4 PUT/DELETE compatible with Cloudflare R2, Aliyun OSS (S3 mode), and MinIO.
func (s *Service) putS3Object(ctx context.Context, cfg configcenter.StorageConfig, key, contentType string, data []byte) error {
	return s.doS3Request(ctx, cfg, http.MethodPut, key, contentType, data)
}

func (s *Service) deleteS3Object(ctx context.Context, cfg configcenter.StorageConfig, key string) error {
	return s.doS3Request(ctx, cfg, http.MethodDelete, key, "", nil)
}

func (s *Service) doS3Request(ctx context.Context, cfg configcenter.StorageConfig, method, key, contentType string, body []byte) error {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, cfg.Bucket, strings.TrimLeft(key, "/"))
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	region := cfg.Region
	if region == "" {
		region = "auto"
	}

	payloadHash := sha256Hex(body)
	req, err := http.NewRequestWithContext(ctx, method, parsed.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Host", parsed.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("User-Agent", s.outbound.UserAgent())

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", parsed.Host, payloadHash, amzDate)
	canonicalRequest := strings.Join([]string{method, parsed.EscapedPath(), parsed.RawQuery, canonicalHeaders, signedHeaders, payloadHash}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonicalRequest))}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+cfg.SecretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", cfg.AccessKeyID, scope, signedHeaders, signature))

	client, err := s.outbound.Client("", 60*time.Second)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("S3 %s 失败 (%d): %s", method, resp.StatusCode, string(msg))
	}
	return nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}
