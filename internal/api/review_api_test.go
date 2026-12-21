package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"wordflow/internal/model"
)

type reviewResultJSON struct {
	UserWordID   uint   `json:"user_word_id"`
	Status       string `json:"status"`
	MemoryLevel  int    `json:"memory_level"`
	IntervalDays int    `json:"interval_days"`
	Mastered     bool   `json:"mastered"`
}

// 复习提交会更新单词状态并写入复习记录；重复提交同一 request_id 不会重复生效。
func TestReviewSubmitIdempotent(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "review_user")

	word := seedWord(t, db, "improve", model.LevelCET4)
	uw := &model.UserWord{UserID: userID(t, r, user), WordID: word.ID, Status: model.UserWordNew, NextReviewAt: time.Now()}
	if err := db.Create(uw).Error; err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"user_word_id": uw.ID,
		"feedback":     "REMEMBERED",
		"request_id":   "req-1",
	}
	w, env := doJSON(r, http.MethodPost, "/api/v1/reviews/submit", body, user)
	if w.Code != http.StatusOK {
		t.Fatalf("提交复习应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var result reviewResultJSON
	if err := json.Unmarshal(env.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.MemoryLevel != 1 || result.IntervalDays != 1 || result.Status != model.UserWordReviewing {
		t.Fatalf("首次记住后状态不正确: %s", env.Data)
	}

	// 重复提交：不报错，且不再产生新的复习记录。
	if w, _ = doJSON(r, http.MethodPost, "/api/v1/reviews/submit", body, user); w.Code != http.StatusOK {
		t.Fatalf("重复提交应返回 200，实际 %d", w.Code)
	}
	var count int64
	if err := db.Model(&model.ReviewRecord{}).Where("request_id = ?", "req-1").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("同一 request_id 只应有一条复习记录，实际 %d", count)
	}

	// 第二次提交（新的 request_id，反馈 VAGUE）会生效
	body["request_id"] = "req-2"
	body["feedback"] = "VAGUE"
	_, env = doJSON(r, http.MethodPost, "/api/v1/reviews/submit", body, user)
	result = reviewResultJSON{}
	if err := json.Unmarshal(env.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.MemoryLevel != 0 || result.IntervalDays != 1 {
		t.Fatalf("模糊后阶段应降回 0，实际: %s", env.Data)
	}
}

// 用户 A 不能提交用户 B 的单词的复习；非法反馈被拒绝。
func TestReviewSubmitIsolation(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	userA := registerAndLogin(t, r, "review_a")
	userB := registerAndLogin(t, r, "review_b")

	word := seedWord(t, db, "improve", model.LevelCET4)
	uw := &model.UserWord{UserID: userID(t, r, userA), WordID: word.ID, Status: model.UserWordNew, NextReviewAt: time.Now()}
	if err := db.Create(uw).Error; err != nil {
		t.Fatal(err)
	}

	body := map[string]any{"user_word_id": uw.ID, "feedback": "REMEMBERED", "request_id": "req-x"}
	if w, _ := doJSON(r, http.MethodPost, "/api/v1/reviews/submit", body, userB); w.Code != http.StatusNotFound {
		t.Fatalf("提交其他用户的单词应返回 404，实际 %d", w.Code)
	}

	body = map[string]any{"user_word_id": uw.ID, "feedback": "MAYBE", "request_id": "req-y"}
	if w, _ := doJSON(r, http.MethodPost, "/api/v1/reviews/submit", body, userA); w.Code != http.StatusBadRequest {
		t.Fatalf("非法反馈应返回 400，实际 %d", w.Code)
	}
}

// 今日复习只返回到期且未掌握的单词。
func TestReviewsToday(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "due_user")
	uid := userID(t, r, user)

	w1 := seedWord(t, db, "improve", model.LevelCET4)
	w2 := seedWord(t, db, "study", model.LevelCET4)
	// 到期未掌握
	due := &model.UserWord{UserID: uid, WordID: w1.ID, Status: model.UserWordNew, NextReviewAt: time.Now().Add(-time.Hour)}
	// 未到期
	future := &model.UserWord{UserID: uid, WordID: w2.ID, Status: model.UserWordNew, NextReviewAt: time.Now().Add(24 * time.Hour)}
	if err := db.Create(due).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(future).Error; err != nil {
		t.Fatal(err)
	}

	_, env := doJSON(r, http.MethodGet, "/api/v1/reviews/today", nil, user)
	var entries []struct {
		ID   uint   `json:"id"`
		Word string `json:"word"`
	}
	if err := json.Unmarshal(env.Data, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Word != "improve" {
		t.Fatalf("今日复习应只包含到期的 improve，实际: %s", env.Data)
	}
}
