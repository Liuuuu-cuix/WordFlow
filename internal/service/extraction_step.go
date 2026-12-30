package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"wordflow/internal/ai"
	"wordflow/internal/model"
	"wordflow/internal/repository"
	"wordflow/internal/vocab"
	"wordflow/internal/worker"
)

// WordExtractor 是 AI 词汇提取能力，由 ai.WordExtractor 实现，测试中可以替换。
type WordExtractor interface {
	Extract(ctx context.Context, text string, candidates []ai.Candidate) ([]ai.ExtractedWord, error)
}

// ExtractionStep 是文档解析后的词汇提取步骤：
// 程序先用词库匹配出每个文本块中的四六级词汇，再让 AI 结合上下文分析，校验后保存为候选词汇。
type ExtractionStep struct {
	contexts  *repository.ContextRepository
	extractor WordExtractor
	bank      *vocab.Bank
}

// maxCandidatesPerChunk 限制单个文本块内参与匹配的候选词数量，控制调用成本。
const maxCandidatesPerChunk = 60

// maxCandidatesPerCall 限制单次发给模型分析的单词数量，避免输出过长被截断。
const maxCandidatesPerCall = 8

var _ worker.Step = (*ExtractionStep)(nil)

func NewExtractionStep(contexts *repository.ContextRepository, extractor WordExtractor, bank *vocab.Bank) *ExtractionStep {
	return &ExtractionStep{contexts: contexts, extractor: extractor, bank: bank}
}

func (s *ExtractionStep) Run(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error {
	var all []model.WordContext
	seen := make(map[uint]bool)
	for _, chunk := range chunks {
		occurrences := s.bank.Scan(chunk.Content)
		if len(occurrences) == 0 {
			continue
		}
		if len(occurrences) > maxCandidatesPerChunk {
			occurrences = occurrences[:maxCandidatesPerChunk]
		}

		byLemma := make(map[string]vocab.Occurrence, len(occurrences))
		for _, o := range occurrences {
			byLemma[o.Candidate.Lemma] = o
		}

		// 候选词分批发给模型，避免单次输出过长被截断。
		for start := 0; start < len(occurrences); start += maxCandidatesPerCall {
			end := min(start+maxCandidatesPerCall, len(occurrences))
			batch := occurrences[start:end]
			candidates := make([]ai.Candidate, len(batch))
			for i, o := range batch {
				candidates[i] = o.Candidate
			}

			started := time.Now()
			words, err := s.extractor.Extract(ctx, chunk.Content, candidates)
			ai.LogCall("extract_words", started, err)
			if err != nil {
				return fmt.Errorf("提取文档 %d 第 %d 块的词汇失败: %w", doc.ID, chunk.ChunkIndex, err)
			}

			for _, w := range words {
				o := byLemma[w.Word]
				wordID, ok := s.bank.WordID(w.Word)
				if !ok || seen[wordID] {
					continue
				}
				seen[wordID] = true
				all = append(all, model.WordContext{
					UserID:         doc.UserID,
					DocumentID:     doc.ID,
					WordID:         wordID,
					ChunkID:        chunk.ID,
					Form:           o.Candidate.Form,
					Sentence:       o.Sentence,
					ContextMeaning: w.ContextMeaning,
					Importance:     w.Importance,
					Explanation:    w.Explanation,
				})
			}
		}
	}

	if err := s.contexts.ReplaceForDocument(doc.ID, all); err != nil {
		return fmt.Errorf("保存文档 %d 的候选词汇失败: %w", doc.ID, err)
	}
	slog.Info("words extracted", "document_id", doc.ID, "count", len(all))
	return nil
}
