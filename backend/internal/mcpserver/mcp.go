package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mcpProtocolVersion = "2025-03-26"
	mcpServerName      = "huabu-app-mcp"
	mcpServerVersion   = "1.0.0"
	maxWaitSeconds     = 15
)

type rpmLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
}

func newRPMLimiter() *rpmLimiter {
	return &rpmLimiter{buckets: make(map[string][]time.Time)}
}

func (l *rpmLimiter) Allow(tokenID string, limit int, now time.Time) bool {
	if limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	history := l.buckets[tokenID]
	kept := history[:0]
	for _, ts := range history {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		l.buckets[tokenID] = kept
		return false
	}
	kept = append(kept, now)
	l.buckets[tokenID] = kept
	return true
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (s *Server) handleMCPPost(w http.ResponseWriter, r *http.Request) {
	token, authErr := s.authenticateMCPBearer(r)
	if authErr != nil {
		s.writeMCPUnauthorized(w, authErr.Error())
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, jsonRPCError(nil, -32700, "读取请求失败"))
		return
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, jsonRPCError(nil, -32700, "JSON 格式无效"))
		return
	}
	if strings.TrimSpace(req.Method) == "" {
		writeJSON(w, http.StatusBadRequest, jsonRPCError(req.ID, -32600, "缺少 method 字段"))
		return
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, jsonRPCResult(req.ID, map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    mcpServerName,
				"version": mcpServerVersion,
			},
			"instructions": fmt.Sprintf(
				"你是连接 %s 的三方智能体mcp 插件，同时支持「通用图片/视频生成与资产库」和「短剧制作」两类能力。生图生视频前请先调 list_models 核对模型参数并用 get_task_status（waitSeconds=10）获取结果；操作短剧时请先用 list_dramas / get_drama_summary / get_drama_episode 读取作品与分镜，再修改镜头或按段调用 generate_drama_segments。",
				s.cfg.BrandName,
			),
		}))
	case "ping":
		writeJSON(w, http.StatusOK, jsonRPCResult(req.ID, map[string]any{}))
	case "tools/list":
		writeJSON(w, http.StatusOK, jsonRPCResult(req.ID, map[string]any{"tools": mcpToolDefinitions(s.cfg.BrandName)}))
	case "tools/call":
		s.handleMCPToolCall(w, r, token, req.ID, req.Params)
	default:
		writeJSON(w, http.StatusOK, jsonRPCError(req.ID, -32601, "不支持的方法: "+req.Method))
	}
}

func (s *Server) handleMCPGet(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", "POST")
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (s *Server) authenticateMCPBearer(r *http.Request) (*TokenRecord, error) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return nil, errors.New("缺少 Bearer 访问凭证")
	}
	rawToken := strings.TrimSpace(auth[7:])
	return s.store.AuthenticateToken(rawToken, s.now())
}

func (s *Server) writeMCPUnauthorized(w http.ResponseWriter, msg string) {
	challenge := fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource", scope="mcp"`, s.cfg.PublicBaseURL)
	w.Header().Set("WWW-Authenticate", challenge)
	writeJSON(w, http.StatusUnauthorized, jsonRPCError(nil, -32001, msg))
}

