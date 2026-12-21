package ai

import (
	"context"
	"fmt"
	"strings"
)

// 单词助手：结合语境解释单词、生成例句、辨析近义词、给出记忆技巧。
// 这些能力都只调用 LLM，返回的结果已经过基本的完整性校验。

type WordExplanation struct {
	ContextMeaning string `json:"context_meaning"`
	PartOfSpeech   string `json:"part_of_speech"`
	Explanation    string `json:"explanation"`
	Usage          string `json:"usage"`
}

type Example struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type ExamplesResult struct {
	Examples []Example `json:"examples"`
	Usage    string    `json:"usage"`
}

type Difference struct {
	Word         string `json:"word"`
	Meaning      string `json:"meaning"`
	Usage        string `json:"usage"`
	Collocations string `json:"collocations"`
	Example      string `json:"example"`
}

type WordComparison struct {
	Group       []string     `json:"group"`
	Differences []Difference `json:"differences"`
}

type Mnemonic struct {
	Word   string `json:"word"`
	Roots  string `json:"roots"`
	Tips   string `json:"tips"`
	Caveat string `json:"caveat"`
}

type Assistant struct {
	client *Client
}

func NewAssistant(client *Client) *Assistant {
	return &Assistant{client: client}
}

// Explain 结合原句解释单词在当前语境中的含义。
func (a *Assistant) Explain(ctx context.Context, word, sentence string) (*WordExplanation, error) {
	var out WordExplanation
	if err := a.client.CompleteJSON(ctx, explanationSystemPrompt, fmt.Sprintf(wordContextUserPrompt, word, sentence), &out); err != nil {
		return nil, err
	}
	out.ContextMeaning = strings.TrimSpace(out.ContextMeaning)
	if out.ContextMeaning == "" {
		return nil, errEmptyResult("上下文释义为空")
	}
	return &out, nil
}

// GenerateExamples 为单词生成两个四六级难度的例句。
func (a *Assistant) GenerateExamples(ctx context.Context, word string) (*ExamplesResult, error) {
	var out ExamplesResult
	if err := a.client.CompleteJSON(ctx, examplesSystemPrompt, fmt.Sprintf(wordUserPrompt, word), &out); err != nil {
		return nil, err
	}
	valid := out.Examples[:0]
	for _, e := range out.Examples {
		if strings.TrimSpace(e.En) != "" && strings.TrimSpace(e.Zh) != "" {
			valid = append(valid, e)
		}
	}
	out.Examples = valid
	if len(out.Examples) == 0 {
		return nil, errEmptyResult("没有生成有效的例句")
	}
	return &out, nil
}

// Compare 挑出最容易混淆的近义词进行辨析。
func (a *Assistant) Compare(ctx context.Context, word string) (*WordComparison, error) {
	var out WordComparison
	if err := a.client.CompleteJSON(ctx, comparisonSystemPrompt, fmt.Sprintf(wordUserPrompt, word), &out); err != nil {
		return nil, err
	}
	if len(out.Differences) == 0 {
		return nil, errEmptyResult("没有生成近义词辨析")
	}
	return &out, nil
}

// GenerateMnemonic 分析构词并给出记忆技巧。
func (a *Assistant) GenerateMnemonic(ctx context.Context, word string) (*Mnemonic, error) {
	var out Mnemonic
	if err := a.client.CompleteJSON(ctx, mnemonicSystemPrompt, fmt.Sprintf(wordUserPrompt, word), &out); err != nil {
		return nil, err
	}
	out.Tips = strings.TrimSpace(out.Tips)
	if out.Tips == "" {
		return nil, errEmptyResult("没有生成记忆技巧")
	}
	return &out, nil
}

// Chat 基于检索到的文章片段回答用户问题。
func (a *Assistant) Chat(ctx context.Context, question string, chunks []string) (string, error) {
	answer, err := a.client.Complete(ctx, ragSystemPrompt, fmt.Sprintf(ragUserPrompt, question, strings.Join(chunks, "\n\n")))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(answer), nil
}

// errEmptyResult 表示模型返回了 JSON 但内容为空或不合预期。
func errEmptyResult(msg string) error {
	return &invalidResultError{msg}
}

type invalidResultError struct{ msg string }

func (e *invalidResultError) Error() string { return "AI 返回内容无效: " + e.msg }
