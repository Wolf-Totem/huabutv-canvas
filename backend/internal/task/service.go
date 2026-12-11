package task

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/billing"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/protocol"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/storage"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type Channel struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	BaseURL   string            `json:"baseUrl"`
	HasAPIKey bool              `json:"hasApiKey"`
	APIKey    string            `json:"apiKey,omitempty"`
	ProxyURL  string            `json:"proxyUrl,omitempty"`
	Headers   map[string]string `json:"headers"`
	Enabled   bool              `json:"enabled"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

type ChannelModel struct {
	ID                string         `json:"id"`
	ChannelID         string         `json:"channelId"`
	ChannelName       string         `json:"channelName,omitempty"`
	ModelKey          string         `json:"modelKey"`
	DisplayName       string         `json:"displayName"`
	Capability        string         `json:"capability"`
	ProtocolID        string         `json:"protocolId"`
	PriceMicrocredits int64          `json:"priceMicrocredits"`
	Pricing           map[string]any `json:"pricing,omitempty"`
	Enabled           bool           `json:"enabled"`
	SortOrder         int            `json:"sortOrder"`
	HealthRate        int            `json:"healthRate,omitempty"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

type Task struct {
	ID             string          `json:"id"`
	UserID         string          `json:"userId"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Capability     string          `json:"capability"`
	ChannelID      string          `json:"channelId"`
	ModelKey       string          `json:"modelKey"`
	ProtocolID     string          `json:"protocolId"`
	Status         string          `json:"status"`
	Progress       int             `json:"progress"`
	Prompt         string          `json:"prompt"`
	Input          json.RawMessage `json:"input"`
	Result         json.RawMessage `json:"result"`
	ErrorMsg       string          `json:"errorMsg,omitempty"`
	ProviderTaskID string          `json:"providerTaskId,omitempty"`
	BillingOrderID string          `json:"billingOrderId,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	CompletedAt    *time.Time      `json:"completedAt,omitempty"`
}

