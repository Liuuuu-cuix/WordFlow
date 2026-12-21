package handler

import (
	"github.com/gin-gonic/gin"

	"wordflow/internal/response"
)

type HealthHandler struct {
	ping func() error
}

func NewHealthHandler(ping func() error) *HealthHandler {
	return &HealthHandler{ping: ping}
}

// Check GET /api/v1/health
func (h *HealthHandler) Check(c *gin.Context) {
	if err := h.ping(); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"status": "ok", "database": "up"})
}
