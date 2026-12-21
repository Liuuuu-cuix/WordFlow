package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"wordflow/internal/model"
)

// 统计接口基于真实记录计算：加入单词本、提交复习后，统计数字相应变化。
func TestStatisticsEndpoints(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	user := registerAndLogin(t, r, "stats_user")
	uid := userID(t, r, user)

	word := seedWord(t, db, "improve", model.LevelCET4)
	now := time.Now()
	uw := &model.UserWord{UserID: uid, WordID: word.ID, Status: model.UserWordReviewing,
		NextReviewAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now}
	if err := db.Create(uw).Error; err != nil {
		t.Fatal(err)
	}
	rec := &model.ReviewRecord{UserID: uid, UserWordID: uw.ID, Feedback: model.FeedbackRemembered,
		ReviewedAt: now, NextReviewAt: now.Add(24 * time.Hour), RequestID: "stats-req-1"}
	if err := db.Create(rec).Error; err != nil {
		t.Fatal(err)
	}

	_, env := doJSON(r, http.MethodGet, "/api/v1/statistics/overview", nil, user)
	var overview struct {
		TotalLearned  int64   `json:"total_learned"`
		TotalReviewed int64   `json:"total_reviewed"`
		Accuracy      float64 `json:"accuracy"`
	}
	if err := json.Unmarshal(env.Data, &overview); err != nil {
		t.Fatal(err)
	}
	if overview.TotalLearned != 1 || overview.TotalReviewed != 1 {
		t.Fatalf("累计学习应为 1、复习应为 1，实际: %s", env.Data)
	}
	if overview.Accuracy != 1.0 {
		t.Fatalf("一次全对时正确率应为 1.0，实际 %v", overview.Accuracy)
	}

	_, env = doJSON(r, http.MethodGet, "/api/v1/statistics/daily?days=7", nil, user)
	var daily []struct {
		Date     string `json:"date"`
		Learned  int    `json:"learned"`
		Reviewed int    `json:"reviewed"`
	}
	if err := json.Unmarshal(env.Data, &daily); err != nil || len(daily) != 7 {
		t.Fatalf("每日统计应返回 7 天，实际: %s", env.Data)
	}
	today := daily[len(daily)-1]
	if today.Date != now.Format("2006-01-02") || today.Learned != 1 || today.Reviewed != 1 {
		t.Fatalf("今天应记录 1 次学习和 1 次复习，实际: %+v", today)
	}

	_, env = doJSON(r, http.MethodGet, "/api/v1/statistics/review", nil, user)
	var review struct {
		TotalReviewed int64 `json:"total_reviewed"`
		Remembered    int64 `json:"remembered"`
	}
	if err := json.Unmarshal(env.Data, &review); err != nil || review.TotalReviewed != 1 || review.Remembered != 1 {
		t.Fatalf("复习统计不正确: %s", env.Data)
	}
}

// 用户之间统计隔离：B 的统计不为 A 的数据所动。
func TestStatisticsIsolation(t *testing.T) {
	application, db := testAppWithDB(t)
	r := application.Engine
	userA := registerAndLogin(t, r, "stats_a")
	userB := registerAndLogin(t, r, "stats_b")

	word := seedWord(t, db, "improve", model.LevelCET4)
	uw := &model.UserWord{UserID: userID(t, r, userA), WordID: word.ID, Status: model.UserWordNew, NextReviewAt: time.Now()}
	if err := db.Create(uw).Error; err != nil {
		t.Fatal(err)
	}

	_, env := doJSON(r, http.MethodGet, "/api/v1/statistics/overview", nil, userB)
	var overview struct {
		TotalLearned int64 `json:"total_learned"`
	}
	if err := json.Unmarshal(env.Data, &overview); err != nil || overview.TotalLearned != 0 {
		t.Fatalf("用户 B 的累计学习应为 0，实际: %s", env.Data)
	}
}
