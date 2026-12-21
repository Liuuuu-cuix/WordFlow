// Package algorithm 封装复习调度算法。第一阶段使用固定间隔，后续可替换为 SM-2。
// 算法只做纯计算，不接触数据库。
package algorithm

import "time"

// FixedIntervals 是每次记住之后的复习间隔（天）。
// 这是项目采用的工程规则，不是对艾宾浩斯遗忘曲线的精确实现。
var FixedIntervals = []int{1, 2, 4, 7, 15, 30}

// Feedback 是用户对本次复习的反馈。
type Feedback string

const (
	Forgot     Feedback = "FORGOT"
	Vague      Feedback = "VAGUE"
	Remembered Feedback = "REMEMBERED"
)

const (
	forgotMinutes = 10
	vagueHours    = 24
)

// Result 是算法计算出的下一次复习安排。
type Result struct {
	NextReviewAt time.Time
	MemoryLevel  int
	IntervalDays int
	Mastered     bool
}

// Apply 根据反馈计算下一次复习时间和新的掌握阶段。
// memoryLevel 是当前掌握的阶段（已经记住的次数，从 0 开始）。
func Apply(memoryLevel int, feedback Feedback, now time.Time) Result {
	switch feedback {
	case Forgot:
		// 忘记：10 分钟后重新复习，阶段不提升。
		return Result{
			NextReviewAt: now.Add(forgotMinutes * time.Minute),
			MemoryLevel:  memoryLevel,
			IntervalDays: 0,
		}
	case Vague:
		// 模糊：24 小时后复习，阶段降一级（不低于 0）。
		level := max(0, memoryLevel-1)
		return Result{
			NextReviewAt: now.Add(vagueHours * time.Hour),
			MemoryLevel:  level,
			IntervalDays: 1,
		}
	case Remembered:
		if memoryLevel >= len(FixedIntervals) {
			// 已经走完所有间隔，进入已掌握状态。
			return Result{
				NextReviewAt: now,
				MemoryLevel:  memoryLevel,
				IntervalDays: FixedIntervals[len(FixedIntervals)-1],
				Mastered:     true,
			}
		}
		level := memoryLevel + 1
		return Result{
			NextReviewAt: now.AddDate(0, 0, FixedIntervals[memoryLevel]),
			MemoryLevel:  level,
			IntervalDays: FixedIntervals[memoryLevel],
		}
	default:
		return Result{}
	}
}
