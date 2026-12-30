package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wordflow/internal/app"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/reading"
	"wordflow/internal/service"
	"wordflow/internal/testutil"
)

// 固定模型响应仅用于验证 HTTP、Worker、索引、引用、练习的连接方式。
func mockReadingModel(t *testing.T) string {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/embeddings" {
			_, _ = io.WriteString(w, `{"data":[{"embedding":[1,0]}]}`)
			return
		}
		var body struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
			http.Error(w, "bad input", 400)
			return
		}
		sys, input := body.Messages[0].Content, body.Messages[1].Content
		answer := `{"words":[]}`
		switch {
		case strings.Contains(sys, "选择一个工具"):
			answer = `{"tool":"practice","word":"address","days":7,"quiz":true,"limit":3}`
		case strings.Contains(sys, "判定【"):
			var args struct{ Contexts map[int]map[string]string }
			_ = json.Unmarshal([]byte(input), &args)
			var out []map[string]any
			for n, item := range args.Contexts {
				sense, clue := "处理", "动词，宾语是需要处理的问题。"
				if strings.Contains(item["context"], "【address】 of") {
					sense, clue = "地址", "名词，of 后面表示具体地点。"
				}
				if strings.Contains(item["context"], "【addressed】 parents") {
					sense, clue = "向……讲话", "动词，parents 是讲话的听众。"
				}
				out = append(out, map[string]any{"ref": n, "sense": sense, "clue": clue})
			}
			data, _ := json.Marshal(map[string]any{"items": out})
			answer = string(data)
		case strings.Contains(sys, "逐句拆解"):
			answer = `{"items":[{"ref":1,"subject":"a city","predicate":"must also protect","parts":[{"label":"让步状语从句","text":"Although street trees can cool a neighborhood"},{"label":"修饰 city","text":"that hopes to address extreme heat"}],"translation":"尽管行道树能给社区降温，城市也必须在树木生长期间保护居民。","common":"让步从句与定语从句","match":true},{"ref":2,"subject":"a school","predicate":"must also teach","parts":[{"label":"修饰 school","text":"that hopes to improve exam results"}],"translation":"虽然延长学习时间对一些学生有帮助，学校也必须教会学生规划学习。","common":"同样以让步从句开头，主语后接定语从句","match":true}]}`
		case strings.Contains(sys, "passage"):
			var args struct {
				Passages []struct {
					Ref  int
					Text string
				}
			}
			_ = json.Unmarshal([]byte(input), &args)
			var out []map[string]any
			for _, p := range args.Passages {
				rel, quote, reason := "", "", ""
				switch {
				case strings.Contains(p.Text, "To tackle"):
					rel, quote, reason = "主旨相近", "tackle", "主张植树与当前防护并行，用 tackle 表达应对危险。"
				case strings.Contains(p.Text, "entire cooling budget"):
					rel, reason = "同题异见", "今年只投资植树。"
				case strings.Contains(p.Text, "Although street trees"):
					rel, reason = "主旨相近", "植树的同时需要保护居民。"
				}
				if reason != "" {
					out = append(out, map[string]any{"ref": p.Ref, "quote": quote, "reason": reason, "relation": rel})
				}
			}
			data, _ := json.Marshal(map[string]any{"items": out})
			answer = string(data)
		case strings.Contains(sys, "英语阅读助教"):
			answer = "城市也需要防暑措施。"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func readingStore(t *testing.T) service.VectorStore {
	if os.Getenv("WF_TEST_QDRANT") != "1" {
		return &ragFakeStore{}
	}
	// 只创建、清理本次运行专用的本机临时集合。
	name := fmt.Sprintf("wf_reading_test_%d", time.Now().UnixNano())
	q := qdrant.New("127.0.0.1", "6333", "", name)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := q.EnsureCollection(ctx, 2); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		req, err := http.NewRequest("DELETE", "http://127.0.0.1:6333/collections/"+name, nil)
		if err != nil {
			t.Error(err)
			return
		}
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("temporary collection cleanup: %d", resp.StatusCode)
		}
	})
	return q
}

