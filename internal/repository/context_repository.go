package repository

import (
	"database/sql"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wordflow/internal/model"
)

type ContextRepository struct {
	db *gorm.DB
}

func NewContextRepository(db *gorm.DB) *ContextRepository {
	return &ContextRepository{db: db}
}

// ReplaceForDocument 删除文档原有的候选词汇后写入新的，保证重复解析不会产生重复记录。
func (r *ContextRepository) ReplaceForDocument(documentID uint, contexts []model.WordContext) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var doc model.Document
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&doc, documentID).Error; err != nil {
			return err
		}
		if err := tx.Where("document_id = ?", documentID).Delete(&model.WordContext{}).Error; err != nil {
			return err
		}
		if len(contexts) == 0 {
			return nil
		}
		return tx.CreateInBatches(&contexts, 500).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

// ListForDocument 返回文档的候选词汇，按重要程度和首次出现顺序排列。
func (r *ContextRepository) ListForDocument(documentID uint) ([]model.WordContext, error) {
	var contexts []model.WordContext
	err := r.db.Where("document_id = ?", documentID).Order("id").Find(&contexts).Error
	return contexts, err
}

// ListForUserWord 返回某个用户在某单词上的全部上下文（可能来自多篇文档）。
func (r *ContextRepository) ListForUserWord(userID, wordID uint) ([]model.WordContext, error) {
	var contexts []model.WordContext
	err := r.db.Where("user_id = ? AND word_id = ?", userID, wordID).Order("id").Find(&contexts).Error
	return contexts, err
}

// DeleteForUserWord 删除某用户在某单词上的全部上下文。
func (r *ContextRepository) DeleteForUserWord(userID, wordID uint) error {
	return r.db.Where("user_id = ? AND word_id = ?", userID, wordID).Delete(&model.WordContext{}).Error
}
