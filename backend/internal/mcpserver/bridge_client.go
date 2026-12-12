package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type BridgeClient struct {
	baseURL string
	secret  string
	http    *http.Client
}

func NewBridgeClient(baseURL, secret string) *BridgeClient {
	return &BridgeClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret:  strings.TrimSpace(secret),
		http: &http.Client{
			Transport: &http.Transport{
				Proxy:               nil,
				MaxIdleConns:        16,
				MaxIdleConnsPerHost: 8,
				IdleConnTimeout:     60 * time.Second,
			},
			Timeout: 45 * time.Second,
		},
	}
}

type apiEnvelope struct {
	Code   int             `json:"code"`
	Data   json.RawMessage `json:"data"`
	Msg    string          `json:"msg"`
	Reason string          `json:"reason"`
}

type BridgeAccount struct {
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

type BridgeModels struct {
	BrandName string           `json:"brandName"`
	Models    []map[string]any `json:"models"`
}

type BridgeTaskReference struct {
	ResourceID string `json:"resourceId"`
	Kind       string `json:"kind"`
	Role       string `json:"role,omitempty"`
}

type BridgeTaskRequest struct {
	Kind           string                `json:"kind"`
	Prompt         string                `json:"prompt"`
	Model          string                `json:"model,omitempty"`
	ChannelID      string                `json:"channelId,omitempty"`
	LogicalModelID string                `json:"logicalModelId,omitempty"`
	Parameters     map[string]any        `json:"parameters,omitempty"`
	References     []BridgeTaskReference `json:"references,omitempty"`
}

type BridgeTaskOutput struct {
	ResourceID string `json:"resourceId"`
	Kind       string `json:"kind"`
	URL        string `json:"url"`
	RelayURL   string `json:"relayUrl,omitempty"`
	MimeType   string `json:"mimeType,omitempty"`
}

type BridgeTask struct {
	ID                           string             `json:"id"`
	Status                       string             `json:"status"`
	Stage                        string             `json:"stage"`
	Progress                     int                `json:"progress"`
	Type                         string             `json:"type"`
	WorkbenchKind                string             `json:"workbenchKind,omitempty"`
	Model                        string             `json:"model"`
	Prompt                       string             `json:"prompt"`
	Error                        string             `json:"error,omitempty"`
	BillingOrderID               string             `json:"billingOrderId,omitempty"`
	AuthorizedChargeMicrocredits int64              `json:"authorizedChargeMicrocredits,omitempty"`
	Outputs                      []BridgeTaskOutput `json:"outputs"`
	CreatedAt                    time.Time          `json:"createdAt"`
	StartedAt                    *time.Time         `json:"startedAt,omitempty"`
	CompletedAt                  *time.Time         `json:"completedAt,omitempty"`
}

type BridgeTaskList struct {
	Tasks []map[string]any `json:"tasks"`
}

type BridgeReferences struct {
	Items    []map[string]any `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int64            `json:"total"`
	HasMore  bool             `json:"hasMore"`
}

func (c *BridgeClient) do(ctx context.Context, userID, method, path string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("X-MCP-Bridge-Secret", c.secret)
	req.Header.Set("X-MCP-User-ID", userID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("连接主站后端失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 400 {
			return fmt.Errorf("主站接口返回异常状态 (%d)", resp.StatusCode)
		}
		return fmt.Errorf("解析主站响应失败: %w", err)
	}
	if resp.StatusCode >= 400 || env.Code != 0 {
		msg := strings.TrimSpace(env.Msg)
		if msg == "" {
			msg = fmt.Sprintf("主站请求失败 (HTTP %d)", resp.StatusCode)
		}
		return errors.New(msg)
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *BridgeClient) GetAccount(ctx context.Context, userID string) (*BridgeAccount, error) {
	var out BridgeAccount
	if err := c.do(ctx, userID, http.MethodGet, "/api/internal/mcp-bridge/account", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *BridgeClient) ListModels(ctx context.Context, userID, capability string) (*BridgeModels, error) {
	path := "/api/internal/mcp-bridge/models"
	if capability = strings.TrimSpace(capability); capability != "" {
		path += "?capability=" + url.QueryEscape(capability)
	}
	var out BridgeModels
	if err := c.do(ctx, userID, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *BridgeClient) CreateTask(ctx context.Context, userID string, req BridgeTaskRequest) (*BridgeTask, error) {
	var out BridgeTask
	if err := c.do(ctx, userID, http.MethodPost, "/api/internal/mcp-bridge/tasks", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *BridgeClient) GetTask(ctx context.Context, userID, taskID string) (*BridgeTask, error) {
	var out BridgeTask
	if err := c.do(ctx, userID, http.MethodGet, "/api/internal/mcp-bridge/tasks/"+url.PathEscape(strings.TrimSpace(taskID)), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *BridgeClient) ListTasks(ctx context.Context, userID, kind string, activeOnly bool, limit int) (*BridgeTaskList, error) {
	q := url.Values{}
	if kind != "" {
		q.Set("kind", kind)
	}
	if activeOnly {
		q.Set("activeOnly", "true")
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/api/internal/mcp-bridge/tasks"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out BridgeTaskList
	if err := c.do(ctx, userID, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *BridgeClient) ListReferences(ctx context.Context, userID, kind, query string, page, pageSize int) (*BridgeReferences, error) {
	q := url.Values{}
	if kind != "" {
		q.Set("kind", kind)
	}
	if query != "" {
		q.Set("q", query)
	}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 {
		q.Set("pageSize", strconv.Itoa(pageSize))
	}
	path := "/api/internal/mcp-bridge/references"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out BridgeReferences
	if err := c.do(ctx, userID, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DramaJSON 通用调用主站内网短剧桥接接口并返回原始 JSON 对象。
func (c *BridgeClient) DramaJSON(ctx context.Context, userID, method, suffix string, body any) (any, error) {
	var out any
	if err := c.do(ctx, userID, method, "/api/internal/mcp-bridge/dramas"+suffix, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}
