package service

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

// WordService 管理公共词库、文档候选词汇和用户单词本。
type WordService struct {
	words     *repository.WordRepository
	contexts  *repository.ContextRepository
	userWords *repository.UserWordRepository
	documents *repository.DocumentRepository
}

func NewWordService(
	words *repository.WordRepository,
	contexts *repository.ContextRepository,
	userWords *repository.UserWordRepository,
	documents *repository.DocumentRepository,
) *WordService {
	return &WordService{words: words, contexts: contexts, userWords: userWords, documents: documents}
}

// SearchPublic 按前缀查询公共词库，level 可为 cet4、cet6 或空。
func (s *WordService) SearchPublic(query, level string) ([]model.Word, error) {
	if level != "" && level != model.LevelCET4 && level != model.LevelCET6 {
		return nil, apperr.BadRequest("level 只能是 cet4 或 cet6")
	}
	words, err := s.words.Search(query, level, 50)
	if err != nil {
		return nil, fmt.Errorf("查询词库失败: %w", err)
	}
	return words, nil
}

// WordDetail 是单词详情：词库信息、用户的学习状态、以及用户自己文章中的上下文。
type WordDetail struct {
	Word       model.Word          `json:"word"`
	InNotebook bool                `json:"in_notebook"`
	UserWord   *model.UserWord     `json:"user_word"`
	Contexts   []WordContextDetail `json:"contexts"`
}

type WordContextDetail struct {
	DocumentID     uint   `json:"document_id"`
	DocumentName   string `json:"document_name"`
	Sentence       string `json:"sentence"`
	ContextMeaning string `json:"context_meaning"`
	Importance     string `json:"importance"`
	Explanation    string `json:"explanation"`
}

func (s *WordService) GetDetail(userID, wordID uint) (*WordDetail, error) {
	word, err := s.words.FindByID(wordID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("单词不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询单词失败: %w", err)
	}

	detail := &WordDetail{Word: *word, Contexts: []WordContextDetail{}}
	if uw, err := s.userWords.FindForUser(userID, wordID); err == nil {
		detail.InNotebook = true
		detail.UserWord = uw
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询学习状态失败: %w", err)
	}

	contexts, err := s.contexts.ListForUserWord(userID, wordID)
	if err != nil {
		return nil, fmt.Errorf("查询单词上下文失败: %w", err)
	}
	names, err := s.documentNames(contexts)
	if err != nil {
		return nil, err
	}
	for _, c := range contexts {
		detail.Contexts = append(detail.Contexts, WordContextDetail{
			DocumentID:     c.DocumentID,
			DocumentName:   names[c.DocumentID],
			Sentence:       c.Sentence,
			ContextMeaning: c.ContextMeaning,
			Importance:     c.Importance,
			Explanation:    c.Explanation,
		})
	}
	return detail, nil
}

// CandidateWord 是文档中的一个候选词汇。
type CandidateWord struct {
	ContextID      uint   `json:"context_id"`
	WordID         uint   `json:"word_id"`
	Word           string `json:"word"`
	Meaning        string `json:"meaning"`
	Level          string `json:"level"`
	Form           string `json:"form"`
	Sentence       string `json:"sentence"`
	ContextMeaning string `json:"context_meaning"`
	Importance     string `json:"importance"`
	Explanation    string `json:"explanation"`
	InNotebook     bool   `json:"in_notebook"`
}

