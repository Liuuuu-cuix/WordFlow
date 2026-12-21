package repository

import (
	"gorm.io/gorm"

	"wordflow/internal/model"
)

type ChunkRepository struct {
	db *gorm.DB
}

func NewChunkRepository(db *gorm.DB) *ChunkRepository {
	return &ChunkRepository{db: db}
}

// ReplaceForDocument 删除文档原有的文本块后写入新的，保证重复解析不会产生重复数据。
func (r *ChunkRepository) ReplaceForDocument(documentID uint, chunks []model.DocumentChunk) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("document_id = ?", documentID).Delete(&model.DocumentChunk{}).Error; err != nil {
			return err
		}
		if len(chunks) == 0 {
			return nil
		}
		return tx.Create(&chunks).Error
	})
}

func (r *ChunkRepository) ListForDocument(documentID uint) ([]model.DocumentChunk, error) {
	var chunks []model.DocumentChunk
	err := r.db.Where("document_id = ?", documentID).Order("chunk_index").Find(&chunks).Error
	return chunks, err
}

func (r *ChunkRepository) DeleteForDocument(documentID uint) error {
	return r.db.Where("document_id = ?", documentID).Delete(&model.DocumentChunk{}).Error
}

// MarkVectorized 把文档所有文本块的 vector_id 记为块自身 ID 的字符串形式（Qdrant 点 ID 即块 ID）。
func (r *ChunkRepository) MarkVectorized(documentID uint) error {
	return r.db.Model(&model.DocumentChunk{}).
		Where("document_id = ?", documentID).
		Update("vector_id", gorm.Expr("CAST(id AS CHAR)")).Error
}
