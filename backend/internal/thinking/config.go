// Package thinking 封装文本模型的思考等级规范：统一档位、能力声明、预设展开、
// 档位解析、按协议写入上游请求与多轮思考回传，与 app 层解耦以便独立复用和测试。
package thinking

import (
	protocolcontract "huabutv/backend/internal/protocol"
)

const (
	LevelOff     = "off"
	LevelMinimal = "minimal"
	LevelLow     = "low"
	LevelMedium  = "medium"
	LevelHigh    = "high"
	LevelMax     = "max"

	// 请求侧的意图值，不是档位：auto = 用模型默认值；deep = 模型支持的最高档（不含 max）。
	IntentAuto = "auto"
	IntentDeep = "deep"

	ModeNone   = "none"
	ModeToggle = "toggle"
	ModeLevels = "levels"
	ModeAlways = "always"

	SwitchNone         = "none"
	SwitchOmit         = "omit"
	SwitchEffortNone   = "effort-none"
	SwitchEnableFlag   = "enable-flag"
	SwitchThinkingType = "thinking-type"
	SwitchBudgetZero   = "budget-zero"

	IntensityNone        = "none"
	IntensityEffort      = "effort"
	IntensityBudget      = "budget"
	IntensityGeminiLevel = "gemini-level"
	IntensityModelSuffix = "model-suffix"

	// WireGemini 只用于思考参数写入：Gemini generateContent 的请求和响应仍由插件映射。
	WireGemini = "gemini"

	BudgetFloor         = 1024
	BudgetFallbackLimit = 16384
)

var levelOrder = []string{LevelOff, LevelMinimal, LevelLow, LevelMedium, LevelHigh, LevelMax}

// Config 是文本模型的思考能力声明。Preset 只给后台回显，运行时只读展开后的字段，
// 以后调整预设不会悄悄改变已上线模型的请求。
type Config struct {
	Preset    string          `json:"preset,omitempty"`
	Mode      string          `json:"mode"`
	Levels    []string        `json:"levels,omitempty"`
	Default   string          `json:"default,omitempty"`
	Switch    SwitchConfig    `json:"switch"`
	Intensity IntensityConfig `json:"intensity"`
}

type SwitchConfig struct {
	Kind string `json:"kind"`
	// OnValue 只用于 thinking-type：开启时写入的 type，默认 enabled，可配 auto/adaptive。
	OnValue string `json:"onValue,omitempty"`
}

type IntensityConfig struct {
	Kind string `json:"kind"`
	// Field 为空时按协议取默认写入位置，见 effortFields / budgetFields。
	Field   string            `json:"field,omitempty"`
	Values  map[string]string `json:"values,omitempty"`
	Budgets map[string]int    `json:"budgets,omitempty"`
}

// Plan 是一次请求解析后的思考决定。
type Plan struct {
	Config *Config
	// Level 为空表示不发送思考参数。
	Level string
}

// Enabled 判断本次计划是否启用了非关闭思考档位。
func (p Plan) Enabled() bool {
	return p.Level != "" && p.Level != LevelOff
}

// Passback 是模型步交给 Pi 运行时保存的思考回传内容，随 Pi 的 thinking 块
// （thinkingSignature 字段）往返，下一步再还原到 canonical assistant 消息上。
type Passback struct {
	Wire   string        `json:"wire"`
	Blocks []interface{} `json:"blocks,omitempty"`
}

// 各协议允许写入的强度字段；第一个是默认值。
var effortFields = map[string][]string{
	protocolcontract.TextWireChatCompletion: {"reasoning_effort", "reasoning.effort"},
	protocolcontract.TextWireResponses:      {"reasoning.effort"},
	protocolcontract.TextWireClaude:         {"output_config.effort"},
}

var budgetFields = map[string][]string{
	protocolcontract.TextWireChatCompletion: {"thinking_budget", "reasoning.max_tokens"},
	protocolcontract.TextWireClaude:         {"thinking.budget_tokens"},
	WireGemini:                              {"generationConfig.thinkingConfig.thinkingBudget"},
}