func (s *Server) handleMCPToolCall(w http.ResponseWriter, r *http.Request, token *TokenRecord, id any, rawParams json.RawMessage) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		writeJSON(w, http.StatusOK, jsonRPCError(id, -32602, "缺少工具名称 name"))
		return
	}
	if params.Arguments == nil {
		params.Arguments = map[string]any{}
	}
	toolName := strings.TrimSpace(params.Name)
	now := s.now()

	if !s.limiter.Allow(token.ID, token.RPMLimit, now) {
		msg := fmt.Sprintf("触发防刷频率限制：当前密钥每分钟最多调用 %d 次，请稍后再试", token.RPMLimit)
		_ = s.store.RecordUsage(UsageLogRecord{TokenID: token.ID, UserID: token.UserID, ToolName: toolName, Status: "rate_limited", ErrorText: msg, CreatedAt: now})
		writeJSON(w, http.StatusOK, jsonRPCResult(id, mcpToolError(msg)))
		return
	}

	isBillableTool := toolName == "generate_image" || toolName == "generate_video" || toolName == "generate_drama_segments" || (toolName == "create_drama_project" && boolArg(params.Arguments, "start"))
	if isBillableTool {
		unlockBudget := s.lockTokenBudget(token.ID)
		defer unlockBudget()
		// 加锁后实时重读今日已用额度，防止并发请求时间差穿仓（TOCTOU）。
		if token.DailyLimitMicrocredits > 0 {
			spentNow := s.store.TodaySpentForToken(token.ID, now)
			if spentNow >= token.DailyLimitMicrocredits {
				msg := fmt.Sprintf("已达到当前密钥设置的每日积分上限（已用 %s / 上限 %s 积分），可在 %s/mcp 调高限额或等待次日 00:00（北京时间）重置",
					FormatCredits(spentNow), token.DailyLimitCredits, strings.TrimRight(s.cfg.MainSitePublicURL, "/"))
				_ = s.store.RecordUsage(UsageLogRecord{TokenID: token.ID, UserID: token.UserID, ToolName: toolName, Status: "budget_blocked", ErrorText: msg, CreatedAt: now})
				writeJSON(w, http.StatusOK, jsonRPCResult(id, mcpToolError(msg)))
				return
			}
		}
	}

	payload, usageMeta, err := s.dispatchMCPTool(r.Context(), token, toolName, params.Arguments)
	if err != nil {
		_ = s.store.RecordUsage(UsageLogRecord{
			TokenID:   token.ID,
			UserID:    token.UserID,
			ToolName:  toolName,
			Model:     usageMeta.Model,
			Status:    "error",
			ErrorText: err.Error(),
			CreatedAt: now,
		})
		writeJSON(w, http.StatusOK, jsonRPCResult(id, mcpToolError(err.Error())))
		return
	}

	_ = s.store.RecordUsage(UsageLogRecord{
		TokenID:            token.ID,
		UserID:             token.UserID,
		ToolName:           toolName,
		TaskID:             usageMeta.TaskID,
		Model:              usageMeta.Model,
		ChargeMicrocredits: usageMeta.ChargeMicrocredits,
		Status:             "ok",
		CreatedAt:          now,
	})
	writeJSON(w, http.StatusOK, jsonRPCResult(id, mcpToolSuccess(payload)))
}

type toolUsageMeta struct {
	TaskID             string
	Model              string
	ChargeMicrocredits int64
}

