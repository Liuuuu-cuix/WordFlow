package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"wordflow/internal/ai"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/repository"
	"wordflow/internal/worker"
)

// EmbeddingStep 是文档解析后的向量化步骤：把每个文本块向量化并写入 Qdrant。
// 向量点 ID 直接用文本块 ID，删除文档时按 document_id 过滤即可清理。
type EmbeddingStep struct {
	embedder Embedder
	store    VectorStore
	chunks   *repository.ChunkRepository
}

var _ worker.Step = (*EmbeddingStep)(nil)

func NewEmbeddingStep(embedder Embedder, store VectorStore, chunks *repository.ChunkRepository) *EmbeddingStep {
	return &EmbeddingStep{embedder: embedder, store: store, chunks: chunks}
}

func (s *EmbeddingStep) Run(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error {
	if len(chunks) == 0 {
		return nil
	}
	points := make([]qdrant.Point, 0, len(chunks))
	for _, ch := range chunks {
		start := time.Now()
		vector, err := s.embedder.Embed(ctx, ch.Content)
		ai.LogCall("embed_chunk", start, err)
		if err != nil {
			return fmt.Errorf("文档 %d 第 %d 块向量化失败: %w", doc.ID, ch.ChunkIndex, err)
		}
		points = append(points, qdrant.Point{
			ID:     uint64(ch.ID),
			Vector: vector,
			Payload: map[string]any{
				"user_id":     doc.UserID,
				"document_id": doc.ID,
				"chunk_id":    ch.ID,
				"content":     ch.Content,
			},
		})
	}

	// 短文的段落即整篇。多块文档用单位向量的均值作篇章候选，复核时仍读取原文。
	if len(points) == 1 {
		points[0].Payload["article_vector"] = true
	} else {
		mean := make([]float32, len(points[0].Vector))
		for _, p := range points {
			if len(p.Vector) != len(mean) {
				return fmt.Errorf("文档向量维度不一致")
			}
			var norm float64
			for _, x := range p.Vector {
				norm += float64(x) * float64(x)
			}
			if norm == 0 {
				continue
			}
			for i, x := range p.Vector {
				mean[i] += x / float32(math.Sqrt(norm)) / float32(len(points))
			}
		}
		// 高位命名空间和自增的文本块 ID 分隔，删除文档时由同一过滤器清理。
		points = append(points, qdrant.Point{ID: uint64(doc.ID) | (1 << 62), Vector: mean, Payload: map[string]any{
			"user_id": doc.UserID, "document_id": doc.ID, "level": "article", "article_vector": true,
		}})
	}
	if err := s.store.Upsert(ctx, points); err != nil {
		return fmt.Errorf("文档 %d 向量写入失败: %w", doc.ID, err)
	}
	if err := s.chunks.MarkVectorized(doc.ID); err != nil {
		return fmt.Errorf("文档 %d 标记向量 ID 失败: %w", doc.ID, err)
	}
	slog.Info("document indexed", "document_id", doc.ID, "chunks", len(points))
	return nil
}
