package main

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"wordflow/internal/ai"
	"wordflow/internal/repository"
	"wordflow/internal/service"
)

func TestStudyScoring(t *testing.T) {
	e := book[0]
	f := &fixture{entries: map[string]entry{e.word: e}, docID: 1}
	q := ai.StudyAction{Tool: "notebook_words", Limit: 1}
	good := func() record {
		item := service.StudyItem{
			StudyWord: repository.StudyWord{Word: e.word, Meaning: e.meaning},
			Source:    &repository.StudySource{DocumentID: 1, Filename: sourceFile, Form: e.form, Sentence: e.sentence},
			Kind:      "cloze", Question: "They ____ trees near the school.", Answer: "planted",
		}
		return record{
			Task:      task{Query: q, Output: "cloze", Selected: []string{"plant"}},
			Decisions: []decision{{Action: q}, {Step: 1, Action: ai.StudyAction{Tool: "find_sentences"}}, {Step: 2, Action: ai.StudyAction{Tool: "make_quiz", Mode: "cloze"}}},
			Selected:  []string{"plant"}, Result: &service.StudyResult{Status: "quiz", Steps: []ai.StudyObservation{{Tool: "notebook_words"}, {Tool: "find_sentences"}, {Tool: "make_quiz"}}, Items: []service.StudyItem{item}},
		}
	}
	r := good()
	if got := score(&r, f, nil); got != "" {
		t.Fatal(got)
	}
	for reason, change := range map[string]func(*record){
		"limit":          func(r *record) { r.Decisions[0].Action.Limit = 2 },
		"selected_words": func(r *record) { r.Selected[0] = "adapt" },
		"bad_cloze":      func(r *record) { r.Result.Items[0].Answer = "plant" },
		"bad_source":     func(r *record) { r.Result.Items[0].Source.DocumentID = 2 },
		"missing_lookup": func(r *record) { r.Result.Steps = nil },
		"quiz_mode":      func(r *record) { r.Decisions[2].Action.Mode = "auto" },
		"invalid_run":    func(r *record) { r.Result.Local = true },
		"no_decisions":   func(r *record) { r.Decisions = nil },
		"timeout":        func(r *record) { r.Milliseconds = 45001 },
	} {
		r := good()
		change(&r)
		if got := score(&r, f, nil); got != reason {
			t.Errorf("got %q, want %q", got, reason)
		}
	}
}

// Re-grade captured outputs without contacting MySQL or the provider. A service
// error has no output and must always be counted as a failure.
func TestStudyArchivedScores(t *testing.T) {
	for _, name := range []string{"baseline", "optimized", "optimized-2", "baseline-2"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile("../../eval/study/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var rep report
			if err := json.Unmarshal(raw, &rep); err != nil {
				t.Fatal(err)
			}
			tasks, err := readTasks("test")
			if err != nil {
				t.Fatal(err)
			}
			if len(tasks) != 40 || len(rep.Records) != len(tasks) || rep.Total != len(tasks) || rep.Split != "test" || rep.DataHash != hash(dataset) {
				t.Fatal("unexpected task set")
			}
			f := &fixture{entries: map[string]entry{}}
			for _, e := range book {
				f.entries[e.word] = e
			}
			var total int
			for i, r := range rep.Records {
				if !reflect.DeepEqual(r.Task, tasks[i]) || len(r.Decisions) == 0 {
					t.Fatalf("task mismatch %s", r.Task.ID)
				}
				var runErr error
				if r.Result == nil {
					runErr = errors.New("no result")
				} else if f.docID == 0 {
					for _, item := range r.Result.Items {
						if item.Source != nil {
							f.docID = item.Source.DocumentID
							break
						}
					}
				}
				reason := score(&r, f, runErr)
				if (reason == "") != r.Passed || (r.Reason == "") != r.Passed {
					t.Fatalf("grade mismatch %s (%s)", r.Task.ID, reason)
				}
				if reason == "" {
					total++
				}
			}
			if total != rep.Passed || f.docID == 0 {
				t.Fatalf("unexpected saved result %d/%d", total, rep.Total)
			}
		})
	}
}