type Event struct {
	TaskID   string `json:"taskId"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	Message  string `json:"message,omitempty"`
	Result   any    `json:"result,omitempty"`
}

type Service struct {
	db       *database.DB
	crypto   *kernel.Crypto
	config   *configcenter.Center
	billing  *billing.Service
	storage  *storage.Service
	protocol *protocol.Engine
	worker   *kernel.SafeWorker
	locks    *kernel.KeyedLocker

	subMu       sync.RWMutex
	subscribers map[string]map[chan Event]struct{}
}

func NewService(db *database.DB, crypto *kernel.Crypto, cfg *configcenter.Center, bill *billing.Service, st *storage.Service, proto *protocol.Engine, worker *kernel.SafeWorker) *Service {
	return &Service{
		db:          db,
		crypto:      crypto,
		config:      cfg,
		billing:     bill,
		storage:     st,
		protocol:    proto,
		worker:      worker,
		locks:       kernel.NewKeyedLocker(),
		subscribers: make(map[string]map[chan Event]struct{}),
	}
}

func (s *Service) Subscribe(taskID string) (<-chan Event, func()) {
	ch := make(chan Event, 16)
	s.subMu.Lock()
	if s.subscribers[taskID] == nil {
		s.subscribers[taskID] = make(map[chan Event]struct{})
	}
	s.subscribers[taskID][ch] = struct{}{}
	s.subMu.Unlock()

	return ch, func() {
		s.subMu.Lock()
		if set, ok := s.subscribers[taskID]; ok {
			delete(set, ch)
			if len(set) == 0 {
				delete(s.subscribers, taskID)
			}
		}
		s.subMu.Unlock()
		close(ch)
	}
}

func (s *Service) publish(ev Event) {
	s.subMu.RLock()
	set := s.subscribers[ev.TaskID]
	for ch := range set {
		select {
		case ch <- ev:
		default:
		}
	}
	s.subMu.RUnlock()
}

// --- Channels & Models ---

func (s *Service) UpsertChannel(ctx context.Context, in Channel) (*Channel, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.BaseURL) == "" {
		return nil, kernel.BadRequest("invalid_channel", "渠道名称和 Base URL 不能为空")
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = kernel.NewID("chn")
	}
	var keyEnc string
	if trimmedKey := strings.TrimSpace(in.APIKey); trimmedKey != "" && trimmedKey != "********" {
		var err error
		keyEnc, err = s.crypto.Encrypt("channel:"+id, trimmedKey)
		if err != nil {
			return nil, kernel.Internal("加密渠道密钥失败", err)
		}
	} else {
		_ = s.db.QueryRow(ctx, `SELECT api_key_enc FROM channels WHERE id = ?`, id).Scan(&keyEnc)
	}
	if in.Headers == nil {
		in.Headers = map[string]string{}
	}
	rawHeaders, _ := json.Marshal(in.Headers)
	now := time.Now().UTC()
	_, err := s.db.Exec(ctx, `
		INSERT INTO channels(id, name, base_url, api_key_enc, proxy_url, headers_json, enabled, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			base_url = excluded.base_url,
			api_key_enc = excluded.api_key_enc,
			proxy_url = excluded.proxy_url,
			headers_json = excluded.headers_json,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, id, strings.TrimSpace(in.Name), strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"), keyEnc, strings.TrimSpace(in.ProxyURL), string(rawHeaders), in.Enabled, now, now)
	if err != nil {
		return nil, kernel.Internal("保存渠道失败", err)
	}
	return s.GetChannel(ctx, id, false)
}

func (s *Service) GetChannel(ctx context.Context, id string, includeSecret bool) (*Channel, error) {
	var c Channel
	var keyEnc, rawHeaders string
	err := s.db.QueryRow(ctx, `SELECT id, name, base_url, api_key_enc, proxy_url, headers_json, enabled, updated_at FROM channels WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.BaseURL, &keyEnc, &c.ProxyURL, &rawHeaders, &c.Enabled, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("channel_not_found", "渠道不存在")
	}
	if err != nil {
		return nil, kernel.Internal("查询渠道失败", err)
	}
	c.HasAPIKey = keyEnc != ""
	if includeSecret && keyEnc != "" {
		c.APIKey, _ = s.crypto.Decrypt("channel:"+c.ID, keyEnc)
	}
	_ = json.Unmarshal([]byte(rawHeaders), &c.Headers)
	if c.Headers == nil {
		c.Headers = map[string]string{}
	}
	return &c, nil
}

func (s *Service) ListChannels(ctx context.Context) ([]Channel, error) {
	rows, err := s.db.Query(ctx, `SELECT id, name, base_url, api_key_enc, proxy_url, headers_json, enabled, updated_at FROM channels ORDER BY created_at DESC`)
	if err != nil {
		return nil, kernel.Internal("查询渠道列表失败", err)
	}
	defer rows.Close()
	var list []Channel
	for rows.Next() {
		var c Channel
		var keyEnc, rawHeaders string
		if err := rows.Scan(&c.ID, &c.Name, &c.BaseURL, &keyEnc, &c.ProxyURL, &rawHeaders, &c.Enabled, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.HasAPIKey = keyEnc != ""
		_ = json.Unmarshal([]byte(rawHeaders), &c.Headers)
		if c.Headers == nil {
			c.Headers = map[string]string{}
		}
		list = append(list, c)
	}
	return list, nil
}

func (s *Service) DeleteChannel(ctx context.Context, id string) error {
	_, _ = s.db.Exec(ctx, `DELETE FROM channel_models WHERE channel_id = ?`, id)
	_, err := s.db.Exec(ctx, `DELETE FROM channels WHERE id = ?`, id)
	return err
}

func (s *Service) UpsertModel(ctx context.Context, in ChannelModel) (*ChannelModel, error) {
	if in.ChannelID == "" || strings.TrimSpace(in.ModelKey) == "" || in.ProtocolID == "" {
		return nil, kernel.BadRequest("invalid_model", "渠道、模型标识和协议包不能为空")
	}
	if _, err := s.protocol.Get(ctx, in.ProtocolID); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = kernel.NewID("mdl")
	}
	if strings.TrimSpace(in.DisplayName) == "" {
		in.DisplayName = in.ModelKey
	}
	if in.Pricing == nil {
		in.Pricing = map[string]any{}
	}
	rawPricing, _ := json.Marshal(in.Pricing)
	now := time.Now().UTC()
	_, err := s.db.Exec(ctx, `
		INSERT INTO channel_models(id, channel_id, model_key, display_name, capability, protocol_id, price_microcredits, pricing_json, enabled, sort_order, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(channel_id, model_key) DO UPDATE SET
			display_name = excluded.display_name,
			capability = excluded.capability,
			protocol_id = excluded.protocol_id,
			price_microcredits = excluded.price_microcredits,
			pricing_json = excluded.pricing_json,
			enabled = excluded.enabled,
			sort_order = excluded.sort_order,
			updated_at = excluded.updated_at
	`, id, in.ChannelID, strings.TrimSpace(in.ModelKey), strings.TrimSpace(in.DisplayName), in.Capability, in.ProtocolID, in.PriceMicrocredits, string(rawPricing), in.Enabled, in.SortOrder, now, now)
	if err != nil {
		return nil, kernel.Internal("保存模型配置失败", err)
	}
	in.ID = id
	in.UpdatedAt = now
	return &in, nil
}

func (s *Service) DeleteModel(ctx context.Context, id string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM channel_models WHERE id = ?`, id)
	return err
}

func (s *Service) ListModels(ctx context.Context, onlyEnabled bool) ([]ChannelModel, error) {
	q := `
		SELECT m.id, m.channel_id, c.name, m.model_key, m.display_name, m.capability, m.protocol_id, m.price_microcredits, m.pricing_json, m.enabled, m.sort_order, m.updated_at
		FROM channel_models m JOIN channels c ON c.id = m.channel_id
	`
	if onlyEnabled {
		q += ` WHERE m.enabled = TRUE AND c.enabled = TRUE`
	}
	q += ` ORDER BY m.sort_order ASC, m.display_name ASC`
	rows, err := s.db.Query(ctx, q)
	if err != nil {
		return nil, kernel.Internal("查询模型目录失败", err)
	}
	defer rows.Close()
	var list []ChannelModel
	for rows.Next() {
		var m ChannelModel
		var rawPricing string
		if err := rows.Scan(&m.ID, &m.ChannelID, &m.ChannelName, &m.ModelKey, &m.DisplayName, &m.Capability, &m.ProtocolID, &m.PriceMicrocredits, &rawPricing, &m.Enabled, &m.SortOrder, &m.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rawPricing), &m.Pricing)
		m.HealthRate = 100
		list = append(list, m)
	}
	return list, nil
}

// --- Task Creation & Execution ---

type CreateTaskInput struct {
	IdempotencyKey string            `json:"idempotencyKey"`
	ModelID        string            `json:"modelId"`
	Prompt         string            `json:"prompt"`
	Params         map[string]string `json:"params"`
}

func (s *Service) CreateTask(ctx context.Context, userID string, in CreateTaskInput) (*Task, bool, error) {
	if s.worker.IsDraining() {
		return nil, false, kernel.ServiceUnavailable("服务正在优雅停机，请稍后再试")
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return nil, false, kernel.BadRequest("empty_prompt", "提示词不能为空")
	}
	idem := strings.TrimSpace(in.IdempotencyKey)
	if idem == "" {
		idem = kernel.NewID("idem")
	}

	unlock := s.locks.Lock(userID)
	defer unlock()

	// Strict idempotency check prevents duplicate tasks & double charges.
	if existing, err := s.getByIdempotency(ctx, userID, idem); err == nil {
		return existing, true, nil
	}

	snap, err := s.config.Snapshot(ctx)
	if err != nil {
		return nil, false, kernel.Internal("读取配置失败", err)
	}
	var activeCount int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE user_id = ? AND status IN ('queued', 'running')`, userID).Scan(&activeCount); err != nil {
		return nil, false, kernel.Internal("检查并发任务数失败", err)
	}
	if activeCount >= snap.Limits.ActiveTaskLimit {
		return nil, false, kernel.TooManyRequests(fmt.Sprintf("当前进行中任务已达上限（%d 个），请等待完成后再提交", snap.Limits.ActiveTaskLimit))
	}

	var mdl ChannelModel
	err = s.db.QueryRow(ctx, `
		SELECT m.id, m.channel_id, m.model_key, m.display_name, m.capability, m.protocol_id, m.price_microcredits
		FROM channel_models m JOIN channels c ON c.id = m.channel_id
		WHERE m.id = ? AND m.enabled = TRUE AND c.enabled = TRUE
	`, in.ModelID).Scan(&mdl.ID, &mdl.ChannelID, &mdl.ModelKey, &mdl.DisplayName, &mdl.Capability, &mdl.ProtocolID, &mdl.PriceMicrocredits)
	if err == sql.ErrNoRows {
		return nil, false, kernel.NotFound("model_not_available", "所选模型不存在或未启用")
	}
	if err != nil {
		return nil, false, kernel.Internal("查询模型失败", err)
	}

	taskID := kernel.NewID("tsk")
	var orderID string
	if snap.Billing.CreditsEnabled && mdl.PriceMicrocredits > 0 {
		ord, _, billErr := s.billing.Reserve(ctx, userID, "task:"+idem, taskID, mdl.PriceMicrocredits, fmt.Sprintf("%s 生成任务", mdl.DisplayName))
		if billErr != nil {
			return nil, false, billErr
		}
		orderID = ord.ID
	}

	rawInput, _ := json.Marshal(in.Params)
	now := time.Now().UTC()
	t := &Task{
		ID:             taskID,
		UserID:         userID,
		IdempotencyKey: idem,
		Capability:     mdl.Capability,
		ChannelID:      mdl.ChannelID,
		ModelKey:       mdl.ModelKey,
		ProtocolID:     mdl.ProtocolID,
		Status:         StatusQueued,
		Progress:       5,
		Prompt:         prompt,
		Input:          rawInput,
		Result:         json.RawMessage(`{}`),
		BillingOrderID: orderID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO tasks(id, user_id, idempotency_key, capability, channel_id, model_key, protocol_id, status, progress, prompt, input_json, result_json, error_msg, provider_task_id, billing_order_id, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '{}', '', '', ?, ?, ?)
	`, t.ID, t.UserID, t.IdempotencyKey, t.Capability, t.ChannelID, t.ModelKey, t.ProtocolID, t.Status, t.Progress, t.Prompt, string(rawInput), t.BillingOrderID, now, now)
	if err != nil {
		if orderID != "" {
			_, _ = s.billing.Refund(ctx, userID, orderID, "任务入库失败")
		}
		return nil, false, kernel.Internal("创建任务失败", err)
	}

	// Dispatch inside panic-protected SafeWorker.
	s.worker.GoTask("task:"+t.ID, func(runCtx context.Context) {
		s.executeTask(runCtx, t, mdl.PriceMicrocredits, in.Params)
	})
	return t, false, nil
}

