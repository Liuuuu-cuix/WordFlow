package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"wordflow/internal/middleware"
	"wordflow/internal/response"
	"wordflow/internal/service"
)

type StatisticsHandler struct {
	stats *service.StatisticsService
}

func NewStatisticsHandler(stats *service.StatisticsService) *StatisticsHandler {
	return &StatisticsHandler{stats: stats}
}

// Overview GET /api/v1/statistics/overview
func (h *StatisticsHandler) Overview(c *gin.Context) {
	result, err := h.stats.Overview(middleware.UserID(c), time.Now())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Daily GET /api/v1/statistics/daily?days=14
func (h *StatisticsHandler) Daily(c *gin.Context) {
	days := 14
	if v, err := strconv.Atoi(c.Query("days")); err == nil && v >= 1 && v <= 365 {
		days = v
	}
	result, err := h.stats.Daily(middleware.UserID(c), time.Now(), days)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Review GET /api/v1/statistics/review
func (h *StatisticsHandler) Review(c *gin.Context) {
	result, err := h.stats.Review(middleware.UserID(c), time.Now())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}
