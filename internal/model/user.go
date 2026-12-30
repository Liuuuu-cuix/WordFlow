package model

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	Username     string         `gorm:"size:32;uniqueIndex;not null" json:"username"`
	PasswordHash string         `gorm:"size:100;not null" json:"-"`
	Email        string         `gorm:"size:255" json:"email"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// All 列出全部数据表，启动时由 AutoMigrate 建表。
func All() []any {
	// All 的顺序固定为父表在前、子表在后，测试工具按倒序清表。
	return []any{
		&User{},
		&Document{},
		&DocumentTask{},
		&DocumentChunk{},
		&Word{},
		&WordContext{},
		&UserWord{},
		&WordAIContent{},
		&ReviewRecord{},
		&Sentence{},
		&WordOccurrence{},
		&ReadingAttempt{},
	}
}
