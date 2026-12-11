package kernel

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Envelope struct {
	Code   int    `json:"code"`
	Data   any    `json:"data"`
	Msg    string `json:"msg"`
	Reason string `json:"reason,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Code: 0, Data: data, Msg: "ok"})
}

func Fail(c *gin.Context, err error) {
	if appErr, ok := AsAppError(err); ok {
		if appErr.HTTPStatus >= 500 && appErr.Err != nil {
			slog.Error("internal error", "reason", appErr.Reason, "err", RedactSecrets(appErr.Err.Error()), "path", c.FullPath())
		}
		c.JSON(appErr.HTTPStatus, Envelope{
			Code:   appErr.Code,
			Data:   nil,
			Msg:    appErr.Message,
			Reason: appErr.Reason,
		})
		return
	}
	if err != nil {
		slog.Error("unhandled error", "err", RedactSecrets(err.Error()), "path", c.FullPath())
	}
	c.JSON(http.StatusInternalServerError, Envelope{
		Code:   50001,
		Data:   nil,
		Msg:    "服务器内部繁忙，请稍后再试",
		Reason: "internal_error",
	})
}
