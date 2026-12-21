package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"wordflow/internal/middleware"
	"wordflow/internal/response"
	"wordflow/internal/service"
)

type WordHandler struct {
	words *service.WordService
}

func NewWordHandler(words *service.WordService) *WordHandler {
	return &WordHandler{words: words}
}

// Search GET /api/v1/words?query=ab&level=cet4  查询公共词库
func (h *WordHandler) Search(c *gin.Context) {
	words, err := h.words.SearchPublic(c.Query("query"), c.Query("level"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, words)
}

// Get GET /api/v1/words/:id  单词详情（词库信息 + 学习状态 + 用户文章中的上下文）
func (h *WordHandler) Get(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	detail, err := h.words.GetDetail(middleware.UserID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, detail)
}

// Learn POST /api/v1/words/:id/learn  加入个人单词本
func (h *WordHandler) Learn(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	uw, created, err := h.words.AddToNotebook(middleware.UserID(c), id, time.Now())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"created": created, "user_word": uw})
}

// Unlearn DELETE /api/v1/words/:id/learn  移出个人单词本
func (h *WordHandler) Unlearn(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.words.RemoveFromNotebook(middleware.UserID(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// Notebook GET /api/v1/user/words?status=  当前用户的单词本
func (h *WordHandler) Notebook(c *gin.Context) {
	entries, err := h.words.ListNotebook(middleware.UserID(c), c.Query("status"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, entries)
}

// Candidates GET /api/v1/documents/:id/words  文档提取出的候选词汇
func (h *WordHandler) Candidates(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	words, err := h.words.CandidatesForDocument(middleware.UserID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, words)
}