func (s *Server) dispatchMCPTool(ctx context.Context, token *TokenRecord, name string, args map[string]any) (any, toolUsageMeta, error) {
	switch name {
	case "list_models":
		capability := strArg(args, "type")
		models, err := s.bridge.ListModels(ctx, token.UserID, capability)
		return models, toolUsageMeta{}, err

	case "get_account_status":
		acct, err := s.bridge.GetAccount(ctx, token.UserID)
		if err != nil {
			return nil, toolUsageMeta{}, err
		}
		return map[string]any{
			"account": acct,
			"tokenGuard": map[string]any{
				"tokenName":         token.Name,
				"todaySpentCredits": token.TodaySpentCredits,
				"dailyLimitCredits": token.DailyLimitCredits,
				"unlimited":         token.DailyLimitMicrocredits == 0,
				"rpmLimit":          token.RPMLimit,
			},
		}, toolUsageMeta{}, nil

	case "generate_image":
		return s.runGenerateTool(ctx, token, "image", args)

	case "generate_video":
		return s.runGenerateTool(ctx, token, "video", args)

	case "get_task_status":
		taskID := strArg(args, "taskId")
		if taskID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 taskId")
		}
		waitSec := intArg(args, "waitSeconds", 0)
		if waitSec < 0 {
			waitSec = 0
		}
		if waitSec > maxWaitSeconds {
			waitSec = maxWaitSeconds
		}
		deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
		for {
			task, err := s.bridge.GetTask(ctx, token.UserID, taskID)
			if err != nil {
				return nil, toolUsageMeta{}, err
			}
			if isTerminalTaskStatus(task.Status) || time.Now().After(deadline) {
				return task, toolUsageMeta{TaskID: task.ID, Model: task.Model}, nil
			}
			select {
			case <-ctx.Done():
				return task, toolUsageMeta{TaskID: task.ID, Model: task.Model}, nil
			case <-time.After(1500 * time.Millisecond):
			}
		}

	case "list_tasks":
		kind := strArg(args, "kind")
		activeOnly := boolArg(args, "activeOnly")
		limit := intArg(args, "limit", 20)
		tasks, err := s.bridge.ListTasks(ctx, token.UserID, kind, activeOnly, limit)
		return tasks, toolUsageMeta{}, err

	case "list_references":
		kind := strArg(args, "kind")
		query := strArg(args, "query")
		page := intArg(args, "page", 1)
		pageSize := intArg(args, "pageSize", 20)
		refs, err := s.bridge.ListReferences(ctx, token.UserID, kind, query, page, pageSize)
		return refs, toolUsageMeta{}, err

	case "list_dramas":
		q := url.Values{}
		if v := strArg(args, "query"); v != "" {
			q.Set("q", v)
		}
		if v := strArg(args, "status"); v != "" {
			q.Set("status", v)
		}
		if p := intArg(args, "page", 1); p > 0 {
			q.Set("page", strconv.Itoa(p))
		}
		if ps := intArg(args, "pageSize", 20); ps > 0 {
			q.Set("pageSize", strconv.Itoa(ps))
		}
		suffix := ""
		if enc := q.Encode(); enc != "" {
			suffix = "?" + enc
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodGet, suffix, nil)
		return res, toolUsageMeta{}, err

	case "get_drama_summary":
		projectID := strArg(args, "projectId")
		if projectID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId")
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodGet, "/"+url.PathEscape(projectID), nil)
		return res, toolUsageMeta{TaskID: projectID}, err

	case "list_drama_cast":
		projectID := strArg(args, "projectId")
		if projectID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId")
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodGet, "/"+url.PathEscape(projectID)+"/cast", nil)
		return res, toolUsageMeta{TaskID: projectID}, err

	case "get_drama_episode":
		projectID := strArg(args, "projectId")
		episodeID := strArg(args, "episodeId")
		if projectID == "" || episodeID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId 或 episodeId")
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodGet, "/"+url.PathEscape(projectID)+"/episodes/"+url.PathEscape(episodeID), nil)
		return res, toolUsageMeta{TaskID: episodeID}, err

	case "create_drama_project":
		name := strArg(args, "name")
		if name == "" {
			return nil, toolUsageMeta{}, errors.New("短剧片名 name 不能为空")
		}
		body := map[string]any{
			"name":  name,
			"start": boolArg(args, "start"),
		}
		for _, k := range []string{"sourceText", "sourceFormat", "aspectRatio", "styleName", "stylePrompt", "chapters"} {
			if v, ok := args[k]; ok && v != nil {
				body[k] = v
			}
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodPost, "", body)
		return res, toolUsageMeta{Model: "short-drama"}, err

	case "update_drama_shot":
		projectID := strArg(args, "projectId")
		shotID := strArg(args, "shotId")
		if projectID == "" || shotID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId 或 shotId")
		}
		patch := map[string]any{}
		for _, k := range []string{"speaker", "dialogue", "action", "shotSize", "camera", "imagePrompt", "videoPrompt", "transition", "durationSeconds"} {
			if v, ok := args[k]; ok && v != nil {
				patch[k] = v
			}
		}
		if len(patch) == 0 {
			return nil, toolUsageMeta{}, errors.New("请至少提供一个需要修改的镜头字段（如 action、dialogue、shotSize、camera）")
		}
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodPatch, "/"+url.PathEscape(projectID)+"/shots/"+url.PathEscape(shotID), patch)
		return res, toolUsageMeta{TaskID: shotID}, err

	case "update_drama_segment_prompt":
		projectID := strArg(args, "projectId")
		episodeID := strArg(args, "episodeId")
		if projectID == "" || episodeID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId 或 episodeId")
		}
		segmentIndex := intArg(args, "segmentIndex", -1)
		if segmentIndex < 0 {
			return nil, toolUsageMeta{}, errors.New("segmentIndex 必须为大于等于 0 的剧情段序号")
		}
		if _, hasPrompt := args["videoPrompt"]; !hasPrompt {
			return nil, toolUsageMeta{}, errors.New("缺少参数 videoPrompt")
		}
		promptVal := strArg(args, "videoPrompt")
		patch := map[string]any{
			"videoPromptOverride": promptVal,
		}
		if rev := intArg(args, "expectedRevision", 0); rev > 0 {
			patch["expectedRevision"] = rev
		}
		suffix := fmt.Sprintf("/%s/episodes/%s/segments/%d", url.PathEscape(projectID), url.PathEscape(episodeID), segmentIndex)
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodPatch, suffix, patch)
		return res, toolUsageMeta{TaskID: fmt.Sprintf("%s#%d", episodeID, segmentIndex)}, err

	case "generate_drama_segments":
		projectID := strArg(args, "projectId")
		episodeID := strArg(args, "episodeId")
		if projectID == "" || episodeID == "" {
			return nil, toolUsageMeta{}, errors.New("缺少参数 projectId 或 episodeId")
		}
		segIndexes := intSliceArg(args, "segments")
		if len(segIndexes) == 0 {
			return nil, toolUsageMeta{}, errors.New("请提供至少一个剧情段序号 segments（如 [0] 或 [0, 1]）")
		}
		action := strings.ToLower(defaultStr(strArg(args, "action"), "video"))
		endpoint := "/segments/generate"
		if action == "prompts" {
			endpoint = "/segments/prompts"
		} else if action != "video" {
			return nil, toolUsageMeta{}, errors.New("action 仅支持 video（生成段视频）或 prompts（AI 撰写提示词）")
		}
		reqBody := map[string]any{
			"segments":     segIndexes,
			"onlySelected": true,
		}
		suffix := fmt.Sprintf("/%s/episodes/%s%s", url.PathEscape(projectID), url.PathEscape(episodeID), endpoint)
		res, err := s.bridge.DramaJSON(ctx, token.UserID, http.MethodPost, suffix, reqBody)
		return res, toolUsageMeta{TaskID: episodeID, Model: "drama-" + action}, err

	default:
		return nil, toolUsageMeta{}, fmt.Errorf("未知工具: %s", name)
	}
}

