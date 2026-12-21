package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/app"
	"wordflow/internal/model"
	"wordflow/internal/testutil"
)

// fakeAIServer 模拟 OpenAI 兼容接口，根据 system 提示词返回不同的结果，并记录调用次数。
func fakeAIServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(body, &req)
		system := ""
		if len(req.Messages) > 0 {
			system = req.Messages[0].Content
		}

		var content string
		switch {
		case strings.Contains(system, "构词"):
			content = `{"word":"significant","roots":"sign- 记号","tips":"记住 sign 是记号，significant 是值得记号的，即重要的。","caveat":""}`
		case strings.Contains(system, "近义词"):
			content = `{"group":["significant","important","considerable"],"differences":[{"word":"significant","meaning":"指有含义、值得注意","usage":"形容变化、结果","collocations":"significant change","example":"There is a significant change."}]}`
		case strings.Contains(system, "例句"):
			content = `{"examples":[{"en":"The results showed a significant improvement.","zh":"结果显示出显著的改善。"},{"en":"This discovery is of significant importance.","zh":"这个发现意义重大。"}],"usage":"常与 improvement、importance 等名词搭配。"}`
		default:
			content = `{"context_meaning":"显著地","part_of_speech":"副词","explanation":"修饰 improved，表示程度大。","usage":"常用于正式文体。"}`
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func testAppWithAI(t *testing.T, baseURL string) (*app.App, *gorm.DB) {
	t.Helper()
	db := testutil.NewDB(t)
	return app.New(testConfig(), db, &app.Options{UploadDir: t.TempDir(), AIBaseURL: baseURL}), db
}

// 单词助手的四个接口返回结构化结果，且例句等结果会被缓存（第二次不重复调用 AI）。
func TestAIWordAssistant(t *testing.T) {
	srv, calls := fakeAIServer(t)
	application, db := testAppWithAI(t, srv.URL)
	r := application.Engine
	user := registerAndLogin(t, r, "ai_user")

	word := &model.Word{Word: "significant", Meaning: "重要的", Level: model.LevelCET4, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := db.Create(word).Error; err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/ai/words/" + strconv.FormatUint(uint64(word.ID), 10)

	// 例句
	w, env := doJSON(r, http.MethodPost, base+"/examples", nil, user)
	if w.Code != http.StatusOK {
		t.Fatalf("例句接口应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var examples struct {
		Examples []struct {
			En string `json:"en"`
			Zh string `json:"zh"`
		} `json:"examples"`
	}
	if err := json.Unmarshal(env.Data, &examples); err != nil || len(examples.Examples) != 2 || examples.Examples[0].En == "" {
		t.Fatalf("例句结果不正确: %s", env.Data)
	}

	// 缓存：第二次调用不应再请求 AI
	if _, _ = doJSON(r, http.MethodPost, base+"/examples", nil, user); *calls != 1 {
		t.Fatalf("例句结果应被缓存，AI 调用次数应为 1，实际 %d", *calls)
	}

	// 近义词辨析
	w, env = doJSON(r, http.MethodPost, base+"/compare", nil, user)
	var compare struct {
		Group       []string `json:"group"`
		Differences []struct {
			Word string `json:"word"`
		} `json:"differences"`
	}
	if err := json.Unmarshal(env.Data, &compare); err != nil || w.Code != http.StatusOK || len(compare.Differences) == 0 {
		t.Fatalf("近义词辨析结果不正确: %d %s", w.Code, env.Data)
	}

	// 记忆技巧
	w, env = doJSON(r, http.MethodPost, base+"/mnemonic", nil, user)
	var mnemonic struct {
		Tips string `json:"tips"`
	}
	if err := json.Unmarshal(env.Data, &mnemonic); err != nil || w.Code != http.StatusOK || mnemonic.Tips == "" {
		t.Fatalf("记忆技巧结果不正确: %d %s", w.Code, env.Data)
	}

	// 上下文释义：带句子
	w, env = doJSON(r, http.MethodPost, base+"/explain", map[string]string{"sentence": "The results have significantly improved."}, user)
	var explain struct {
		ContextMeaning string `json:"context_meaning"`
	}
	if err := json.Unmarshal(env.Data, &explain); err != nil || w.Code != http.StatusOK || explain.ContextMeaning == "" {
		t.Fatalf("上下文释义结果不正确: %d %s", w.Code, env.Data)
	}

	// 上下文释义：没有句子也没有文章上下文时返回 400
	if w, _ = doJSON(r, http.MethodPost, base+"/explain", nil, user); w.Code != http.StatusBadRequest {
		t.Fatalf("缺少句子时应返回 400，实际 %d", w.Code)
	}

	// 不存在的单词返回 404
	if w, _ = doJSON(r, http.MethodPost, "/api/v1/ai/words/999999/examples", nil, user); w.Code != http.StatusNotFound {
		t.Fatalf("不存在的单词应返回 404，实际 %d", w.Code)
	}
}

// 上下文释义在没有 sentence 参数时使用该词在用户文章中的第一个句子。
func TestAIExplainUsesContextSentence(t *testing.T) {
	srv, _ := fakeAIServer(t)
	application, db := testAppWithAI(t, srv.URL)
	r := application.Engine
	user := registerAndLogin(t, r, "ai_explain_user")

	word := &model.Word{Word: "improve", Meaning: "改善", Level: model.LevelCET4, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := db.Create(word).Error; err != nil {
		t.Fatal(err)
	}
	doc := &model.Document{UserID: userID(t, r, user), Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.WordContext{
		UserID: doc.UserID, DocumentID: doc.ID, WordID: word.ID, Sentence: "The results have improved.",
	}).Error; err != nil {
		t.Fatal(err)
	}

	base := "/api/v1/ai/words/" + strconv.FormatUint(uint64(word.ID), 10)
	w, _ := doJSON(r, http.MethodPost, base+"/explain", nil, user)
	if w.Code != http.StatusOK {
		t.Fatalf("应使用文章中的句子进行释义，实际 %d %s", w.Code, w.Body.String())
	}
}