func (s *Service) executeTask(ctx context.Context, t *Task, priceMicrocredits int64, params map[string]string) {
	failTask := func(msg string) {
		now := time.Now().UTC()
		_, _ = s.db.Exec(context.Background(), `UPDATE tasks SET status = ?, error_msg = ?, updated_at = ?, completed_at = ? WHERE id = ?`, StatusFailed, msg, now, now, t.ID)
		if t.BillingOrderID != "" {
			_, _ = s.billing.Refund(context.Background(), t.UserID, t.BillingOrderID, msg)
		}
		s.publish(Event{TaskID: t.ID, Status: StatusFailed, Progress: t.Progress, Message: msg})
	}

	_, _ = s.db.Exec(ctx, `UPDATE tasks SET status = ?, progress = 15, updated_at = ? WHERE id = ?`, StatusRunning, time.Now().UTC(), t.ID)
	s.publish(Event{TaskID: t.ID, Status: StatusRunning, Progress: 15, Message: "正在向模型通道提交请求"})

	chn, err := s.GetChannel(ctx, t.ChannelID, true)
	if err != nil {
		failTask("渠道配置读取失败")
		return
	}
	pkg, err := s.protocol.Get(ctx, t.ProtocolID)
	if err != nil {
		failTask("协议包配置读取失败")
		return
	}
	snap, _ := s.config.Snapshot(ctx)
	timeout := time.Duration(snap.Runtime.TaskTimeoutSeconds) * time.Second
	if timeout < 30*time.Second {
		timeout = 300 * time.Second
	}

	vars := map[string]string{
		"model":       t.ModelKey,
		"prompt":      t.Prompt,
		"size":        "1024x1024",
		"aspectRatio": "16:9",
		"resolution":  "720p",
	}
	for k, v := range params {
		if strings.TrimSpace(v) != "" {
			vars[k] = v
		}
	}

	res, err := s.protocol.ExecuteOperation(ctx, pkg.Manifest, pkg.Manifest.Create, protocol.ExecuteInput{
		BaseURL:  chn.BaseURL,
		APIKey:   chn.APIKey,
		ProxyURL: chn.ProxyURL,
		Headers:  chn.Headers,
		Vars:     vars,
		Timeout:  timeout,
	})
	s.recordCallLog(t, res, err)
	if err != nil {
		failTask(kernel.RedactSecrets(err.Error()))
		return
	}
	if res.StatusCode >= 400 || res.ErrorMsg != "" {
		failTask(res.ErrorMsg)
		return
	}

	// Async polling loop for async video/image protocols.
	if pkg.Manifest.Mode == "async" && pkg.Manifest.Poll != nil && res.TaskID != "" {
		_, _ = s.db.Exec(ctx, `UPDATE tasks SET provider_task_id = ?, progress = 30, updated_at = ? WHERE id = ?`, res.TaskID, time.Now().UTC(), t.ID)
		s.publish(Event{TaskID: t.ID, Status: StatusRunning, Progress: 30, Message: "上游任务已受理，正在轮询进度"})
		vars["taskId"] = res.TaskID
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				failTask("任务因服务停机中断")
				return
			case <-time.After(3 * time.Second):
			}
			pollRes, pollErr := s.protocol.ExecuteOperation(ctx, pkg.Manifest, *pkg.Manifest.Poll, protocol.ExecuteInput{
				BaseURL:  chn.BaseURL,
				APIKey:   chn.APIKey,
				ProxyURL: chn.ProxyURL,
				Headers:  chn.Headers,
				Vars:     vars,
				Timeout:  30 * time.Second,
			})
			if pollErr != nil {
				continue
			}
			res = pollRes
			if slices.Contains(pkg.Manifest.Extract.FailedValues, res.Status) || res.ErrorMsg != "" {
				msg := res.ErrorMsg
				if msg == "" {
					msg = "上游任务执行失败"
				}
				failTask(msg)
				return
			}
			if slices.Contains(pkg.Manifest.Extract.SuccessValues, res.Status) || len(res.MediaURLs) > 0 || res.Text != "" {
				break
			}
			prog := max(35, min(95, res.Progress))
			_, _ = s.db.Exec(ctx, `UPDATE tasks SET progress = ?, updated_at = ? WHERE id = ?`, prog, time.Now().UTC(), t.ID)
			s.publish(Event{TaskID: t.ID, Status: StatusRunning, Progress: prog})
		}
	}

	resultPayload := map[string]any{
		"text":      res.Text,
		"mediaUrls": res.MediaURLs,
	}
	rawResult, _ := json.Marshal(resultPayload)
	now := time.Now().UTC()
	_, _ = s.db.Exec(context.Background(), `UPDATE tasks SET status = ?, progress = 100, result_json = ?, updated_at = ?, completed_at = ? WHERE id = ?`, StatusSucceeded, string(rawResult), now, now, t.ID)
	if t.BillingOrderID != "" {
		_, _ = s.billing.Settle(context.Background(), t.UserID, t.BillingOrderID, priceMicrocredits)
	}
	s.publish(Event{TaskID: t.ID, Status: StatusSucceeded, Progress: 100, Result: resultPayload})
}

