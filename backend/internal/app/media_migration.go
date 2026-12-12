package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	awss3 "github.com/aws/aws-sdk-go/service/s3"
	"gorm.io/gorm"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/outbound"
	"huabutv/backend/internal/repository"
	"huabutv/backend/internal/storage"
)

type MediaMigrationItem struct {
	Source    model.Resource `json:"source"`
	TargetKey string         `json:"targetKey"`
	URL       string         `json:"url"`
	Checksum  string         `json:"sha256"`
	State     string         `json:"state"`
	Error     string         `json:"error,omitempty"`
}
type MediaMigrationReport struct {
	Bucket           string                         `json:"bucket"`
	Endpoint         string                         `json:"endpoint"`
	Items            map[string]*MediaMigrationItem `json:"items"`
	ReferenceChanges int                            `json:"referenceChanges"`
	Completed        bool                           `json:"completed"`
}

// RunR2Migration is an explicitly invoked maintenance tool; it never starts workers.
// It preserves source objects and writes a private, atomic manifest before changing bindings.
func RunR2Migration(db *gorm.DB, dataDir, targetPath, manifest string) (*MediaMigrationReport, error) {
	if os.Getenv("CANVAS_MEDIA_MIGRATION_CONFIRM") != "backup-verified" {
		return nil, fmt.Errorf("verified backup confirmation required")
	}
	base, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	dest, err := filepath.Abs(manifest)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(base, dest)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("manifest must be inside application data directory")
	}
	s := New(repository.New(db), dataDir)
	var admin model.User
	if err = db.Where("role = ?", "admin").Order("created_at").First(&admin).Error; err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, err
	}
	var req OSSSettingRequest
	if err = json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	req.Provider = "s3"
	req.S3Preset = "r2"
	req.Enabled = true
	if os.Getenv("CANVAS_MEDIA_USE_SAVED_R2") == "1" {
		saved, e := s.readR2Profile()
		if e != nil {
			return nil, e
		}
		if saved.Endpoint != req.Endpoint || saved.Bucket != req.Bucket || saved.AccessKeyID == "" || saved.AccessKeySecret == "" {
			return nil, fmt.Errorf("saved R2 profile does not match the requested target")
		}
		req.AccessKeyID, req.AccessKeySecret = saved.AccessKeyID, saved.AccessKeySecret
	}
	if _, err = s.SaveR2Setting(&admin, req); err != nil {
		return nil, err
	}
	target, err := s.readR2Profile()
	if err != nil {
		return nil, err
	}
	client, err := storage.NewS3Client(target, 30*time.Second)
	if err != nil {
		return nil, err
	}
	if _, err = client.ListObjectsV2(&awss3.ListObjectsV2Input{Bucket: aws.String(target.Bucket), MaxKeys: aws.Int64(1)}); err != nil {
		return nil, fmt.Errorf("R2 list permission check failed")
	}
	if _, err = s.TestR2Setting(&admin, req); err != nil {
		return nil, err
	}
	fmt.Println("R2 bucket list/read/write/delete checks passed")
	location, err := s.requireTestedS3Location("platform", "", target)
	if err != nil {
		return nil, err
	}
	target.StorageLocationID = location.ID
	probe := []byte("huabutv media route probe\n")
	if _, err = storage.PutOSSObject(target, path.Join(target.PathPrefix, "_media/probe.bin"), "application/octet-stream", int64(len(probe)), bytes.NewReader(probe)); err != nil {
		return nil, err
	}
	// Do not switch new uploads to a domain that rejects upstream/server readers.
	probeURL := strings.TrimRight(target.CDNBaseURL, "/") + "/" + storage.EscapeObjectKey(path.Join(target.PathPrefix, "_media/probe.bin"))
	probeRequest, err := http.NewRequest(http.MethodGet, probeURL, nil)
	if err != nil {
		return nil, err
	}
	probeRequest.Header.Set("Origin", "https://www.huabutv.com")
	probeResponse, err := outbound.OutboundHTTPClient(30 * time.Second).Do(probeRequest)
	if err != nil {
		return nil, fmt.Errorf("public media probe unavailable; default storage unchanged")
	}
	probeBody, readErr := io.ReadAll(io.LimitReader(probeResponse.Body, int64(len(probe))+1))
	probeResponse.Body.Close()
	if probeResponse.StatusCode != http.StatusOK || readErr != nil || !bytes.Equal(probeBody, probe) {
		return nil, fmt.Errorf("public media probe rejected (HTTP %d); default storage unchanged", probeResponse.StatusCode)
	}
	if _, err = s.ActivateR2Setting(&admin); err != nil {
		return nil, err
	}
	report := &MediaMigrationReport{Bucket: target.Bucket, Items: map[string]*MediaMigrationItem{}}
	if prior, e := os.ReadFile(manifest); e == nil {
		if e = json.Unmarshal(prior, report); e != nil {
			return nil, e
		}
		if report.Bucket != target.Bucket || (report.Endpoint != "" && report.Endpoint != target.Endpoint) {
			return nil, fmt.Errorf("manifest target differs")
		}
	}
	report.Endpoint = target.Endpoint
	report.Completed = false
	save := func() error {
		if e := os.MkdirAll(filepath.Dir(manifest), 0700); e != nil {
			return e
		}
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			return e
		}
		if e = os.WriteFile(manifest+".part", b, 0600); e != nil {
			return e
		}
		return os.Rename(manifest+".part", manifest)
	}
	var resources []model.Resource
	if err = db.Where("status = ?", model.ResourceStatusReady).Find(&resources).Error; err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, item := range report.Items {
		if (item.State == "switched" || item.State == "verified") && strings.HasPrefix(item.Source.PublicURL, "http") {
			refs[item.Source.PublicURL] = item.URL
		}
	}
	for _, resource := range resources {
		if resource.Provider == "s3" && resource.Endpoint == target.Endpoint && resource.Bucket == target.Bucket {
			if item := report.Items[resource.ID]; item != nil && item.State == "verified" && resource.ObjectKey == item.TargetKey {
				item.State = "switched"
				if err = save(); err != nil {
					return report, err
				}
			}
			continue
		}
		if resource.PlaybackStatus == "ready" || resource.ThumbnailStatus == "ready" {
			return report, fmt.Errorf("resource %s has a derivative requiring explicit variant migration", resource.ID)
		}
		if prior := report.Items[resource.ID]; prior != nil && (prior.Source.Provider != resource.Provider || prior.Source.ObjectKey != resource.ObjectKey || !prior.Source.UpdatedAt.Equal(resource.UpdatedAt)) {
			return report, fmt.Errorf("resource %s differs from saved migration source; review conflict before resuming", resource.ID)
		}
		item := &MediaMigrationItem{Source: resource, TargetKey: path.Join(target.PathPrefix, "migrated", resource.UserID, resource.ID, filepath.Base(resource.ObjectKey)), State: "copying"}
		report.Items[resource.ID] = item
		if err = save(); err != nil {
			return report, err
		}
		if err = s.copyMigrationResource(target, item); err != nil {
			item.State = "failed"
			item.Error = "source/target copy or integrity validation failed"
			save()
			return report, fmt.Errorf("media %s copy failed: %w", resource.ID, err)
		}
		item.State = "verified"
		if err = save(); err != nil {
			return report, err
		}
		updates := map[string]any{"provider": "s3", "endpoint": target.Endpoint, "bucket": target.Bucket, "storage_setting_id": target.StorageLocationID, "object_key": item.TargetKey, "public_url": item.URL, "updated_at": time.Now().UTC()}
		// The SHA-256 is a migration integrity digest, not an S3 ETag or If-Match value.
		updates["e_tag"] = ""
		result := db.Model(&model.Resource{}).Where("id = ? AND provider = ? AND object_key = ? AND updated_at = ?", resource.ID, resource.Provider, resource.ObjectKey, resource.UpdatedAt).Updates(updates)
		if result.Error != nil {
			return report, result.Error
		}
		if result.RowsAffected != 1 {
			item.State = "conflict"
			save()
			return report, fmt.Errorf("resource %s changed during copy", resource.ID)
		}
		item.State = "switched"
		if strings.HasPrefix(resource.PublicURL, "http") {
			refs[resource.PublicURL] = item.URL
		}
		if err = save(); err != nil {
			return report, err
		}
	}
	changed, err := rewriteMigrationReferences(db, refs, filepath.Join(filepath.Dir(manifest), "references.jsonl"))
	if err != nil {
		return report, err
	}
	report.ReferenceChanges += changed
	var remaining int64
	if err = db.Model(&model.Resource{}).Where("status = ? AND NOT (provider = ? AND endpoint = ? AND bucket = ?)", model.ResourceStatusReady, "s3", target.Endpoint, target.Bucket).Count(&remaining).Error; err != nil {
		return report, err
	}
	if remaining == 0 && req.MediaDelivery != nil {
		if _, err = s.UpdateOSSSetting(&admin, req); err != nil {
			return report, err
		}
	}
	report.Completed = remaining == 0
	if err = save(); err != nil {
		return report, err
	}
	if !report.Completed {
		return report, fmt.Errorf("%d resources still need migration", remaining)
	}
	return report, nil
}