func (s *Server) runGenerateTool(ctx context.Context, token *TokenRecord, kind string, args map[string]any) (any, toolUsageMeta, error) {
	prompt := strArg(args, "prompt")
	if prompt == "" {
		return nil, toolUsageMeta{}, errors.New("提示词 prompt 不能为空")
	}
	params := map[string]any{}
	if kind == "image" {
		for _, k := range []string{"size", "quality", "imageResolution", "count"} {
			if v, ok := args[k]; ok && v != nil {
				params[k] = v
			}
		}
	} else {
		for _, k := range []string{"seconds", "ratio", "resolution", "generateAudio", "watermark"} {
			if v, ok := args[k]; ok && v != nil {
				params[k] = v
			}
		}
	}
	refs := parseBridgeReferences(args["references"])
	req := BridgeTaskRequest{
		Kind:           kind,
		Prompt:         prompt,
		Model:          strArg(args, "model"),
		ChannelID:      strArg(args, "channelId"),
		LogicalModelID: strArg(args, "logicalModelId"),
		Parameters:     params,
		References:     refs,
	}
	task, err := s.bridge.CreateTask(ctx, token.UserID, req)
	if err != nil {
		return nil, toolUsageMeta{Model: req.Model}, err
	}
	return task, toolUsageMeta{
		TaskID:             task.ID,
		Model:              task.Model,
		ChargeMicrocredits: task.AuthorizedChargeMicrocredits,
	}, nil
}

