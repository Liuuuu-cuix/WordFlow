package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"wordflow/internal/model"
)

// StudyRepository 的查询均绑定本次请求的登录用户。模型不能指定用户、单词或文档 ID。
type StudyRepository struct{ db *gorm.DB }

func NewStudyRepository(db *gorm.DB) *StudyRepository { return &StudyRepository{db} }

type StudyWord struct {
	WordID  uint   `json:"-"`
	Word    string `json:"word"`
	Meaning string `json:"meaning"`
}

type StudySource struct {
	WordID         uint   `json:"-"`
	DocumentID     uint   `json:"document_id"`
	Filename       string `json:"filename"`
	Form           string `json:"form"`
	Sentence       string `json:"sentence"`
	ContextMeaning string `json:"context_meaning"`
}

func (r *StudyRepository) words(ctx context.Context, userID uint) *gorm.DB {
	return r.db.WithContext(ctx).Table("user_words AS uw").
		Select("w.id AS word_id, w.word, w.meaning").
		Joins("JOIN words AS w ON w.id = uw.word_id").
		Where("uw.user_id = ?", userID)
}

// ReviewWords 在 [from, to) 内按最后一次符合反馈条件的时间排序。同一个词只出一次。
func (r *StudyRepository) ReviewWords(ctx context.Context, userID uint, from, to time.Time, feedback []string, limit int) ([]StudyWord, error) {
	var words []StudyWord
	err := r.words(ctx, userID).
		Joins("JOIN review_records AS rr ON rr.user_word_id = uw.id AND rr.user_id = uw.user_id").
		Where("rr.reviewed_at >= ? AND rr.reviewed_at < ? AND rr.feedback IN ?", from, to, feedback).
		Group("w.id, w.word, w.meaning").
		Order("MAX(rr.reviewed_at) DESC, w.id").Limit(limit).Scan(&words).Error
	return words, err
}

func (r *StudyRepository) NotebookWords(ctx context.Context, userID uint, dueAt *time.Time, limit int) ([]StudyWord, error) {
	var words []StudyWord
	q := r.words(ctx, userID)
	if dueAt != nil {
		q = q.Where("uw.next_review_at <= ? AND uw.status <> ?", *dueAt, model.UserWordMastered).
			Order("uw.next_review_at, uw.id")
	} else {
		q = q.Order("uw.created_at DESC, uw.id DESC")
	}
	err := q.Limit(limit).Scan(&words).Error
	return words, err
}

// Sources 一次取回每个词最新的有效原句。手工 JOIN 需要显式排除软删除的文档。
func (r *StudyRepository) Sources(ctx context.Context, userID uint, wordIDs []uint) ([]StudySource, error) {
	if len(wordIDs) == 0 {
		return nil, nil
	}
	db := r.db.WithContext(ctx)
	newest := db.Table("word_contexts AS wc").Select("MAX(wc.id)").
		Joins("JOIN documents AS d ON d.id = wc.document_id AND d.user_id = wc.user_id").
		Where("wc.user_id = ? AND wc.word_id IN ?", userID, wordIDs).
		Where("d.deleted_at IS NULL AND d.status = ?", model.StatusCompleted).
		Where("CHAR_LENGTH(TRIM(wc.sentence)) BETWEEN 1 AND 600").
		Group("wc.word_id")
	var sources []StudySource
	err := db.Table("word_contexts AS wc").
		Select("wc.word_id, wc.document_id, d.filename, wc.form, wc.sentence, wc.context_meaning").
		Joins("JOIN documents AS d ON d.id = wc.document_id").
		Where("wc.id IN (?)", newest).Scan(&sources).Error
	return sources, err
}
