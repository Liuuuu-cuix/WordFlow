package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"wordflow/internal/apperr"
	"wordflow/internal/middleware"
	"wordflow/internal/response"
	"wordflow/internal/service"
)

type AIHandler struct {
	ai    *service.AIService
	rag   *service.RAGService
	agent *service.StudyAgent
}

func NewAIHandler(ai *service.AIService, rag *service.RAGService, agent *service.StudyAgent) *AIHandler {
	return &AIHandler{ai: ai, rag: rag, agent: agent}
}

// Study POST /api/v1/ai/agent。用户身份只从登录中间件获取。
func (h *AIHandler) Study(c *gin.Context) {
	var body service.StudyRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Timezone) > 64 {
		response.Fail(c, apperr.BadRequest("学习任务参数无效"))
		return
	}
	result, err := h.agent.Run(c.Request.Context(), middleware.UserID(c), body, time.Now())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Chat POST /api/v1/ai/chat  请求体 {"document_id": 12, "question": "..."}
func (h *AIHandler) Chat(c *gin.Context) {
	var body struct {
		DocumentID uint   `json:"document_id" binding:"required"`
		Question   string `json:"question" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(c, apperr.BadRequest("缺少 document_id 或 question"))
		return
	}
	result, err := h.rag.Chat(c.Request.Context(), middleware.UserID(c), body.DocumentID, body.Question)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Explain POST /api/v1/ai/words/:id/explain  请求体 {"sentence": "..."}（可选）
func (h *AIHandler) Explain(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var body struct {
		Sentence string `json:"sentence"`
	}
	// 句子可选，绑定失败不视为错误。
	_ = c.ShouldBindJSON(&body)

	result, err := h.ai.Explain(c.Request.Context(), middleware.UserID(c), id, body.Sentence)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Examples POST /api/v1/ai/words/:id/examples
func (h *AIHandler) Examples(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.ai.Examples(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Compare POST /api/v1/ai/words/:id/compare
func (h *AIHandler) Compare(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.ai.Compare(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Mnemonic POST /api/v1/ai/words/:id/mnemonic
func (h *AIHandler) Mnemonic(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.ai.Mnemonic(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}
