package worker

import (
	"context"
	"fmt"
	"os"
	"strings"

	"gorm.io/gorm"

	"wordflow/internal/model"
	"wordflow/internal/parser"
	"wordflow/internal/repository"
)

// Step 是文档解析完成后依次执行的后续处理步骤（AI 词汇提取、向量化等）。
type Step interface {
	Run(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error
}

// StepFunc 让普通函数可以直接当作 Step 使用。
type StepFunc func(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error

func (f StepFunc) Run(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error {
	return f(ctx, doc, chunks)
}

// PermanentError 表示重试也不会成功的错误，任务直接标记为失败。
type PermanentError struct{ Err error }

func (e *PermanentError) Error() string { return e.Err.Error() }
func (e *PermanentError) Unwrap() error { return e.Err }

type DocumentProcessor struct {
	tasks         *repository.TaskRepository
	docs          *repository.DocumentRepository
	chunks        *repository.ChunkRepository
	steps         []Step
	maxChunkChars int
}

func NewDocumentProcessor(
	tasks *repository.TaskRepository,
	docs *repository.DocumentRepository,
	chunks *repository.ChunkRepository,
	steps []Step,
) *DocumentProcessor {
	return &DocumentProcessor{
		tasks: tasks, docs: docs, chunks: chunks, steps: steps,
		maxChunkChars: parser.DefaultMaxChunkChars,
	}
}

// Process 读取或创建文本块，依次执行后续步骤，全部成功后标记完成。
func (p *DocumentProcessor) Process(ctx context.Context, taskID uint) error {
	var task model.DocumentTask
	if err := p.tasks.ByID(taskID, &task); err != nil {
		return fmt.Errorf("查询任务失败: %w", err)
	}
	doc, err := p.docs.FindByID(task.DocumentID)
	if err != nil {
		// 文档在排队期间被删除，任务作废即可。
		if err == gorm.ErrRecordNotFound {
			return &PermanentError{Err: fmt.Errorf("文档已被删除")}
		}
		return fmt.Errorf("查询文档失败: %w", err)
	}

	saved, err := p.loadOrCreateChunks(doc)
	if err != nil {
		return err
	}

	for _, step := range p.steps {
		if err := step.Run(ctx, doc, saved); err != nil {
			return fmt.Errorf("处理步骤失败: %w", err)
		}
	}
	return p.tasks.Complete(&task)
}

// 文本块整批提交，块 ID 也是 Qdrant 的点 ID。重试时复用已提交的块，避免生成重复向量。
func (p *DocumentProcessor) loadOrCreateChunks(doc *model.Document) ([]model.DocumentChunk, error) {
	saved, err := p.chunks.ListForDocument(doc.ID)
	if err != nil {
		return nil, fmt.Errorf("读取文本块失败: %w", err)
	}
	if len(saved) > 0 {
		return saved, nil
	}

	chunks, err := p.splitFile(doc)
	if err != nil {
		return nil, err
	}
	if err := p.chunks.CreateIfMissing(doc.ID, chunks); err != nil {
		return nil, fmt.Errorf("保存文本块失败: %w", err)
	}
	// 以数据库实际保存的主键为准，供后续词汇提取和向量化使用。
	return p.chunks.ListForDocument(doc.ID)
}

// splitFile 读取文件并提取、切分文本。文件内容问题属于永久错误，不做重试。
func (p *DocumentProcessor) splitFile(doc *model.Document) ([]model.DocumentChunk, error) {
	file, err := os.Open(doc.StoragePath)
	if err != nil {
		return nil, &PermanentError{Err: fmt.Errorf("打开文件失败: %w", err)}
	}
	defer file.Close()

	text, err := parser.Extract(doc.FileType, file)
	if err != nil {
		return nil, &PermanentError{Err: err}
	}
	pieces := parser.SplitChunks(text, p.maxChunkChars)
	if len(pieces) == 0 {
		return nil, &PermanentError{Err: fmt.Errorf("文档中没有可用的文本")}
	}

	chunks := make([]model.DocumentChunk, len(pieces))
	for i, piece := range pieces {
		chunks[i] = model.DocumentChunk{
			DocumentID: doc.ID,
			UserID:     doc.UserID,
			ChunkIndex: i,
			Content:    piece,
		}
	}
	return chunks, nil
}

// TruncateMessage 把错误信息限制在数据库字段长度内，按字符截断以免切坏中文。
func TruncateMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	runes := []rune(msg)
	if len(runes) > 500 {
		return string(runes[:500])
	}
	return msg
}
