package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

type studyPlanner interface {
	NextStudyAction(context.Context, ai.StudyState) (ai.StudyAction, error)
}

type studyReader interface {
	ReviewWords(context.Context, uint, time.Time, time.Time, []string, int) ([]repository.StudyWord, error)
	NotebookWords(context.Context, uint, *time.Time, int) ([]repository.StudyWord, error)
	Sources(context.Context, uint, []uint) ([]repository.StudySource, error)
}

type StudyAgent struct {
	db      studyReader
	planner studyPlanner
}

func NewStudyAgent(db studyReader, planner studyPlanner) *StudyAgent {
	return &StudyAgent{db: db, planner: planner}
}

type StudyRequest struct {
	Goal     string `json:"goal"`
	Preset   string `json:"preset"`
	Timezone string `json:"timezone"`
}

type StudyResult struct {
	Status  string                `json:"status"`
	Scope   string                `json:"scope"`
	Message string                `json:"message"`
	Steps   []ai.StudyObservation `json:"steps"`
	Items   []StudyItem           `json:"items"`
	Local   bool                  `json:"local"`
}

type StudyItem struct {
	repository.StudyWord
	Source   *repository.StudySource `json:"source,omitempty"`
	Kind     string                  `json:"kind,omitempty"`
	Question string                  `json:"question,omitempty"`
	Answer   string                  `json:"answer,omitempty"`
	Tip      string                  `json:"tip,omitempty"`
}

// 允许用户显式选择不访问模型的快捷练习。和自由输入共用同一组只读工具和题目校验。
var localPresets = map[string]ai.StudyAction{
	"yesterday": {Tool: "review_words", Period: "yesterday", Feedback: "forgot", Limit: 5},
	"recent":    {Tool: "review_words", Period: "last7", Feedback: "weak", Limit: 5},
	"due":       {Tool: "due_words", Limit: 5},
	"notebook":  {Tool: "notebook_words", Limit: 5},
}

func (s *StudyAgent) Run(ctx context.Context, userID uint, req StudyRequest, now time.Time) (*StudyResult, error) {
	goal := strings.TrimSpace(req.Goal)
	preset, local := localPresets[req.Preset]
	if (goal == "" && !local) || (goal != "" && req.Preset != "") || utf8.RuneCountInString(goal) > 300 {
		return nil, apperr.BadRequest("请填写 1–300 字的学习目标，或选择一种快捷练习")
	}
	if req.Timezone != "" {
		loc, err := time.LoadLocation(req.Timezone)
		if err != nil {
			return nil, apperr.BadRequest("无法识别时区")
		}
		now = now.In(loc)
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	result := &StudyResult{Local: local, Items: []StudyItem{}, Steps: []ai.StudyObservation{}}
	state := ai.StudyState{Goal: goal, Allowed: []string{"review_words", "due_words", "notebook_words", "unsupported"}}
	corrected := false
	localPlan := []ai.StudyAction{preset, {Tool: "find_sentences"}, {Tool: "make_quiz", Mode: "auto"}}
	// 每轮最多一次有效工具调用。选词、可选原句、出题或展示，另外只给一次纠错机会。
	for turn := 0; turn < 4; turn++ {
		if err := ctx.Err(); err != nil {
			return nil, studyFailure(err)
		}
		state.Steps = result.Steps
		var a ai.StudyAction
		if local {
			if turn >= len(localPlan) {
				break
			}
			a = localPlan[turn]
		} else {
			var err error
			a, err = s.planner.NextStudyAction(ctx, state)
			if err != nil && !errors.Is(err, ai.ErrInvalidStudyAction) {
				return nil, studyFailure(err)
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, studyFailure(err)
		}
		if !validStudyAction(&a, state.Allowed) {
			if corrected || local {
				break
			}
			corrected = true
			state.Correction = "上次工具或参数无效。严格按 allowed_tools 和参数格式重选，不要重复已执行的操作。auto 和 cloze 出题前必须先查原句。"
			continue
		}
		state.Correction = ""
		step := ai.StudyObservation{Tool: a.Tool}
		switch a.Tool {
		case "unsupported":
			result.Status = "unsupported"
			result.Message = "可以查错词、找文章原句或生成练习。请指定今天、昨天、近 7 天、近 30 天的复习记录，也可以使用到期词或单词本。"
			return result, nil
		case "review_words", "due_words", "notebook_words":
			words, scope, err := s.selectWords(ctx, userID, now, a)
			if err != nil {
				return nil, studyReadFailure(err)
			}
			result.Scope = scope
			for _, w := range words {
				result.Items = append(result.Items, StudyItem{StudyWord: w})
				state.Words = append(state.Words, w.Word)
			}
			step.Count = len(words)
			step.Detail = fmt.Sprintf("%s · %d 个词", scope, len(words))
			if len(words) == 0 {
				result.Steps = append(result.Steps, step)
				result.Status = "empty"
				result.Message = "没有找到符合条件的单词。可以调整时间范围，或从单词本开始练习。"
				return result, nil
			}
			state.Allowed = []string{"find_sentences", "show_words", "make_quiz"}
		case "find_sentences":
			n, err := s.attachSources(ctx, userID, result.Items)
			if err != nil {
				return nil, studyReadFailure(err)
			}
			step.Count = n
			step.Detail = fmt.Sprintf("在已完成的资料里找到 %d 条对应原句", n)
			state.Allowed = []string{"show_words", "make_quiz"}
		case "show_words":
			result.Status = "words"
			for i := range result.Items {
				result.Items[i].Question = ""
			}
			step.Count = len(result.Items)
			step.Detail = fmt.Sprintf("整理了 %d 个单词", step.Count)
		case "make_quiz":
			result.buildQuiz(a)
			step.Count = len(result.Items)
			step.Detail = fmt.Sprintf("生成 %d 道练习", step.Count)
		}
		result.Steps = append(result.Steps, step)
		if result.Status != "" {
			return result, nil
		}
	}
	return nil, apperr.New(http.StatusBadGateway, "未能确定练习步骤，请换个说法或使用快捷练习")
}

func studyReadFailure(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return studyFailure(err)
	}
	return apperr.New(http.StatusInternalServerError, "暂时无法读取学习资料，请稍后重试")
}

func studyFailure(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return apperr.New(http.StatusGatewayTimeout, "学习任务已超时或取消，请重试")
	}
	// 不回传模型供应商的错误正文和数据库细节。
	return apperr.New(http.StatusBadGateway, "暂时无法完成学习任务，请重试或选择快捷练习")
}

