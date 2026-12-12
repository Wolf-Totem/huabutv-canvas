package assets

import (
	"io"

	"huabutv/backend/internal/model"
)

type ResourceStream struct {
	Resource      *model.Resource
	Body          io.ReadCloser
	StatusCode    int
	ETag          string
	ContentLength int64
	ContentRange  string
	AcceptRanges  string
}

type ResourceDelivery struct {
	Resource *model.Resource
	Stream   *ResourceStream
	Access   *ResourceAccess
}
