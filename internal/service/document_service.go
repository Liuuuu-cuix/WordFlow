package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

var allowedExtensions = map[string]string{".txt": "txt", ".pdf": "pdf"}

type DocumentService struct {
	docs    *repository.DocumentRepository
	upload  UploadSettings
	notify  chan<- uint
	vectors VectorStore
}

type UploadSettings struct {
	Dir          string
	MaxSizeBytes int64
}

func NewDocumentService(docs *repository.DocumentRepository, upload UploadSettings, notify chan<- uint, vectors VectorStore) *DocumentService {
	return &DocumentService{docs: docs, upload: upload, notify: notify, vectors: vectors}
}

type DocumentStatus struct {
	Status       string `json:"status"`
	ErrorMessage string `json:"error_message"`
	Attempts     int    `json:"attempts"`
}

// Upload 校验并保存文件，创建文档记录和解析任务，然后通知 Worker。
func (s *DocumentService) Upload(userID uint, header *multipart.FileHeader) (*model.Document, error) {
	fileType, err := validateFile(header.Filename, header.Size, s.upload.MaxSizeBytes)
	if err != nil {
		return nil, err
	}

	src, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("打开上传文件失败: %w", err)
	}
	defer src.Close()

	content, err := io.ReadAll(io.LimitReader(src, s.upload.MaxSizeBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取上传文件失败: %w", err)
	}
	if err := checkContent(fileType, content); err != nil {
		return nil, err
	}

	storagePath, err := s.saveFile(userID, fileType, content)
	if err != nil {
		return nil, err
	}

	doc := &model.Document{
		UserID:      userID,
		Filename:    filepath.Base(strings.TrimSpace(header.Filename)),
		StoragePath: storagePath,
		FileType:    fileType,
		FileSize:    int64(len(content)),
		Status:      model.StatusPending,
	}
	if err := s.docs.CreateWithTask(doc); err != nil {
		_ = os.Remove(storagePath)
		return nil, fmt.Errorf("保存文档记录失败: %w", err)
	}

	s.notifyWorker(doc.ID)
	return doc, nil
}

func (s *DocumentService) List(userID uint) ([]model.Document, error) {
	docs, err := s.docs.ListForUser(userID)
	if err != nil {
		return nil, fmt.Errorf("查询文档列表失败: %w", err)
	}
	return docs, nil
}

func (s *DocumentService) Get(userID, id uint) (*model.Document, error) {
	return s.findForUser(userID, id)
}

func (s *DocumentService) Status(userID, id uint) (*DocumentStatus, error) {
	task, err := s.docs.FindTaskForUser(id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("文档不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询任务状态失败: %w", err)
	}
	return &DocumentStatus{Status: task.Status, ErrorMessage: task.ErrorMessage, Attempts: task.Attempts}, nil
}

// Retry 让处理失败的文档重新排队。
func (s *DocumentService) Retry(userID, id uint) (*DocumentStatus, error) {
	task, err := s.docs.FindTaskForUser(id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("文档不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询任务状态失败: %w", err)
	}
	if task.Status != model.StatusFailed {
		return nil, apperr.Conflict("只有处理失败的文档可以重新处理")
	}
	if err := s.docs.ResetTask(task); err != nil {
		return nil, fmt.Errorf("重置任务失败: %w", err)
	}
	s.notifyWorker(id)
	return &DocumentStatus{Status: task.Status, Attempts: task.Attempts}, nil
}

func (s *DocumentService) Delete(ctx context.Context, userID, id uint) error {
	doc, err := s.docs.DeleteForUser(id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperr.NotFound("文档不存在")
	}
	if err != nil {
		return fmt.Errorf("删除文档失败: %w", err)
	}
	// 数据库记录已删除，磁盘文件删除失败只记录不影响结果。
	if doc.StoragePath != "" {
		if err := os.Remove(doc.StoragePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("删除文档文件失败", "path", doc.StoragePath, "err", err)
		}
	}
	// 清理向量。向量删除失败只记录，不影响删除结果。
	if s.vectors != nil {
		if err := s.vectors.Delete(ctx, docFilter(doc.ID)); err != nil {
			slog.Warn("删除文档向量失败", "document_id", doc.ID, "err", err)
		}
	}
	return nil
}

func (s *DocumentService) findForUser(userID, id uint) (*model.Document, error) {
	doc, err := s.docs.FindForUser(id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("文档不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	return doc, nil
}

// saveFile 把文件写入 uploads/<用户ID>/<随机ID>.<扩展名>，不使用用户提供的文件名作为路径。
func (s *DocumentService) saveFile(userID uint, fileType string, content []byte) (string, error) {
	dir := filepath.Join(s.upload.Dir, fmt.Sprint(userID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建上传目录失败: %w", err)
	}
	path := filepath.Join(dir, uuid.NewString()+"."+fileType)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return "", fmt.Errorf("保存文件失败: %w", err)
	}
	return path, nil
}

func (s *DocumentService) notifyWorker(documentID uint) {
	if s.notify == nil {
		return
	}
	// 通道满时忽略：Worker 会定时扫描待处理任务，不会漏掉。
	select {
	case s.notify <- documentID:
	default:
	}
}

// validateFile 根据扩展名和大小做第一层校验。
func validateFile(filename string, size, maxSize int64) (string, error) {
	if size <= 0 {
		return "", apperr.BadRequest("上传的文件为空")
	}
	if size > maxSize {
		return "", apperr.New(http.StatusRequestEntityTooLarge, fmt.Sprintf("文件不能超过 %d MB", maxSize>>20))
	}
	fileType, ok := allowedExtensions[strings.ToLower(filepath.Ext(filename))]
	if !ok {
		return "", apperr.BadRequest("仅支持 TXT 和 PDF 文件")
	}
	return fileType, nil
}

// checkContent 根据文件内容做第二层校验，防止改了扩展名的其他文件混入。
func checkContent(fileType string, content []byte) error {
	switch fileType {
	case "pdf":
		if !bytes.HasPrefix(bytes.TrimLeft(content, " \t\r\n"), []byte("%PDF-")) {
			return apperr.BadRequest("文件内容不是有效的 PDF")
		}
	case "txt":
		text := strings.TrimPrefix(string(content), "\ufeff")
		if strings.TrimSpace(text) == "" {
			return apperr.BadRequest("文件内容为空")
		}
		if !utf8.ValidString(text) {
			return apperr.BadRequest("TXT 文件需使用 UTF-8 编码，请另存为 UTF-8 后重新上传")
		}
		if strings.ContainsRune(text, '\x00') {
			return apperr.BadRequest("文件内容不是有效的文本")
		}
	}
	return nil
}
