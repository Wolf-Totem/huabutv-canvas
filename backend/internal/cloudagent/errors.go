package cloudagent

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/model"
)

// 工具调用失败的稳定归类常量：用于把"模型输出问题"、"权限边界"、"状态冲突"和"上游故障"清晰分层。
const (
	ToolErrorInvalidModelOutput = "invalid_model_output"
	ToolErrorSchemaError        = "schema_error"
	ToolErrorStateConflict      = "state_conflict"
	ToolErrorPermission         = "permission_violation"
	ToolErrorUpstream           = "upstream_failure"
	ToolErrorAdmission          = "admission_failure"
	ToolErrorApprovalDeferred   = "approval_deferred"
	ToolErrorExternalUncertain  = "external_result_uncertain"
	ToolErrorUnknown            = "tool_error"
)

// ErrJSONSingleObject 表示模型传入的工具参数不是单个合法 JSON 对象。
var ErrJSONSingleObject = errors.New("参数必须是单个 JSON 对象")

// ArgumentError 标记可由模型根据参数规范自动修正的工具入参错误。
type ArgumentError struct{ Err error }

func (e *ArgumentError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *ArgumentError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// FieldArgumentError 携带具体失败字段路径、问题码与允许值，供模型按 schema 精准修正。
type FieldArgumentError struct {
	Err           error
	Field         string
	Issue         string
	AllowedValues any
}

func (e *FieldArgumentError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *FieldArgumentError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func FieldError(field, issue, message string) error {
	return FieldErrorWithAllowed(field, issue, message, nil)
}

func FieldErrorWithAllowed(field, issue, message string, allowedValues any) error {
	return &FieldArgumentError{
		Err:           &ArgumentError{Err: kernel.BadAuthRequest(message)},
		Field:         field,
		Issue:         issue,
		AllowedValues: allowedValues,
	}
}

// JSONArgumentError 将底层 JSON 解析报错转成不回显模型不可信键值的安全中文提示。
func JSONArgumentError(err error) error {
	message := "工具参数 JSON 格式无效，请按参数规范修正后重试"
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, ErrJSONSingleObject):
		message = "工具参数必须是单个 JSON 对象，不能是字符串、数组、null 或多个对象；无参数时传 {}"
	case errors.As(err, &typeErr):
		message = "工具参数字段类型不匹配，请按参数规范使用整数、字符串或数组，不要把数字或数组写成字符串"
	case err != nil && strings.HasPrefix(err.Error(), "json: unknown field "):
		message = "工具参数含有不支持的字段，请移除参数规范以外的字段后重试"
	}
	return &ArgumentError{Err: kernel.BadAuthRequest(message)}
}

// DecodeJSONObject 严格解析不可信的模型工具参数：只接受单个 JSON 对象，拒绝未知字段与尾部垃圾字节。
func DecodeJSONObject(raw string, target any) error {
	data := bytes.TrimSpace([]byte(raw))
	if len(data) == 0 || data[0] != '{' {
		return ErrJSONSingleObject
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return ErrJSONSingleObject
		}
		return err
	}
	return nil
}

const (
	TaskErrorModerationMessage  = "内容审核未通过，本次平台积分未扣除或已退还。请修改提示词后重新生成。"
	TaskErrorDefaultMessage     = "生成失败，请稍后重试。"
	TaskErrorNetworkMessage     = "网络异常。"
	TaskErrorUnavailableMessage = "模型服务暂时不可用，请稍后再试。"
)

var (
	taskErrorNetworkPattern        = regexp.MustCompile(`(?i)\b(?:dial tcp|connection refused|connection reset|no such host|i/o timeout|context deadline exceeded|network error|failed to fetch|fetch failed|socket hang up|econnrefused|econnreset|etimedout|broken pipe|unexpected eof|tls handshake timeout)\b`)
	taskErrorInfrastructurePattern = regexp.MustCompile(`(?i)(?:接口请求失败|Request failed with status code|https?://|\b(?:GET|POST|PUT|PATCH|DELETE)\s+["']?|Bad Gateway|Service Unavailable|Gateway Timeout|upstream_error|\bread tcp\b|\bwrite tcp\b)`)
	taskErrorWrappedInterface      = regexp.MustCompile(`(?s)^接口请求失败[:：]\s*(.*)$`)
	taskErrorWrappedRequest        = regexp.MustCompile(`(?is)^Request failed with status code \d{3}\s*[:：-]?\s*(.+)$`)
	taskErrorWrappedStatusPrefix   = regexp.MustCompile(`(?i)^\d{3}(?:\s+(?:Bad Gateway|Service Unavailable|Gateway Timeout|Internal Server Error|Not Found|Unauthorized|Forbidden|Too Many Requests))?\s*[:：-]?\s*`)
	taskErrorStorageDisabled       = regexp.MustCompile(`(?i)\bUserDisable\b`)
	taskErrorStorageUpload         = regexp.MustCompile(`(?i)(?:参考(?:图片|媒体)上传失败|OSS 上传失败|对象存储|腾讯云 COS|七牛云)`)
	userVisibleTaskID              = regexp.MustCompile(`(?i)\btask[_-][a-z0-9][a-z0-9_-]{2,}\b`)
)

