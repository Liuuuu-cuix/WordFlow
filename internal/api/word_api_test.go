package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
	"wordflow/internal/app"
	"wordflow/internal/model"
	"wordflow/internal/testutil"
)

type userWordJSON struct {
	Created  bool `json:"created"`
	UserWord struct {
		ID     uint   `json:"id"`
		Status string `json:"status"`
	} `json:"user_word"`
}

type notebookEntryJSON struct {
	ID     uint   `json:"id"`
	WordID uint   `json:"word_id"`
	Word   string `json:"word"`
	Status string `json:"status"`
}

// 加入单词本 → 重复加入不产生新记录 → 移出单词本。
func TestNotebookAddTwiceAndRemove(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "notebook_user")

	word := seedWord(t, db, "significant", model.LevelCET4)
	path := "/api/v1/words/" + strconv.FormatUint(uint64(word.ID), 10)

	w, env := doJSON(r, http.MethodPost, path+"/learn", nil, user)
	if w.Code != http.StatusOK {
		t.Fatalf("加入单词本应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var result userWordJSON
	if err := json.Unmarshal(env.Data, &result); err != nil || !result.Created || result.UserWord.Status != model.UserWordNew {
		t.Fatalf("首次加入应 created=true 且状态为 NEW，实际: %s", env.Data)
	}

	w, env = doJSON(r, http.MethodPost, path+"/learn", nil, user)
	var again userWordJSON
	if err := json.Unmarshal(env.Data, &again); err != nil || w.Code != http.StatusOK || again.Created {
		t.Fatalf("重复加入应返回 200 且 created=false，实际 %d %s", w.Code, w.Body.String())
	}
	if again.UserWord.ID != result.UserWord.ID {
		t.Fatalf("重复加入应返回同一条学习状态，实际 %d != %d", again.UserWord.ID, result.UserWord.ID)
	}

	_, env = doJSON(r, http.MethodGet, "/api/v1/user/words", nil, user)
	var entries []notebookEntryJSON
	if err := json.Unmarshal(env.Data, &entries); err != nil || len(entries) != 1 || entries[0].Word != "significant" {
		t.Fatalf("单词本应只有一条记录，实际: %s", env.Data)
	}

	if w, _ = doJSON(r, http.MethodDelete, path+"/learn", nil, user); w.Code != http.StatusOK {
		t.Fatalf("移出单词本应返回 200，实际 %d", w.Code)
	}
	_, env = doJSON(r, http.MethodGet, "/api/v1/user/words", nil, user)
	if err := json.Unmarshal(env.Data, &entries); err != nil || len(entries) != 0 {
		t.Fatalf("移出后单词本应为空，实际: %s", env.Data)
	}

	if w, _ = doJSON(r, http.MethodPost, "/api/v1/words/999999/learn", nil, user); w.Code != http.StatusNotFound {
		t.Fatalf("加入不存在的单词应返回 404，实际 %d", w.Code)
	}
}

// 用户 B 看不到用户 A 的单词本，也不能替 A 移出单词。
func TestNotebookIsolation(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	userA := registerAndLogin(t, r, "notebook_a")
	userB := registerAndLogin(t, r, "notebook_b")

	word := seedWord(t, db, "considerable", model.LevelCET6)
	path := "/api/v1/words/" + strconv.FormatUint(uint64(word.ID), 10)
	if w, _ := doJSON(r, http.MethodPost, path+"/learn", nil, userA); w.Code != http.StatusOK {
		t.Fatalf("用户 A 加入单词本失败: %d", w.Code)
	}

	_, env := doJSON(r, http.MethodGet, "/api/v1/user/words", nil, userB)
	var entries []notebookEntryJSON
	if err := json.Unmarshal(env.Data, &entries); err != nil || len(entries) != 0 {
		t.Fatalf("用户 B 的单词本应为空，实际: %s", env.Data)
	}
	if w, _ := doJSON(r, http.MethodDelete, path+"/learn", nil, userB); w.Code != http.StatusOK {
		t.Fatalf("用户 B 移出一个自己没有的单词也应成功（幂等），实际 %d", w.Code)
	}
	_, env = doJSON(r, http.MethodGet, "/api/v1/user/words", nil, userA)
	if err := json.Unmarshal(env.Data, &entries); err != nil || len(entries) != 1 {
		t.Fatalf("用户 B 的操作不应影响用户 A 的单词本，实际: %s", env.Data)
	}
}

// 文档候选词汇只能被文档所有者查看，并标记是否已加入单词本。
func TestDocumentCandidates(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	userA := registerAndLogin(t, r, "cand_a")
	userB := registerAndLogin(t, r, "cand_b")

	doc := &model.Document{UserID: userID(t, r, userA), Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	word := seedWord(t, db, "improve", model.LevelCET4)
	context := &model.WordContext{
		UserID: doc.UserID, DocumentID: doc.ID, WordID: word.ID, Form: "improved",
		Sentence: "The results have improved.", ContextMeaning: "提高", Importance: "high",
	}
	if err := db.Create(context).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/documents/" + strconv.FormatUint(uint64(doc.ID), 10)

	if w, _ := doJSON(r, http.MethodGet, path+"/words", nil, userB); w.Code != http.StatusNotFound {
		t.Fatalf("其他用户查看候选词汇应返回 404，实际 %d", w.Code)
	}

	type candidateJSON struct {
		Word       string `json:"word"`
		Form       string `json:"form"`
		InNotebook bool   `json:"in_notebook"`
	}
	_, env := doJSON(r, http.MethodGet, path+"/words", nil, userA)
	var candidates []candidateJSON
	if err := json.Unmarshal(env.Data, &candidates); err != nil || len(candidates) != 1 {
		t.Fatalf("应返回一个候选词汇，实际: %s", env.Data)
	}
	if candidates[0].Word != "improve" || candidates[0].Form != "improved" || candidates[0].InNotebook {
		t.Fatalf("候选词汇内容不正确: %+v", candidates[0])
	}

	if w, _ := doJSON(r, http.MethodPost, "/api/v1/words/"+strconv.FormatUint(uint64(word.ID), 10)+"/learn", nil, userA); w.Code != http.StatusOK {
		t.Fatalf("加入单词本失败: %d", w.Code)
	}
	_, env = doJSON(r, http.MethodGet, path+"/words", nil, userA)
	candidates = nil
	if err := json.Unmarshal(env.Data, &candidates); err != nil || len(candidates) != 1 || !candidates[0].InNotebook {
		t.Fatalf("加入单词本后候选词汇应标记 in_notebook，实际: %s", env.Data)
	}
}

// 单词详情包含词库信息、学习状态和用户文章中的上下文。
func TestWordDetail(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "detail_user")

	word := seedWord(t, db, "improve", model.LevelCET4)
	doc := &model.Document{UserID: userID(t, r, user), Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.WordContext{
		UserID: doc.UserID, DocumentID: doc.ID, WordID: word.ID, Form: "improved",
		Sentence: "The results have improved.", ContextMeaning: "提高", Importance: "high",
	}).Error; err != nil {
		t.Fatal(err)
	}

	type detailJSON struct {
		InNotebook bool `json:"in_notebook"`
		Contexts   []struct {
			DocumentName string `json:"document_name"`
			Sentence     string `json:"sentence"`
		} `json:"contexts"`
	}
	_, env := doJSON(r, http.MethodGet, "/api/v1/words/"+strconv.FormatUint(uint64(word.ID), 10), nil, user)
	var detail detailJSON
	if err := json.Unmarshal(env.Data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.InNotebook || len(detail.Contexts) != 1 || detail.Contexts[0].DocumentName != "a.txt" {
		t.Fatalf("单词详情不正确: %s", env.Data)
	}
}

// 公共词库查询支持前缀和等级过滤。
func TestSearchPublicWords(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "search_user")
	seedWord(t, db, "significant", model.LevelCET4)
	seedWord(t, db, "sign", model.LevelCET6)

	_, env := doJSON(r, http.MethodGet, "/api/v1/words?query=sign", nil, user)
	var words []struct {
		Word string `json:"word"`
	}
	if err := json.Unmarshal(env.Data, &words); err != nil || len(words) != 2 {
		t.Fatalf("前缀 sign 应匹配两个单词，实际: %s", env.Data)
	}
	_, env = doJSON(r, http.MethodGet, "/api/v1/words?query=sign&level=cet6", nil, user)
	words = nil
	if err := json.Unmarshal(env.Data, &words); err != nil || len(words) != 1 || words[0].Word != "sign" {
		t.Fatalf("等级过滤后应只剩 sign，实际: %s", env.Data)
	}
	if w, _ := doJSON(r, http.MethodGet, "/api/v1/words?level=cet8", nil, user); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 level 应返回 400，实际 %d", w.Code)
	}
}

// testAppWithDB 与 testApp 相同，同时返回测试数据库，便于直接插入准备数据。
func testAppWithDB(t *testing.T) (*app.App, *gorm.DB) {
	t.Helper()
	db := testutil.NewDB(t)
	return app.New(testConfig(), db, &app.Options{UploadDir: t.TempDir()}), db
}

func seedWord(t *testing.T, db *gorm.DB, text, level string) *model.Word {
	t.Helper()
	word := &model.Word{Word: text, Meaning: "释义", Level: level, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := db.Create(word).Error; err != nil {
		t.Fatal(err)
	}
	return word
}

// userID 从注册响应中拿不到，这里通过 /auth/me 查询当前用户 ID。
func userID(t *testing.T, r *gin.Engine, headers map[string]string) uint {
	t.Helper()
	_, env := doJSON(r, http.MethodGet, "/api/v1/auth/me", nil, headers)
	var me struct {
		ID uint `json:"id"`
	}
	if err := json.Unmarshal(env.Data, &me); err != nil || me.ID == 0 {
		t.Fatalf("获取当前用户失败: %s", env.Data)
	}
	return me.ID
}
