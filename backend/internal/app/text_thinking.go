// 文本模型思考等级：领域实现已下沉至 internal/thinking，本文件只保留 app 层的类型别名、
// HTTP 400 错误包装与画布/Agent 上下文适配桥接，避免重复逻辑。
package app

import (
	"context"

	"huabutv/backend/internal/model"
	protocolcontract "huabutv/backend/internal/protocol"
	"huabutv/backend/internal/thinking"
)

const (
	ThinkingLevelOff     = thinking.LevelOff
	ThinkingLevelMinimal = thinking.LevelMinimal
	ThinkingLevelLow     = thinking.LevelLow
	ThinkingLevelMedium  = thinking.LevelMedium
	ThinkingLevelHigh    = thinking.LevelHigh
	ThinkingLevelMax     = thinking.LevelMax

	ThinkingIntentAuto = thinking.IntentAuto
	ThinkingIntentDeep = thinking.IntentDeep

	ThinkingModeNone   = thinking.ModeNone
	ThinkingModeToggle = thinking.ModeToggle
	ThinkingModeLevels = thinking.ModeLevels
	ThinkingModeAlways = thinking.ModeAlways

	ThinkingSwitchNone         = thinking.SwitchNone
	ThinkingSwitchOmit         = thinking.SwitchOmit
	ThinkingSwitchEffortNone   = thinking.SwitchEffortNone
	ThinkingSwitchEnableFlag   = thinking.SwitchEnableFlag
	ThinkingSwitchThinkingType = thinking.SwitchThinkingType
	ThinkingSwitchBudgetZero   = thinking.SwitchBudgetZero

	ThinkingIntensityNone        = thinking.IntensityNone
	ThinkingIntensityEffort      = thinking.IntensityEffort
	ThinkingIntensityBudget      = thinking.IntensityBudget
	ThinkingIntensityGeminiLevel = thinking.IntensityGeminiLevel
	ThinkingIntensityModelSuffix = thinking.IntensityModelSuffix

	thinkingWireGemini = thinking.WireGemini
)

type TextThinkingConfig = thinking.Config
type ThinkingSwitchConfig = thinking.SwitchConfig
type ThinkingIntensityConfig = thinking.IntensityConfig
type textThinkingPlan = thinking.Plan
type agentReasoningPassback = thinking.Passback

var textThinkingPresets = thinking.Presets

func isThinkingLevel(level string) bool { return thinking.IsLevel(level) }

func thinkingLevelsContain(levels []string, level string) bool {
	return thinking.ContainsLevel(levels, level)
}

func intFromAny(value interface{}) int { return thinking.IntFromAny(value) }

// ValidateThinkingLevelRequest 校验请求侧的思考档位：空、auto、deep 或统一档位。
func ValidateThinkingLevelRequest(value string) error {
	if err := thinking.ValidateLevelRequest(value); err != nil {
		return BadAuthRequest(err.Error())
	}
	return nil
}

// normalizeTextThinkingConfig 展开预设并校验。wire 为空表示保存时无法确定协议格式，只做通用校验。
func normalizeTextThinkingConfig(value *TextThinkingConfig, wire string, maxOutputTokens int) (*TextThinkingConfig, error) {
	cfg, err := thinking.NormalizeConfig(value, wire, maxOutputTokens)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	return cfg, nil
}

func legacyTextThinkingConfig(wire string) *TextThinkingConfig {
	return thinking.LegacyConfig(wire)
}

// effectiveTextThinkingConfig 取本次请求实际生效的思考能力：模型声明优先，未声明按协议兜底。
func effectiveTextThinkingConfig(input canvasGenerationInput, wire string) *TextThinkingConfig {
	if capability := input.Config.CapabilityConfig; capability != nil && capability.Text != nil && capability.Text.Thinking != nil {
		return capability.Text.Thinking
	}
	return legacyTextThinkingConfig(wire)
}

func resolveThinkingLevel(config *TextThinkingConfig, requested string) (string, error) {
	level, err := thinking.ResolveLevel(config, requested)
	if err != nil {
		return "", BadAuthRequest(err.Error())
	}
	return level, nil
}

