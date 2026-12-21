package repository

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wordflow/internal/model"
)

type WordAIContentRepository struct {
	db *gorm.DB
}

func NewWordAIContentRepository(db *gorm.DB) *WordAIContentRepository {
	return &WordAIContentRepository{db: db}
}

func (r *WordAIContentRepository) FindByWordID(wordID uint) (*model.WordAIContent, error) {
	var c model.WordAIContent
	if err := r.db.Where("word_id = ?", wordID).First(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

// Save 按 word_id 覆盖写入缓存。
func (r *WordAIContentRepository) Save(c *model.WordAIContent) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "word_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"examples_json", "comparison_json", "mnemonic_json", "updated_at"}),
	}).Create(c).Error
}
