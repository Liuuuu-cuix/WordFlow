package repository

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wordflow/internal/model"
)

type ChunkRepository struct {
	db *gorm.DB
}

func NewChunkRepository(db *gorm.DB) *ChunkRepository {
	return &ChunkRepository{db: db}
}

func (r *ChunkRepository) ShortText(ctx context.Context, uid, docID uint) ([]model.DocumentChunk, error) {
	var rows []model.DocumentChunk
	if err := r.db.WithContext(ctx).Where("user_id=? AND document_id=?", uid, docID).Order("chunk_index").Limit(9).Find(&rows).Error; err != nil {
		return nil, err
	}
	n := 0
	for _, row := range rows {
		n += len(row.Content)
	}
	if len(rows) > 8 || n > 8000 {
		return nil, nil
	}
	return rows, nil
}

// CreateIfMissing 锁定文档后再次检查，防止并发解析时覆盖另一任务已提交的文本块。
func (r *ChunkRepository) CreateIfMissing(documentID uint, chunks []model.DocumentChunk) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").First(&model.Document{}, documentID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.DocumentChunk{}).Where("document_id = ?", documentID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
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
