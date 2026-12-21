package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/algorithm"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

// ReviewService 处理复习调度：查询到期单词、提交复习反馈。
// 复习状态的更新和复习记录的插入由 ReviewRepository 在同一个事务中完成。
type ReviewService struct {
	userWords *repository.UserWordRepository
	reviews   *repository.ReviewRepository
	words     *repository.WordRepository
}

func NewReviewService(userWords *repository.UserWordRepository, reviews *repository.ReviewRepository, words *repository.WordRepository) *ReviewService {
	return &ReviewService{userWords: userWords, reviews: reviews, words: words}
}

// ReviewResult 是提交复习后的状态。
type ReviewResult struct {
	UserWordID   uint      `json:"user_word_id"`
	Status       string    `json:"status"`
	MemoryLevel  int       `json:"memory_level"`
	IntervalDays int       `json:"interval_days"`
	NextReviewAt time.Time `json:"next_review_at"`
	Mastered     bool      `json:"mastered"`
}

// ReviewEntry 是今日待复习的一个单词。
type ReviewEntry struct {
	model.UserWord
	Word    string `json:"word"`
	Meaning string `json:"meaning"`
	Level   string `json:"level"`
}

// Submit 记录一次复习反馈。request_id 用于幂等：同一个请求重复提交不会重复更新状态。
func (s *ReviewService) Submit(userID, userWordID uint, feedback, requestID string, now time.Time) (*ReviewResult, error) {
	feed := algorithm.Feedback(strings.ToUpper(strings.TrimSpace(feedback)))
	if feed != algorithm.Forgot && feed != algorithm.Vague && feed != algorithm.Remembered {
		return nil, apperr.BadRequest("feedback 只能是 FORGOT、VAGUE 或 REMEMBERED")
	}
	if strings.TrimSpace(requestID) == "" {
		return nil, apperr.BadRequest("缺少 request_id")
	}

	exists, err := s.reviews.Exists(requestID)
	if err != nil {
		return nil, fmt.Errorf("查询幂等标识失败: %w", err)
	}

	uw, err := s.userWords.FindByIDForUser(userWordID, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("单词不在你的单词本中")
	}
	if err != nil {
		return nil, fmt.Errorf("查询学习状态失败: %w", err)
	}

	if exists {
		return toResult(uw), nil
	}

	result := algorithm.Apply(uw.MemoryLevel, feed, now)

	previousInterval := uw.IntervalDays
	uw.ReviewCount++
	uw.LastReviewAt = &now
	uw.MemoryLevel = result.MemoryLevel
	uw.IntervalDays = result.IntervalDays
	uw.NextReviewAt = result.NextReviewAt
	switch feed {
	case algorithm.Forgot:
		uw.WrongCount++
	case algorithm.Remembered:
		uw.CorrectCount++
	}
	if result.Mastered {
		uw.Status = model.UserWordMastered
	} else if uw.Status == model.UserWordNew {
		uw.Status = model.UserWordReviewing
	}

	rec := &model.ReviewRecord{
		UserID:               userID,
		UserWordID:           uw.ID,
		Feedback:             string(feed),
		PreviousIntervalDays: previousInterval,
		NextIntervalDays:     result.IntervalDays,
		ReviewedAt:           now,
		NextReviewAt:         result.NextReviewAt,
		RequestID:            requestID,
	}
	if err := s.reviews.Submit(uw, rec); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			// 并发重复提交：唯一索引兜底，返回当前状态。
			return toResult(uw), nil
		}
		return nil, fmt.Errorf("保存复习结果失败: %w", err)
	}
	return toResult(uw), nil
}

// DueNow 返回此刻之前到期、尚未掌握的单词，最多 limit 条。
func (s *ReviewService) DueNow(userID uint, now time.Time, limit int) ([]ReviewEntry, error) {
	list, err := s.userWords.DueBefore(userID, now, limit)
	if err != nil {
		return nil, fmt.Errorf("查询到期单词失败: %w", err)
	}
	return s.decorate(list)
}

func (s *ReviewService) decorate(list []model.UserWord) ([]ReviewEntry, error) {
	entries := make([]ReviewEntry, 0, len(list))
	if len(list) == 0 {
		return entries, nil
	}
	ids := make([]uint, len(list))
	for i, uw := range list {
		ids[i] = uw.WordID
	}
	words, err := s.words.FindByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("查询词库失败: %w", err)
	}
	byID := make(map[uint]model.Word, len(words))
	for _, w := range words {
		byID[w.ID] = w
	}
	for _, uw := range list {
		w := byID[uw.WordID]
		entries = append(entries, ReviewEntry{
			UserWord: uw, Word: w.Word, Meaning: w.Meaning, Level: w.Level,
		})
	}
	return entries, nil
}

func toResult(uw *model.UserWord) *ReviewResult {
	return &ReviewResult{
		UserWordID:   uw.ID,
		Status:       uw.Status,
		MemoryLevel:  uw.MemoryLevel,
		IntervalDays: uw.IntervalDays,
		NextReviewAt: uw.NextReviewAt,
		Mastered:     uw.Status == model.UserWordMastered,
	}
}
