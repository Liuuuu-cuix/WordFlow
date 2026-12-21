package repository

import (
	"gorm.io/gorm"

	"wordflow/internal/model"
)

type ReviewRepository struct {
	db *gorm.DB
}

func NewReviewRepository(db *gorm.DB) *ReviewRepository {
	return &ReviewRepository{db: db}
}

// Submit 在同一事务中写入复习记录并更新用户单词状态。
// 复习记录带唯一 request_id：重复提交时 Create 会返回 ErrDuplicatedKey，状态不会更新。
func (r *ReviewRepository) Submit(uw *model.UserWord, rec *model.ReviewRecord) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(rec).Error; err != nil {
			return err
		}
		return tx.Save(uw).Error
	})
}

// Exists 判断 request_id 是否已经提交过。
func (r *ReviewRepository) Exists(requestID string) (bool, error) {
	var count int64
	err := r.db.Model(&model.ReviewRecord{}).Where("request_id = ?", requestID).Count(&count).Error
	return count > 0, err
}