func (s *Service) copyMigrationResource(target ossSettingValue, item *MediaMigrationItem) error {
	r := item.Source
	var reader io.ReadCloser
	var err error
	if r.Provider == "local" {
		root := filepath.Join(s.dataDir, "resources")
		name := filepath.Join(root, filepath.FromSlash(r.ObjectKey))
		rel, e := filepath.Rel(root, name)
		if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid local key")
		}
		reader, err = os.Open(name)
	} else {
		v, e := s.ossSettingForResource(r.UserID, &r)
		if e != nil {
			return e
		}
		stream, e := storage.GetOriginObjectRange(v, r.ObjectKey, "")
		if e != nil {
			return fmt.Errorf("source unreadable")
		}
		reader = stream.Body
	}
	if err != nil {
		return err
	}
	defer reader.Close()
	file, err := os.CreateTemp(filepath.Join(s.dataDir, "media-migrations"), "copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, h), io.LimitReader(reader, r.Size+1))
	if err != nil || n != r.Size {
		return fmt.Errorf("source size mismatch")
	}
	item.Checksum = hex.EncodeToString(h.Sum(nil))
	if _, err = file.Seek(0, 0); err != nil {
		return err
	}
	if _, err = storage.PutOSSObject(target, item.TargetKey, r.MimeType, n, file); err != nil {
		return fmt.Errorf("R2 write failed")
	}
	stream, err := storage.GetOriginObjectRange(target, item.TargetKey, "")
	if err != nil {
		return fmt.Errorf("R2 verification read failed")
	}
	defer stream.Body.Close()
	verify := sha256.New()
	m, err := io.Copy(verify, io.LimitReader(stream.Body, n+1))
	if err != nil || m != n || hex.EncodeToString(verify.Sum(nil)) != item.Checksum {
		return fmt.Errorf("R2 checksum mismatch")
	}
	item.URL = strings.TrimRight(target.CDNBaseURL, "/") + "/" + storage.EscapeObjectKey(item.TargetKey)
	request, err := http.NewRequest(http.MethodGet, item.URL, nil)
	if err != nil {
		return err
	}
	response, err := outbound.OutboundHTTPClient(2 * time.Minute).Do(request)
	if err != nil {
		return fmt.Errorf("public media domain unavailable")
	}
	defer response.Body.Close()
	publicHash := sha256.New()
	m, err = io.Copy(publicHash, io.LimitReader(response.Body, n+1))
	if response.StatusCode != 200 || err != nil || m != n || hex.EncodeToString(publicHash.Sum(nil)) != item.Checksum {
		return fmt.Errorf("public media integrity mismatch")
	}
	return nil
}

