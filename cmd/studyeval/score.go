package main

import (
	"context"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/service"
)

//go:embed tasks.csv
var dataset string

type task struct {
	ID       string         `json:"id"`
	Goal     string         `json:"goal"`
	Account  string         `json:"account"`
	Query    ai.StudyAction `json:"query"`
	Output   string         `json:"output"`
	Selected []string       `json:"selected"`
}

func readTasks(split string) ([]task, error) {
	rows, err := csv.NewReader(strings.NewReader(dataset)).ReadAll()
	if err != nil {
		return nil, err
	}
	var tasks []task
	seen := map[string]bool{}
	for _, r := range rows[1:] {
		limit, err := strconv.Atoi(r[6])
		if err != nil || r[0] == "" || seen[r[0]] || r[1] == "" || (r[2] != "main" && r[2] != "blank") ||
			!slices.Contains([]string{"list", "sources", "auto", "cloze", "spelling", "empty", "unsupported"}, r[7]) ||
			limit < 0 || limit > 10 || (limit == 0) != (r[3] == "unsupported") {
			return nil, fmt.Errorf("无效任务 %q", r[0])
		}
		seen[r[0]] = true
		if strings.HasPrefix(r[0], "D") != (split == "dev") {
			continue
		}
		tasks = append(tasks, task{r[0], r[1], r[2], ai.StudyAction{Tool: r[3], Period: r[4], Feedback: r[5], Limit: limit}, r[7], strings.Fields(r[8])})
	}
	return tasks, nil
}

type decision struct {
	Step       int            `json:"completed_steps"`
	Correcting bool           `json:"correcting"`
	Action     ai.StudyAction `json:"action"`
	Issue      string         `json:"issue,omitempty"`
}
type record struct {
	Task         task                 `json:"task"`
	Decisions    []decision           `json:"decisions"`
	Selected     []string             `json:"selected"`
	Result       *service.StudyResult `json:"result"`
	Milliseconds int64                `json:"ms"`
	Reason       string               `json:"failure,omitempty"`
	Passed       bool                 `json:"passed"`
}

type planner interface {
	NextStudyAction(context.Context, ai.StudyState) (ai.StudyAction, error)
}
type trace struct {
	planner planner
	record  *record
}

func (p trace) NextStudyAction(ctx context.Context, state ai.StudyState) (ai.StudyAction, error) {
	if len(state.Steps) == 1 {
		p.record.Selected = slices.Clone(state.Words)
	}
	a, err := p.planner.NextStudyAction(ctx, state)
	d := decision{Step: len(state.Steps), Correcting: state.Correction != "", Action: a}
	d.Action.Tips = nil
	if err != nil {
		var api *ai.APIError
		var nw net.Error
		switch {
		case errors.As(err, &api):
			d.Issue = fmt.Sprintf("http_%d", api.Status)
		case errors.Is(err, ai.ErrInvalidStudyAction):
			d.Issue = "invalid_action"
		case errors.Is(err, context.DeadlineExceeded):
			d.Issue = "timeout"
		case errors.As(err, &nw):
			d.Issue = "network"
		default:
			d.Issue = "model_error"
		}
	}
	p.record.Decisions = append(p.record.Decisions, d)
	return a, err
}

