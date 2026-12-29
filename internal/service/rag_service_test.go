package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

// fakeChatServer 记录每次问答实际发送的用户提示词。
func fakeChatServer(t *testing.T, answer string) (*httptest.Server, *[]string) {
	t.Helper()
	var prompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 {
			t.Errorf("无法解析问答请求: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		prompts = append(prompts, req.Messages[1].Content)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + answer + `"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &prompts
}

func newRAGFixture(t *testing.T, hits []qdrant.Hit) (*RAGService, *gorm.DB, *[]string) {
	t.Helper()
	db := testutil.NewDB(t)
	docs := repository.NewDocumentRepository(db)
	store := &fakeVectorStore{hits: hits}
	srv, prompts := fakeChatServer(t, "这是基于文章内容的回答。")
	client := ai.NewClient(srv.URL, "k", "m", "e", time.Second)
	return NewRAGService(docs, &fakeEmbedder{vec: []float32{0.5}}, store, ai.NewAssistant(client), 0.7), db, prompts
}

// 相似度测试只需一篇已完成的文档，不依赖 MySQL。
type readyRAGDocs struct{}

func (readyRAGDocs) FindForUser(id, userID uint) (*model.Document, error) {
	return &model.Document{ID: id, UserID: userID, Status: model.StatusCompleted}, nil
}

func TestRAGChatFiltersByScore(t *testing.T) {
	hit := func(id float64, score float32, content string) qdrant.Hit {
		return qdrant.Hit{Score: score, Payload: map[string]any{"chunk_id": id, "content": content}}
	}
	for _, tc := range []struct {
		name     string
		minScore float32
		hits     []qdrant.Hit
		want     []RAGSource
		prompt   string
	}{
		{"no hits", 0.7, nil, nil, ""},
		{"all below", 0.7, []qdrant.Hit{hit(1, 0.699, "unrelated"), hit(2, 0.3, "irrelevant")}, nil, ""},
		{"blank content", 0.7, []qdrant.Hit{hit(1, 0.99, "  ")}, nil, ""},
		{"custom threshold", 0.8, []qdrant.Hit{hit(1, 0.75, "below custom minimum")}, nil, ""},
		{"at threshold", 0.7, []qdrant.Hit{hit(2, 0.7, "exact")}, []RAGSource{{2, "exact", 0.7}}, "[1] exact"},
		{
			"mixed", 0.7,
			[]qdrant.Hit{hit(1, 0.9, "first"), hit(2, 0.2, "unrelated"), hit(3, 0.7, "last")},
			[]RAGSource{{1, "first", 0.9}, {3, "last", 0.7}},
			"[1] first\n\n[2] last",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, prompts := fakeChatServer(t, "answer")
			client := ai.NewClient(server.URL, "k", "m", "e", time.Second)
			embedder := &fakeEmbedder{vec: []float32{0.5}}
			store := &fakeVectorStore{hits: tc.hits}
			svc := NewRAGService(readyRAGDocs{}, embedder, store, ai.NewAssistant(client), tc.minScore)
			got, err := svc.Chat(context.Background(), 1, 101, "为什么种树？")
			if err != nil {
				t.Fatal(err)
			}
			if embedder.calls != 1 || len(store.searched) != 1 {
				t.Fatal("应先向量化问题并检索一次")
			}
			if got.Sources == nil || !slices.Equal(got.Sources, tc.want) {
				t.Fatalf("来源不正确，期望 %v，实际 %v", tc.want, got.Sources)
			}
			if len(tc.want) == 0 {
				if len(*prompts) != 0 || !strings.Contains(got.Answer, "无法回答") {
					t.Fatalf("无有效片段时应跳过问答并提示依据不足，模型调用 %d 次，结果 %+v", len(*prompts), got)
				}
				return
			}
			if got.Answer != "answer" || len(*prompts) != 1 || !strings.HasSuffix((*prompts)[0], tc.prompt) {
				t.Fatalf("回答或发送给模型的片段不正确: %v, %v", got, *prompts)
			}
		})
	}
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
	svc, db, prompts := newRAGFixture(t, nil)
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
	if len(*prompts) != 0 {
		t.Fatalf("没有检索结果时不应调用模型，实际调用 %d 次", len(*prompts))
	}
}

func TestRAGChatRejectsUnfinishedDocuments(t *testing.T) {
	svc, db, prompts := newRAGFixture(t, nil)
	for _, status := range []string{model.StatusPending, model.StatusProcessing, model.StatusFailed} {
		t.Run(status, func(t *testing.T) {
			doc := &model.Document{UserID: 1, Filename: "a.txt", FileType: "txt", Status: status}
			if err := db.Create(doc).Error; err != nil {
				t.Fatal(err)
			}
			_, err := svc.Chat(context.Background(), doc.UserID, doc.ID, "这篇文章讲了什么？")
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
				t.Fatalf("未完成的文档应返回 409，实际: %v", err)
			}
		})
	}
	if svc.embedder.(*fakeEmbedder).calls != 0 || len(svc.store.(*fakeVectorStore).searched) != 0 || len(*prompts) != 0 {
		t.Fatal("未完成的文档不应调用向量化、检索或问答服务")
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
