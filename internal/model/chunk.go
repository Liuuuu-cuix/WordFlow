package model

import "time"

// DocumentChunk 是文档切分后的一个文本块。向量本身保存在 Qdrant 中，这里只记录关联的向量 ID。
type DocumentChunk struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	DocumentID uint      `gorm:"not null;index;index:idx_chunks_user_doc,priority:2" json:"document_id"`
	UserID     uint      `gorm:"not null;index:idx_chunks_user_doc,priority:1" json:"user_id"`
	ChunkIndex int       `gorm:"not null" json:"chunk_index"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	PageNumber *int      `json:"page_number"`
	VectorID   string    `gorm:"size:64" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}