func (s *Service) recordCallLog(t *Task, res *protocol.ExecuteResult, err error) {
	status := "succeeded"
	code := 200
	var latency int64
	var reqID, errMsg string
	if res != nil {
		code = res.StatusCode
		latency = res.LatencyMs
		reqID = res.RequestID
		errMsg = res.ErrorMsg
	}
	if err != nil || code >= 400 || errMsg != "" {
		status = "failed"
		if err != nil && errMsg == "" {
			errMsg = kernel.RedactSecrets(err.Error())
		}
	}
	_, _ = s.db.Exec(context.Background(), `
		INSERT INTO api_call_logs(id, user_id, channel_id, model_key, capability, provider_request_id, status, status_code, latency_ms, error_msg, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, kernel.NewID("log"), t.UserID, t.ChannelID, t.ModelKey, t.Capability, reqID, status, code, latency, errMsg, time.Now().UTC())
}

func (s *Service) getByIdempotency(ctx context.Context, userID, key string) (*Task, error) {
	var t Task
	var inRaw, resRaw string
	var completed sql.NullTime
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, idempotency_key, capability, channel_id, model_key, protocol_id, status, progress, prompt, input_json, result_json, error_msg, provider_task_id, billing_order_id, created_at, updated_at, completed_at
		FROM tasks WHERE user_id = ? AND idempotency_key = ?
	`, userID, key).Scan(
		&t.ID, &t.UserID, &t.IdempotencyKey, &t.Capability, &t.ChannelID, &t.ModelKey, &t.ProtocolID,
		&t.Status, &t.Progress, &t.Prompt, &inRaw, &resRaw, &t.ErrorMsg, &t.ProviderTaskID,
		&t.BillingOrderID, &t.CreatedAt, &t.UpdatedAt, &completed,
	)
	if err != nil {
		return nil, err
	}
	t.Input = json.RawMessage(inRaw)
	t.Result = json.RawMessage(resRaw)
	if completed.Valid {
		ct := completed.Time
		t.CompletedAt = &ct
	}
	return &t, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (*Task, error) {
	var t Task
	var inRaw, resRaw string
	var completed sql.NullTime
	err := s.db.QueryRow(ctx, `
		SELECT id, user_id, idempotency_key, capability, channel_id, model_key, protocol_id, status, progress, prompt, input_json, result_json, error_msg, provider_task_id, billing_order_id, created_at, updated_at, completed_at
		FROM tasks WHERE id = ? AND user_id = ?
	`, id, userID).Scan(
		&t.ID, &t.UserID, &t.IdempotencyKey, &t.Capability, &t.ChannelID, &t.ModelKey, &t.ProtocolID,
		&t.Status, &t.Progress, &t.Prompt, &inRaw, &resRaw, &t.ErrorMsg, &t.ProviderTaskID,
		&t.BillingOrderID, &t.CreatedAt, &t.UpdatedAt, &completed,
	)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("task_not_found", "任务不存在或无权查看")
	}
	if err != nil {
		return nil, kernel.Internal("查询任务失败", err)
	}
	t.Input = json.RawMessage(inRaw)
	t.Result = json.RawMessage(resRaw)
	if completed.Valid {
		ct := completed.Time
		t.CompletedAt = &ct
	}
	return &t, nil
}

