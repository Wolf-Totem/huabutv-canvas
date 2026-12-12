package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"huabutv/backend/internal/assets"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/workbench"
)

const mcpTicketSignatureDomain = "huabu-mcp-ticket-v1\n"

type MCPBridgeAccountView struct {
	UserID                string `json:"userId"`
	Username              string `json:"username"`
	DisplayName           string `json:"displayName"`
	Email                 string `json:"email,omitempty"`
	Role                  string `json:"role"`
	UserGroup             string `json:"userGroup"`
	AvailableMicrocredits int64  `json:"availableMicrocredits"`
	ReservedMicrocredits  int64  `json:"reservedMicrocredits"`
	AvailableCredits      string `json:"availableCredits"`
	ReservedCredits       string `json:"reservedCredits"`
	BrandName             string `json:"brandName"`
}

type MCPBridgeModelItem struct {
	ChannelID             string                        `json:"channelId"`
	ChannelName           string                        `json:"channelName"`
	ModelKey              string                        `json:"modelKey"`
	DisplayName           string                        `json:"displayName"`
	Capability            string                        `json:"capability"`
	Description           string                        `json:"description,omitempty"`
	PricingMode           string                        `json:"pricingMode"`
	PriceLabel            string                        `json:"priceLabel"`
	DisplayPrice          *int64                        `json:"displayPrice,omitempty"`
	CapabilityConfig      map[string]any                `json:"capabilityConfig,omitempty"`
	DefaultOptions        map[string]any                `json:"defaultOptions,omitempty"`
	PriceTiers            []PublicChannelModelPriceTier `json:"priceTiers,omitempty"`
	ReferenceVideoBilling bool                          `json:"referenceVideoBilling,omitempty"`
}

type MCPBridgeModelsView struct {
	BrandName string               `json:"brandName"`
	Models    []MCPBridgeModelItem `json:"models"`
}

type MCPBridgeTaskReference struct {
	ResourceID string `json:"resourceId"`
	Kind       string `json:"kind"`
	Role       string `json:"role,omitempty"`
}

type MCPBridgeTaskRequest struct {
	Kind           string                   `json:"kind"`
	Prompt         string                   `json:"prompt"`
	Model          string                   `json:"model,omitempty"`
	ChannelID      string                   `json:"channelId,omitempty"`
	LogicalModelID string                   `json:"logicalModelId,omitempty"`
	Parameters     map[string]any           `json:"parameters,omitempty"`
	References     []MCPBridgeTaskReference `json:"references,omitempty"`
}

type MCPBridgeTaskOutput struct {
	ResourceID string `json:"resourceId"`
	Kind       string `json:"kind"`
	URL        string `json:"url"`
	RelayURL   string `json:"relayUrl,omitempty"`
	MimeType   string `json:"mimeType,omitempty"`
}

type MCPBridgeTaskView struct {
	ID                           string                `json:"id"`
	Status                       string                `json:"status"`
	Stage                        string                `json:"stage"`
	Progress                     int                   `json:"progress"`
	Type                         string                `json:"type"`
	WorkbenchKind                string                `json:"workbenchKind,omitempty"`
	Model                        string                `json:"model"`
	Prompt                       string                `json:"prompt"`
	Error                        string                `json:"error,omitempty"`
	BillingOrderID               string                `json:"billingOrderId,omitempty"`
	AuthorizedChargeMicrocredits int64                 `json:"authorizedChargeMicrocredits,omitempty"`
	Outputs                      []MCPBridgeTaskOutput `json:"outputs"`
	CreatedAt                    time.Time             `json:"createdAt"`
	StartedAt                    *time.Time            `json:"startedAt,omitempty"`
	CompletedAt                  *time.Time            `json:"completedAt,omitempty"`
}

