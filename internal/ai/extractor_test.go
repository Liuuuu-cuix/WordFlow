package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testCandidates = []Candidate{
	{Form: "improved", Lemma: "improve"},
	{Form: "studies", Lemma: "study"},
	{Form: "considerable", Lemma: "considerable"},
}

const testSource = "The results have improved. Studies show it is considerable."

func aiWords(t *testing.T, words string) []ExtractedWord {
	t.Helper()
	var result struct {
		Words []ExtractedWord `json:"words"`
	}
	if err := json.Unmarshal([]byte(`{"words":`+words+`}`), &result); err != nil {
		t.Fatal(err)
	}
	return result.Words
}

func TestValidateExtractedWords(t *testing.T) {
	words := aiWords(t, `[
		{"word":"improved","context":"The results have improved.","context_meaning":"改善了","importance":"high","explanation":"现在完成时"},
		{"word":"improve","context":"x","context_meaning":"重复","importance":"high"},
		{"word":"Studies","context":"Studies show it is considerable.","context_meaning":"研究","importance":"medium"},
		{"word":"results","context":"y","context_meaning":"不在候选列表","importance":"high"},
		{"word":"study","context":"z","context_meaning":"这个词其实在原文里","importance":"medium"},
		{"word":"considerable","context":"w","context_meaning":"adj","importance":"very-high"},
		{"word":"improve","context":"v","context_meaning":"没有出现在原文的写法","importance":"low"}
	]`)

	valid := ValidateExtractedWords(words, testSource, testCandidates)
	// 第 1 条通过；第 2 条与第 1 条原形重复；第 3 条是 study 的文中形式，通过；
	// 第 4 条不在候选列表；第 5 条 study（原形）没有出现在原文；第 6 条 importance 取值非法；第 7 条重复。
	if len(valid) != 2 {
		t.Fatalf("应保留 2 条，实际 %d 条: %+v", len(valid), valid)
	}
	if valid[0].Word != "improve" || valid[0].Form != "improved" {
		t.Errorf("第一条应统一为原形 improve 并保留文中形式，实际 %+v", valid[0])
	}
	if valid[1].Word != "study" || valid[1].Form != "Studies" {
		t.Errorf("第二条应为 study，实际 %+v", valid[1])
	}
}

func TestValidateExtractedWordsRejectsEmptyAndMalformed(t *testing.T) {
	words := aiWords(t, `[
		{"word":"","importance":"high"},
		{"word":"im-prove","importance":"high"},
		{"word":"<script>","importance":"high"}
	]`)
	if got := ValidateExtractedWords(words, testSource, testCandidates); len(got) != 0 {
		t.Errorf("格式不合法的单词应全部丢弃，实际 %+v", got)
	}
}

func TestValidateExtractedWordsRequiresWholeWordMatch(t *testing.T) {
	// 原文只有 considerably，没有 considerable；不能把它当作 considerable 出现在原文中。
	source := "This matters considerably."
	words := aiWords(t, `[{"word":"considerable","context":"c","context_meaning":"m","importance":"low"}]`)
	if got := ValidateExtractedWords(words, source, testCandidates); len(got) != 0 {
		t.Errorf("单词必须以整词形式出现在原文中，实际 %+v", got)
	}
}

func TestExtractSendsCandidatesAndReturnsValidatedWords(t *testing.T) {
	var system, user string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			if m.Role == "system" {
				system = m.Content
			} else {
				user = m.Content
			}
		}
		_ = json.NewEncoder(w).Encode(chatResponse{Choices: []struct {
			Message chatMessage `json:"message"`
		}{{
			Message: chatMessage{Role: "assistant", Content: `{"words":[
				{"word":"improved","context":"The results have improved.","context_meaning":"改善了","importance":"high","explanation":"完成时"},
				{"word":"hacked","context":"h","context_meaning":"h","importance":"high"}
			]}`},
		}}})
	}))
	defer server.Close()

	extractor := NewWordExtractor(NewClient(server.URL, "k", "m", "e", 5*time.Second))
	got, err := extractor.Extract(context.Background(), testSource, testCandidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Word != "improve" {
		t.Fatalf("应只保留通过校验的 1 条，实际 %+v", got)
	}
	if !strings.Contains(system, "JSON") {
		t.Errorf("系统提示词应规定 JSON 输出")
	}
	if !strings.Contains(user, testSource) {
		t.Errorf("用户提示词应包含原文")
	}
	if !strings.Contains(user, "improved (improve)") || !strings.Contains(user, "considerable") {
		t.Errorf("用户提示词应包含候选词及其原形，实际:\n%s", user)
	}
}

func TestExtractSkipsCallWithoutCandidates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("没有候选词时不应调用模型")
	}))
	defer server.Close()

	extractor := NewWordExtractor(NewClient(server.URL, "k", "m", "e", 5*time.Second))
	got, err := extractor.Extract(context.Background(), testSource, nil)
	if err != nil || got != nil {
		t.Fatalf("没有候选词时应直接返回空结果，实际 %+v err=%v", got, err)
	}
}
