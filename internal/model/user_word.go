package model

import "time"

// 用户单词的学习状态。
const (
	UserWordNew       = "NEW"
	UserWordLearning  = "LEARNING"
	UserWordReviewing = "REVIEWING"
	UserWordMastered  = "MASTERED"
)

// UserWord 是用户单词本中的一个单词及其记忆状态。同一用户对同一单词只有一条记录。
type UserWord struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	UserID       uint       `gorm:"not null;uniqueIndex:idx_user_words_user_word,priority:1;index:idx_user_words_user_due,priority:1;index:idx_user_words_user_status,priority:1" json:"user_id"`
	WordID       uint       `gorm:"not null;uniqueIndex:idx_user_words_user_word,priority:2" json:"word_id"`
	Status       string     `gorm:"size:16;not null;default:NEW;index:idx_user_words_user_status,priority:2" json:"status"`
	ReviewCount  int        `gorm:"not null;default:0" json:"review_count"`
	CorrectCount int        `gorm:"not null;default:0" json:"correct_count"`
	WrongCount   int        `gorm:"not null;default:0" json:"wrong_count"`
	MemoryLevel  int        `gorm:"not null;default:0" json:"memory_level"`
	IntervalDays int        `gorm:"not null;default:0" json:"interval_days"`
	NextReviewAt time.Time  `gorm:"not null;index:idx_user_words_user_due,priority:2" json:"next_review_at"`
	LastReviewAt *time.Time `json:"last_review_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
