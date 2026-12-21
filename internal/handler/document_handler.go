package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"wordflow/internal/apperr"
	"wordflow/internal/middleware"
	"wordflow/internal/response"
	"wordflow/internal/service"
)

type DocumentHandler struct {
	docs    *service.DocumentService
	maxSize int64
}

func NewDocumentHandler(docs *service.DocumentService, maxSizeBytes int64) *DocumentHandler {
	return &DocumentHandler{docs: docs, maxSize: maxSizeBytes}
}

// paramID 解析路径中的 :id 参数。
func paramID(c *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, apperr.BadRequest("无效的 ID")
	}
	return uint(id), nil
}

// Upload POST /api/v1/documents  (multipart/form-data, 字段名 file)
func (h *DocumentHandler) Upload(c *gin.Context) {
	// 多留 1MB 给 multipart 表单的其他部分。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxSize+(1<<20))

	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Fail(c, apperr.New(http.StatusRequestEntityTooLarge, "文件超过大小限制"))
			return
		}
		response.Fail(c, apperr.BadRequest("请选择要上传的文件"))
		return
	}

	doc, err := h.docs.Upload(middleware.UserID(c), header)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, doc)
}

// List GET /api/v1/documents
func (h *DocumentHandler) List(c *gin.Context) {
	docs, err := h.docs.List(middleware.UserID(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, docs)
}

// Get GET /api/v1/documents/:id
func (h *DocumentHandler) Get(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	doc, err := h.docs.Get(middleware.UserID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, doc)
}

// Status GET /api/v1/documents/:id/status
func (h *DocumentHandler) Status(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	status, err := h.docs.Status(middleware.UserID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, status)
}

// Retry POST /api/v1/documents/:id/retry
func (h *DocumentHandler) Retry(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	status, err := h.docs.Retry(middleware.UserID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, status)
}

// Delete DELETE /api/v1/documents/:id
func (h *DocumentHandler) Delete(c *gin.Context) {
	id, err := paramID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.docs.Delete(c.Request.Context(), middleware.UserID(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}