// ClassifyUserFacingTaskError 将原始任务错误分类为可读中文原因，与前端 generationErrorMessage 保持同口径。
func ClassifyUserFacingTaskError(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return TaskErrorDefaultMessage
	}
	if index := strings.Index(raw, "；上游："); index >= 0 {
		prefix := strings.TrimSpace(raw[:index])
		if TaskErrorIsModeration(prefix) {
			return TaskErrorModerationMessage
		}
		if hint := ActionableUpstreamReason(raw[index+len("；上游："):]); hint != "" {
			if prefix != "" {
				return prefix + "；" + hint
			}
			return hint
		}
		if prefix != "" {
			return prefix
		}
		return TaskErrorDefaultMessage
	}
	if TaskErrorIsModeration(raw) {
		return TaskErrorModerationMessage
	}
	providerMessage := TaskErrorStructuredProviderMessage(raw)
	if providerMessage == "" {
		providerMessage = TaskErrorWrappedProviderMessage(raw)
	}
	display := raw
	if providerMessage != "" {
		display = providerMessage
	}
	if TaskErrorIsModeration(display) {
		return TaskErrorModerationMessage
	}
	if message := TaskErrorStorageMessage(raw); message != "" {
		return message
	}
	if message := TaskErrorStorageMessage(display); message != "" {
		return message
	}
	if taskErrorNetworkPattern.MatchString(display) {
		return TaskErrorNetworkMessage
	}
	if providerMessage == "" {
		if !strings.Contains(display, "；上游：") {
			switch {
			case TaskErrorHasStatus(raw, "429"):
				return "服务当前繁忙，请稍后重试。"
			case TaskErrorHasStatus(raw, "401", "403"):
				return "生成服务鉴权失败，请检查渠道配置。"
			case TaskErrorHasStatus(raw, "404"):
				return "生成服务地址不可用，请检查渠道配置。"
			case TaskErrorHasStatus(raw, "500", "502", "503", "504"):
				return TaskErrorUnavailableMessage
			}
		}
		if taskErrorInfrastructurePattern.MatchString(raw) {
			return TaskErrorNetworkMessage
		}
	}
	return kernel.TruncateRunes(display, 240)
}

func SanitizeUserVisibleError(value string, redactUpstream func(string) string) string {
	if redactUpstream != nil {
		value = redactUpstream(value)
	}
	return userVisibleTaskID.ReplaceAllString(value, "[任务标识已隐藏]")
}

func UserFacingTaskError(raw string, redactUpstream func(string) string) string {
	return SanitizeUserVisibleError(ClassifyUserFacingTaskError(raw), redactUpstream)
}

func UserFacingTaskKind(task *model.Task, agentOps ...string) string {
	if task == nil {
		return "任务"
	}
	for _, op := range agentOps {
		if op != "" && task.Operation == op {
			return "模型调用"
		}
	}
	switch {
	case task.Type == "canvas_image" || strings.Contains(task.Type, "image"):
		return "图片生成"
	case task.Type == "canvas_video" || strings.HasPrefix(task.Type, "video_") || strings.Contains(task.Type, "video"):
		return "视频生成"
	case strings.Contains(task.Type, "audio"):
		return "音频生成"
	case task.Type == "canvas_text":
		return "文本生成"
	}
	return "任务"
}

func UserFacingTaskFailure(task *model.Task, redactUpstream func(string) string, agentOps ...string) string {
	if task == nil {
		return "任务失败：" + TaskErrorDefaultMessage
	}
	reason := UserFacingTaskError(task.Error, redactUpstream)
	if task.Status == model.TaskStatusCancelled && strings.TrimSpace(task.Error) == "" {
		reason = "任务已取消"
	}
	return UserFacingTaskKind(task, agentOps...) + "失败：" + reason
}

func InnermostMessage(err error) string {
	for err != nil {
		next := errors.Unwrap(err)
		if next == nil {
			return strings.TrimSpace(err.Error())
		}
		err = next
	}
	return ""
}

