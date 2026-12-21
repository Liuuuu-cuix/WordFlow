package vocab

import (
	"testing"

	"wordflow/internal/model"
)

func testBank() *Bank {
	return NewBank([]model.Word{
		{ID: 1, Word: "improve"},
		{ID: 2, Word: "study"},
		{ID: 3, Word: "considerable"},
		{ID: 4, Word: "carry"},
	})
}

func TestLookup(t *testing.T) {
	b := testBank()
	cases := []struct {
		token, lemma string
		ok           bool
	}{
		{"improve", "improve", true},
		{"Improve", "improve", true},
		{"improved", "improve", true},          // 按 -ed 后缀规则还原
		{"improving", "improve", true},         // 按 -ing 后缀规则还原
		{"studies", "study", true},             // 按 -ies 后缀规则还原
		{"carried", "carry", true},             // 按 -ied 后缀规则还原
		{"considerably", "considerable", true}, // 按 -ly 后缀规则还原
		{"considerable", "considerable", true},
		{"studying", "study", true},
		{"improvement", "", false}, // 包含 improve 但不是同一个词
		{"xyz", "", false},
	}
	for _, c := range cases {
		lemma, ok := b.Lookup(c.token)
		if ok != c.ok || lemma != c.lemma {
			t.Errorf("Lookup(%q) = (%q, %v)，期望 (%q, %v)", c.token, lemma, ok, c.lemma, c.ok)
		}
	}
}

func TestLookupUsesSuffixRules(t *testing.T) {
	// considerable 的副词形式按 -ly 后缀规则还原。
	b := NewBank([]model.Word{{ID: 9, Word: "considerable"}})
	if lemma, ok := b.Lookup("considerably"); !ok || lemma != "considerable" {
		t.Errorf("按 -ly 规则应还原为 considerable，实际 (%q, %v)", lemma, ok)
	}
}

func TestScan(t *testing.T) {
	b := testBank()
	text := "The results have significantly improved.\n\nStudies carried out earlier were considerable."

	found := b.Scan(text)
	var lemmas []string
	for _, o := range found {
		lemmas = append(lemmas, o.Candidate.Lemma)
	}
	// 按首次出现顺序，且同一原形只出现一次。
	want := []string{"improve", "study", "carry", "considerable"}
	if len(lemmas) != len(want) {
		t.Fatalf("应找到 %v，实际 %v", want, lemmas)
	}
	for i := range want {
		if lemmas[i] != want[i] {
			t.Fatalf("应找到 %v，实际 %v", want, lemmas)
		}
	}

	first := found[0]
	if first.Candidate.Form != "improved" || first.Candidate.Lemma != "improve" {
		t.Errorf("第一个候选应为 improved (improve)，实际 %+v", first.Candidate)
	}
	if first.Sentence != "The results have significantly improved." {
		t.Errorf("句子应取到句末标点为止，实际 %q", first.Sentence)
	}
	if found[1].Sentence != "Studies carried out earlier were considerable." {
		t.Errorf("跨行后的句子应从新行开始，实际 %q", found[1].Sentence)
	}
}

func TestScanSkipsNonVocabularyAndShortTokens(t *testing.T) {
	b := testBank()
	if got := b.Scan("A cat sat on the mat. Unknown words here."); len(got) != 0 {
		t.Errorf("没有词库词汇时应返回空，实际 %+v", got)
	}
}

func TestScanDoesNotMatchInsideWords(t *testing.T) {
	b := testBank()
	// "improvement" 包含 improve 但不是同一个词，不应被匹配。
	if got := b.Scan("This improvement matters. They studied it."); len(got) != 1 || got[0].Candidate.Lemma != "study" {
		t.Errorf("不应把 improve 匹配到 improvement 内部，实际 %+v", got)
	}
}