type MCPBridgeTaskSummary struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Stage       string    `json:"stage"`
	Progress    int       `json:"progress"`
	Type        string    `json:"type"`
	Model       string    `json:"model"`
	Prompt      string    `json:"prompt"`
	Error       string    `json:"error,omitempty"`
	PreviewURL  string    `json:"previewUrl,omitempty"`
	PreviewKind string    `json:"previewKind,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type MCPBridgeReferenceItem struct {
	AssetID    string `json:"assetId"`
	ResourceID string `json:"resourceId"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Category   string `json:"category,omitempty"`
	URL        string `json:"url,omitempty"`
}

type MCPBridgeReferencesView struct {
	Items    []MCPBridgeReferenceItem `json:"items"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"pageSize"`
	Total    int64                    `json:"total"`
	HasMore  bool                     `json:"hasMore"`
}

type mcpBridgeTicketPayload struct {
	UserID      string `json:"uid"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	ExpiresAt   int64  `json:"exp"`
	Nonce       string `json:"nonce"`
}

func MCPBridgeSignTicket(user *model.User, secret string, now time.Time) (string, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return "", Unauthorized("请先登录")
	}
	secret = strings.TrimSpace(secret)
	if len(secret) < 24 {
		return "", errors.New("MCP 桥接密钥未正确配置")
	}
	var rawNonce [16]byte
	if _, err := rand.Read(rawNonce[:]); err != nil {
		return "", err
	}
	payload := mcpBridgeTicketPayload{
		UserID:      user.ID,
		Username:    user.Username,
		DisplayName: defaultString(strings.TrimSpace(user.DisplayName), user.Username),
		ExpiresAt:   now.UTC().Add(60 * time.Second).Unix(),
		Nonce:       hex.EncodeToString(rawNonce[:]),
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(rawJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(mcpTicketSignatureDomain))
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (s *Service) activeMCPBridgeUser(userID string) (*model.User, error) {
	if s == nil || s.repo == nil {
		return nil, &AppError{Status: 503, Code: 503, Message: "服务尚未初始化"}
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, Unauthorized("缺少用户身份")
	}
	user, err := s.repo.User(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, Unauthorized("账号不存在或已失效")
		}
		return nil, err
	}
	if user.Status == model.UserStatusDisabled {
		return nil, Forbidden("账号已被停用，无法通过外部插件调用")
	}
	return user, nil
}

func (s *Service) MCPBridgeRequireShortDrama(userID string) error {
	if _, err := s.activeMCPBridgeUser(userID); err != nil {
		return err
	}
	return s.RequireFeature(FeatureShortDrama)
}

func (s *Service) MCPBridgeAccount(userID string) (*MCPBridgeAccountView, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	view := &MCPBridgeAccountView{
		UserID:           user.ID,
		Username:         user.Username,
		DisplayName:      defaultString(strings.TrimSpace(user.DisplayName), user.Username),
		Email:            user.Email,
		Role:             string(user.Role),
		UserGroup:        defaultString(strings.TrimSpace(user.UserGroup), "default"),
		AvailableCredits: "0",
		ReservedCredits:  "0",
		BrandName:        s.appearanceBrandName(),
	}
	if err := s.RequireFeature(FeatureCredits); err == nil {
		if account, acctErr := s.repo.CreditAccount(user.ID); acctErr == nil && account != nil {
			view.AvailableMicrocredits = account.AvailableMicrocredits
			view.ReservedMicrocredits = account.ReservedMicrocredits
			view.AvailableCredits = formatMCPCredits(account.AvailableMicrocredits)
			view.ReservedCredits = formatMCPCredits(account.ReservedMicrocredits)
		}
	}
	return view, nil
}

func (s *Service) MCPBridgeModels(userID, capability string) (*MCPBridgeModelsView, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	capability = strings.ToLower(strings.TrimSpace(capability))
	if capability != "" && capability != "image" && capability != "video" {
		return nil, BadAuthRequest("模型类型仅支持 image 或 video")
	}
	catalog, err := s.ModelCatalogForUser(user, nil)
	if err != nil {
		return nil, err
	}
	items := make([]MCPBridgeModelItem, 0, 32)
	for _, channel := range catalog.Channels {
		channelName := defaultString(strings.TrimSpace(channel.DisplayName), channel.Name)
		for _, m := range channel.Models {
			if !m.Available {
				continue
			}
			capKind := strings.ToLower(strings.TrimSpace(m.Capability))
			if capKind != "image" && capKind != "video" {
				continue
			}
			if capability != "" && capKind != capability {
				continue
			}
			items = append(items, MCPBridgeModelItem{
				ChannelID:             channel.ID,
				ChannelName:           channelName,
				ModelKey:              m.ModelKey,
				DisplayName:           defaultString(strings.TrimSpace(m.DisplayName), m.ModelKey),
				Capability:            capKind,
				Description:           m.Description,
				PricingMode:           m.PricingMode,
				PriceLabel:            m.PriceLabel,
				DisplayPrice:          m.DisplayPrice,
				CapabilityConfig:      m.CapabilityConfig,
				DefaultOptions:        m.DefaultOptions,
				PriceTiers:            m.PriceTiers,
				ReferenceVideoBilling: m.ReferenceVideoBilling,
			})
		}
	}
	return &MCPBridgeModelsView{
		BrandName: s.appearanceBrandName(),
		Models:    items,
	}, nil
}

func (s *Service) MCPBridgeCreateTask(userID string, req MCPBridgeTaskRequest, traceID, requestID string) (*MCPBridgeTaskView, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != WorkbenchKindImage && kind != WorkbenchKindVideo {
		return nil, BadAuthRequest("任务类型仅支持 image 或 video")
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, BadAuthRequest("提示词不能为空")
	}
	channelID := strings.TrimSpace(req.ChannelID)
	modelKey := strings.TrimSpace(req.Model)
	logicalModelID := strings.TrimSpace(req.LogicalModelID)
	if channelID == "" && logicalModelID == "" {
		resolvedChannelID, resolvedModelKey, resolveErr := s.resolveMCPModelChoice(user, kind, modelKey)
		if resolveErr != nil {
			return nil, resolveErr
		}
		channelID = resolvedChannelID
		modelKey = resolvedModelKey
	}

	refs := make([]workbench.TaskReference, 0, len(req.References))
	for _, ref := range req.References {
		resID := strings.TrimPrefix(strings.TrimSpace(ref.ResourceID), "resource:")
		if resID == "" {
			continue
		}
		refKind := strings.ToLower(strings.TrimSpace(ref.Kind))
		if refKind == "" {
			refKind = "image"
		}
		refs = append(refs, workbench.TaskReference{
			ResourceID: resID,
			Kind:       refKind,
			Role:       strings.TrimSpace(ref.Role),
		})
	}

	task, err := s.CreateWorkbenchTask(user.ID, WorkbenchTaskInput{
		Kind:           kind,
		Prompt:         prompt,
		Model:          modelKey,
		ChannelID:      channelID,
		LogicalModelID: logicalModelID,
		Parameters:     req.Parameters,
		References:     refs,
	}, traceID, requestID)
	if err != nil {
		return nil, err
	}
	return s.mcpTaskView(user.ID, task), nil
}

func (s *Service) resolveMCPModelChoice(user *model.User, kind, selector string) (string, string, error) {
	modelsView, err := s.MCPBridgeModels(user.ID, kind)
	if err != nil {
		return "", "", err
	}
	if len(modelsView.Models) == 0 {
		return "", "", BadAuthRequest("当前账号暂无可用的" + map[string]string{"image": "图片", "video": "视频"}[kind] + "模型")
	}
	selector = strings.TrimSpace(selector)
	if selector == "" {
		first := modelsView.Models[0]
		return first.ChannelID, first.ModelKey, nil
	}
	if ch, mk, ok := strings.Cut(selector, ":"); ok && ch != "" && mk != "" {
		for _, item := range modelsView.Models {
			if item.ChannelID == ch && strings.EqualFold(item.ModelKey, mk) {
				return item.ChannelID, item.ModelKey, nil
			}
		}
	}
	for _, item := range modelsView.Models {
		if strings.EqualFold(item.ModelKey, selector) {
			return item.ChannelID, item.ModelKey, nil
		}
	}
	for _, item := range modelsView.Models {
		if strings.EqualFold(item.DisplayName, selector) {
			return item.ChannelID, item.ModelKey, nil
		}
	}
	return "", "", BadAuthRequest(fmt.Sprintf("未找到可用模型 %q，请先调用 list_models 查询当前可用模型", selector))
}

func (s *Service) MCPBridgeTask(userID, taskID string) (*MCPBridgeTaskView, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	task, err := s.Task(user.ID, strings.TrimSpace(taskID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound("任务不存在")
		}
		return nil, err
	}
	return s.mcpTaskView(user.ID, task), nil
}

func (s *Service) MCPBridgeTasks(userID, kind string, activeOnly bool, limit int) ([]MCPBridgeTaskSummary, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" && kind != WorkbenchKindImage && kind != WorkbenchKindVideo {
		return nil, BadAuthRequest("筛选类型仅支持 image 或 video")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.TasksWithOptions(user.ID, TaskListOptions{
		Limit:         limit,
		ActiveOnly:    activeOnly,
		WorkbenchKind: kind,
	})
	if err != nil {
		return nil, err
	}
	result := make([]MCPBridgeTaskSummary, 0, len(rows))
	for _, row := range rows {
		result = append(result, MCPBridgeTaskSummary{
			ID:          row.ID,
			Status:      string(row.Status),
			Stage:       row.Stage,
			Progress:    row.Progress,
			Type:        row.Type,
			Model:       row.Model,
			Prompt:      row.Prompt,
			Error:       row.Error,
			PreviewURL:  absolutizeMCPResourceURL(row.PreviewURL),
			PreviewKind: row.PreviewKind,
			CreatedAt:   row.CreatedAt,
		})
	}
	return result, nil
}

func (s *Service) MCPBridgeReferences(userID, kind, query string, page, pageSize int) (*MCPBridgeReferencesView, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" && kind != "image" && kind != "video" && kind != "audio" {
		return nil, BadAuthRequest("素材类型仅支持 image、video 或 audio")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	assetPage, err := s.UserAssetsPage(user.ID, page, pageSize, UserAssetPageFilter{
		Kind:  kind,
		Query: strings.TrimSpace(query),
	})
	if err != nil {
		return nil, err
	}
	items := make([]MCPBridgeReferenceItem, 0, len(assetPage.Assets))
	accessReqs := make([]ResourceAccessRequest, 0, len(assetPage.Assets))
	for _, raw := range assetPage.Assets {
		var payload map[string]any
		if json.Unmarshal(raw, &payload) != nil || payload == nil {
			continue
		}
		assetID := strings.TrimSpace(stringValue(payload["id"]))
		assetKind := strings.TrimSpace(stringValue(payload["kind"]))
		category := strings.TrimSpace(stringValue(payload["category"]))
		name := strings.TrimSpace(stringValue(payload["name"]))
		if name == "" {
			name = strings.TrimSpace(stringValue(payload["title"]))
		}
		resID := extractResourceIDFromMap(payload)
		if resID == "" {
			continue
		}
		items = append(items, MCPBridgeReferenceItem{
			AssetID:    assetID,
			ResourceID: resID,
			Name:       defaultString(name, resID),
			Kind:       defaultString(assetKind, "image"),
			Category:   category,
		})
		accessReqs = append(accessReqs, ResourceAccessRequest{
			ResourceID: resID,
			AccessOptions: ResourceAccessOptions{
				Variant: assets.VariantOriginal,
				Purpose: assets.PurposeDisplay,
			},
		})
	}
	if len(accessReqs) > 0 {
		if resolved, accessErr := s.ResourceAccessBatch(user.ID, accessReqs); accessErr == nil {
			byID := make(map[string]string, len(resolved))
			for _, item := range resolved {
				if item.Access != nil && strings.TrimSpace(item.Access.URL) != "" {
					byID[item.ResourceID] = absolutizeMCPResourceURL(item.Access.URL)
				}
			}
			for i := range items {
				items[i].URL = byID[items[i].ResourceID]
			}
		}
	}
	return &MCPBridgeReferencesView{
		Items:    items,
		Page:     assetPage.Page,
		PageSize: assetPage.PageSize,
		Total:    assetPage.Total,
		HasMore:  assetPage.HasMore,
	}, nil
}

func (s *Service) mcpTaskView(userID string, task *model.Task) *MCPBridgeTaskView {
	view := &MCPBridgeTaskView{
		ID:                           task.ID,
		Status:                       string(task.Status),
		Stage:                        task.Stage,
		Progress:                     task.Progress,
		Type:                         task.Type,
		WorkbenchKind:                task.WorkbenchKind,
		Model:                        task.Model,
		Prompt:                       task.Prompt,
		Error:                        task.Error,
		BillingOrderID:               task.BillingOrderID,
		AuthorizedChargeMicrocredits: task.AuthorizedChargeMicrocredits,
		Outputs:                      []MCPBridgeTaskOutput{},
		CreatedAt:                    task.CreatedAt,
		StartedAt:                    task.StartedAt,
		CompletedAt:                  task.CompletedAt,
	}
	ids := extractAllTaskOutputResources(task.ResultJSON)
	if len(ids) == 0 {
		return view
	}
	mediaKind := taskOutputMediaType(task.Type)
	reqs := make([]ResourceAccessRequest, 0, len(ids))
	for _, id := range ids {
		reqs = append(reqs, ResourceAccessRequest{
			ResourceID: id,
			AccessOptions: ResourceAccessOptions{
				Variant: assets.VariantOriginal,
				Purpose: assets.PurposeDisplay,
			},
		})
	}
	resolved, err := s.ResourceAccessBatch(userID, reqs)
	if err != nil {
		for _, id := range ids {
			view.Outputs = append(view.Outputs, MCPBridgeTaskOutput{
				ResourceID: id,
				Kind:       mediaKind,
				URL:        absolutizeMCPResourceURL("/api/resources/" + id + "/file"),
			})
		}
		return view
	}
	for _, res := range resolved {
		output := MCPBridgeTaskOutput{
			ResourceID: res.ResourceID,
			Kind:       mediaKind,
		}
		if res.Access != nil {
			output.URL = absolutizeMCPResourceURL(res.Access.URL)
			if res.Access.RelayURL != "" {
				output.RelayURL = absolutizeMCPResourceURL(res.Access.RelayURL)
			}
		} else {
			output.URL = absolutizeMCPResourceURL("/api/resources/" + res.ResourceID + "/file")
		}
		view.Outputs = append(view.Outputs, output)
	}
	return view
}

func extractAllTaskOutputResources(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return nil
	}
	seen := make(map[string]struct{})
	order := make([]string, 0, 4)
	var walk func(any)
	walk = func(node any) {
		switch item := node.(type) {
		case []any:
			for _, child := range item {
				walk(child)
			}
		case map[string]any:
			for _, key := range []string{"resourceId", "storageKey", "url", "resultUrl", "outputUrl"} {
				if rawVal, ok := item[key].(string); ok {
					text := strings.TrimSpace(rawVal)
					var id string
					if strings.HasPrefix(text, "resource:") {
						id = strings.TrimPrefix(text, "resource:")
					} else if key == "resourceId" && text != "" {
						id = text
					} else {
						id = resourceIDFromFileURL(text)
					}
					if id != "" {
						if _, exists := seen[id]; !exists {
							seen[id] = struct{}{}
							order = append(order, id)
						}
					}
				}
			}
			keys := make([]string, 0, len(item))
			for k := range item {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(item[k])
			}
		}
	}
	walk(value)
	return order
}

func extractResourceIDFromMap(payload map[string]any) string {
	for _, key := range []string{"resourceId", "storageKey", "coverStorageKey", "url"} {
		if raw, ok := payload[key].(string); ok {
			text := strings.TrimSpace(raw)
			if strings.HasPrefix(text, "resource:") {
				return strings.TrimPrefix(text, "resource:")
			}
			if key == "resourceId" && text != "" {
				return text
			}
			if id := resourceIDFromFileURL(text); id != "" {
				return id
			}
		}
	}
	if nested, ok := payload["data"].(map[string]any); ok {
		return extractResourceIDFromMap(nested)
	}
	return ""
}

func absolutizeMCPResourceURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("CANVAS_PUBLIC_BASE_URL")), "/")
	if base == "" {
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return base + raw
}

func formatMCPCredits(micro int64) string {
	negative := micro < 0
	if negative {
		micro = -micro
	}
	whole := micro / CreditScale
	frac := micro % CreditScale
	if frac == 0 {
		if negative {
			return fmt.Sprintf("-%d", whole)
		}
		return fmt.Sprintf("%d", whole)
	}
	fracStr := strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	if negative {
		return fmt.Sprintf("-%d.%s", whole, fracStr)
	}
	return fmt.Sprintf("%d.%s", whole, fracStr)
}

type MCPBridgeCreateDramaRequest struct {
	Name         string              `json:"name"`
	SourceText   string              `json:"sourceText,omitempty"`
	Chapters     []DramaChapterInput `json:"chapters,omitempty"`
	SourceFormat string              `json:"sourceFormat,omitempty"`
	AspectRatio  string              `json:"aspectRatio,omitempty"`
	StyleName    string              `json:"styleName,omitempty"`
	StylePrompt  string              `json:"stylePrompt,omitempty"`
	Start        bool                `json:"start"`
}

func (s *Service) MCPBridgeCreateDrama(userID string, input MCPBridgeCreateDramaRequest) (any, error) {
	user, err := s.activeMCPBridgeUser(userID)
	if err != nil {
		return nil, err
	}
	preset, err := s.RecommendedDramaSettingsPreset(user.ID)
	if err != nil {
		return nil, err
	}
	req := preset.NewCreationRequest()
	req.Name = strings.TrimSpace(input.Name)
	if req.Name == "" {
		return nil, BadAuthRequest("短剧片名 name 不能为空")
	}
	format := strings.ToLower(strings.TrimSpace(input.SourceFormat))
	if format == "" {
		format = "script"
	}
	if format != "novel" && format != "script" && format != "storyboard" {
		return nil, BadAuthRequest("素材类型 sourceFormat 仅支持 novel、script 或 storyboard")
	}
	req.SourceFormat = format
	if len(input.Chapters) > 0 {
		req.Chapters = input.Chapters
	} else if text := strings.TrimSpace(input.SourceText); text != "" {
		req.Chapters = []DramaChapterInput{{Title: "第 1 集", Text: text}}
	}
	if len(req.Chapters) == 0 {
		return nil, BadAuthRequest("请至少提供 sourceText 或 chapters 原文内容")
	}
	if ratio := strings.TrimSpace(input.AspectRatio); ratio != "" {
		req.Settings.AspectRatio = ratio
	}
	if styleName := strings.TrimSpace(input.StyleName); styleName != "" {
		req.Settings.StyleName = styleName
	}
	if stylePrompt := strings.TrimSpace(input.StylePrompt); stylePrompt != "" {
		req.Settings.StylePrompt = stylePrompt
	}
	req.Start = input.Start
	if !req.Start {
		rawSource := strings.TrimSpace(input.SourceText)
		if rawSource == "" {
			var parts []string
			for _, ch := range req.Chapters {
				parts = append(parts, strings.TrimSpace(ch.Title)+"\n"+strings.TrimSpace(ch.Text))
			}
			rawSource = strings.Join(parts, "\n\n")
		}
		req.Draft = &DramaDraftForm{SourceText: rawSource}
	}
	return s.CreateDrama(user.ID, req)
}
