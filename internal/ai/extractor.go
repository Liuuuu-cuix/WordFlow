package ai

import (
	"context"
	"regexp"
	"strings"
)

// Candidate 是程序通过词库匹配到的一个候选词：Form 是它在文中的写法，Lemma 是词库中的原形。
type Candidate struct {
	Form  string
	Lemma string
}

// ExtractedWord 是一条通过校验的候选词汇。Word 恒为词库原形，Form 是它在原文中的写法。
type ExtractedWord struct {
	Word           string `json:"word"`
	Form           string `json:"form"`
	Context        string `json:"context"`
	ContextMeaning string `json:"context_meaning"`
	Importance     string `json:"importance"`
	Explanation    string `json:"explanation"`
}

type extractionResult struct {
	Words []ExtractedWord `json:"words"`
}

var (
	validWord       = regexp.MustCompile(`^[A-Za-z][A-Za-z'-]*$`)
	validImportance = map[string]bool{"high": true, "medium": true, "low": true}
	nonWordChar     = regexp.MustCompile(`[^A-Za-z -]+`)
)

// WordExtractor 结合四六级词库匹配与 AI 上下文分析，从一段文本中提取候选词汇。
type WordExtractor struct {
	client *Client
}

func NewWordExtractor(client *Client) *WordExtractor {
	return &WordExtractor{client: client}
}

// Extract 调用模型分析文本，返回通过校验的候选词汇。
//
// 单词是否属于四六级由词库（candidates）决定，模型只负责结合上下文给出释义和重要程度。
// 模型的输出必须经过 ValidateExtractedWords 校验后才能使用。
func (e *WordExtractor) Extract(ctx context.Context, text string, candidates []Candidate) ([]ExtractedWord, error) {
	if len(candidates) == 0 {
		return nil, nil
	}

	lines := make([]string, len(candidates))
	for i, c := range candidates {
		lines[i] = c.Form
		if c.Lemma != c.Form {
			lines[i] += " (" + c.Lemma + ")"
		}
	}
	prompt := strings.Replace(extractionUserPrompt, "%s", text, 1)
	prompt = strings.Replace(prompt, "%s", strings.Join(lines, "\n"), 1)

	var result extractionResult
	if err := e.client.CompleteJSON(ctx, extractionSystemPrompt, prompt, &result); err != nil {
		return nil, err
	}

	return ValidateExtractedWords(result.Words, text, candidates), nil
}

// ValidateExtractedWords 校验模型的输出，丢弃不合格的条目并去重。
// 合格的条目必须：单词格式正确、在候选列表中、以整词形式真实出现在原文中、重要程度取值合法。
// 返回的结果按原形去重，Word 统一为词库原形。
func ValidateExtractedWords(words []ExtractedWord, source string, candidates []Candidate) []ExtractedWord {
	lemmaOf := make(map[string]string, len(candidates)*2)
	for _, c := range candidates {
		lemmaOf[normalizeWord(c.Form)] = c.Lemma
		lemmaOf[normalizeWord(c.Lemma)] = c.Lemma
	}
	sourceTokens := " " + nonWordChar.ReplaceAllString(strings.ToLower(source), " ") + " "

	seen := make(map[string]bool)
	var valid []ExtractedWord
	for _, w := range words {
		w.Word = strings.TrimSpace(w.Word)
		lemma, isCandidate := lemmaOf[normalizeWord(w.Word)]
		switch {
		case w.Word == "" || !validWord.MatchString(w.Word), !isCandidate:
			continue
		case seen[lemma]:
			continue
		case !strings.Contains(sourceTokens, " "+strings.ReplaceAll(strings.ToLower(w.Word), "'", "")+" "):
			continue
		case !validImportance[w.Importance]:
			continue
		}
		w.Form = w.Word
		w.Word = lemma
		w.Context = truncateRunes(strings.TrimSpace(w.Context), 500)
		w.ContextMeaning = truncateRunes(strings.TrimSpace(w.ContextMeaning), 200)
		w.Explanation = truncateRunes(strings.TrimSpace(w.Explanation), 500)
		seen[lemma] = true
		valid = append(valid, w)
	}
	return valid
}

// normalizeWord 统一大小写并去掉撇号，让 Model's 与 model 对应到同一个词。
func normalizeWord(w string) string {
	return strings.ReplaceAll(strings.ToLower(w), "'", "")
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