var mediaReferenceKeys = map[string]bool{"url": true, "src": true, "publicUrl": true, "imageUrl": true, "videoUrl": true, "audioUrl": true, "thumbnailUrl": true, "posterUrl": true, "avatarUrl": true, "logoUrl": true, "logoDarkUrl": true, "authVideoUrl": true, "authVideoPosterUrl": true, "coverUrl": true, "previewUrl": true, "mediaUrl": true, "sourceUrl": true}

func rewriteMediaJSON(value any, refs map[string]string) bool {
	changed := false
	switch v := value.(type) {
	case map[string]any:
		for k, x := range v {
			if text, ok := x.(string); ok && mediaReferenceKeys[k] {
				if next, yes := refs[text]; yes && next != text {
					v[k] = next
					changed = true
				}
			} else if rewriteMediaJSON(x, refs) {
				changed = true
			}
		}
	case []any:
		for _, x := range v {
			if rewriteMediaJSON(x, refs) {
				changed = true
			}
		}
	}
	return changed
}
func rewriteMigrationReferences(db *gorm.DB, refs map[string]string, logPath string) (int, error) {
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	changes := 0
	targets := [][2]string{{"assets", "payload_json"}, {"canvas_projects", "payload_json"}, {"canvas_snapshots", "payload_json"}, {"tasks", "input_json"}, {"tasks", "result_json"}, {"results", "url"}, {"user_identities", "avatar_url"}, {"system_settings", "value_json"}}
	for _, target := range targets {
		table, column := target[0], target[1]
		if !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, column) {
			continue
		}
		key := "id"
		query := db.Table(table)
		if table == "system_settings" {
			key = "key"
			query = query.Where("key = ?", "appearance")
		}
		var rows []map[string]any
		if err = query.Select(key, column).Find(&rows).Error; err != nil {
			return changes, err
		}
		for _, row := range rows {
			old, ok := row[column].(string)
			if bytesValue, yes := row[column].([]byte); yes {
				old, ok = string(bytesValue), true
			}
			if !ok || old == "" {
				continue
			}
			next := old
			if column == "url" || column == "avatar_url" {
				if v, ok := refs[old]; ok {
					next = v
				}
			} else {
				var data any
				if json.Unmarshal([]byte(old), &data) != nil || !rewriteMediaJSON(data, refs) {
					continue
				}
				raw, e := json.Marshal(data)
				if e != nil {
					return changes, e
				}
				next = string(raw)
			}
			if next == old {
				continue
			}
			record := map[string]any{"table": table, "key": key, "id": row[key], "column": column, "before": old, "after": next}
			if err = json.NewEncoder(file).Encode(record); err != nil {
				return changes, err
			}
			if err = file.Sync(); err != nil {
				return changes, err
			}
			result := db.Table(table).Where(key+" = ? AND "+column+" = ?", row[key], old).Update(column, next)
			if result.Error != nil {
				return changes, result.Error
			}
			if result.RowsAffected != 1 {
				return changes, fmt.Errorf("media reference changed concurrently in %s", table)
			}
			changes++
		}
	}
	return changes, nil
}