func (s *Service) List(ctx context.Context, userID string, limit, offset int) ([]Task, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, kernel.Internal("统计任务失败", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, idempotency_key, capability, channel_id, model_key, protocol_id, status, progress, prompt, input_json, result_json, error_msg, provider_task_id, billing_order_id, created_at, updated_at, completed_at
		FROM tasks WHERE user_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, userID, limit, offset)
	if err != nil {
		return nil, 0, kernel.Internal("查询任务列表失败", err)
	}
	defer rows.Close()
	var list []Task
	for rows.Next() {
		var t Task
		var inRaw, resRaw string
		var completed sql.NullTime
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.IdempotencyKey, &t.Capability, &t.ChannelID, &t.ModelKey, &t.ProtocolID,
			&t.Status, &t.Progress, &t.Prompt, &inRaw, &resRaw, &t.ErrorMsg, &t.ProviderTaskID,
			&t.BillingOrderID, &t.CreatedAt, &t.UpdatedAt, &completed,
		); err != nil {
			return nil, 0, err
		}
		t.Input = json.RawMessage(inRaw)
		t.Result = json.RawMessage(resRaw)
		if completed.Valid {
			ct := completed.Time
			t.CompletedAt = &ct
		}
		list = append(list, t)
	}
	return list, total, nil
}