// textThinkingWire 是本次请求写入思考参数时使用的协议格式。agent 为 true 时取插件的 agent 路径格式。
func textThinkingWire(ctx context.Context, interfaceType string, agent bool) string {
	switch interfaceType {
	case string(model.ChannelInterfaceChatCompletion):
		return protocolcontract.TextWireChatCompletion
	case string(model.ChannelInterfaceOpenAIResponse):
		return protocolcontract.TextWireResponses
	case string(model.ChannelInterfaceClaudeAPI):
		return protocolcontract.TextWireClaude
	}
	wire := declaredTextWire(ctx, interfaceType)
	if agent {
		wire = declaredAgentWire(ctx, interfaceType)
	}
	if wire != "" {
		return wire
	}
	if adapter, ok := declarativeProtocolAdapterForContext(ctx, interfaceType); ok {
		summary := adapter.Metadata().Create
		if agent {
			summary = adapter.Metadata().Agent
		}
		if thinking.IsGeminiGenerateContentPath(protocolcontract.OperationPath(summary)) {
			return thinkingWireGemini
		}
	}
	if interfaceType == "" {
		// 旧任务没有接口类型时走 Responses 兜底，与 runLegacyTextTask 一致。
		return protocolcontract.TextWireResponses
	}
	return ""
}

func thinkingWireForProtocol(protocol string, registry *protocolcontract.Registry) string {
	return thinking.WireForProtocol(protocol, registry)
}

func resolveTextThinkingPlan(input canvasGenerationInput, wire string) (textThinkingPlan, error) {
	config := effectiveTextThinkingConfig(input, wire)
	level, err := resolveThinkingLevel(config, input.TextOptions.ThinkingLevel)
	if err != nil {
		return textThinkingPlan{}, err
	}
	return textThinkingPlan{Config: config, Level: level}, nil
}

// applyTextThinking 按模型声明把思考档位写进上游请求体，返回是否开启了思考。
func applyTextThinking(body map[string]interface{}, input canvasGenerationInput, wire string) bool {
	if wire == protocolcontract.TextWireClaude {
		// Messages API no longer accepts sampling controls; remove them even when thinking is omitted.
		delete(body, "temperature")
		delete(body, "top_p")
		delete(body, "top_k")
	}
	plan, err := resolveTextThinkingPlan(input, wire)
	if err != nil || plan.Level == "" || plan.Config == nil {
		return false
	}
	return writeTextThinking(body, plan, wire, input.MaxOutputTokens)
}

func writeTextThinking(body map[string]interface{}, plan textThinkingPlan, wire string, maxOutputTokens int) bool {
	return thinking.Write(body, plan, wire, maxOutputTokens)
}

func markAgentReasoningWire(result map[string]interface{}, wire string) {
	thinking.MarkReasoningWire(result, wire)
}

func decodeAgentReasoningPassback(raw string) (agentReasoningPassback, bool) {
	return thinking.DecodePassback(raw)
}

func canonicalAssistantReasoning(message map[string]any, reasoning, wire string, blocks []interface{}) {
	thinking.CanonicalAssistantReasoning(message, reasoning, wire, blocks)
}

func attachCanonicalAgentReasoning(converted, message map[string]interface{}, claude bool) {
	thinking.AttachCanonicalReasoning(converted, message, claude)
}

// claudeToolLoopMissingThinking 判断会话是否停在一轮没有 Claude 思考块的工具循环里：
// 最后一条 user 消息之后存在工具调用，且最近的工具调用消息没有同协议的思考块。
func claudeToolLoopMissingThinking(source *canonicalAgentRequest) bool {
	if source == nil {
		return false
	}
	for index := len(source.Messages) - 1; index >= 0; index-- {
		message := source.Messages[index]
		switch {
		case stringField(message, "role") == "user":
			return false
		case stringField(message, "type") == "function_call":
			return true
		case stringField(message, "role") == "assistant" && len(canonicalAgentToolCalls(message["tool_calls"])) > 0:
			return stringField(message, "reasoning_wire") != protocolcontract.TextWireClaude || len(interfaceSlice(message["reasoning_blocks"])) == 0
		}
	}
	return false
}
