package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"wordflow/internal/ai"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

// AIService 提供单词助手能力：上下文释义、例句、近义词辨析、记忆技巧。
// 例句、辨析、记忆技巧只依赖单词本身，结果缓存到 word_ai_contents；
// 上下文释义依赖具体句子，不缓存。
type AIService struct {
	words     *repository.WordRepository
	contexts  *repository.ContextRepository
	cache     *repository.WordAIContentRepository
	assistant *ai.Assistant
}

func NewAIService(
	words *repository.WordRepository,
	contexts *repository.ContextRepository,
	cache *repository.WordAIContentRepository,
	assistant *ai.Assistant,
) *AIService {
	return &AIService{words: words, contexts: contexts, cache: cache, assistant: assistant}
}

// Explain 解释单词在给定句子中的含义；句子为空时用该词在用户文章里的第一句。
func (s *AIService) Explain(ctx context.Context, userID, wordID uint, sentence string) (*ai.WordExplanation, error) {
	word, err := s.requireWord(wordID)
	if err != nil {
		return nil, err
	}
	if sentence == "" {
		sentence = s.firstContextSentence(userID, wordID)
	}
	if sentence == "" {
		return nil, apperr.BadRequest("缺少包含该单词的句子，请提供 sentence 参数")
	}
	return s.assistant.Explain(ctx, word.Word, sentence)
}

func (s *AIService) Examples(ctx context.Context, wordID uint) (*ai.ExamplesResult, error) {
	word, err := s.requireWord(wordID)
	if err != nil {
		return nil, err
	}
	if c, err := s.cache.FindByWordID(wordID); err == nil && c.ExamplesJSON != "" {
		var out ai.ExamplesResult
		if json.Unmarshal([]byte(c.ExamplesJSON), &out) == nil && len(out.Examples) > 0 {
			return &out, nil
		}
	}
	out, err := s.assistant.GenerateExamples(ctx, word.Word)
	if err != nil {
		return nil, err
	}
	s.cacheExamples(wordID, out)
	return out, nil
}

func (s *AIService) Compare(ctx context.Context, wordID uint) (*ai.WordComparison, error) {
	word, err := s.requireWord(wordID)
	if err != nil {
		return nil, err
	}
	if c, err := s.cache.FindByWordID(wordID); err == nil && c.ComparisonJSON != "" {
		var out ai.WordComparison
		if json.Unmarshal([]byte(c.ComparisonJSON), &out) == nil && len(out.Differences) > 0 {
			return &out, nil
		}
	}
	out, err := s.assistant.Compare(ctx, word.Word)
	if err != nil {
		return nil, err
	}
	s.cacheComparison(wordID, out)
	return out, nil
}

func (s *AIService) Mnemonic(ctx context.Context, wordID uint) (*ai.Mnemonic, error) {
	word, err := s.requireWord(wordID)
	if err != nil {
		return nil, err
	}
	if c, err := s.cache.FindByWordID(wordID); err == nil && c.MnemonicJSON != "" {
		var out ai.Mnemonic
		if json.Unmarshal([]byte(c.MnemonicJSON), &out) == nil && out.Tips != "" {
			return &out, nil
		}
	}
	out, err := s.assistant.GenerateMnemonic(ctx, word.Word)
	if err != nil {
		return nil, err
	}
	s.cacheMnemonic(wordID, out)
	return out, nil
}

func (s *AIService) requireWord(wordID uint) (*model.Word, error) {
	word, err := s.words.FindByID(wordID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("单词不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询单词失败: %w", err)
	}
	return word, nil
}

func (s *AIService) firstContextSentence(userID, wordID uint) string {
	contexts, err := s.contexts.ListForUserWord(userID, wordID)
	if err != nil || len(contexts) == 0 {
		return ""
	}
	return contexts[0].Sentence
}

func (s *AIService) cacheExamples(wordID uint, out *ai.ExamplesResult) {
	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	_ = s.cache.Save(&model.WordAIContent{WordID: wordID, ExamplesJSON: string(data)})
}

func (s *AIService) cacheComparison(wordID uint, out *ai.WordComparison) {
	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	_ = s.cache.Save(&model.WordAIContent{WordID: wordID, ComparisonJSON: string(data)})
}

func (s *AIService) cacheMnemonic(wordID uint, out *ai.Mnemonic) {
	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	_ = s.cache.Save(&model.WordAIContent{WordID: wordID, MnemonicJSON: string(data)})
}
