package repository

import (
	"gorm.io/gorm"

	"wordflow/internal/model"
)

type WordRepository struct {
	db *gorm.DB
}

func NewWordRepository(db *gorm.DB) *WordRepository {
	return &WordRepository{db: db}
}

// LoadAll 返回全部词库词条，供启动时构建内存词库。
func (r *WordRepository) LoadAll() ([]model.Word, error) {
	var words []model.Word
	err := r.db.Order("id").Find(&words).Error
	return words, err
}

// Search 按前缀或精确匹配查询公共词库，level 为空时不限等级。
func (r *WordRepository) Search(query, level string, limit int) ([]model.Word, error) {
	db := r.db
	if query != "" {
		db = db.Where("word LIKE ?", query+"%")
	}
	if level != "" {
		db = db.Where("level = ?", level)
	}
	var words []model.Word
	err := db.Order("word").Limit(limit).Find(&words).Error
	return words, err
}

func (r *WordRepository) FindByID(id uint) (*model.Word, error) {
	var word model.Word
	if err := r.db.First(&word, id).Error; err != nil {
		return nil, err
	}
	return &word, nil
}

func (r *WordRepository) FindByIDs(ids []uint) ([]model.Word, error) {
	var words []model.Word
	err := r.db.Find(&words, ids).Error
	return words, err
}