func validStudyAction(a *ai.StudyAction, allowed []string) bool {
	if !slices.Contains(allowed, a.Tool) {
		return false
	}
	if a.Tool != "make_quiz" && (len(a.Tips) != 0 || a.Mode != "") {
		return false
	}
	if a.Tool != "review_words" && (a.Period != "" || a.Feedback != "") {
		return false
	}
	switch a.Tool {
	case "review_words", "due_words", "notebook_words":
		if a.Limit == 0 {
			a.Limit = 5
		}
		if a.Limit < 1 || a.Limit > 10 {
			return false
		}
		return a.Tool != "review_words" || (slices.Contains([]string{"today", "yesterday", "last7", "last30"}, a.Period) &&
			slices.Contains([]string{"forgot", "vague", "weak"}, a.Feedback))
	case "make_quiz":
		if a.Limit != 0 {
			return false
		}
		if a.Mode == "" {
			a.Mode = "auto"
		}
		return a.Mode == "spelling" || ((a.Mode == "auto" || a.Mode == "cloze") && !slices.Contains(allowed, "find_sentences"))
	default:
		return a.Limit == 0
	}
}

func (s *StudyAgent) selectWords(ctx context.Context, uid uint, now time.Time, a ai.StudyAction) ([]repository.StudyWord, string, error) {
	switch a.Tool {
	case "due_words":
		words, err := s.db.NotebookWords(ctx, uid, &now, a.Limit)
		return words, "当前到期", err
	case "notebook_words":
		words, err := s.db.NotebookWords(ctx, uid, nil, a.Limit)
		return words, "单词本最近添加", err
	}
	// 用用户时区的日历日，不用固定 24 小时，以兼容跨夏令时的日期。
	today := startOfDay(now)
	from, to, label := today, today.AddDate(0, 0, 1), "今天"
	switch a.Period {
	case "yesterday":
		from, to, label = today.AddDate(0, 0, -1), today, "昨天"
	case "last7":
		from, label = today.AddDate(0, 0, -6), "近 7 天"
	case "last30":
		from, label = today.AddDate(0, 0, -29), "近 30 天"
	}
	feedback, category := []string{model.FeedbackForgot}, "忘记的词"
	switch a.Feedback {
	case "vague":
		feedback, category = []string{model.FeedbackVague}, "模糊的词"
	case "weak":
		feedback, category = []string{model.FeedbackForgot, model.FeedbackVague}, "忘记或模糊的词"
	}
	words, err := s.db.ReviewWords(ctx, uid, from, to, feedback, a.Limit)
	return words, label + category, err
}
