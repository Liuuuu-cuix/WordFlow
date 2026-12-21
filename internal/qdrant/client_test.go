package qdrant

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 用 httptest 校验发给 Qdrant 的请求体，不依赖真实 Qdrant。
func TestClientRequests(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &gotBody)
		switch r.URL.Path {
		case "/collections/wordflow/points/search":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": []Hit{{Score: 0.9, Payload: map[string]any{"content": "text", "chunk_id": float64(7)}}}})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	c := New("127.0.0.1", "6333", "", "wordflow")
	c.baseURL = srv.URL
	c.httpClient = srv.Client()
	ctx := context.Background()

	if err := c.EnsureCollection(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/collections/wordflow" {
		t.Fatalf("EnsureCollection 路径错误: %s", gotPath)
	}
	if size := gotBody["vectors"].(map[string]any)["size"].(float64); size != 4 {
		t.Fatalf("向量维度应为 4，实际 %v", gotBody["vectors"])
	}

	if err := c.Upsert(ctx, []Point{{ID: 7, Vector: []float32{0.1}, Payload: map[string]any{"user_id": float64(3)}}}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/collections/wordflow/points" {
		t.Fatalf("Upsert 路径错误: %s", gotPath)
	}
	points := gotBody["points"].([]any)
	if len(points) != 1 {
		t.Fatalf("应写入 1 个点，实际 %d", len(points))
	}

	hits, err := c.Search(ctx, []float32{0.1}, map[string]any{"must": []map[string]any{{"key": "user_id", "match": map[string]any{"value": float64(3)}}}}, 3)
	if err != nil || len(hits) != 1 {
		t.Fatalf("Search 失败: err=%v hits=%v", err, hits)
	}
	if id := payloadUintTest(hits[0].Payload["chunk_id"]); id != 7 {
		t.Fatalf("应取回 chunk_id=7，实际 %v", hits[0].Payload["chunk_id"])
	}

	if err := c.Delete(ctx, map[string]any{"must": []map[string]any{{"key": "document_id", "match": map[string]any{"value": float64(1)}}}}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/collections/wordflow/points/delete" {
		t.Fatalf("Delete 路径错误: %s", gotPath)
	}
}

func payloadUintTest(v any) uint {
	f, _ := v.(float64)
	return uint(f)
}
