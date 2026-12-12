package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"huabutv/backend/internal/assets"
	"huabutv/backend/internal/mediaextension"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/storage"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type MediaPolicy = mediaextension.Policy
type PublicMediaPolicy struct {
	mediaextension.Policy
	ProbeURL              string `json:"probeUrl"`
	PublicBaseURL         string `json:"publicBaseUrl"`
	Revision              string `json:"revision"`
	ServerCacheTTLSeconds int    `json:"serverCacheTtlSeconds"`
}

func (s *Service) MediaDeliveryPolicy() (*PublicMediaPolicy, error) {
	_, setting, err := s.readOSSSetting()
	if err != nil {
		return nil, err
	}
	p := mediaextension.Normalize(setting.MediaDelivery)
	if setting.Provider != "s3" || setting.S3Preset != "r2" || !setting.Enabled || os.Getenv("MEDIA_CACHE_URL") == "" {
		p.Enabled = false
	}
	base := strings.TrimRight(setting.CDNBaseURL, "/")
	if base == "" {
		p.Enabled = false
	}
	raw, _ := json.Marshal(struct {
		Policy mediaextension.Policy
		Base   string
	}{p, base})
	h := sha256.Sum256(raw)
	publicBase := ""
	if setting.Provider == "s3" && setting.S3Preset == "r2" {
		publicBase = base
	}
	return &PublicMediaPolicy{Policy: p, PublicBaseURL: publicBase, ProbeURL: base + "/" + strings.Trim(setting.PathPrefix, "/") + "/_media/probe.bin", Revision: hex.EncodeToString(h[:12]), ServerCacheTTLSeconds: 14400}, nil
}

func (s *Service) mediaRelayURL(resource *model.Resource, variant assets.ResourceVariant, expires time.Time) (string, error) {
	expiry := fmt.Sprint(expires.Unix())
	signature, err := s.signPublicResource(resource.ID+"\n"+string(variant)+"\nrelay", expiry)
	if err != nil {
		return "", err
	}
	return "/api/public/resources/" + resource.ID + "/relay?variant=" + string(variant) + "&expires=" + expiry + "&signature=" + signature, nil
}

func (s *Service) mediaOriginAllowed(setting storage.Settings) bool {
	u, err := url.Parse(setting.Endpoint)
	if err != nil || u.Scheme != "https" {
		return false
	}
	for _, host := range strings.Split(os.Getenv("MEDIA_ORIGIN_HOSTS"), ",") {
		if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
			return true
		}
	}
	return false
}

func (s *Service) PrepareMediaRelay(ctx context.Context, id, expiry, signature string, options ResourceAccessOptions, rangeHeader string, headOnly bool) (*ResourceDelivery, error) {
	options, err := assets.NormalizeAccessOptions(options, false)
	if err != nil {
		return nil, err
	}
	if err = s.verifyPublicResourceSignature(id+"\n"+string(options.Variant)+"\nrelay", expiry, signature); err != nil {
		return nil, err
	}
	p, err := s.MediaDeliveryPolicy()
	if err != nil {
		return nil, err
	}
	if !p.Enabled {
		return nil, Forbidden("服务器媒体中转已关闭")
	}
	resource, err := s.repo.Resource(id)
	if err != nil {
		return nil, NotFound("资源不存在")
	}
	if resource.Status != model.ResourceStatusReady || resource.Provider == "local" {
		return nil, BadAuthRequest("资源不可中转")
	}
	setting, err := s.ossSettingForResource(resource.UserID, resource)
	if err != nil {
		return nil, err
	}
	if setting.Provider != "s3" || setting.S3Preset != "r2" || !s.mediaOriginAllowed(setting) {
		return nil, BadAuthRequest("该资源不在R2")
	}
	// Resolve the actual variant first. A missing playback/thumbnail stays the original.
	access, err := s.resolveResourceAccess(resource, options)
	if err != nil {
		return nil, err
	}
	if access.ActualVariant != assets.VariantOriginal {
		return nil, BadAuthRequest("该资源变体不可中转")
	}
	source, err := signedOriginObjectURL(setting, resource.ObjectKey, time.Now().Add(30*time.Minute))
	if err != nil {
		return nil, err
	}
	etag := resource.ETag
	if etag != "" && !strings.HasPrefix(etag, "\"") {
		etag = "\"" + etag + "\""
	}
	body, _ := json.Marshal(mediaextension.Fetch{ResourceID: resource.ID, HeadOnly: headOnly, Key: resource.ID + "\n" + setting.Endpoint + "\n" + setting.Bucket + "\n" + resource.ObjectKey, Source: source, Size: resource.Size, ETag: etag, Mime: resource.MimeType, Range: rangeHeader})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(os.Getenv("MEDIA_CACHE_URL"), "/")+"/fetch", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("MEDIA_CACHE_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := mediaCacheFetchClient.Do(req)
	if err != nil {
		return &ResourceDelivery{Resource: resource, Access: access}, nil
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		resp.Body.Close()
		if resp.StatusCode == 416 {
			return nil, WrapAppError(416, "请求的媒体范围无效", fmt.Errorf("invalid range"))
		}
		return &ResourceDelivery{Resource: resource, Access: access}, nil
	}
	access.Delivery = assets.DeliveryProxy
	return &ResourceDelivery{Resource: resource, Access: access, Stream: &ResourceStream{Resource: resource, Body: resp.Body, StatusCode: resp.StatusCode, ContentLength: resp.ContentLength, ContentRange: resp.Header.Get("Content-Range"), AcceptRanges: "bytes"}}, nil
}

// Called by the existing deletion outbox. A failure remains retryable there.
func (s *Service) invalidateMediaCache(resourceID string) error {
	base := os.Getenv("MEDIA_CACHE_URL")
	if base == "" {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"resourceId": resourceID})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/invalidate", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("MEDIA_CACHE_TOKEN"))
	resp, err := mediaCacheInvalidateClient.Do(req)
	if err != nil {
		return fmt.Errorf("媒体缓存清理服务不可用")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("媒体缓存清理失败")
	}
	return nil
}

// 内部容器通信强制直连（Proxy: nil），避免继承环境变量代理导致内网请求外泄或失败。
var (
	mediaCacheInternalTransport = &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	mediaCacheFetchClient = &http.Client{
		Transport:     mediaCacheInternalTransport,
		Timeout:       30 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	mediaCacheInvalidateClient = &http.Client{
		Transport: mediaCacheInternalTransport,
		Timeout:   20 * time.Second,
	}
)
