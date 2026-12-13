package app

import (
	"huabutv/backend/internal/cloudagent"
	"huabutv/backend/internal/model"
)

const (
	taskErrorModerationMessage  = cloudagent.TaskErrorModerationMessage
	taskErrorDefaultMessage     = cloudagent.TaskErrorDefaultMessage
	taskErrorNetworkMessage     = cloudagent.TaskErrorNetworkMessage
	taskErrorUnavailableMessage = cloudagent.TaskErrorUnavailableMessage
)

func userFacingTaskError(raw string) string {
	return cloudagent.UserFacingTaskError(raw, redactUpstreamAddress)
}

func classifyUserFacingTaskError(raw string) string {
	return cloudagent.ClassifyUserFacingTaskError(raw)
}

func userFacingTaskFailure(task *model.Task) string {
	return cloudagent.UserFacingTaskFailure(task, redactUpstreamAddress, cloudAgentStepOperation, cloudAgentOperation, cloudAgentContextCompactionOperation)
}

func userFacingTaskKind(task *model.Task) string {
	return cloudagent.UserFacingTaskKind(task, cloudAgentStepOperation, cloudAgentOperation, cloudAgentContextCompactionOperation)
}

func cloudAgentUserFailureMessage(runID string, cause error) string {
	return cloudagent.UserFailureMessage(runID, cause, safeTaskDiagnosticMessage)
}

func cloudAgentInnermostMessage(err error) string {
	return cloudagent.InnermostMessage(err)
}

func cloudAgentReadableMessage(message string) bool {
	return cloudagent.ReadableMessage(message, safeTaskDiagnosticMessage)
}

func sanitizeUserVisibleError(value string) string {
	return cloudagent.SanitizeUserVisibleError(value, redactUpstreamAddress)
}

func taskErrorIsModeration(value string) bool {
	return cloudagent.TaskErrorIsModeration(value)
}

func actionableUpstreamReason(value string) string {
	return cloudagent.ActionableUpstreamReason(value)
}
