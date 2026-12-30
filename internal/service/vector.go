package service

import (
	"context"

	"wordflow/internal/qdrant"
)

// Embedder 把文本转换成向量，由 ai.Client 实现，测试中可以替换。
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// VectorStore 是向量数据库的抽象，由 qdrant.Client 实现，测试中可以替换。
type VectorStore interface {
	Upsert(ctx context.Context, points []qdrant.Point) error
	Search(ctx context.Context, vector []float32, filter map[string]any, limit int) ([]qdrant.Hit, error)
	Delete(ctx context.Context, filter map[string]any) error
}

// userDocFilter 构造"用户 + 文档"的检索过滤条件，保证用户只能检索自己的文档。
func userDocFilter(userID, documentID uint) map[string]any {
	return map[string]any{"must_not": []map[string]any{{"key": "level", "match": map[string]any{"value": "article"}}}, "must": []map[string]any{
		{"key": "user_id", "match": map[string]any{"value": userID}},
		{"key": "document_id", "match": map[string]any{"value": documentID}},
	}}
}

// docFilter 构造按文档删除向量的过滤条件。
func docFilter(documentID uint) map[string]any {
	return map[string]any{"must": []map[string]any{
		{"key": "document_id", "match": map[string]any{"value": documentID}},
	}}
}
