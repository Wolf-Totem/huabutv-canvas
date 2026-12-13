package cloudagent

import (
	"strings"

	agenttool "huabutv/backend/internal/agent/tool"
)

// ActionContract 描述用户明确要求执行真实业务写入动作时的强制工具契约。
type ActionContract struct {
	RequiredTool string `json:"requiredTool,omitempty"`
	Label        string `json:"label,omitempty"`
}

// ActionContractFor 从用户自然语言指令与当前页面类型中推导必调工具契约，自动过滤疑问句和否定句。
func ActionContractFor(prompt string, pageKind string) ActionContract {
	text := strings.Join(strings.Fields(strings.TrimSpace(prompt)), "")
	if text == "" {
		return ActionContract{}
	}
	if isQuestion(text) || isNegated(text) {
		return ActionContract{}
	}
	if isDirectDramaWrite(text) {
		return ActionContract{RequiredTool: agenttool.DramaProjectCreate, Label: "把正文写入短剧制作台"}
	}
	if isDirectDramaCreate(text) {
		return ActionContract{RequiredTool: agenttool.DramaProjectCreate, Label: "创建短剧作品"}
	}
	if pageKind == "drama" && isDirectEpisodeCreate(text) {
		return ActionContract{RequiredTool: agenttool.DramaEpisodeCreate, Label: "新增短剧集"}
	}
	return ActionContract{}
}

func isQuestion(text string) bool {
	for _, marker := range []string{"能不能", "可不可以", "可以吗", "能否", "可否", "是否", "怎么", "如何", "为什么", "什么是", "了解", "介绍", "建议", "想法", "方向"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return strings.HasSuffix(text, "吗") || strings.HasSuffix(text, "？") || strings.HasSuffix(text, "?")
}

func isNegated(text string) bool {
	for _, marker := range []string{
		"不要写入", "别写入", "不写入", "无需写入", "不用写入",
		"不要创建", "别创建", "不创建", "无需创建", "不用创建",
		"不要添加", "别添加", "不添加", "无需添加", "不用添加",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func isDirectDramaWrite(text string) bool {
	if !strings.Contains(text, "短剧") || !strings.Contains(text, "写入") {
		return false
	}
	return strings.Contains(text, "制作台") || strings.Contains(text, "制作") || strings.Contains(text, "项目")
}

func isDirectDramaCreate(text string) bool {
	if !strings.Contains(text, "短剧") {
		return false
	}
	if strings.Contains(text, "做成短剧") || strings.Contains(text, "导入短剧") || strings.Contains(text, "生成短剧") {
		return true
	}
	return strings.ContainsAny(text, "创建新建建立") && strings.Contains(text, "短剧")
}

func isDirectEpisodeCreate(text string) bool {
	return strings.ContainsAny(text, "新增添加新建增加写入加") && (strings.Contains(text, "集") || strings.Contains(text, "章"))
}

// LayoutLane 将画布节点类型映射到整理泳道（与前端 canvasLayoutLane 语义保持一致）。
func LayoutLane(nodeType string) (string, bool) {
	switch nodeType {
	case "video":
		return "video", true
	case "audio":
		return "audio", true
	case "image":
		return "image", true
	case "text", "markdown", "script", "batch-table":
		return "text", true
	default:
		return "", false
	}
}
