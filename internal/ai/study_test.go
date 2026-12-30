package ai

import (
	"errors"
	"strings"
	"testing"
)

func TestStudyStagePrompts(t *testing.T) {
	server, prompts := fakeAIServer(t, chatReply(`{"tool":"show_words"}`))
	client := newTestClient(server)
	s := StudyState{Goal: "用单词本里的词做原句练习"}
	for i, tc := range []struct{ allow, deny string }{
		{"notebook_words", "make_quiz"},
		{"find_sentences", "notebook_words"},
		{"make_quiz", "find_sentences"},
	} {
		if _, err := client.NextStudyAction(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		system := (*prompts)[2*i]
		if !strings.Contains(system, tc.allow) || strings.Contains(system, tc.deny) {
			t.Fatalf("stage %d: wrong tool instructions", i)
		}
		s.Steps = append(s.Steps, StudyObservation{Tool: tc.allow})
	}
	s.Correction = "请重选"
	if got := studyPrompt(s); got != finishStudyPrompt {
		t.Fatal("纠正无效动作时不应退回选词阶段")
	}
}

func TestStudyToolArguments(t *testing.T) {
	server, _ := fakeAIServer(t,
		chatReply(`{"tool":"notebook_words","limit":3,"user_id":42}`),
		chatReply(`{"tool":"find_sentences","document_id":99}`),
		chatReply(`{"tool":"notebook_words","limit":"3"}`),
		chatReply(`{"tool":"notebook_words","limit":3}`),
	)
	client := newTestClient(server)
	for range 3 {
		a, err := client.NextStudyAction(t.Context(), StudyState{Goal: "新词"})
		if !errors.Is(err, ErrInvalidStudyAction) || a.Tool != "" {
			t.Fatalf("不能接受未知字段或错误类型，也不能保留部分参数 %+v %v", a, err)
		}
	}
	a, err := client.NextStudyAction(t.Context(), StudyState{Goal: "新词"})
	if err != nil || a.Tool != "notebook_words" || a.Limit != 3 {
		t.Fatalf("%+v %v", a, err)
	}
}
