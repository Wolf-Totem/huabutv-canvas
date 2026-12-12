package service

import (
	"time"

	"huabutv/backend/internal/app"
	"huabutv/backend/internal/model"
)

type (
	MCPBridgeAccountView        = app.MCPBridgeAccountView
	MCPBridgeModelItem          = app.MCPBridgeModelItem
	MCPBridgeModelsView         = app.MCPBridgeModelsView
	MCPBridgeTaskReference      = app.MCPBridgeTaskReference
	MCPBridgeTaskRequest        = app.MCPBridgeTaskRequest
	MCPBridgeTaskOutput         = app.MCPBridgeTaskOutput
	MCPBridgeTaskView           = app.MCPBridgeTaskView
	MCPBridgeTaskSummary        = app.MCPBridgeTaskSummary
	MCPBridgeReferenceItem      = app.MCPBridgeReferenceItem
	MCPBridgeReferencesView     = app.MCPBridgeReferencesView
	MCPBridgeCreateDramaRequest = app.MCPBridgeCreateDramaRequest
)

func MCPBridgeSignTicket(user *model.User, secret string, now time.Time) (string, error) {
	return app.MCPBridgeSignTicket(user, secret, now)
}
