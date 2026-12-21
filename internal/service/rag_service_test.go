package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/ai"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

// fakeChatServer 对 /chat/completions 返回纯文本回答，并记录调用次数。
func fakeChatServer(t *testing.T, answer string) (*httptest.Server, *int) {
	t.Helper()
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + answer + `"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func newRAGFixture(t *testing.T, hits []qdrant.Hit) (*RAGService, *gorm.DB, *int) {
	t.Helper()
	db := testutil.NewDB(t)
	docs := repository.NewDocumentRepository(db)
	store := &fakeVectorStore{hits: hits}
	srv, calls := fakeChatServer(t, "这是基于文章内容的回答。")
	client := ai.NewClient(srv.URL, "k", "m", "e", time.Second)
	return NewRAGService(docs, &fakeEmbedder{vec: []float32{0.5}}, store, ai.NewAssistant(client)), db, calls
}

func TestRAGChatUsesRetrievedChunks(t *testing.T) {
	svc, db, _ := newRAGFixture(t, []qdrant.Hit{{
		Score: 0.9, Payload: map[string]any{"chunk_id": float64(5), "content": "The results have significantly improved."},
	}})
	doc := &model.Document{UserID: 1, Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}

	answer, err := svc.Chat(context.Background(), 1, doc.ID, "significant 是什么意思？")
	if err != nil {
		t.Fatal(err)
	}
	if answer.Answer == "" || len(answer.Sources) != 1 || answer.Sources[0].ChunkID != 5 {
		t.Fatalf("回答或来源不正确: %+v", answer)
	}
}

func TestRAGChatNoHitsSkipsModel(t *testing.T) {
	svc, db, calls := newRAGFixture(t, nil)
	doc := &model.Document{UserID: 1, Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}

	answer, err := svc.Chat(context.Background(), 1, doc.ID, "这篇文章讲了什么？")
	if err != nil {
		t.Fatal(err)
	}
	if answer.Answer == "" || len(answer.Sources) != 0 {
		t.Fatalf("没有检索结果时应返回提示且无来源，实际: %+v", answer)
	}
	if *calls != 0 {
		t.Fatalf("没有检索结果时不应调用模型，实际调用 %d 次", *calls)
	}
}

func TestRAGChatRejectsOtherUsersDocument(t *testing.T) {
	svc, db, _ := newRAGFixture(t, nil)
	doc := &model.Document{UserID: 2, Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Chat(context.Background(), 1, doc.ID, "hello"); err == nil {
		t.Fatal("访问其他用户的文档应返回错误")
	}
}