func TestReadingWorkflow(t *testing.T) {
	db := testutil.NewDB(t)
	if err := db.Create(&model.Word{Word: "address", Level: "cet4", Meaning: "地址；处理"}).Error; err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	cfg.AI.Timeout = 5 * time.Second
	cfg.AI.RAGMinScore = .65
	store := readingStore(t)
	application := app.New(cfg, db, &app.Options{AIBaseURL: mockReadingModel(t), VectorStore: store, UploadDir: t.TempDir()})
	r := application.Engine
	owner := registerAndLogin(t, r, "reading_a")
	other := registerAndLogin(t, r, "reading_b")
	files, err := filepath.Glob("../../docs/examples/reading/*.txt")
	if err != nil || len(files) != 4 {
		t.Fatal("reading fixtures missing")
	}
	var docs []uint
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		w, env := doUpload(r, filepath.Base(name), string(content), owner)
		var d model.Document
		if w.Code != 200 || json.Unmarshal(env.Data, &d) != nil {
			t.Fatalf("upload: %s", w.Body)
		}
		docs = append(docs, d.ID)
	}
	application.Worker.Poll(t.Context())
	application.Worker.WaitIdle()
	const path = "/api/v1/reading/query"
	call := func(body reading.Request) reading.Result {
		t.Helper()
		if body.Scope == "" {
			body.Scope = "all"
		}
		w, env := doJSON(r, "POST", path, body, owner)
		var result reading.Result
		if w.Code != 200 || json.Unmarshal(env.Data, &result) != nil {
			t.Fatalf("query: %s", w.Body)
		}
		return result
	}
	if w, _ := doJSON(r, "POST", path, nil, nil); w.Code != 401 {
		t.Fatalf("missing auth: %d", w.Code)
	}
	if w, _ := doJSON(r, "POST", path, map[string]any{"action": "word", "scope": "all", "word": "address", "user_id": 35}, owner); w.Code != 400 {
		t.Fatalf("unknown user_id accepted")
	}
	if w, _ := doJSON(r, "POST", path, reading.Request{Scope: "selected", Action: "word", Documents: docs, Word: "address"}, other); w.Code != 404 {
		t.Fatalf("foreign docs: %d", w.Code)
	}
	result := call(reading.Request{Action: "senses", Word: "address"})
	if result.Analyzed != 5 || len(result.Senses) != 3 {
		t.Fatalf("senses: %+v", result)
	}
	list := call(reading.Request{Action: "sentences", Document: docs[0]})
	matches := call(reading.Request{Action: "similar", Sentence: list.Sources[0].ID})
	if len(matches.Sources) != 2 || len(matches.Sources[0].Parts) != 4 {
		t.Fatalf("syntax: %+v", matches)
	}
	comp := call(reading.Request{Action: "compare", Scope: "selected", Documents: docs, Document: docs[0]})
	if len(comp.Sources) != 3 {
		t.Fatalf("compare: %+v", comp)
	}
	quiz := call(reading.Request{Action: "agent", Question: "比较 address 的含义，给我出题"})
	if len(quiz.Quiz) < 1 {
		t.Fatal("empty quiz")
	}
	q := quiz.Quiz[0]
	a := reading.Answer{Occurrence: q.Source.OccurrenceID, RequestID: "test-123456", Kind: q.Kind, Value: q.Source.Sense}
	w, env := doJSON(r, "POST", "/api/v1/reading/submit", a, owner)
	if w.Code != 200 || !strings.Contains(string(env.Data), `"correct":true`) {
		t.Fatalf("submit: %s", w.Body)
	}
	if w, _ := doJSON(r, "POST", "/api/v1/reading/submit", a, other); w.Code != 404 {
		t.Fatal("foreign submission")
	}
	w, env = doJSON(r, "POST", "/api/v1/ai/chat", map[string]any{"document_id": docs[0], "question": "概括主旨"}, owner)
	var shortAnswer service.RAGAnswer
	if w.Code != 200 || json.Unmarshal(env.Data, &shortAnswer) != nil || !shortAnswer.FullText || !strings.Contains(string(env.Data), "Although street trees") {
		t.Fatalf("short article: %s", w.Body)
	}
	if os.Getenv("WF_TEST_QDRANT") == "1" {
		var id uint
		for _, v := range result.Sources {
			if v.DocumentID == docs[0] && v.Number == 1 {
				id = v.OccurrenceID
			}
		}
		res := call(reading.Request{Action: "expressions", Occurrence: id})
		if len(res.Sources) != 2 || res.Sources[1].Title != "tackle" {
			t.Fatalf("Qdrant expressions: %+v", res)
		}
		compar := call(reading.Request{Action: "compare", Question: "比较高温应对措施", Document: docs[0]})
		if len(compar.Sources) != 3 {
			t.Fatalf("Qdrant comparison: %+v", compar)
		}
		// 覆盖多块向量写入、文章级过滤与长文的段落回退。
		text := strings.Repeat("We address heat by providing shaded paths for residents. ", 165) + "We address heat"
		w, env := doUpload(r, "long.txt", text, owner)
		var long model.Document
		if w.Code != 200 || json.Unmarshal(env.Data, &long) != nil {
			t.Fatalf("upload long: %s", w.Body)
		}
		application.Worker.Poll(t.Context())
		application.Worker.WaitIdle()
		stats := call(reading.Request{Action: "word", Scope: "selected", Documents: []uint{long.ID}, Word: "address"})
		if stats.Total != 166 || !stats.More {
			t.Fatalf("lost words: %d", stats.Total)
		}
		filter := map[string]any{"must": []map[string]any{
			{"key": "document_id", "match": map[string]any{"value": long.ID}},
			{"key": "article_vector", "match": map[string]any{"value": true}},
		}}
		profiles, err := store.Search(t.Context(), []float32{1, 0}, filter, 4)
		if err != nil || len(profiles) != 1 || profiles[0].Payload["level"] != "article" {
			t.Fatalf("article vector: %v %v", profiles, err)
		}
		w, env = doJSON(r, "POST", "/api/v1/ai/chat", map[string]any{"document_id": long.ID, "question": "高温"}, owner)
		var longAnswer service.RAGAnswer
		if w.Code != 200 || json.Unmarshal(env.Data, &longAnswer) != nil || longAnswer.FullText || len(longAnswer.Sources) != 5 {
			t.Fatalf("long article: status %d, sources %d", w.Code, len(longAnswer.Sources))
		}
		for _, source := range longAnswer.Sources {
			if source.ChunkID == 0 || source.Content == "" {
				t.Fatal("article vector leaked into citations")
			}
		}
		w, _ = doJSON(r, "DELETE", fmt.Sprintf("/api/v1/documents/%d", long.ID), nil, owner)
		profiles, err = store.Search(t.Context(), []float32{1, 0}, filter, 4)
		if w.Code != 200 || err != nil || len(profiles) != 0 {
			t.Fatalf("document cleanup: %d %v", w.Code, err)
		}
	}
}
