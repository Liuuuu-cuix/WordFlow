package model

import (
	"time"

	"gorm.io/gorm"
)

// 文档与解析任务共用的状态取值。
const (
	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusCompleted  = "completed"
	StatusFailed     = "failed"
)

type Document struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	UserID         uint           `gorm:"not null;index:idx_documents_user_created,priority:1" json:"user_id"`
	Filename       string         `gorm:"size:255;not null" json:"filename"`
	WordCount      int            `gorm:"not null;default:0" json:"word_count"`
	ReadingVersion int            `gorm:"not null;default:0" json:"reading_version"`
	StoragePath    string         `gorm:"size:512;not null" json:"-"`
	FileType       string         `gorm:"size:16;not null" json:"file_type"`
	FileSize       int64          `gorm:"not null;default:0" json:"file_size"`
	Status         string         `gorm:"size:16;not null;index" json:"status"`
	ErrorMessage   string         `gorm:"size:512" json:"error_message"`
	CreatedAt      time.Time      `gorm:"index:idx_documents_user_created,priority:2" json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

// DocumentTask 是文档的解析任务。一个文档只保留一行，重新处理时重置这一行并累加 attempts。
type DocumentTask struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	DocumentID   uint      `gorm:"not null;uniqueIndex" json:"document_id"`
	Status       string    `gorm:"size:16;not null" json:"status"`
	Attempts     int       `gorm:"not null;default:0" json:"attempts"`
	ErrorMessage string    `gorm:"size:512" json:"error_message"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