func parseBridgeReferences(raw any) []BridgeTaskReference {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil
	}
	out := make([]BridgeTaskReference, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if id := strings.TrimPrefix(strings.TrimSpace(v), "resource:"); id != "" {
				out = append(out, BridgeTaskReference{ResourceID: id, Kind: "image"})
			}
		case map[string]any:
			id := strings.TrimPrefix(strArg(v, "resourceId"), "resource:")
			if id == "" {
				continue
			}
			kind := defaultStr(strArg(v, "kind"), "image")
			out = append(out, BridgeTaskReference{
				ResourceID: id,
				Kind:       kind,
				Role:       strArg(v, "role"),
			})
		}
	}
	return out
}

func isTerminalTaskStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "succeeded", "success", "failed", "cancelled", "canceled":
		return true
	default:
		return false
	}
}

func strArg(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func intArg(m map[string]any, key string, fallback int) int {
	v, ok := m[key]
	if !ok || v == nil {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return fallback
	}
}

func boolArg(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func intSliceArg(m map[string]any, key string) []int {
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(items))
	for _, item := range items {
		switch n := item.(type) {
		case float64:
			if int(n) >= 0 {
				out = append(out, int(n))
			}
		case int:
			if n >= 0 {
				out = append(out, n)
			}
		}
	}
	return out
}

func jsonRPCResult(id any, result any) map[string]any {
	return map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	}
}

func jsonRPCError(id any, code int, message string) map[string]any {
	return map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
}

func mcpToolSuccess(payload any) map[string]any {
	raw, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": string(raw)},
		},
		"isError": false,
	}
}

func mcpToolError(message string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": message},
		},
		"isError": true,
	}
}

