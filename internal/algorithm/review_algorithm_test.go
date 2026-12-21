package algorithm

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

func TestApplyForgot(t *testing.T) {
	r := Apply(3, Forgot, now)
	if r.NextReviewAt != now.Add(10*time.Minute) {
		t.Fatalf("忘记后应 10 分钟后复习，实际 %v", r.NextReviewAt)
	}
	if r.MemoryLevel != 3 || r.Mastered {
		t.Fatalf("忘记不应改变阶段: %+v", r)
	}
}

func TestApplyVague(t *testing.T) {
	r := Apply(3, Vague, now)
	if r.NextReviewAt != now.Add(24*time.Hour) {
		t.Fatalf("模糊后应 24 小时后复习，实际 %v", r.NextReviewAt)
	}
	if r.MemoryLevel != 2 {
		t.Fatalf("模糊后阶段应降一级，实际 %d", r.MemoryLevel)
	}
	if r.Mastered {
		t.Fatal("模糊不应进入已掌握")
	}
}

func TestApplyVagueAtZeroStaysZero(t *testing.T) {
	r := Apply(0, Vague, now)
	if r.MemoryLevel != 0 {
		t.Fatalf("阶段不能降到负数，实际 %d", r.MemoryLevel)
	}
}

func TestApplyRememberedAdvances(t *testing.T) {
	r := Apply(0, Remembered, now)
	if r.MemoryLevel != 1 || r.IntervalDays != 1 || r.NextReviewAt != now.AddDate(0, 0, 1) {
		t.Fatalf("第一次记住应 1 天后复习: %+v", r)
	}
	r = Apply(5, Remembered, now)
	if r.MemoryLevel != 6 || r.IntervalDays != 30 || r.NextReviewAt != now.AddDate(0, 0, 30) {
		t.Fatalf("第六次记住应 30 天后复习: %+v", r)
	}
}

func TestApplyRememberedMastersAtEnd(t *testing.T) {
	r := Apply(6, Remembered, now)
	if !r.Mastered {
		t.Fatal("走完全部间隔后应进入已掌握")
	}
}
