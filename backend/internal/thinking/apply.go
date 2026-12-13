package thinking

import (
	"encoding/json"
	"strings"

	protocolcontract "huabutv/backend/internal/protocol"
)

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func stringField(data map[string]interface{}, key string) string {
	if data == nil {
		return ""
	}
	value, ok := data[key]
	if !ok || value == nil {
		return ""
	}
	str, ok := value.(string)
	if !ok {
		return ""
	}
	return str
}

func interfaceSlice(value interface{}) []interface{} {
	items, _ := value.([]interface{})
	return items
}

// Write 按解析后的思考计划把上游参数写入请求体，返回是否开启了思考。
func Write(body map[string]interface{}, plan Plan, wire string, maxOutputTokens int) bool {
	config := plan.Config
	level := plan.Level
	if level == LevelOff {
		switch config.Switch.Kind {
		case SwitchEffortNone:
			if field, ok := effortField(config.Intensity.Field, wire); ok {
				SetField(body, field, "none")
			}
		case SwitchEnableFlag:
			body["enable_thinking"] = false
		case SwitchThinkingType:
			body["thinking"] = map[string]interface{}{"type": "disabled"}
		case SwitchBudgetZero:
			if field, ok := budgetField(config.Intensity.Field, wire); ok {
				SetField(body, field, 0)
			}
		}
		return false
	}
	switch config.Switch.Kind {
	case SwitchEnableFlag:
		body["enable_thinking"] = true
	case SwitchThinkingType:
		body["thinking"] = map[string]interface{}{"type": defaultString(config.Switch.OnValue, "enabled")}
	}
	switch config.Intensity.Kind {
	case IntensityEffort:
		field, ok := effortField(config.Intensity.Field, wire)
		if !ok {
			return false
		}
		SetField(body, field, defaultString(config.Intensity.Values[level], level))
		if wire == protocolcontract.TextWireClaude {
			body["thinking"] = map[string]interface{}{"type": "adaptive"}
		}
	case IntensityBudget:
		field, ok := budgetField(config.Intensity.Field, wire)
		if !ok {
			return false
		}
		budget := BudgetFor(config, level, OutputLimit(body, wire, maxOutputTokens))
		if wire == protocolcontract.TextWireClaude {
			body["thinking"] = map[string]interface{}{"type": "enabled", "budget_tokens": budget}
			EnsureClaudeMaxTokens(body, budget, maxOutputTokens)
		} else {
			SetField(body, field, budget)
		}
	case IntensityGeminiLevel:
		SetField(body, "generationConfig.thinkingConfig.thinkingLevel", defaultString(config.Intensity.Values[level], level))
	case IntensityModelSuffix:
		if modelName, ok := body["model"].(string); ok && modelName != "" {
			suffix := config.Intensity.Values[level]
			if !strings.HasSuffix(modelName, suffix) {
				body["model"] = modelName + suffix
			}
		}
	}
	if wire == protocolcontract.TextWireResponses {
		if reasoning, ok := body["reasoning"].(map[string]interface{}); ok {
			reasoning["summary"] = "auto"
		} else {
			body["reasoning"] = map[string]interface{}{"summary": "auto"}
		}
	}
	return true
}

// OutputLimit 取本次请求的输出上限，预算按它的比例分配。
func OutputLimit(body map[string]interface{}, wire string, maxOutputTokens int) int {
	for _, field := range []string{"max_tokens", "max_output_tokens", "max_completion_tokens"} {
		if value := IntFromAny(body[field]); value > 0 {
			return value
		}
	}
	if wire == WireGemini {
		if config, ok := body["generationConfig"].(map[string]interface{}); ok {
			if value := IntFromAny(config["maxOutputTokens"]); value > 0 {
				return value
			}
		}
	}
	if maxOutputTokens > 0 {
		return maxOutputTokens
	}
	return BudgetFallbackLimit
}

// BudgetFor 计算指定档位的思考 token 预算。
func BudgetFor(config *Config, level string, limit int) int {
	if budget := config.Intensity.Budgets[level]; budget > 0 {
		return budget
	}
	ratio := budgetRatios[level]
	if ratio == 0 {
		ratio = budgetRatios[LevelMedium]
	}
	budget := int(float64(limit) * ratio)
	if budget < BudgetFloor {
		budget = BudgetFloor
	}
	return budget
}

// EnsureClaudeMaxTokens 保证 max_tokens 大于思考预算，并给正文和工具参数留出空间。
func EnsureClaudeMaxTokens(body map[string]interface{}, budget, maxOutputTokens int) {
	current := IntFromAny(body["max_tokens"])
	required := budget + BudgetFloor
	if current > budget {
		return
	}
	if maxOutputTokens > 0 && required > maxOutputTokens {
		required = maxOutputTokens
	}
	if required <= budget {
		required = budget + 1
	}
	body["max_tokens"] = required
}

// SetField 按点分路径向 JSON map 写入嵌套字段。
func SetField(body map[string]interface{}, path string, value interface{}) {
	parts := strings.Split(path, ".")
	current := body
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]interface{})
		if !ok {
			next = map[string]interface{}{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

// IntFromAny 将常见整数/浮点接口值转为 int。
func IntFromAny(value interface{}) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case float64:
		return int(number)
	}
	return 0
}

// MarkReasoningWire 给带思考内容的 Agent 结果记上产生它的协议。思考签名和
// reasoning_content 只能回传给同一协议，运行中换模型后必须丢弃。
func MarkReasoningWire(result map[string]interface{}, wire string) {
	if result == nil {
		return
	}
	if stringField(result, "reasoning") != "" || len(interfaceSlice(result["reasoningBlocks"])) > 0 {
		result["reasoningWire"] = wire
	}
}

// DecodePassback 解码 Pi 往返保存的思考回传载荷。
func DecodePassback(raw string) (Passback, bool) {
	var passback Passback
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &passback) != nil || passback.Wire == "" {
		return Passback{}, false
	}
	return passback, true
}

// CanonicalAssistantReasoning 把模型步结果里的思考内容整理成 canonical assistant 消息字段。
func CanonicalAssistantReasoning(message map[string]any, reasoning, wire string, blocks []interface{}) {
	if wire == "" {
		return
	}
	if wire == protocolcontract.TextWireClaude {
		if len(blocks) > 0 {
			message["reasoning_blocks"] = blocks
			message["reasoning_wire"] = wire
		}
		return
	}
	if wire == protocolcontract.TextWireChatCompletion && strings.TrimSpace(reasoning) != "" {
		message["reasoning_content"] = reasoning
		message["reasoning_wire"] = wire
	}
}

// AttachCanonicalReasoning 只回传同协议产生的思考内容；Claude 块必须原样带签名。
// 原始协议内容不能按展示限制截断，整体状态容量仍由已有 checkpoint 边界校验。
func AttachCanonicalReasoning(converted, message map[string]interface{}, claude bool) {
	wire := stringField(message, "reasoning_wire")
	if claude {
		if wire == protocolcontract.TextWireClaude {
			if blocks := interfaceSlice(message["reasoning_blocks"]); len(blocks) > 0 {
				converted["reasoning_blocks"] = blocks
			}
		}
		return
	}
	if wire == protocolcontract.TextWireChatCompletion {
		if reasoning := stringField(message, "reasoning_content"); reasoning != "" {
			converted["reasoning_content"] = reasoning
		}
	}
}
