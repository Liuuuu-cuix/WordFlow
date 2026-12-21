package model

import "time"

// 复习反馈。
const (
	FeedbackForgot     = "FORGOT"
	FeedbackVague      = "VAGUE"
	FeedbackRemembered = "REMEMBERED"
)

// ReviewRecord 是一条复习记录。request_id 唯一，用于幂等，防止同一请求重复执行。
type ReviewRecord struct {
	ID                   uint      `gorm:"primaryKey" json:"id"`
	UserID               uint      `gorm:"not null;index" json:"user_id"`
	UserWordID           uint      `gorm:"not null;index" json:"user_word_id"`
	Feedback             string    `gorm:"size:16;not null" json:"feedback"`
	PreviousIntervalDays int       `gorm:"not null;default:0" json:"previous_interval_days"`
	NextIntervalDays     int       `gorm:"not null;default:0" json:"next_interval_days"`
	ReviewedAt           time.Time `gorm:"not null" json:"reviewed_at"`
	NextReviewAt         time.Time `gorm:"not null" json:"next_review_at"`
	RequestID            string    `gorm:"size:64;uniqueIndex;not null" json:"request_id"`
	CreatedAt            time.Time `json:"created_at"`
}
