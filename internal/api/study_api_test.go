package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"wordflow/internal/ai"
	"wordflow/internal/app"
	"wordflow/internal/model"
	"wordflow/internal/service"
	"wordflow/internal/testutil"
)

// 通过真实登录、路由、MySQL、模型 HTTP 客户端和三轮模拟模型响应完成一轮学习任务。
func TestStudyAgentAPI(t *testing.T) {
	const path = "/api/v1/ai/agent"
	db := testutil.NewDB(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 {
			t.Error("模型请求格式错误")
			w.WriteHeader(400)
			return
		}
		prompt := req.Messages[1].Content
		var state ai.StudyState
		if err := json.Unmarshal([]byte(prompt), &state); err != nil || strings.Contains(prompt, "private") || strings.Contains(prompt, "trees") {
			t.Errorf("不应发送原文或文件名 %s", prompt)
		}
		i := int(calls.Add(1)) - 1
		if i != len(state.Steps) || i > 2 || (i > 0 && (len(state.Words) != 1 || state.Words[0] != "plant")) {
			t.Errorf("步骤数据有误 %s", prompt)
			w.WriteHeader(400)
			return
		}
		content := []string{
			`{"tool":"review_words","period":"yesterday","feedback":"forgot","limit":5}`,
			`{"tool":"find_sentences"}`,
			`{"tool":"make_quiz","mode":"auto","tips":{"plant":"注意过去时。"}}`,
		}[i]
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	defer srv.Close()
	router := app.New(testConfig(), db, &app.Options{UploadDir: t.TempDir(), AIBaseURL: srv.URL}).Engine
	a := registerAndLogin(t, router, "study_a")
	b := registerAndLogin(t, router, "study_b")
	uid, other := userID(t, router, a), userID(t, router, b)
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	plant := seedWord(t, db, "plant", model.LevelCET4)
	air := seedWord(t, db, "air", model.LevelCET4)
	own := model.UserWord{UserID: uid, WordID: plant.ID, NextReviewAt: time.Now().Add(-time.Hour)}
	second := model.UserWord{UserID: uid, WordID: air.ID, NextReviewAt: time.Now().Add(time.Hour)}
	create(&own)
	create(&second)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := today.Add(-24 * time.Hour)
	for i, review := range []struct {
		uw       uint
		feedback string
		at       time.Time
	}{
		{own.ID, "FORGOT", yesterday}, {own.ID, "FORGOT", yesterday.Add(time.Hour)},
		{second.ID, "VAGUE", yesterday.Add(time.Hour)}, {second.ID, "FORGOT", today},
		{second.ID, "FORGOT", yesterday.Add(-time.Second)},
	} {
		create(&model.ReviewRecord{UserID: uid, UserWordID: review.uw, Feedback: review.feedback, ReviewedAt: review.at, NextReviewAt: review.at.Add(time.Hour), RequestID: fmt.Sprint(i)})
	}
	sentence := "The city planted trees."
	addDoc := func(owner uint, status string, deleted bool, text string) {
		doc := model.Document{UserID: owner, Filename: "private.txt", FileType: "txt", Status: status}
		create(&doc)
		create(&model.WordContext{UserID: owner, WordID: plant.ID, DocumentID: doc.ID, Form: "planted", Sentence: text})
		if deleted {
			if err := db.Delete(&doc).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	addDoc(uid, model.StatusCompleted, false, sentence)
	addDoc(uid, model.StatusProcessing, false, "Unfinished planted.")
	addDoc(uid, model.StatusCompleted, true, "Deleted planted.")
	addDoc(other, model.StatusCompleted, false, "Other planted.")

	body := map[string]any{"goal": "用昨天的错词出题", "timezone": "UTC", "user_id": other}
	if w, _ := doJSON(router, http.MethodPost, path, body, nil); w.Code != 401 {
		t.Fatalf("未登录应返回 401，实际 %d", w.Code)
	}
	if w, _ := doJSON(router, http.MethodPost, path, map[string]string{"goal": " "}, a); w.Code != 400 {
		t.Fatal("应拒绝空目标")
	}
	run := func(headers map[string]string, task any) service.StudyResult {
		t.Helper()
		w, env := doJSON(router, http.MethodPost, path, task, headers)
		var result service.StudyResult
		if w.Code != 200 || json.Unmarshal(env.Data, &result) != nil {
			t.Fatalf("请求失败 %s", w.Body.String())
		}
		return result
	}
	result := run(a, body)
	if result.Status != "quiz" || result.Local || len(result.Items) != 1 || len(result.Steps) != 3 {
		t.Fatalf("结果错误 %+v", result)
	}
	item := result.Items[0]
	if item.Source == nil || item.Source.Sentence != sentence || item.Answer != "planted" || item.Question != "The city ____ trees." || item.Tip != "注意过去时。" {
		t.Fatalf("原句或答案有误 %+v", item)
	}
	if got := run(b, map[string]any{"preset": "yesterday", "user_id": uid, "timezone": "UTC"}); got.Status != "empty" || len(got.Items) > 0 {
		t.Fatal("用户 B 不应该看到用户 A 的历史")
	}
	if got := run(a, map[string]string{"preset": "due"}); !got.Local || len(got.Items) != 1 || got.Items[0].Word != "plant" {
		t.Fatalf("到期词不正确 %+v", got)
	}
	if got := run(a, map[string]string{"preset": "recent"}); len(got.Items) != 2 {
		t.Fatalf("薄弱词不正确 %+v", got)
	}
	if got := run(a, map[string]string{"preset": "notebook"}); len(got.Items) != 2 {
		t.Fatalf("单词本不正确 %+v", got)
	}
	var n int64
	if err := db.Model(&model.ReviewRecord{}).Count(&n).Error; err != nil || n != 5 || calls.Load() != 3 {
		t.Fatalf("练习改动了复习历史或额外调用了模型 %v %d %d", err, n, calls.Load())
	}
}
