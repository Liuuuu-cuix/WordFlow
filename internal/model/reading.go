package model

import "time"

// Sentence 是清洗后原文的稳定位置。向量块仅用于召回，不作为展示的事实来源。
type Sentence struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	UserID     uint   `gorm:"not null;index:idx_sentence_owner,priority:1" json:"-"`
	DocumentID uint   `gorm:"not null;uniqueIndex:idx_sentence_position,priority:1;index:idx_sentence_owner,priority:2" json:"document_id"`
	ChunkID    uint   `gorm:"not null;index" json:"-"`
	Number     int    `gorm:"not null;uniqueIndex:idx_sentence_position,priority:2" json:"number"`
	Text       string `gorm:"type:longtext;not null" json:"text"`
	Pattern    uint   `gorm:"not null" json:"-"`
	Words      int    `gorm:"not null" json:"words"`
}

// 每次出现单独计数，Start/End 为句内 UTF-8 字节偏移，右端不含。
type WordOccurrence struct {
	ID         uint   `gorm:"primaryKey"`
	UserID     uint   `gorm:"not null;index:idx_occ_lemma,priority:1;index:idx_occ_form,priority:1"`
	DocumentID uint   `gorm:"not null;index;index:idx_occ_lemma,priority:3;index:idx_occ_form,priority:3"`
	SentenceID uint   `gorm:"not null;uniqueIndex:idx_occ_position,priority:1"`
	Start      int    `gorm:"not null;uniqueIndex:idx_occ_position,priority:2"`
	End        int    `gorm:"not null"`
	Form       string `gorm:"size:128;not null;index:idx_occ_form,priority:2"`
	Lemma      string `gorm:"size:128;not null;index:idx_occ_lemma,priority:2"`
	Sense      string `gorm:"size:80"`
	Clue       string `gorm:"size:200"`
}

// ReadingAttempt 只记录主动提交的语境练习，与单词本复习排期分离。
type ReadingAttempt struct {
	ID           uint   `gorm:"primaryKey"`
	UserID       uint   `gorm:"not null;uniqueIndex:idx_reading_submit,priority:1;index:idx_reading_attempt,priority:1"`
	RequestID    string `gorm:"size:64;not null;uniqueIndex:idx_reading_submit,priority:2"`
	DocumentID   uint   `gorm:"not null;index"`
	OccurrenceID uint   `gorm:"not null;index:idx_reading_attempt,priority:2"`
	Kind         string `gorm:"size:16;not null"`
	Sense        string `gorm:"size:80"`
	Correct      bool   `gorm:"not null"`
	CreatedAt    time.Time
}
