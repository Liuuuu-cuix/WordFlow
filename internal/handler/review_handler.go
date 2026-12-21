package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"wordflow/internal/apperr"
	"wordflow/internal/middleware"
	"wordflow/internal/response"
	"wordflow/internal/service"
)

type ReviewHandler struct {
	reviews *service.ReviewService
}

func NewReviewHandler(reviews *service.ReviewService) *ReviewHandler {
	return &ReviewHandler{reviews: reviews}
}

// Today GET /api/v1/reviews/today  今日到期的复习单词
func (h *ReviewHandler) Today(c *gin.Context) {
	entries, err := h.reviews.DueNow(middleware.UserID(c), time.Now(), 100)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, entries)
}

// Submit POST /api/v1/reviews/submit  提交复习反馈
func (h *ReviewHandler) Submit(c *gin.Context) {
	var body struct {
		UserWordID uint   `json:"user_word_id" binding:"required"`
		Feedback   string `json:"feedback" binding:"required"`
		RequestID  string `json:"request_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, apperr.BadRequest("缺少 user_word_id、feedback 或 request_id"))
		return
	}
	result, err := h.reviews.Submit(middleware.UserID(c), body.UserWordID, body.Feedback, body.RequestID, time.Now())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}
