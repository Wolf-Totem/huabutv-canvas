package channels

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/outbound"
)

// NormalizeModelTags 校验并规整渠道模型展示标签（最多 5 个，1–12 字，去重，限定颜色）。
func NormalizeModelTags(input []model.ChannelModelTag) ([]model.ChannelModelTag, error) {
	if len(input) > 5 {
		return nil, errors.New("每个模型最多配置 5 个标签")
	}
	tags := make([]model.ChannelModelTag, 0, len(input))
	seen := make(map[string]bool)
	for _, tag := range input {
		tag.Text = strings.TrimSpace(tag.Text)
		if len([]rune(tag.Text)) == 0 || len([]rune(tag.Text)) > 12 {
			return nil, errors.New("标签文字须为 1–12 字")
		}
		if seen[tag.Text] {
			return nil, errors.New("标签文字不能重复")
		}
		switch tag.Color {
		case "purple", "blue", "green", "gold", "orange", "pink":
		default:
			return nil, errors.New("请选择有效的标签颜色")
		}
		seen[tag.Text] = true
		tags = append(tags, tag)
	}
	return tags, nil
}

// ValidateSortOrder 校验渠道与模型的排序值区间（0–999999）。
func ValidateSortOrder(value int) error {
	if value < 0 || value > 999999 {
		return errors.New("排序值必须是 0-999999 的整数，数值越小越靠前")
	}
	return nil
}

// CatalogDigest 计算渠道模型目录源摘要，用于判断目录快照是否过期。
func CatalogDigest(channel model.ModelChannel) string {
	data, _ := json.Marshal([]string{
		channel.BaseURL,
		channel.APIFormat,
		channel.ProxyURL,
		channel.APIKey,
		channel.SecretKey,
		channel.HeadersJSON,
	})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// MergeWebsiteHeaders 合并网站级公共请求头与 Key 分组私有请求头。
func MergeWebsiteHeaders(private, public []outbound.OutboundHeader) []outbound.OutboundHeader {
	result := make([]outbound.OutboundHeader, 0, len(private)+len(public))
	for _, header := range private {
		if !model.IsWebsitePublicHeader(header.Name) {
			result = append(result, header)
		}
	}
	return append(result, public...)
}

// ChannelMatchesWebsite 判断某个渠道是否与指定网站分组的连接参数完全一致。
func ChannelMatchesWebsite(channel model.ModelChannel, site model.ChannelWebsite) bool {
	public, _ := model.WebsitePublicHeadersJSON(channel.HeadersJSON)
	return model.CanonicalWebsiteURL(channel.BaseURL) == model.CanonicalWebsiteURL(site.BaseURL) &&
		channel.APIFormat == site.APIFormat &&
		channel.ProxyURL == site.ProxyURL &&
		public == site.HeadersJSON
}

// SameWebsiteConnection 判断两个渠道是否共用相同的网站连接配置。
func SameWebsiteConnection(a, b model.ModelChannel) bool {
	aHeaders, _ := model.WebsitePublicHeadersJSON(a.HeadersJSON)
	bHeaders, _ := model.WebsitePublicHeadersJSON(b.HeadersJSON)
	return model.CanonicalWebsiteURL(a.BaseURL) == model.CanonicalWebsiteURL(b.BaseURL) &&
		a.APIFormat == b.APIFormat &&
		a.ProxyURL == b.ProxyURL &&
		aHeaders == bHeaders
}
