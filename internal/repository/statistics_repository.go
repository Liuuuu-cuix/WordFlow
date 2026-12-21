package repository

import (
	"time"

	"gorm.io/gorm"

	"wordflow/internal/model"
)

// StatisticsRepository 从真实学习记录中计算统计数据。
type StatisticsRepository struct {
	db *gorm.DB
}

func NewStatisticsRepository(db *gorm.DB) *StatisticsRepository {
	return &StatisticsRepository{db: db}
}

func (r *StatisticsRepository) CountUserWords(userID uint) (int64, error) {
	var n int64
	err := r.db.Model(&model.UserWord{}).Where("user_id = ?", userID).Count(&n).Error
	return n, err
}

func (r *StatisticsRepository) CountUserWordsSince(userID uint, since time.Time) (int64, error) {
	var n int64
	err := r.db.Model(&model.UserWord{}).Where("user_id = ? AND created_at >= ?", userID, since).Count(&n).Error
	return n, err
}

func (r *StatisticsRepository) CountReviewsSince(userID uint, since time.Time) (int64, error) {
	var n int64
	err := r.db.Model(&model.ReviewRecord{}).Where("user_id = ? AND reviewed_at >= ?", userID, since).Count(&n).Error
	return n, err
}

func (r *StatisticsRepository) CountReviewsTotal(userID uint) (int64, error) {
	var n int64
	err := r.db.Model(&model.ReviewRecord{}).Where("user_id = ?", userID).Count(&n).Error
	return n, err
}

func (r *StatisticsRepository) CountReviewsByFeedback(userID uint, feedback string) (int64, error) {
	var n int64
	err := r.db.Model(&model.ReviewRecord{}).Where("user_id = ? AND feedback = ?", userID, feedback).Count(&n).Error
	return n, err
}

func (r *StatisticsRepository) CountDue(userID uint, now time.Time) (int64, error) {
	var n int64
	err := r.db.Model(&model.UserWord{}).
		Where("user_id = ? AND next_review_at <= ? AND status <> ?", userID, now, model.UserWordMastered).
		Count(&n).Error
	return n, err
}

// LearnedDatesSince 返回用户自 since 以来加入单词本的时间，用于按天统计。
func (r *StatisticsRepository) LearnedDatesSince(userID uint, since time.Time) ([]time.Time, error) {
	var dates []time.Time
	err := r.db.Model(&model.UserWord{}).
		Where("user_id = ? AND created_at >= ?", userID, since).
		Pluck("created_at", &dates).Error
	return dates, err
}

// ReviewDatesSince 返回用户自 since 以来每次复习的时间。
func (r *StatisticsRepository) ReviewDatesSince(userID uint, since time.Time) ([]time.Time, error) {
	var dates []time.Time
	err := r.db.Model(&model.ReviewRecord{}).
		Where("user_id = ? AND reviewed_at >= ?", userID, since).
		Pluck("reviewed_at", &dates).Error
	return dates, err
}
