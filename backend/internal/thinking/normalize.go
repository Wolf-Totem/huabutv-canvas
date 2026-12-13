package thinking

import (
	"errors"
	"fmt"
	"strings"

	"huabutv/backend/internal/model"
	protocolcontract "huabutv/backend/internal/protocol"
)

func levelRank(level string) int {
	for index, item := range levelOrder {
		if item == level {
			return index
		}
	}
	return -1
}

// IsLevel 判断字符串是否为有效的统一思考档位。
func IsLevel(level string) bool { return levelRank(level) >= 0 }

// ContainsLevel 判断档位列表中是否包含指定档位（去首尾空白匹配）。
func ContainsLevel(levels []string, level string) bool {
	return containsString(levels, level)
}

func containsString(values []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

// ValidateLevelRequest 校验请求侧的思考档位：空、auto、deep 或统一档位。
func ValidateLevelRequest(value string) error {
	switch strings.TrimSpace(value) {
	case "", IntentAuto, IntentDeep:
		return nil
	}
	if IsLevel(strings.TrimSpace(value)) {
		return nil
	}
	return fmt.Errorf("思考等级 %q 无效，仅支持 off、minimal、low、medium、high、max、auto、deep", value)
}

// NormalizeConfig 展开预设并校验。wire 为空表示保存时无法确定协议格式，只做通用校验。
func NormalizeConfig(value *Config, wire string, maxOutputTokens int) (*Config, error) {
	if value == nil {
		return nil, nil
	}
	config := *value
	config.Preset = strings.TrimSpace(config.Preset)
	if preset, ok := Presets[config.Preset]; ok {
		if config.Mode == "" {
			config.Mode = preset.Mode
		}
		if config.Levels == nil {
			config.Levels = append([]string(nil), preset.Levels...)
		}
		if config.Default == "" && value.Mode == "" {
			config.Default = preset.Default
		}
		if config.Switch.Kind == "" {
			config.Switch = preset.Switch
		}
		if config.Intensity.Kind == "" {
			config.Intensity = preset.Intensity
			config.Intensity.Values = cloneStringMap(preset.Intensity.Values)
		}
	}
	config.Mode = strings.TrimSpace(config.Mode)
	if config.Mode == ModeNone {
		return &Config{Preset: config.Preset, Mode: ModeNone, Switch: SwitchConfig{Kind: SwitchNone}, Intensity: IntensityConfig{Kind: IntensityNone}}, nil
	}
	if config.Mode != ModeToggle && config.Mode != ModeLevels && config.Mode != ModeAlways {
		return nil, errors.New("思考模式仅支持 none、toggle、levels 或 always")
	}
	levels, err := normalizeLevels(config.Levels)
	if err != nil {
		return nil, err
	}
	config.Levels = levels
	hasOff := ContainsLevel(levels, LevelOff)
	switch config.Mode {
	case ModeToggle:
		if len(levels) != 2 || !hasOff {
			return nil, errors.New("开关型思考只能配置「关闭」加一个开启档位")
		}
	case ModeAlways:
		if hasOff {
			return nil, errors.New("必须思考的模型不能包含「关闭」档位")
		}
	case ModeLevels:
		if len(levels) < 2 {
			return nil, errors.New("分档思考至少需要两个档位")
		}
	}
	config.Default = strings.TrimSpace(config.Default)
	if config.Default != "" && !ContainsLevel(levels, config.Default) {
		return nil, errors.New("默认思考档位必须属于支持的档位")
	}
	config.Switch.Kind = strings.TrimSpace(config.Switch.Kind)
	switch config.Switch.Kind {
	case SwitchNone:
		if hasOff {
			return nil, errors.New("思考开关为「不能关闭」时不能包含「关闭」档位")
		}
	case SwitchOmit, SwitchEffortNone, SwitchEnableFlag, SwitchBudgetZero:
	case SwitchThinkingType:
		config.Switch.OnValue = strings.TrimSpace(config.Switch.OnValue)
		switch config.Switch.OnValue {
		case "", "enabled", "auto", "adaptive":
		default:
			return nil, errors.New("thinking.type 开启值仅支持 enabled、auto 或 adaptive")
		}
	default:
		return nil, errors.New("思考开关方式无效")
	}
	if err := normalizeIntensity(&config.Intensity, levels, maxOutputTokens); err != nil {
		return nil, err
	}
	if config.Switch.Kind == SwitchEffortNone && config.Intensity.Kind != IntensityEffort {
		return nil, errors.New("「effort 发 none 关闭」需要强度方式为 effort")
	}
	if config.Switch.Kind == SwitchBudgetZero && config.Intensity.Kind != IntensityBudget {
		return nil, errors.New("「预算发 0 关闭」需要强度方式为 budget")
	}
	if wire != "" {
		if err := validateWire(&config, wire); err != nil {
			return nil, err
		}
	}
	return &config, nil
}

func normalizeLevels(values []string) ([]string, error) {
	seen := map[string]bool{}
	for _, value := range values {
		level := strings.TrimSpace(value)
		if !IsLevel(level) {
			return nil, fmt.Errorf("思考档位 %q 无效", value)
		}
		seen[level] = true
	}
	levels := make([]string, 0, len(seen))
	for _, level := range levelOrder {
		if seen[level] {
			levels = append(levels, level)
		}
	}
	if len(levels) == 0 {
		return nil, errors.New("请至少配置一个思考档位")
	}
	return levels, nil
}

func normalizeIntensity(value *IntensityConfig, levels []string, maxOutputTokens int) error {
	value.Kind = strings.TrimSpace(value.Kind)
	value.Field = strings.TrimSpace(value.Field)
	for level := range value.Values {
		if !ContainsLevel(levels, level) || level == LevelOff {
			return fmt.Errorf("思考取值映射里的档位 %q 不在支持的开启档位中", level)
		}
	}
	for level := range value.Budgets {
		if !ContainsLevel(levels, level) || level == LevelOff {
			return fmt.Errorf("思考预算里的档位 %q 不在支持的开启档位中", level)
		}
	}
	switch value.Kind {
	case IntensityNone:
		value.Field, value.Values, value.Budgets = "", nil, nil
	case IntensityEffort:
		value.Budgets = nil
		for level, wireValue := range value.Values {
			if strings.TrimSpace(wireValue) == "" {
				return fmt.Errorf("档位 %s 的上游取值不能为空", level)
			}
		}
		if value.Field != "" && !fieldAllowed(effortFields, value.Field) {
			return errors.New("思考强度字段不在允许的写入位置中")
		}
	case IntensityBudget:
		value.Values = nil
		for level, budget := range value.Budgets {
			if budget < BudgetFloor {
				return fmt.Errorf("档位 %s 的思考预算不能小于 %d", level, BudgetFloor)
			}
			if maxOutputTokens > 0 && budget >= maxOutputTokens {
				return fmt.Errorf("档位 %s 的思考预算必须小于最大输出 Token", level)
			}
		}
		if value.Field != "" && !fieldAllowed(budgetFields, value.Field) {
			return errors.New("思考预算字段不在允许的写入位置中")
		}
	case IntensityGeminiLevel:
		value.Field, value.Budgets = "", nil
	case IntensityModelSuffix:
		value.Field, value.Budgets = "", nil
		for _, level := range levels {
			if level == LevelOff {
				continue
			}
			suffix := strings.TrimSpace(value.Values[level])
			if suffix == "" || strings.ContainsAny(suffix, " /?#") {
				return fmt.Errorf("档位 %s 需要配置不含空格和斜杠的模型名后缀", level)
			}
		}
	default:
		return errors.New("思考强度方式无效")
	}
	return nil
}

func validateWire(config *Config, wire string) error {
	if wires, ok := switchWires[config.Switch.Kind]; ok && !containsString(wires, wire) {
		return fmt.Errorf("当前接口格式（%s）不支持这种思考开关写法", wire)
	}
	switch config.Intensity.Kind {
	case IntensityEffort:
		if _, ok := effortField(config.Intensity.Field, wire); !ok {
			return fmt.Errorf("当前接口格式（%s）不支持 effort 思考强度或该字段", wire)
		}
	case IntensityBudget:
		if _, ok := budgetField(config.Intensity.Field, wire); !ok {
			return fmt.Errorf("当前接口格式（%s）不支持思考预算或该字段", wire)
		}
	case IntensityGeminiLevel:
		if wire != WireGemini {
			return errors.New("thinkingLevel 只适用于 Gemini generateContent 接口")
		}
	case IntensityModelSuffix:
		if wire == WireGemini {
			return errors.New("Gemini generateContent 的模型名在请求路径里，不能用模型名后缀切换思考")
		}
	}
	if wire == WireGemini && config.Intensity.Kind == IntensityNone && config.Mode != ModeAlways {
		return errors.New("Gemini generateContent 需要配置 thinkingLevel 或 thinkingBudget")
	}
	return nil
}

func fieldAllowed(fields map[string][]string, field string) bool {
	for _, items := range fields {
		if containsString(items, field) {
			return true
		}
	}
	return false
}

func effortField(field, wire string) (string, bool) {
	return wireField(effortFields, field, wire)
}

func budgetField(field, wire string) (string, bool) {
	return wireField(budgetFields, field, wire)
}

func wireField(fields map[string][]string, field, wire string) (string, bool) {
	allowed := fields[wire]
	if len(allowed) == 0 {
		return "", false
	}
	if field == "" {
		return allowed[0], true
	}
	return field, containsString(allowed, field)
}

// LegacyConfig 是模型未声明思考能力时的行为：开 = medium，默认关闭。
// Claude 网关可能默认开启思考，关闭时显式发送 disabled；其他协议省略参数。
// Gemini 和插件自定义接口没有通用写法，视为不支持。
func LegacyConfig(wire string) *Config {
	switch wire {
	case protocolcontract.TextWireChatCompletion, protocolcontract.TextWireResponses:
		return &Config{Mode: ModeToggle, Levels: []string{"off", "medium"}, Default: "off",
			Switch: SwitchConfig{Kind: SwitchOmit}, Intensity: IntensityConfig{Kind: IntensityEffort}}
	case protocolcontract.TextWireClaude:
		return &Config{Mode: ModeToggle, Levels: []string{"off", "medium"}, Default: "off",
			Switch: SwitchConfig{Kind: SwitchThinkingType}, Intensity: IntensityConfig{Kind: IntensityBudget, Budgets: map[string]int{"medium": BudgetFloor}}}
	default:
		return &Config{Mode: ModeNone}
	}
}

// ResolveLevel 把请求的档位或意图归一到模型实际支持的档位。
// 返回空字符串表示不发送任何思考参数，交给上游默认行为。
func ResolveLevel(config *Config, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if err := ValidateLevelRequest(requested); err != nil {
		return "", err
	}
	if config == nil || config.Mode == ModeNone || len(config.Levels) == 0 {
		return "", nil
	}
	switch requested {
	case "", IntentAuto:
		return config.Default, nil
	case IntentDeep:
		deepest := ""
		for _, level := range config.Levels {
			if level != LevelOff && level != LevelMax {
				deepest = level
			}
		}
		if deepest == "" {
			deepest = config.Levels[len(config.Levels)-1]
		}
		return deepest, nil
	}
	if ContainsLevel(config.Levels, requested) {
		return requested, nil
	}
	if requested == LevelOff {
		// 不能关闭的模型降到最低开启档，而不是发一个上游会拒绝的关闭参数。
		return config.Levels[0], nil
	}
	// 就近取档，等距取低档；开启请求不会被归到 off。
	target := levelRank(requested)
	best, bestDistance := "", 0
	for _, level := range config.Levels {
		if level == LevelOff {
			continue
		}
		distance := levelRank(level) - target
		if distance < 0 {
			distance = -distance
		}
		if best == "" || distance < bestDistance {
			best, bestDistance = level, distance
		}
	}
	if best == "" {
		return LevelOff, nil
	}
	return best, nil
}

// WireForProtocol 在后台保存模型配置时确定协议格式；确定不了返回空，只做通用校验。
func WireForProtocol(protocol string, registry *protocolcontract.Registry) string {
	switch protocol {
	case string(model.ChannelInterfaceChatCompletion):
		return protocolcontract.TextWireChatCompletion
	case string(model.ChannelInterfaceOpenAIResponse):
		return protocolcontract.TextWireResponses
	case string(model.ChannelInterfaceClaudeAPI):
		return protocolcontract.TextWireClaude
	}
	if registry == nil {
		return ""
	}
	adapter, ok := registry.Resolve(protocol)
	if !ok {
		return ""
	}
	metadata := adapter.Metadata()
	if metadata.TextWire != "" {
		return metadata.TextWire
	}
	if metadata.AgentWire != "" {
		return metadata.AgentWire
	}
	if IsGeminiGenerateContentPath(protocolcontract.OperationPath(metadata.Create)) {
		return WireGemini
	}
	return ""
}

// IsGeminiGenerateContentPath 判断请求路径是否为 Gemini generateContent / streamGenerateContent。
func IsGeminiGenerateContentPath(path string) bool {
	path = strings.ToLower(strings.TrimSpace(path))
	if index := strings.IndexAny(path, "?#"); index >= 0 {
		path = path[:index]
	}
	return strings.HasSuffix(path, ":generatecontent") || strings.HasSuffix(path, ":streamgeneratecontent")
}