// Check the accepted action (a rejected attempt has the same step index as its correction),
// then check the actual words, source sentences, questions and answers against the fixture.
func score(r *record, f *fixture, err error) string {
	t, v := r.Task, r.Result
	if len(r.Decisions) == 0 {
		return "no_decisions"
	}
	last := r.Decisions[len(r.Decisions)-1]
	if err != nil {
		var app *apperr.Error
		if errors.As(err, &app) {
			if app.Status == 504 {
				return "timeout"
			}
			if app.Status == 500 {
				return "storage_error"
			}
		}
		if last.Issue != "" {
			return last.Issue
		}
		return "invalid_plan"
	}
	if v == nil || v.Local || len(r.Decisions) > 4 {
		return "invalid_run"
	}
	if r.Milliseconds > 45000 {
		return "timeout"
	}
	q := r.Decisions[0].Action
	for _, d := range r.Decisions {
		if d.Step == 0 {
			q = d.Action
		}
	}
	if q.Tool != t.Query.Tool {
		return "word_source"
	}
	if q.Period != t.Query.Period {
		return "period"
	}
	if q.Feedback != t.Query.Feedback {
		return "feedback"
	}
	if q.Limit == 0 && q.Tool != "unsupported" {
		q.Limit = 5
	}
	if q.Limit != t.Query.Limit {
		return "limit"
	}
	if !slices.Equal(r.Selected, t.Selected) {
		return "selected_words"
	}
	if t.Output == "unsupported" || t.Output == "empty" {
		if v.Status != t.Output || len(v.Items) != 0 || v.Message == "" {
			return "boundary"
		}
		return ""
	}
	hasSourceTool := slices.ContainsFunc(v.Steps, func(s ai.StudyObservation) bool { return s.Tool == "find_sentences" })
	needSources := t.Output == "sources" || t.Output == "cloze" || t.Output == "auto"
	if needSources && !hasSourceTool {
		return "missing_lookup"
	}
	list := t.Output == "list" || t.Output == "sources"
	if list {
		if v.Status != "words" || last.Action.Tool != "show_words" {
			return "list_vs_quiz"
		}
	} else {
		if last.Action.Tool != "make_quiz" {
			return "list_vs_quiz"
		}
		mode := last.Action.Mode
		if mode == "" {
			mode = "auto"
		}
		if mode != t.Output {
			return "quiz_mode"
		}
	}
	count := 0
	for _, word := range t.Selected {
		e, ok := f.entries[word]
		if !ok {
			return "unknown_reference"
		}
		if t.Output == "cloze" && e.form == "" {
			continue
		}
		if len(v.Items) <= count {
			return "missing_item"
		}
		item := v.Items[count]
		count++
		if item.Word != word || item.Meaning != e.meaning {
			return "wrong_item"
		}
		if s := item.Source; s != nil {
			if e.form == "" || s.DocumentID != f.docID || s.Filename != sourceFile || s.Form != e.form || s.Sentence != e.sentence {
				return "bad_source"
			}
		} else if needSources && e.form != "" {
			return "missing_source"
		}
		if list {
			if item.Question != "" || item.Answer != "" || item.Kind != "" {
				return "unexpected_quiz"
			}
		} else if t.Output == "spelling" || e.form == "" {
			if item.Kind != "spelling" || item.Question != e.meaning || item.Answer != word {
				return "bad_spelling"
			}
		} else if item.Kind != "cloze" || item.Question != strings.ReplaceAll(e.sentence, e.form, "____") || item.Answer != e.form {
			return "bad_cloze"
		}
	}
	if count != len(v.Items) {
		return "count"
	}
	if !list {
		if count == 0 && (v.Status != "empty" || v.Message == "") {
			return "boundary"
		}
		if count > 0 && v.Status != "quiz" {
			return "missing_quiz"
		}
	}
	return ""
}

// reference is only used by -check to verify the hand-labeled dataset against the SQL fixture.
type reference struct{ task }

func (t reference) NextStudyAction(_ context.Context, s ai.StudyState) (ai.StudyAction, error) {
	if len(s.Steps) == 0 {
		return t.Query, nil
	}
	if len(s.Steps) == 1 && t.Output != "list" && t.Output != "spelling" {
		return ai.StudyAction{Tool: "find_sentences"}, nil
	}
	if t.Output == "list" || t.Output == "sources" {
		return ai.StudyAction{Tool: "show_words"}, nil
	}
	return ai.StudyAction{Tool: "make_quiz", Mode: t.Output}, nil
}

func (r *record) finish(start time.Time, f *fixture, err error) {
	r.Milliseconds = time.Since(start).Milliseconds()
	r.Reason = score(r, f, err)
	r.Passed = r.Reason == ""
	if r.Result != nil {
		// The rubric excludes subjective learning tips. Do not store free-form model output.
		for i := range r.Result.Items {
			r.Result.Items[i].Tip = ""
		}
	}
}
