package apperr

import "net/http"

// Error 是业务错误，Handler/Service 返回它，由 response 包统一转成 HTTP 响应。
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	return e.Message
}

func New(status int, message string) *Error {
	return &Error{Status: status, Message: message}
}

func BadRequest(message string) *Error   { return New(http.StatusBadRequest, message) }
func Unauthorized(message string) *Error { return New(http.StatusUnauthorized, message) }
func Forbidden(message string) *Error    { return New(http.StatusForbidden, message) }
func NotFound(message string) *Error     { return New(http.StatusNotFound, message) }
func Conflict(message string) *Error     { return New(http.StatusConflict, message) }

// ErrInternal 用于不想向用户暴露细节的内部错误。
var ErrInternal = New(http.StatusInternalServerError, "服务器内部错误")
