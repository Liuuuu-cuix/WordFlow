package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"wordflow/internal/ai"
)

func (s *StudyAgent) attachSources(ctx context.Context, uid uint, items []StudyItem) (int, error) {
	ids := make([]uint, len(items))
	byID := make(map[uint]*StudyItem, len(items))
	for i := range items {
		ids[i] = items[i].WordID
		byID[ids[i]] = &items[i]
	}
	sources, err := s.db.Sources(ctx, uid, ids)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, source := range sources {
		item := byID[source.WordID]
		if item == nil || item.Source != nil {
			continue
		}
		form := strings.TrimSpace(source.Form)
		if form == "" {
			form = item.Word
		}
		if form == "" {
			continue
		}
		// 原文实际词形才是答案，如 planted 而非 plant。只替换整词，保留其余标点和大小写。
		match := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(form) + `\b`)
		exact := match.FindString(source.Sentence)
		if exact == "" {
			continue
		}
		source.Form = exact
		item.Source = &source
		item.Question = match.ReplaceAllString(source.Sentence, "____")
		n++
	}
	return n, nil
}

// 题干、出处和标准答案只取自已查到的数据。模型生成的建议在作答后单独展示。
func (r *StudyResult) buildQuiz(a ai.StudyAction) {
	original := len(r.Items)
	questions := make([]StudyItem, 0, original)
	spelling := 0
	for _, item := range r.Items {
		switch {
		case item.Source != nil && a.Mode != "spelling":
			item.Kind = "cloze"
			item.Answer = item.Source.Form
		case a.Mode != "cloze" && strings.TrimSpace(item.Meaning) != "":
			item.Kind = "spelling"
			item.Question = item.Meaning
			item.Answer = item.Word
			spelling++
		default:
			continue
		}
		if tip := strings.TrimSpace(a.Tips[item.Word]); utf8.RuneCountInString(tip) <= 100 {
			item.Tip = tip
		}
		questions = append(questions, item)
	}
	r.Status = "quiz"
	r.Items = questions
	if len(questions) == 0 {
		r.Status = "empty"
		r.Message = "这些单词没有符合题型的原句或释义。可以上传含有这些词的文章，或换一种题型。"
		return
	}
	if spelling > 0 && a.Mode == "auto" {
		r.Message = fmt.Sprintf("%d 个词没有可用原句，已改为释义拼写。", spelling)
	}
	if skipped := original - len(questions); skipped > 0 {
		r.Message += fmt.Sprintf("已跳过 %d 个缺少所需材料的词。", skipped)
	}
}
