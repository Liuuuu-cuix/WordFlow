package service

import (
	"fmt"
	"time"

	"wordflow/internal/repository"
)

// StatisticsService 基于真实的用户单词本和复习记录计算学习统计。
type StatisticsService struct {
	stats *repository.StatisticsRepository
}

func NewStatisticsService(stats *repository.StatisticsRepository) *StatisticsService {
	return &StatisticsService{stats: stats}
}

// Overview 是首页仪表盘需要的一屏汇总数据。
type Overview struct {
	TodayLearned  int     `json:"today_learned"`
	TodayReviewed int     `json:"today_reviewed"`
	TotalLearned  int64   `json:"total_learned"`
	TotalReviewed int64   `json:"total_reviewed"`
	Accuracy      float64 `json:"accuracy"`
	StreakDays    int     `json:"streak_days"`
	DueCount      int64   `json:"due_count"`
}

// DailyCount 是某一天的学习和复习数量。
type DailyCount struct {
	Date     string `json:"date"`
	Learned  int    `json:"learned"`
	Reviewed int    `json:"reviewed"`
}

// ReviewStat 是复习维度的统计。
type ReviewStat struct {
	TotalReviewed int64   `json:"total_reviewed"`
	Remembered    int64   `json:"remembered"`
	Forgot        int64   `json:"forgot"`
	Vague         int64   `json:"vague"`
	Accuracy      float64 `json:"accuracy"`
	TodayReviewed int64   `json:"today_reviewed"`
}

func (s *StatisticsService) Overview(userID uint, now time.Time) (*Overview, error) {
	today := startOfDay(now)

	todayLearned, err := s.stats.CountUserWordsSince(userID, today)
	if err != nil {
		return nil, fmt.Errorf("统计今日学习失败: %w", err)
	}
	todayReviewed, err := s.stats.CountReviewsSince(userID, today)
	if err != nil {
		return nil, fmt.Errorf("统计今日复习失败: %w", err)
	}
	totalLearned, err := s.stats.CountUserWords(userID)
	if err != nil {
		return nil, fmt.Errorf("统计累计学习失败: %w", err)
	}
	totalReviewed, err := s.stats.CountReviewsTotal(userID)
	if err != nil {
		return nil, fmt.Errorf("统计累计复习失败: %w", err)
	}
	remembered, err := s.stats.CountReviewsByFeedback(userID, "REMEMBERED")
	if err != nil {
		return nil, fmt.Errorf("统计复习正确次数失败: %w", err)
	}
	due, err := s.stats.CountDue(userID, now)
	if err != nil {
		return nil, fmt.Errorf("统计待复习失败: %w", err)
	}

	accuracy := 0.0
	if totalReviewed > 0 {
		accuracy = float64(remembered) / float64(totalReviewed)
	}

	streak, err := s.streak(userID, now)
	if err != nil {
		return nil, err
	}

	return &Overview{
		TodayLearned:  int(todayLearned),
		TodayReviewed: int(todayReviewed),
		TotalLearned:  totalLearned,
		TotalReviewed: totalReviewed,
		Accuracy:      accuracy,
		StreakDays:    streak,
		DueCount:      due,
	}, nil
}

// Daily 返回最近 days 天（含今天）每天的学习和复习数量。
func (s *StatisticsService) Daily(userID uint, now time.Time, days int) ([]DailyCount, error) {
	since := startOfDay(now).AddDate(0, 0, -(days - 1))
	learned, err := s.stats.LearnedDatesSince(userID, since)
	if err != nil {
		return nil, fmt.Errorf("统计每日学习失败: %w", err)
	}
	reviewed, err := s.stats.ReviewDatesSince(userID, since)
	if err != nil {
		return nil, fmt.Errorf("统计每日复习失败: %w", err)
	}

	result := make([]DailyCount, days)
	for i := 0; i < days; i++ {
		day := startOfDay(now).AddDate(0, 0, -(days - 1 - i))
		result[i].Date = day.Format("2006-01-02")
	}
	byDate := make(map[string]*DailyCount, days)
	for i := range result {
		byDate[result[i].Date] = &result[i]
	}
	for _, t := range learned {
		if d := byDate[startOfDay(t).Format("2006-01-02")]; d != nil {
			d.Learned++
		}
	}
	for _, t := range reviewed {
		if d := byDate[startOfDay(t).Format("2006-01-02")]; d != nil {
			d.Reviewed++
		}
	}
	return result, nil
}

// Review 返回复习维度的统计。
func (s *StatisticsService) Review(userID uint, now time.Time) (*ReviewStat, error) {
	total, err := s.stats.CountReviewsTotal(userID)
	if err != nil {
		return nil, fmt.Errorf("统计累计复习失败: %w", err)
	}
	remembered, err := s.stats.CountReviewsByFeedback(userID, "REMEMBERED")
	if err != nil {
		return nil, err
	}
	forgot, err := s.stats.CountReviewsByFeedback(userID, "FORGOT")
	if err != nil {
		return nil, err
	}
	vague, err := s.stats.CountReviewsByFeedback(userID, "VAGUE")
	if err != nil {
		return nil, err
	}
	today, err := s.stats.CountReviewsSince(userID, startOfDay(now))
	if err != nil {
		return nil, err
	}

	accuracy := 0.0
	if total > 0 {
		accuracy = float64(remembered) / float64(total)
	}
	return &ReviewStat{
		TotalReviewed: total, Remembered: remembered, Forgot: forgot, Vague: vague,
		Accuracy: accuracy, TodayReviewed: today,
	}, nil
}

// streak 计算连续学习天数：从今天（或昨天）往前数，有学习或复习记录的天都算。
func (s *StatisticsService) streak(userID uint, now time.Time) (int, error) {
	since := startOfDay(now).AddDate(0, 0, -365)
	learned, err := s.stats.LearnedDatesSince(userID, since)
	if err != nil {
		return 0, fmt.Errorf("统计连续学习失败: %w", err)
	}
	reviewed, err := s.stats.ReviewDatesSince(userID, since)
	if err != nil {
		return 0, fmt.Errorf("统计连续学习失败: %w", err)
	}

	active := make(map[string]bool, len(learned)+len(reviewed))
	for _, t := range learned {
		active[startOfDay(t).Format("2006-01-02")] = true
	}
	for _, t := range reviewed {
		active[startOfDay(t).Format("2006-01-02")] = true
	}

	streak := 0
	cursor := startOfDay(now)
	// 今天还没有任何活动时，从昨天开始算。
	if !active[cursor.Format("2006-01-02")] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for active[cursor.Format("2006-01-02")] {
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak, nil
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
