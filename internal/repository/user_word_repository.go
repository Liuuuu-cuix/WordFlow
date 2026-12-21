package repository

import (
	"time"

	"gorm.io/gorm"

	"wordflow/internal/model"
)

type UserWordRepository struct {
	db *gorm.DB
}

func NewUserWordRepository(db *gorm.DB) *UserWordRepository {
	return &UserWordRepository{db: db}
}

func (r *UserWordRepository) FindForUser(userID, wordID uint) (*model.UserWord, error) {
	var uw model.UserWord
	if err := r.db.Where("user_id = ? AND word_id = ?", userID, wordID).First(&uw).Error; err != nil {
		return nil, err
	}
	return &uw, nil
}

// FindByIDForUser 按主键查询用户单词本记录，同时校验归属。
func (r *UserWordRepository) FindByIDForUser(id, userID uint) (*model.UserWord, error) {
	var uw model.UserWord
	if err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&uw).Error; err != nil {
		return nil, err
	}
	return &uw, nil
}

// CreateIfAbsent 把单词加入单词本；已经存在时返回已有记录和 false。
// 并发重复加入时由 user_id + word_id 唯一索引兜底。
func (r *UserWordRepository) CreateIfAbsent(uw *model.UserWord) (created bool, err error) {
	err = r.db.Create(uw).Error
	if err == nil {
		return true, nil
	}
	if existing, findErr := r.FindForUser(uw.UserID, uw.WordID); findErr == nil {
		*uw = *existing
		return false, nil
	}
	return false, err
}

// ListForUser 返回用户单词本，status 为空时返回全部。
func (r *UserWordRepository) ListForUser(userID uint, status string) ([]model.UserWord, error) {
	var list []model.UserWord
	query := r.db.Where("user_id = ?", userID)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	err := query.Order("created_at DESC").Find(&list).Error
	return list, err
}

func (r *UserWordRepository) DeleteForUser(userID, wordID uint) error {
	return r.db.Where("user_id = ? AND word_id = ?", userID, wordID).Delete(&model.UserWord{}).Error
}

// WordIDsForUser 返回用户单词本中的全部词条 ID，用于标记"是否已加入单词本"。
func (r *UserWordRepository) WordIDsForUser(userID uint, wordIDs []uint) (map[uint]bool, error) {
	if len(wordIDs) == 0 {
		return map[uint]bool{}, nil
	}
	var ids []uint
	if err := r.db.Model(&model.UserWord{}).
		Where("user_id = ? AND word_id IN ?", userID, wordIDs).
		Pluck("word_id", &ids).Error; err != nil {
		return nil, err
	}
	result := make(map[uint]bool, len(ids))
	for _, id := range ids {
		result[id] = true
	}
	return result, nil
}

// DueBefore 返回某时间点之前到期、且尚未掌握的单词。
func (r *UserWordRepository) DueBefore(userID uint, before time.Time, limit int) ([]model.UserWord, error) {
	var list []model.UserWord
	err := r.db.
		Where("user_id = ? AND next_review_at <= ? AND status <> ?", userID, before, model.UserWordMastered).
		Order("next_review_at").
		Limit(limit).
		Find(&list).Error
	return list, err
}
