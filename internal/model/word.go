package model

import "time"

// Word 是公共四六级词库中的一个词条，只记录单词、释义和等级。
type Word struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Word      string    `gorm:"size:64;uniqueIndex;not null" json:"word"`
	Meaning   string    `gorm:"type:text" json:"meaning"`
	Level     string    `gorm:"size:16;index;not null" json:"level"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// 词汇等级。
const (
	LevelCET4 = "cet4"
	LevelCET6 = "cet6"
)

// WordContext 记录某个单词在用户某篇文档中的出现情况，即 AI 提取出的候选词汇。
// 只有用户选择加入单词本后，才会创建对应的 user_words 记录。
type WordContext struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	UserID         uint      `gorm:"not null;uniqueIndex:idx_contexts_user_doc_word,priority:1;index:idx_contexts_user_word,priority:1" json:"user_id"`
	DocumentID     uint      `gorm:"not null;uniqueIndex:idx_contexts_user_doc_word,priority:2;index" json:"document_id"`
	WordID         uint      `gorm:"not null;uniqueIndex:idx_contexts_user_doc_word,priority:3;index:idx_contexts_user_word,priority:2" json:"word_id"`
	ChunkID        uint      `gorm:"index" json:"chunk_id"`
	Form           string    `gorm:"size:64" json:"form"`
	Sentence       string    `gorm:"type:text" json:"sentence"`
	ContextMeaning string    `gorm:"size:255" json:"context_meaning"`
	Importance     string    `gorm:"size:16" json:"importance"`
	Explanation    string    `gorm:"size:512" json:"explanation"`
	CreatedAt      time.Time `json:"created_at"`
}
