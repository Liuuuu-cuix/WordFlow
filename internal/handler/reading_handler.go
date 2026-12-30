package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"wordflow/internal/apperr"
	"wordflow/internal/middleware"
	"wordflow/internal/reading"
	"wordflow/internal/response"
)

type ReadingHandler struct{ Library *reading.Library }

func bindReading(c *gin.Context, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		response.Fail(c, apperr.BadRequest("阅读任务参数无效"))
		return false
	}
	return true
}
func (h *ReadingHandler) Query(c *gin.Context) {
	var input reading.Request
	if !bindReading(c, &input) {
		return
	}
	out, err := h.Library.Query(c.Request.Context(), middleware.UserID(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
func (h *ReadingHandler) Submit(c *gin.Context) {
	var input reading.Answer
	if !bindReading(c, &input) {
		return
	}
	ok, err := h.Library.Submit(c.Request.Context(), middleware.UserID(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"correct": ok})
}