func ReadableMessage(message string, safeDiagnostic func(string) string) bool {
	message = strings.TrimSpace(message)
	if message == "" || !utf8.ValidString(message) || strings.ContainsAny(message, "\r\n\x00") {
		return false
	}
	han, letters := 0, 0
	for _, r := range message {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case r < unicode.MaxASCII && unicode.IsLetter(r):
			letters++
		}
	}
	if han == 0 || letters > han*2 {
		return false
	}
	if safeDiagnostic != nil && safeDiagnostic(message) != kernel.TruncateRunes(message, 240) {
		return false
	}
	return !taskErrorInfrastructurePattern.MatchString(message) && !taskErrorNetworkPattern.MatchString(message)
}

func UserFailureMessage(runID string, cause error, safeDiagnostic func(string) string) string {
	if cause == nil {
		return "Agent 执行中断，请重新发送消息"
	}
	var appErr *kernel.AppError
	if errors.As(cause, &appErr) && appErr != nil && ReadableMessage(appErr.Message, safeDiagnostic) {
		return strings.TrimSpace(appErr.Message)
	}
	if message := InnermostMessage(cause); ReadableMessage(message, safeDiagnostic) {
		return message
	}
	log.Printf("[Agent] internal failure run=%s: %v", runID, cause)
	return "Agent 执行中断，请重新发送消息；如反复出现，请把诊断号 " + runID + " 反馈给管理员"
}

func TaskErrorIsModeration(value string) bool {
	return strings.Contains(strings.ToLower(value), "sensitive_words_detected") || strings.Contains(value, "内容审核未通过")
}

func TaskErrorStorageMessage(value string) string {
	switch {
	case value == "":
		return ""
	case taskErrorStorageDisabled.MatchString(value):
		return "对象存储账号已停用，请检查或更换对象存储配置。"
	case taskErrorStorageUpload.MatchString(value):
		return "参考素材上传到对象存储失败，请检查对象存储配置后重试。"
	}
	return ""
}

func ActionableUpstreamReason(value string) string {
	lower := strings.ToLower(value)
	image := strings.Contains(lower, "image") || strings.Contains(lower, "图片") || strings.Contains(lower, "file") || strings.Contains(lower, "参考图")
	tooLarge := strings.Contains(lower, "too large") || strings.Contains(lower, "exceed") || strings.Contains(lower, "超过") || strings.Contains(lower, "25mb") || strings.Contains(lower, "25 mb")
	switch {
	case image && tooLarge:
		return "参考图片超过模型支持的大小限制，请压缩图片后重试。"
	case strings.Contains(lower, "model_not_found") || strings.Contains(lower, "model not found") || strings.Contains(lower, "无可用渠道"):
		return "当前模型暂无可用渠道，请更换模型或联系管理员。"
	case image && (strings.Contains(lower, "unsupported size") || strings.Contains(lower, "图片尺寸不支持") || strings.Contains(lower, "unsupported format") || strings.Contains(lower, "图片格式不支持")):
		return "参考图片的尺寸或格式不符合模型要求，请调整图片后重试。"
	}
	return ""
}

func TaskErrorHasStatus(value string, statuses ...string) bool {
	for _, status := range statuses {
		if regexp.MustCompile(`\b` + status + `\b`).MatchString(value) {
			return true
		}
	}
	return false
}

func TaskErrorStructuredProviderMessage(raw string) string {
	for index := strings.Index(raw, "{"); index >= 0; {
		var payload any
		if json.Unmarshal([]byte(strings.TrimSpace(raw[index:])), &payload) == nil {
			if message := taskErrorPayloadMessage(payload); message != "" {
				return message
			}
		}
		next := strings.Index(raw[index+1:], "{")
		if next < 0 {
			break
		}
		index += next + 1
	}
	return ""
}

func TaskErrorWrappedProviderMessage(raw string) string {
	var wrapped string
	if match := taskErrorWrappedInterface.FindStringSubmatch(raw); match != nil {
		wrapped = match[1]
	} else if match := taskErrorWrappedRequest.FindStringSubmatch(raw); match != nil {
		wrapped = match[1]
	} else {
		return ""
	}
	message := strings.TrimSpace(taskErrorWrappedStatusPrefix.ReplaceAllString(wrapped, ""))
	if message == "" || taskErrorInfrastructurePattern.MatchString(message) {
		return ""
	}
	return message
}

func taskErrorPayloadMessage(payload any) string {
	switch value := payload.(type) {
	case string:
		return strings.TrimSpace(value)
	case map[string]any:
		if nested, ok := value["error"].(map[string]any); ok {
			if message := taskErrorPayloadMessage(nested); message != "" {
				return message
			}
		}
		for _, key := range []string{"message", "msg", "detail"} {
			if text, ok := value[key].(string); ok && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
		if text, ok := value["error"].(string); ok {
			return strings.TrimSpace(text)
		}
	}
	return ""
}
