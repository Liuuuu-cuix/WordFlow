package response

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"wordflow/internal/apperr"
)

type body struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// OK 返回 code=0 的成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, body{Code: 0, Message: "success", Data: data})
}

// Fail 把 err 转成 HTTP 响应：业务错误使用其状态码和消息，其他错误统一返回 500 并记录日志。
func Fail(c *gin.Context, err error) {
	var be *apperr.Error
	if !errors.As(err, &be) {
		slog.Error("internal error", "path", c.FullPath(), "err", err)
		be = apperr.ErrInternal
	}
	c.AbortWithStatusJSON(be.Status, body{Code: be.Status, Message: be.Message})
}