// CandidatesForDocument 返回某篇文档提取出的候选词汇。只允许查看自己的文档。
func (s *WordService) CandidatesForDocument(userID, documentID uint) ([]CandidateWord, error) {
	if _, err := s.documents.FindForUser(documentID, userID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("文档不存在")
		}
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}

	contexts, err := s.contexts.ListForDocument(documentID)
	if err != nil {
		return nil, fmt.Errorf("查询候选词汇失败: %w", err)
	}
	result := make([]CandidateWord, 0, len(contexts))
	if len(contexts) == 0 {
		return result, nil
	}

	ids := make([]uint, len(contexts))
	for i, c := range contexts {
		ids[i] = c.WordID
	}
	words, err := s.words.FindByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("查询词库失败: %w", err)
	}
	byID := make(map[uint]model.Word, len(words))
	for _, w := range words {
		byID[w.ID] = w
	}
	inNotebook, err := s.userWords.WordIDsForUser(userID, ids)
	if err != nil {
		return nil, fmt.Errorf("查询单词本失败: %w", err)
	}

	for _, c := range contexts {
		w, ok := byID[c.WordID]
		if !ok {
			continue
		}
		result = append(result, CandidateWord{
			ContextID:      c.ID,
			WordID:         c.WordID,
			Word:           w.Word,
			Meaning:        w.Meaning,
			Level:          w.Level,
			Form:           c.Form,
			Sentence:       c.Sentence,
			ContextMeaning: c.ContextMeaning,
			Importance:     c.Importance,
			Explanation:    c.Explanation,
			InNotebook:     inNotebook[c.WordID],
		})
	}
	return result, nil
}

// AddToNotebook 把单词加入个人单词本，新单词立即进入今天的待复习列表。
// 重复加入不会产生新的学习状态，此时返回已有状态和 false。
func (s *WordService) AddToNotebook(userID, wordID uint, now time.Time) (*model.UserWord, bool, error) {
	if _, err := s.words.FindByID(wordID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, apperr.NotFound("单词不存在")
		}
		return nil, false, fmt.Errorf("查询单词失败: %w", err)
	}

	existing, err := s.userWords.FindForUser(userID, wordID)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, fmt.Errorf("查询学习状态失败: %w", err)
	}
	uw := &model.UserWord{UserID: userID, WordID: wordID, Status: model.UserWordNew, NextReviewAt: now}
	created, err := s.userWords.CreateIfAbsent(uw)
	if err != nil {
		return nil, false, fmt.Errorf("加入单词本失败: %w", err)
	}
	return uw, created, nil
}

// RemoveFromNotebook 把单词移出单词本，连带删除其学习状态。
func (s *WordService) RemoveFromNotebook(userID, wordID uint) error {
	if err := s.userWords.DeleteForUser(userID, wordID); err != nil {
		return fmt.Errorf("移出单词本失败: %w", err)
	}
	return nil
}

// NotebookEntry 是单词本中的一个条目：学习状态加上词条信息。
type NotebookEntry struct {
	model.UserWord
	Word    string `json:"word"`
	Meaning string `json:"meaning"`
	Level   string `json:"level"`
}

// ListNotebook 返回用户单词本，status 为空时返回全部。
func (s *WordService) ListNotebook(userID uint, status string) ([]NotebookEntry, error) {
	list, err := s.userWords.ListForUser(userID, status)
	if err != nil {
		return nil, fmt.Errorf("查询单词本失败: %w", err)
	}
	entries := make([]NotebookEntry, 0, len(list))
	if len(list) == 0 {
		return entries, nil
	}

	ids := make([]uint, len(list))
	for i, uw := range list {
		ids[i] = uw.WordID
	}
	words, err := s.words.FindByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("查询词库失败: %w", err)
	}
	byID := make(map[uint]model.Word, len(words))
	for _, w := range words {
		byID[w.ID] = w
	}
	for _, uw := range list {
		w := byID[uw.WordID]
		entries = append(entries, NotebookEntry{
			UserWord: uw, Word: w.Word, Meaning: w.Meaning, Level: w.Level,
		})
	}
	return entries, nil
}

// documentNames 返回文档 ID 到文件名的映射，只查询用户自己的文档。
func (s *WordService) documentNames(contexts []model.WordContext) (map[uint]string, error) {
	ids := make([]uint, 0, len(contexts))
	seen := map[uint]bool{}
	for _, c := range contexts {
		if !seen[c.DocumentID] {
			seen[c.DocumentID] = true
			ids = append(ids, c.DocumentID)
		}
	}
	docs, err := s.documents.FindByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	names := make(map[uint]string, len(docs))
	for _, d := range docs {
		names[d.ID] = d.Filename
	}
	return names, nil
}