func mcpToolDefinitions(brandName string) []map[string]any {
	brand := defaultStr(brandName, "画布APP")
	return []map[string]any{
		{
			"name":        "list_models",
			"description": fmt.Sprintf("查询当前%s账号可用的图片和视频模型、规格与价格信息。调用生成工具前建议先执行此工具。", brand),
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"type": map[string]any{
						"type":        "string",
						"enum":        []string{"image", "video"},
						"description": "可选，按 image 或 video 筛选模型类型",
					},
				},
			},
		},
		{
			"name":        "get_account_status",
			"description": "查询当前授权账号、用户分组、可用积分余额及当前密钥的今日用量与防烧钱限额。",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "generate_image",
			"description": fmt.Sprintf("提交一张或多张 AI 图片生成任务，扣减%s站内积分并自动沉淀到用户的素材库与任务记录。", brand),
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"prompt"},
				"properties": map[string]any{
					"prompt":          map[string]any{"type": "string", "description": "生图提示词"},
					"model":           map[string]any{"type": "string", "description": "模型标识（来自 list_models），留空自动使用首个可用图片模型"},
					"channelId":       map[string]any{"type": "string", "description": "可选，指定渠道 ID"},
					"size":            map[string]any{"type": "string", "description": "画面比例或尺寸，如 16:9、9:16、1:1"},
					"quality":         map[string]any{"type": "string", "description": "画质档位"},
					"imageResolution": map[string]any{"type": "string", "description": "分辨率档位，如 1k、2k、4k"},
					"count":           map[string]any{"type": "integer", "description": "生成张数（默认 1）"},
					"references": map[string]any{
						"type":        "array",
						"description": "可选参考图列表（来自 list_references 返回的 resourceId）",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"resourceId": map[string]any{"type": "string"},
								"kind":       map[string]any{"type": "string", "enum": []string{"image"}},
							},
						},
					},
				},
			},
		},
		{
			"name":        "generate_video",
			"description": fmt.Sprintf("提交 AI 视频生成任务（支持文生视频、图生视频、首尾帧参考），扣减%s站内积分并沉淀到用户素材库。", brand),
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"prompt"},
				"properties": map[string]any{
					"prompt":        map[string]any{"type": "string", "description": "视频提示词"},
					"model":         map[string]any{"type": "string", "description": "模型标识（来自 list_models），留空自动使用首个可用视频模型"},
					"channelId":     map[string]any{"type": "string", "description": "可选，指定渠道 ID"},
					"seconds":       map[string]any{"type": "integer", "description": "视频时长（秒）"},
					"ratio":         map[string]any{"type": "string", "description": "画面比例，如 16:9、9:16、1:1"},
					"resolution":    map[string]any{"type": "string", "description": "视频分辨率，如 720p、1080p"},
					"generateAudio": map[string]any{"type": "boolean", "description": "是否同时生成声音（需模型支持）"},
					"references": map[string]any{
						"type":        "array",
						"description": "可选参考素材列表（来自 list_references 的 resourceId）",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"resourceId": map[string]any{"type": "string"},
								"kind":       map[string]any{"type": "string", "enum": []string{"image", "video", "audio"}},
								"role":       map[string]any{"type": "string", "description": "可选角色，如 first_frame、last_frame、reference"},
							},
						},
					},
				},
			},
		},
		{
			"name":        "get_task_status",
			"description": "查询异步图片/视频任务的最新进度与结果链接；支持传 waitSeconds（0-15秒）短轮询等待出图。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"taskId"},
				"properties": map[string]any{
					"taskId":      map[string]any{"type": "string", "description": "任务 ID"},
					"waitSeconds": map[string]any{"type": "integer", "description": "最多等待秒数（0-15），默认 0 立即返回"},
				},
			},
		},
		{
			"name":        "list_tasks",
			"description": fmt.Sprintf("查看当前%s账号最近的图片/视频生成任务列表。", brand),
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":       map[string]any{"type": "string", "enum": []string{"image", "video"}},
					"activeOnly": map[string]any{"type": "boolean", "description": "仅查看进行中的任务"},
					"limit":      map[string]any{"type": "integer", "description": "返回条数（1-50，默认 20）"},
				},
			},
		},
		{
			"name":        "list_references",
			"description": fmt.Sprintf("列出当前%s账号素材库中的图片/视频/音频，供 generate_image 或 generate_video 作为参考素材传入。", brand),
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":     map[string]any{"type": "string", "enum": []string{"image", "video", "audio"}},
					"query":    map[string]any{"type": "string", "description": "按素材名称搜索"},
					"page":     map[string]any{"type": "integer"},
					"pageSize": map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "list_dramas",
			"description": fmt.Sprintf("列出当前%s账号下的短剧制作项目列表（返回 projectId、名称、集数和进度状态）。", brand),
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "按短剧片名搜索"},
					"status":   map[string]any{"type": "string", "description": "按制作状态筛选，如 draft、running、paused、completed"},
					"page":     map[string]any{"type": "integer"},
					"pageSize": map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "get_drama_summary",
			"description": "查看指定短剧项目的总览设置、全部分集列表（含 episodeId 与出片统计）及待处理告警。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId"},
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "短剧项目 ID（来自 list_dramas）"},
				},
			},
		},
		{
			"name":        "list_drama_cast",
			"description": "查看指定短剧项目中的角色、场景、道具资产设定及参考图状态。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId"},
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "短剧项目 ID"},
				},
			},
		},
		{
			"name":        "get_drama_episode",
			"description": "读取指定短剧分集的全部镜头（shots）与剧情段（segments，含提示词、视频状态和关联参考图）。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId", "episodeId"},
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "短剧项目 ID"},
					"episodeId": map[string]any{"type": "string", "description": "分集 ID（来自 get_drama_summary）"},
				},
			},
		},
		{
			"name":        "create_drama_project",
			"description": "新建短剧项目（默认保存为草稿 start=false 更安全；明确传 start=true 时立即按预设启动自动改编与制作）。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":         map[string]any{"type": "string", "description": "短剧片名"},
					"sourceText":   map[string]any{"type": "string", "description": "单章剧本/小说/分镜正文（若未传 chapters 则必填）"},
					"sourceFormat": map[string]any{"type": "string", "enum": []string{"novel", "script", "storyboard"}, "description": "素材类型，默认 script"},
					"aspectRatio":  map[string]any{"type": "string", "description": "可选画幅比例，如 9:16 或 16:9"},
					"styleName":    map[string]any{"type": "string", "description": "可选画风名称"},
					"stylePrompt":  map[string]any{"type": "string", "description": "可选画风提示词"},
					"start":        map[string]any{"type": "boolean", "description": "是否立即启动制作，默认 false（先存草稿）"},
					"chapters": map[string]any{
						"type":        "array",
						"description": "可选多章原文数组",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title": map[string]any{"type": "string"},
								"text":  map[string]any{"type": "string"},
							},
						},
					},
				},
			},
		},
		{
			"name":        "update_drama_shot",
			"description": "修改短剧某个镜头的景别、运镜、画面动作、说话人、台词或时长（会自动同步可安全同步的提示词）。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId", "shotId"},
				"properties": map[string]any{
					"projectId":       map[string]any{"type": "string", "description": "短剧项目 ID"},
					"shotId":          map[string]any{"type": "string", "description": "镜头 ID（来自 get_drama_episode）"},
					"speaker":         map[string]any{"type": "string", "description": "说话人/角色名"},
					"dialogue":        map[string]any{"type": "string", "description": "台词或旁白"},
					"action":          map[string]any{"type": "string", "description": "画面动作与构图描述"},
					"shotSize":        map[string]any{"type": "string", "description": "景别，如特写、中景、全景"},
					"camera":          map[string]any{"type": "string", "description": "运镜方式，如固定镜头、缓推、跟拍"},
					"transition":      map[string]any{"type": "string", "description": "转场说明"},
					"durationSeconds": map[string]any{"type": "number", "description": "镜头时长（秒）"},
				},
			},
		},
		{
			"name":        "update_drama_segment_prompt",
			"description": "直接修改短剧某个剧情段的最终视频提示词（传空字符串表示恢复 AI 自动撰写的版本）。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId", "episodeId", "segmentIndex", "videoPrompt"},
				"properties": map[string]any{
					"projectId":        map[string]any{"type": "string", "description": "短剧项目 ID"},
					"episodeId":        map[string]any{"type": "string", "description": "分集 ID"},
					"segmentIndex":     map[string]any{"type": "integer", "description": "剧情段序号（从 0 开始）"},
					"videoPrompt":      map[string]any{"type": "string", "description": "最终视频提示词正文"},
					"expectedRevision": map[string]any{"type": "integer", "description": "可选乐观锁版本号"},
				},
			},
		},
		{
			"name":        "generate_drama_segments",
			"description": "对指定短剧分集的选中剧情段触发视频生成（action=video）或 AI 撰写提示词（action=prompts），受防烧钱限额保护并按站内价格计费。",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"projectId", "episodeId", "segments"},
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "短剧项目 ID"},
					"episodeId": map[string]any{"type": "string", "description": "分集 ID"},
					"segments": map[string]any{
						"type":        "array",
						"description": "需要处理的剧情段序号列表（从 0 开始，如 [0] 或 [0, 1]）",
						"items":       map[string]any{"type": "integer"},
					},
					"action": map[string]any{"type": "string", "enum": []string{"video", "prompts"}, "description": "video=生成段视频（默认），prompts=让 AI 重新撰写提示词"},
				},
			},
		},
	}
}
