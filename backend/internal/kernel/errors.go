package kernel

import (
	"errors"
	"net/http"
)

type AppError struct {
	HTTPStatus int
	Code       int
	Reason     string
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Reason
}

func (e *AppError) Unwrap() error { return e.Err }

func BadRequest(reason, message string) *AppError {
	return &AppError{HTTPStatus: http.StatusBadRequest, Code: 40001, Reason: reason, Message: message}
}

func Unauthorized(message string) *AppError {
	return &AppError{HTTPStatus: http.StatusUnauthorized, Code: 40101, Reason: "unauthorized", Message: message}
}

func Forbidden(reason, message string) *AppError {
	return &AppError{HTTPStatus: http.StatusForbidden, Code: 40301, Reason: reason, Message: message}
}

func NotFound(reason, message string) *AppError {
	return &AppError{HTTPStatus: http.StatusNotFound, Code: 40401, Reason: reason, Message: message}
}

func Conflict(reason, message string) *AppError {
	return &AppError{HTTPStatus: http.StatusConflict, Code: 40901, Reason: reason, Message: message}
}

func TooManyRequests(message string) *AppError {
	return &AppError{HTTPStatus: http.StatusTooManyRequests, Code: 42901, Reason: "rate_limited", Message: message}
}

func ServiceUnavailable(message string) *AppError {
	return &AppError{HTTPStatus: http.StatusServiceUnavailable, Code: 50301, Reason: "service_unavailable", Message: message}
}

func Internal(message string, err error) *AppError {
	return &AppError{HTTPStatus: http.StatusInternalServerError, Code: 50001, Reason: "internal_error", Message: message, Err: err}
}

func AsAppError(err error) (*AppError, bool) {
	var target *AppError
	if errors.As(err, &target) && target != nil {
		return target, true
	}
	return nil, false
}
