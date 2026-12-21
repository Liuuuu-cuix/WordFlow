package model

import "time"

// WordAIContent 缓存单词级 AI 生成的内容（例句、近义词辨析、记忆技巧）。
// 这些内容只取决于单词本身，所以可以按 word_id 缓存复用。
// 上下文释义（explain）依赖具体句子，不在这里缓存。
type WordAIContent struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	WordID         uint      `gorm:"not null;uniqueIndex" json:"word_id"`
	ExamplesJSON   string    `gorm:"type:text" json:"-"`
	ComparisonJSON string    `gorm:"type:text" json:"-"`
	MnemonicJSON   string    `gorm:"type:text" json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
