package generation

import (
	"testing"

	"huabutv/backend/internal/model"
)

func TestClassifyModalityCoversFourModalitiesAndWorkflow(t *testing.T) {
	cases := []struct {
		taskType string
		mode     string
		want     Modality
	}{
		{"canvas_text", "text", ModalityText},
		{"canvas_image", "image", ModalityImage},
		{"video_text_to_video", "video", ModalityVideo},
		{"canvas_audio_music", "audio", ModalityAudio},
		{"tts_generate", "", ModalityAudio},
		{"video_compare_versions", "workflow", ModalityWorkflow},
		{"", "", ModalityUnknown},
	}
	for _, tc := range cases {
		if got := ClassifyModality(tc.taskType, tc.mode); got != tc.want {
			t.Fatalf("ClassifyModality(%q, %q) = %q, want %q", tc.taskType, tc.mode, got, tc.want)
		}
	}
}

func TestTaskStateMachineTransitionsAndProgress(t *testing.T) {
	if !CanTransition(model.TaskStatusQueued, model.TaskStatusRunning) {
		t.Fatalf("queued -> running should be valid")
	}
	if !CanTransition(model.TaskStatusRunning, model.TaskStatusSucceeded) {
		t.Fatalf("running -> succeeded should be valid")
	}
	if !CanTransition(model.TaskStatusFailed, model.TaskStatusQueued) {
		t.Fatalf("failed -> queued (retry) should be valid")
	}
	if CanTransition(model.TaskStatusSucceeded, model.TaskStatusFailed) {
		t.Fatalf("succeeded -> failed must be rejected")
	}
	if err := ValidateTransition(model.TaskStatusQueued, model.TaskStatusSucceeded); err == nil {
		t.Fatalf("queued -> succeeded directly without running should be rejected")
	}
	if !IsActive(model.TaskStatusQueued) || !IsActive(model.TaskStatusRunning) || IsActive(model.TaskStatusSucceeded) {
		t.Fatalf("IsActive mismatch")
	}
	if !IsTerminal(model.TaskStatusSucceeded) || !IsTerminal(model.TaskStatusFailed) || !IsTerminal(model.TaskStatusCancelled) || IsTerminal(model.TaskStatusRunning) {
		t.Fatalf("IsTerminal mismatch")
	}
	if !CanRetry(model.TaskStatusFailed) || !CanRetry(model.TaskStatusCancelled) || CanRetry(model.TaskStatusSucceeded) || CanRetry(model.TaskStatusRunning) {
		t.Fatalf("CanRetry mismatch")
	}
	if got := NormalizeProgress(model.TaskStatusSucceeded, 10); got != 100 {
		t.Fatalf("succeeded progress = %d, want 100", got)
	}
	if got := NormalizeProgress(model.TaskStatusRunning, 100); got != 99 {
		t.Fatalf("running capped progress = %d, want 99", got)
	}
	if got := NormalizeProgress(model.TaskStatusQueued, -5); got != 0 {
		t.Fatalf("negative progress = %d, want 0", got)
	}
}