var switchWires = map[string][]string{
	SwitchEffortNone:   {protocolcontract.TextWireChatCompletion, protocolcontract.TextWireResponses},
	SwitchEnableFlag:   {protocolcontract.TextWireChatCompletion},
	SwitchThinkingType: {protocolcontract.TextWireChatCompletion, protocolcontract.TextWireClaude},
	SwitchBudgetZero:   {protocolcontract.TextWireChatCompletion, WireGemini},
}

// 未配置强度取值时按 maxOutputTokens 的比例给预算。
var budgetRatios = map[string]float64{
	LevelMinimal: 0.1, LevelLow: 0.2, LevelMedium: 0.4, LevelHigh: 0.6, LevelMax: 0.8,
}

// Presets 是后台的快捷模板。取值以各家官方文档为准，型号差异由管理员在档位里增删。
var Presets = map[string]Config{
	"openai-gpt5": {Mode: ModeLevels, Levels: []string{"off", "minimal", "low", "medium", "high", "max"},
		Switch: SwitchConfig{Kind: SwitchEffortNone}, Intensity: IntensityConfig{Kind: IntensityEffort, Values: map[string]string{"max": "xhigh"}}},
	"openai-o": {Mode: ModeAlways, Levels: []string{"low", "medium", "high"}, Default: "medium",
		Switch: SwitchConfig{Kind: SwitchNone}, Intensity: IntensityConfig{Kind: IntensityEffort}},
	"claude-adaptive": {Mode: ModeAlways, Levels: []string{"low", "medium", "high", "max"},
		Switch: SwitchConfig{Kind: SwitchNone}, Intensity: IntensityConfig{Kind: IntensityEffort, Field: "output_config.effort"}},
	"claude-budget": {Mode: ModeLevels, Levels: []string{"off", "low", "medium", "high"}, Default: "off",
		Switch: SwitchConfig{Kind: SwitchOmit}, Intensity: IntensityConfig{Kind: IntensityBudget, Field: "thinking.budget_tokens"}},
	"gemini-3-pro": {Mode: ModeAlways, Levels: []string{"low", "high"},
		Switch: SwitchConfig{Kind: SwitchNone}, Intensity: IntensityConfig{Kind: IntensityGeminiLevel}},
	"gemini-3-flash": {Mode: ModeAlways, Levels: []string{"minimal", "low", "medium", "high"},
		Switch: SwitchConfig{Kind: SwitchNone}, Intensity: IntensityConfig{Kind: IntensityGeminiLevel}},
	"gemini-2.5": {Mode: ModeLevels, Levels: []string{"off", "low", "medium", "high"},
		Switch: SwitchConfig{Kind: SwitchBudgetZero}, Intensity: IntensityConfig{Kind: IntensityBudget}},
	"deepseek": {Mode: ModeLevels, Levels: []string{"off", "low", "high", "max"},
		Switch: SwitchConfig{Kind: SwitchThinkingType}, Intensity: IntensityConfig{Kind: IntensityEffort, Field: "reasoning_effort"}},
	"qwen-hybrid": {Mode: ModeToggle, Levels: []string{"off", "medium"},
		Switch: SwitchConfig{Kind: SwitchEnableFlag}, Intensity: IntensityConfig{Kind: IntensityNone}},
	"qwen-budget": {Mode: ModeLevels, Levels: []string{"off", "low", "medium", "high"},
		Switch: SwitchConfig{Kind: SwitchEnableFlag}, Intensity: IntensityConfig{Kind: IntensityBudget, Field: "thinking_budget"}},
	"thinking-type-toggle": {Mode: ModeToggle, Levels: []string{"off", "medium"},
		Switch: SwitchConfig{Kind: SwitchThinkingType}, Intensity: IntensityConfig{Kind: IntensityNone}},
	"openrouter": {Mode: ModeLevels, Levels: []string{"off", "minimal", "low", "medium", "high", "max"},
		Switch: SwitchConfig{Kind: SwitchEffortNone}, Intensity: IntensityConfig{Kind: IntensityEffort, Field: "reasoning.effort"}},
	"model-suffix": {Mode: ModeToggle, Levels: []string{"off", "medium"}, Default: "off",
		Switch: SwitchConfig{Kind: SwitchOmit}, Intensity: IntensityConfig{Kind: IntensityModelSuffix, Values: map[string]string{"medium": "-thinking"}}},
}
