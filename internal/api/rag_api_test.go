package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/app"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/testutil"
)

type ragFakeStore struct {
	hits []qdrant.Hit
}

func (s *ragFakeStore) Upsert(_ context.Context, _ []qdrant.Point) error { return nil }
func (s *ragFakeStore) Search(_ context.Context, _ []float32, _ map[string]any, _ int) ([]qdrant.Hit, error) {
	return s.hits, nil
}
func (s *ragFakeStore) Delete(_ context.Context, _ map[string]any) error { return nil }

// ragFakeAI 同时处理 /embeddings 和 /chat/completions。
func ragFakeAI(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/embeddings":
			_, _ = io.WriteString(w, `{"data":[{"embedding":[0.1,0.2,0.3]}]}`)
		case "/chat/completions":
			_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"significant 在这里表示程度明显。"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testAppWithRAG(t *testing.T, store *ragFakeStore) (*app.App, *gorm.DB) {
	t.Helper()
	db := testutil.NewDB(t)
	return app.New(testConfig(), db, &app.Options{UploadDir: t.TempDir(), AIBaseURL: ragFakeAI(t).URL, VectorStore: store}), db
}

func TestRAGChatAPI(t *testing.T) {
	store := &ragFakeStore{hits: []qdrant.Hit{{Score: 0.9, Payload: map[string]any{"chunk_id": float64(11), "content": "The results have significantly improved."}}}}
	application, db := testAppWithRAG(t, store)
	r := application.Engine
	userA := registerAndLogin(t, r, "rag_a")
	userB := registerAndLogin(t, r, "rag_b")

	doc := &model.Document{UserID: userID(t, r, userA), Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}

	body := map[string]any{"document_id": doc.ID, "question": "significant 是什么意思？"}
	w, env := doJSON(r, http.MethodPost, "/api/v1/ai/chat", body, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("问答应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var answer struct {
		Answer  string `json:"answer"`
		Sources []struct {
			ChunkID uint `json:"chunk_id"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(env.Data, &answer); err != nil || answer.Answer == "" || len(answer.Sources) != 1 {
		t.Fatalf("回答结果不正确: %s", env.Data)
	}

	// 用户 B 不能对 A 的文档提问
	if w, _ = doJSON(r, http.MethodPost, "/api/v1/ai/chat", body, userB); w.Code != http.StatusNotFound {
		t.Fatalf("对其他用户的文档提问应返回 404，实际 %d", w.Code)
	}
}

func TestRAGChatNoHits(t *testing.T) {
	store := &ragFakeStore{}
	application, db := testAppWithRAG(t, store)
	r := application.Engine
	user := registerAndLogin(t, r, "rag_nohit")

	doc := &model.Document{UserID: userID(t, r, user), Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}

	body := map[string]any{"document_id": doc.ID, "question": "随便问" + strconv.Itoa(time.Now().Nanosecond())}
	w, env := doJSON(r, http.MethodPost, "/api/v1/ai/chat", body, user)
	if w.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d", w.Code)
	}
	var answer struct {
		Answer  string `json:"answer"`
		Sources []any  `json:"sources"`
	}
	if err := json.Unmarshal(env.Data, &answer); err != nil || answer.Answer == "" || len(answer.Sources) != 0 {
		t.Fatalf("没有检索结果时应返回提示且无来源，实际: %s", env.Data)
	}
}
