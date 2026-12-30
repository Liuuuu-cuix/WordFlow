package service

import (
	"context"
	"fmt"
	"testing"

	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

type fakeEmbedder struct {
	calls int
	vec   []float32
}

func (f *fakeEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	f.calls++
	return f.vec, nil
}

type fakeVectorStore struct {
	upserted []qdrant.Point
	searched [][]float32
	hits     []qdrant.Hit
	deleted  []map[string]any
}

func (f *fakeVectorStore) Upsert(_ context.Context, points []qdrant.Point) error {
	f.upserted = append(f.upserted, points...)
	return nil
}

func (f *fakeVectorStore) Search(_ context.Context, vector []float32, filter map[string]any, limit int) ([]qdrant.Hit, error) {
	f.searched = append(f.searched, vector)
	return f.hits, nil
}

func (f *fakeVectorStore) Delete(_ context.Context, filter map[string]any) error {
	f.deleted = append(f.deleted, filter)
	return nil
}

// 向量化步骤把每个文本块写入向量库，点 ID 用块 ID，payload 带上用户和文档 ID。
func TestEmbeddingStepUpsertsChunks(t *testing.T) {
	db := testutil.NewDB(t)
	embedder := &fakeEmbedder{vec: []float32{0.1, 0.2}}
	store := &fakeVectorStore{}
	chunks := repository.NewChunkRepository(db)

	doc := &model.Document{UserID: 9, Filename: "a.txt", FileType: "txt", Status: model.StatusProcessing}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	block := model.DocumentChunk{DocumentID: doc.ID, UserID: doc.UserID, ChunkIndex: 0, Content: "Hello world."}
	if err := db.Create(&block).Error; err != nil {
		t.Fatal(err)
	}

	step := NewEmbeddingStep(embedder, store, chunks)
	if err := step.Run(context.Background(), doc, []model.DocumentChunk{block}); err != nil {
		t.Fatal(err)
	}

	if len(store.upserted) != 1 {
		t.Fatalf("应写入 1 个向量点，实际 %d", len(store.upserted))
	}
	p := store.upserted[0]
	if p.ID != uint64(block.ID) {
		t.Fatalf("点 ID 应为块 ID %d，实际 %d", block.ID, p.ID)
	}
	uid, _ := p.Payload["user_id"].(uint)
	did, _ := p.Payload["document_id"].(uint)
	if uid != 9 || did != doc.ID || p.Payload["content"] != "Hello world." {
		t.Fatalf("payload 不正确: %v", p.Payload)
	}
	// vector_id 应被标记为块自身 ID
	var got model.DocumentChunk
	if err := db.First(&got, block.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.VectorID != fmt.Sprint(block.ID) {
		t.Fatalf("vector_id 应为 %d，实际 %s", block.ID, got.VectorID)
	}
}

// 没有文本块时不调用 Embedding。
func TestEmbeddingStepSkipsEmptyChunks(t *testing.T) {
	embedder := &fakeEmbedder{vec: []float32{1}}
	step := NewEmbeddingStep(embedder, &fakeVectorStore{}, nil)
	if err := step.Run(context.Background(), &model.Document{ID: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if embedder.calls != 0 {
		t.Fatalf("没有文本块时不应调用 Embedding，实际调用 %d 次", embedder.calls)
	}
}

func TestMultipleChunksGetOneSeparateArticleVector(t *testing.T) {
	db := testutil.NewDB(t)
	doc := model.Document{UserID: 2, Filename: "article.txt"}
	if err := db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	rows := []model.DocumentChunk{{ID: 1, Content: "First."}, {ID: 2, Content: "Last."}}
	store := &fakeVectorStore{}
	embed := &fakeEmbedder{vec: []float32{3, 4}}
	if err := NewEmbeddingStep(embed, store, repository.NewChunkRepository(db)).Run(t.Context(), &doc, rows); err != nil {
		t.Fatal(err)
	}
	if embed.calls != 2 || len(store.upserted) != 3 {
		t.Fatal("expected one extra local article vector")
	}
	profile := store.upserted[2]
	if profile.ID < 1<<62 || profile.Payload["article_vector"] != true || profile.Vector[0] != .6 || profile.Vector[1] != .8 {
		t.Fatal(profile)
	}
}
