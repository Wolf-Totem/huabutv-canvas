package generation

import (
	"fmt"
	"strings"

	"huabutv/backend/internal/model"
)

// Modality 统一表示画布与创作台平级支持的生成模态。
type Modality string

const (
	ModalityText     Modality = "text"
	ModalityImage    Modality = "image"
	ModalityVideo    Modality = "video"
	ModalityAudio    Modality = "audio"
	ModalityWorkflow Modality = "workflow"
	ModalityUnknown  Modality = "unknown"
)

// ClassifyModality 按任务类型或请求模式归一到四模态（文/图/视/音）或工作流。
func ClassifyModality(taskType, mode string) Modality {
	for _, candidate := range []string{strings.ToLower(strings.TrimSpace(mode)), strings.ToLower(strings.TrimSpace(taskType))} {
		if candidate == "" {
			continue
		}
		switch {
		case candidate == "audio" || strings.Contains(candidate, "audio") || strings.Contains(candidate, "music") || strings.Contains(candidate, "tts") || strings.Contains(candidate, "speech"):
			return ModalityAudio
		case candidate == "video" || strings.Contains(candidate, "video") || strings.Contains(candidate, "animate"):
			return ModalityVideo
		case candidate == "image" || strings.Contains(candidate, "image") || strings.Contains(candidate, "inpaint") || strings.Contains(candidate, "outpaint") || strings.Contains(candidate, "upscale"):
			return ModalityImage
		case candidate == "workflow" || strings.Contains(candidate, "workflow") || strings.Contains(candidate, "compare"):
			return ModalityWorkflow
		case candidate == "text" || strings.Contains(candidate, "text") || strings.Contains(candidate, "chat") || strings.Contains(candidate, "script") || strings.Contains(candidate, "llm"):
			return ModalityText
		}
	}
	return ModalityUnknown
}

// IsTerminal 判断任务状态是否为终态（成功、失败或已取消）。
func IsTerminal(status model.TaskStatus) bool {
	switch status {
	case model.TaskStatusSucceeded, model.TaskStatusFailed, model.TaskStatusCancelled:
		return true
	default:
		return false
	}
}

// IsActive 判断任务是否仍处于排队或运行中的活跃状态。
func IsActive(status model.TaskStatus) bool {
	return status == model.TaskStatusQueued || status == model.TaskStatusRunning
}

// CanRetry 判断当前任务状态是否允许手动重试（仅失败或已取消任务）。
func CanRetry(status model.TaskStatus) bool {
	return status == model.TaskStatusFailed || status == model.TaskStatusCancelled
}

// CanTransition 定义文/图/视/音任务状态机唯一合法的状态流转表：
// - queued -> running | failed | cancelled
// - running -> succeeded | failed | cancelled
// - failed | cancelled -> queued（仅通过显式重试或媒体恢复重新入队）
// - succeeded 为最终完成态，不再流转。
func CanTransition(from, to model.TaskStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case model.TaskStatusQueued:
		return to == model.TaskStatusRunning || to == model.TaskStatusFailed || to == model.TaskStatusCancelled
	case model.TaskStatusRunning:
		return to == model.TaskStatusSucceeded || to == model.TaskStatusFailed || to == model.TaskStatusCancelled
	case model.TaskStatusFailed, model.TaskStatusCancelled:
		return to == model.TaskStatusQueued
	case model.TaskStatusSucceeded:
		return false
	default:
		return false
	}
}

// ValidateTransition 校验状态迁移合法性，非法流转返回明确错误。
func ValidateTransition(from, to model.TaskStatus) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("invalid generation task transition: %s -> %s", from, to)
	}
	return nil
}

// NormalizeProgress 统一裁剪任务进度百分比（终态成功固定 100，活跃态裁剪到 0..99）。
func NormalizeProgress(status model.TaskStatus, raw int) int {
	if status == model.TaskStatusSucceeded {
		return 100
	}
	if raw < 0 {
		return 0
	}
	if status == model.TaskStatusRunning && raw >= 100 {
		return 99
	}
	if raw > 100 {
		return 100
	}
	return raw
}
