package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
)

type ragDocumentReader interface {
	FindForUser(id, userID uint) (*model.Document, error)
}

// RAGService 基于用户上传的文档回答问题：先把问题向量化，再在用户自己的文档中检索相关片段，
// 最后把片段交给 LLM 生成回答。检索范围始终带上用户过滤条件。
type RAGService struct {
	docs      ragDocumentReader
	embedder  Embedder
	store     VectorStore
	assistant *ai.Assistant
	minScore  float32
}

func NewRAGService(docs ragDocumentReader, embedder Embedder, store VectorStore, assistant *ai.Assistant, minScore float32) *RAGService {
	return &RAGService{docs: docs, embedder: embedder, store: store, assistant: assistant, minScore: minScore}
}

type RAGSource struct {
	ChunkID uint    `json:"chunk_id"`
	Content string  `json:"content"`
	Score   float32 `json:"score"`
}

type RAGAnswer struct {
	Answer  string      `json:"answer"`
	Sources []RAGSource `json:"sources"`
}

const maxRAGChunks = 5

// Chat 针对某篇文档回答用户问题。
func (s *RAGService) Chat(ctx context.Context, userID, documentID uint, question string) (*RAGAnswer, error) {
	if strings.TrimSpace(question) == "" {
		return nil, apperr.BadRequest("问题不能为空")
	}
	doc, err := s.docs.FindForUser(documentID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("文档不存在")
		}
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	if doc.Status != model.StatusCompleted {
		return nil, apperr.Conflict("文档尚未处理完成，暂时无法问答")
	}

	vector, err := s.embedder.Embed(ctx, question)
	if err != nil {
		return nil, fmt.Errorf("问题向量化失败: %w", err)
	}
	hits, err := s.store.Search(ctx, vector, userDocFilter(userID, documentID), maxRAGChunks)
	if err != nil {
		return nil, fmt.Errorf("检索文档片段失败: %w", err)
	}

	// Top-K 只限制数量。让提示词和返回的来源共用同一批达标片段。
	parts := make([]string, 0, len(hits))
	sources := make([]RAGSource, 0, len(hits))
	for _, h := range hits {
		if h.Score < s.minScore {
			continue
		}
		content, _ := h.Payload["content"].(string)
		if strings.TrimSpace(content) == "" {
			continue
		}
		sources = append(sources, RAGSource{ChunkID: payloadUint(h.Payload["chunk_id"]), Content: content, Score: h.Score})
		parts = append(parts, fmt.Sprintf("[%d] %s", len(sources), content))
	}
	if len(sources) == 0 {
		return &RAGAnswer{Answer: "根据现有文章内容无法回答这个问题，文章中没有找到相关的依据。", Sources: sources}, nil
	}

	start := time.Now()
	answer, err := s.assistant.Chat(ctx, question, parts)
	ai.LogCall("rag_chat", start, err)
	if err != nil {
		return nil, fmt.Errorf("生成回答失败: %w", err)
	}
	return &RAGAnswer{Answer: answer, Sources: sources}, nil
}

// payloadUint 从 Qdrant payload 中读取整数（JSON 反序列化为 float64）。
func payloadUint(v any) uint {
	f, _ := v.(float64)
	return uint(f)
}
