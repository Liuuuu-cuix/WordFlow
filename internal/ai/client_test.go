package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeAIServer 按顺序返回预设的回复；用完后重复最后一个。
func fakeAIServer(t *testing.T, replies ...func(w http.ResponseWriter)) (*httptest.Server, *[]string) {
	t.Helper()
	var prompts []string
	i := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			prompts = append(prompts, m.Content)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		replies[min(i, len(replies)-1)](w)
		i++
	}))
	t.Cleanup(server.Close)
	return server, &prompts
}

func chatReply(content string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
		})
	}
}

func newTestClient(server *httptest.Server) *Client {
	return NewClient(server.URL, "test-key", "test-model", "test-embed-model", 10*time.Second)
}

func TestCompleteJSON(t *testing.T) {
	server, prompts := fakeAIServer(t,
		chatReply("```json\n{\"words\":[{\"word\":\"improve\"}]}\n```"),
	)
	var out struct {
		Words []map[string]string `json:"words"`
	}
	if err := newTestClient(server).CompleteJSON(context.Background(), "system-prompt", "user-prompt", &out); err != nil {
		t.Fatalf("应能解析带代码块标记的 JSON: %v", err)
	}
	if len(out.Words) != 1 || out.Words[0]["word"] != "improve" {
		t.Errorf("解析结果不符: %+v", out)
	}
	if len(*prompts) != 2 || (*prompts)[0] != "system-prompt" || (*prompts)[1] != "user-prompt" {
		t.Errorf("应按系统提示、用户提示的顺序发送，实际 %v", *prompts)
	}
}

func TestCompleteJSONRetriesThenSucceeds(t *testing.T) {
	server, _ := fakeAIServer(t,
		chatReply("抱歉，我无法处理。"), // 无效 JSON
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusTooManyRequests) },
		chatReply(`{"ok":true}`),
	)
	var out map[string]bool
	if err := newTestClient(server).CompleteJSON(context.Background(), "s", "u", &out); err != nil {
		t.Fatalf("前两次失败后第三次应成功: %v", err)
	}
	if !out["ok"] {
		t.Errorf("解析结果不符: %v", out)
	}
}

func TestCompleteJSONGivesUpAfterMaxRetries(t *testing.T) {
	server, _ := fakeAIServer(t, chatReply("not json at all"))
	err := newTestClient(server).CompleteJSON(context.Background(), "s", "u", &map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "不是有效 JSON") {
		t.Fatalf("多次重试仍无效时应返回明确错误，实际: %v", err)
	}
}

func TestCompleteJSONDoesNotRetryClientError(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad request"}}`))
	}))
	defer server.Close()

	err := newTestClient(server).CompleteJSON(context.Background(), "s", "u", &map[string]any{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest {
		t.Fatalf("应返回 400 的 APIError，实际: %v", err)
	}
	if calls != 1 {
		t.Errorf("参数错误不应重试，实际请求了 %d 次", calls)
	}
}

func TestCompleteJSONHonoursContextCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := newTestClient(server).CompleteJSON(ctx, "s", "u", &map[string]any{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("请求被取消时应返回 context.Canceled，实际: %v", err)
	}
}
