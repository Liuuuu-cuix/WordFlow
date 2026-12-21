package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"wordflow/internal/auth"
)

const userIDKey = "current_user_id"

// Auth 校验 Authorization: Bearer <token>，并把用户 ID 写入请求上下文。
func Auth(m *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": http.StatusUnauthorized, "message": "请先登录"})
			return
		}
		claims, err := m.Parse(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": http.StatusUnauthorized, "message": "登录已失效，请重新登录"})
			return
		}
		c.Set(userIDKey, claims.UserID)
		c.Next()
	}
}

// UserID 返回当前登录用户的 ID，只能用在通过了 Auth 中间件的路由中。
func UserID(c *gin.Context) uint {
	return c.GetUint(userIDKey)
}
