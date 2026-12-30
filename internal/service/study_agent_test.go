package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

type studyFixture struct {
	words        []repository.StudyWord
	sources      []repository.StudySource
	from, to     time.Time
	feedback     []string
	selected     []uint
	steps        []ai.StudyAction
	calls, reads int
	fail         error
}

func (f *studyFixture) ReviewWords(_ context.Context, _ uint, from, to time.Time, feedback []string, _ int) ([]repository.StudyWord, error) {
	f.reads++
	f.from, f.to, f.feedback = from, to, feedback
	return f.words, nil
}
func (f *studyFixture) NotebookWords(_ context.Context, _ uint, _ *time.Time, _ int) ([]repository.StudyWord, error) {
	f.reads++
	return f.words, nil
}
func (f *studyFixture) Sources(_ context.Context, _ uint, ids []uint) ([]repository.StudySource, error) {
	f.selected = ids
	return f.sources, nil
}
func (f *studyFixture) NextStudyAction(_ context.Context, _ ai.StudyState) (ai.StudyAction, error) {
	f.calls++
	if f.fail != nil {
		return ai.StudyAction{}, f.fail
	}
	return f.steps[f.calls-1], nil
}

func TestStudyYesterdayAndMixedQuiz(t *testing.T) {
	f := &studyFixture{
		words: []repository.StudyWord{{WordID: 12, Word: "plant", Meaning: "种植"}, {WordID: 15, Word: "air", Meaning: "空气"}},
		sources: []repository.StudySource{
			{WordID: 12, Form: "planted", Sentence: "Planted trees grew faster than newly planted ones."},
			{WordID: 15, Form: "air", Sentence: "We saw a chair."},
			{WordID: 999, Form: "more", Sentence: "More plants."},
		},
		steps: []ai.StudyAction{
			{Tool: "review_words", Period: "yesterday", Feedback: "forgot", Limit: 2},
			{Tool: "find_sentences"},
			{Tool: "make_quiz", Mode: "auto", Tips: map[string]string{"plant": "动词过去式", "air": strings.Repeat("长", 101)}},
		},
	}
	// 纽约 3 月 8 日为 23 小时的夏令时切换日。
	now := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	got, err := NewStudyAgent(f, f).Run(t.Context(), 7, StudyRequest{Goal: "昨天的错词，出两题", Timezone: "America/New_York"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if f.to.Sub(f.from) != 23*time.Hour || f.from.Hour() != 0 || f.to.Hour() != 0 || !slices.Equal(f.feedback, []string{model.FeedbackForgot}) {
		t.Fatalf("日期或反馈条件错误 %+v", f)
	}
	if got.Status != "quiz" || len(got.Steps) != 3 || got.Steps[1].Count != 1 || !slices.Equal(f.selected, []uint{12, 15}) || len(got.Items) != 2 {
		t.Fatalf("%+v", got)
	}
	first, second := got.Items[0], got.Items[1]
	if first.Question != "____ trees grew faster than newly ____ ones." || first.Answer != "Planted" || first.Tip != "动词过去式" || first.Kind != "cloze" {
		t.Fatalf("%+v", first)
	}
	if second.Source != nil || second.Question != "空气" || second.Answer != "air" || second.Tip != "" || second.Kind != "spelling" || !strings.Contains(got.Message, "1 个词") {
		t.Fatalf("%+v", second)
	}
}

func TestStudyActionBranches(t *testing.T) {
	for _, tc := range []struct {
		name   string
		steps  []ai.StudyAction
		status string
	}{
		{"纯拼写不查原句", []ai.StudyAction{{Tool: "due_words"}, {Tool: "make_quiz", Mode: "spelling"}}, "quiz"},
		{"只列单词", []ai.StudyAction{{Tool: "notebook_words"}, {Tool: "show_words"}}, "words"},
		{"无原句不编造", []ai.StudyAction{{Tool: "due_words"}, {Tool: "find_sentences"}, {Tool: "make_quiz", Mode: "cloze"}}, "empty"},
		{"纠正越序调用", []ai.StudyAction{{Tool: "find_sentences"}, {Tool: "due_words"}, {Tool: "find_sentences"}, {Tool: "make_quiz"}}, "quiz"},
		{"超出范围", []ai.StudyAction{{Tool: "unsupported"}}, "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &studyFixture{words: []repository.StudyWord{{Word: "air", WordID: 1, Meaning: "空气"}}, steps: tc.steps}
			got, err := NewStudyAgent(f, f).Run(t.Context(), 1, StudyRequest{Goal: tc.name}, time.Now())
			if err != nil || got.Status != tc.status || f.calls != len(tc.steps) {
				t.Fatalf("结果 %+v %v", got, err)
			}
			if len(tc.steps) == 2 && f.selected != nil {
				t.Fatal("不应读取文章")
			}
		})
	}
}

func TestStudyFailureBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name               string
		req                StudyRequest
		steps              []ai.StudyAction
		fail               error
		code, calls, reads int
	}{
		{"空目标", StudyRequest{Goal: "  "}, nil, nil, 400, 0, 0},
		{"目标过长", StudyRequest{Goal: strings.Repeat("字", 301)}, nil, nil, 400, 0, 0},
		{"非法时区", StudyRequest{Preset: "due", Timezone: "no/such/zone"}, nil, nil, 400, 0, 0},
		{"重复指定模式", StudyRequest{Preset: "due", Goal: "查词"}, nil, nil, 400, 0, 0},
		{"模型超时", StudyRequest{Goal: "查词"}, nil, context.DeadlineExceeded, 504, 1, 0},
		{"隐藏供应商错误", StudyRequest{Goal: "查词"}, nil, errors.New("private body"), 502, 1, 0},
		{"参数越界", StudyRequest{Goal: "查词"}, []ai.StudyAction{{Tool: "due_words", Limit: 11}, {Tool: "unknown"}}, nil, 502, 2, 0},
		{"重复选词只执行一次", StudyRequest{Goal: "查词"}, []ai.StudyAction{{Tool: "due_words"}, {Tool: "due_words"}, {Tool: "due_words"}}, nil, 502, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &studyFixture{words: []repository.StudyWord{{Word: "air", WordID: 1, Meaning: "空气"}}, steps: tc.steps, fail: tc.fail}
			_, err := NewStudyAgent(f, f).Run(t.Context(), 1, tc.req, time.Now())
			var apiErr *apperr.Error
			if !errors.As(err, &apiErr) || apiErr.Status != tc.code || strings.Contains(err.Error(), "private") || f.calls != tc.calls || f.reads != tc.reads {
				t.Fatalf("%v %+v", err, f)
			}
		})
	}
}

func TestStudyEarlyStop(t *testing.T) {
	f := &studyFixture{steps: []ai.StudyAction{{Tool: "review_words", Period: "last7", Feedback: "weak"}}}
	agent := NewStudyAgent(f, f)
	result, err := agent.Run(t.Context(), 1, StudyRequest{Goal: "最近的薄弱词"}, time.Now())
	if err != nil || result.Status != "empty" || f.calls != 1 || f.selected != nil || !slices.Equal(f.feedback, []string{model.FeedbackForgot, model.FeedbackVague}) {
		t.Fatalf("%+v %v", result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = agent.Run(ctx, 1, StudyRequest{Goal: "查词"}, time.Now()); err == nil || f.calls != 1 {
		t.Fatal("取消后不应发起请求")
	}
}
