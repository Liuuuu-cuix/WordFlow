package reading

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
)

type SenseCount struct {
	Sense string `json:"sense"`
	Count int    `json:"count"`
}

func (s *session) wordFilter() (string, string, error) {
	word := strings.ToLower(s.req.Word)
	if !wordInput.MatchString(word) || len(word) > 128 {
		return "", "", apperr.BadRequest("请输入一个英文单词")
	}
	if s.req.Exact {
		return "o.form = ?", word, nil
	}
	return "o.lemma = ?", s.lemma(word), nil
}

const pageSize = 12

func (s *session) words(analyze bool) error {
	cond, word, err := s.wordFilter()
	if err != nil {
		return err
	}
	s.out.Word = word
	q := func() *gorm.DB {
		return s.db.Table("word_occurrences AS o").Joins("JOIN documents d ON d.id=o.document_id AND d.user_id=o.user_id").
			Where("o.user_id=? AND o.document_id IN ? AND d.deleted_at IS NULL AND d.status=?", s.uid, s.ids, model.StatusCompleted).Where(cond, word)
	}
	if err := q().Select("o.document_id, d.filename, d.word_count AS words, COUNT(*) AS count").
		Group("o.document_id, d.filename, d.word_count").Order("count DESC, o.document_id DESC").Scan(&s.out.Frequencies).Error; err != nil {
		return err
	}
	for _, f := range s.out.Frequencies {
		s.out.Total += f.Count
	}
	s.step("%s 在 %d 份资料中共出现 %d 次", word, len(s.out.Frequencies), s.out.Total)
	if s.out.Total == 0 {
		s.note("没有匹配的原句。可尝试其他词形或修改范围。")
		return nil
	}
	// 同一篇文章有很多次时，第一页也能覆盖多篇。
	ranked := q().Select("o.id, ROW_NUMBER() OVER(PARTITION BY o.document_id ORDER BY o.id) AS pos, o.document_id")
	if err := s.occurrences().Joins("JOIN (?) ranked ON ranked.id=o.id", ranked).
		Order("ranked.pos, ranked.document_id DESC").Limit(pageSize).Offset(s.req.Offset).Find(&s.out.Sources).Error; err != nil {
		return err
	}
	s.out.More = s.req.Offset+len(s.out.Sources) < s.out.Total
	for i := range s.out.Sources {
		decorate(&s.out.Sources[i])
	}
	if analyze {
		if err := s.annotate(s.out.Sources); err != nil {
			return err
		}
	}
	if err := q().Where("o.sense<>''").Select("o.sense, COUNT(*) AS count").Group("o.sense").Order("count DESC, o.sense").Scan(&s.out.Senses).Error; err != nil {
		return err
	}
	for _, g := range s.out.Senses {
		s.out.Analyzed += g.Count
	}
	if analyze {
		s.step("已辨析 %d/%d 处用法", s.out.Analyzed, s.out.Total)
		if s.out.Analyzed < s.out.Total {
			s.note("义项分布仅计入已辨析的位置。未分析或语境不明确的用法保留原句。")
		}
	}
	return nil
}

type senseAnswer struct {
	Ref   int    `json:"ref"`
	Sense string `json:"sense"`
	Clue  string `json:"clue"`
}

// 词义按出现位置缓存。上下文及示例义项只来自本次范围，引用编号仅限本批。
func (s *session) annotate(rows []Source) error {
	for start := 0; start < len(rows); start += pageSize {
		batch := rows[start:min(start+pageSize, len(rows))]
		refs := map[int]map[string]string{}
		hints := map[string][]string{}
		for i, v := range batch {
			if v.Sense != "" {
				hints[v.Lemma] = append(hints[v.Lemma], v.Sense)
				continue
			}
			if len(v.Text) > 3500 || v.Before+v.Form+v.After != v.Text {
				continue
			}
			refs[i+1] = map[string]string{"word": v.Lemma, "context": v.Before + "【" + v.Form + "】" + v.After}
		}
		if len(refs) == 0 {
			continue
		}
		lemmas := []string{}
		for _, v := range refs {
			if !slices.Contains(lemmas, v["word"]) {
				lemmas = append(lemmas, v["word"])
			}
		}
		var learned []struct{ Lemma, Sense string }
		if err := s.db.Model(&model.WordOccurrence{}).Distinct("lemma", "sense").Where("user_id=? AND document_id IN ? AND lemma IN ? AND sense<>''", s.uid, s.ids, lemmas).Limit(60).Find(&learned).Error; err != nil {
			return err
		}
		for _, v := range learned {
			hints[v.Lemma] = append(hints[v.Lemma], v.Sense)
		}
		var result struct {
			Items []senseAnswer `json:"items"`
		}
		err := s.ask(`判定【】中单词在每个位置的实际含义。相同词义必须使用完全一致的简短中文标签，优先沿用 hints 中已有的匹配义项，不按整句主题归并。无法判断时 sense 为空。clue 用中文说明词性和搭配线索。只返回 {"items":[{"ref":1,"sense":"处理","clue":"动词，宾语是问题"}]}，不要复制示例。`, map[string]any{"contexts": refs, "hints": hints}, &result)
		if err != nil {
			return err
		}
		if err := s.db.Transaction(func(tx *gorm.DB) error {
			for _, a := range result.Items {
				a.Sense = strings.TrimSpace(a.Sense)
				if _, ok := refs[a.Ref]; !ok || a.Sense == "" || a.Sense == "待确认" || utf8.RuneCountInString(a.Sense) > 80 || utf8.RuneCountInString(a.Clue) > 200 {
					continue
				}
				delete(refs, a.Ref)
				v := &batch[a.Ref-1]
				wr := tx.Model(&model.WordOccurrence{}).Where("id=? AND user_id=? AND document_id=? AND sense=''", v.OccurrenceID, s.uid, v.DocumentID).
					Updates(map[string]any{"sense": a.Sense, "clue": a.Clue})
				if wr.Error != nil {
					return wr.Error
				}
				if wr.RowsAffected == 0 {
					var actual model.WordOccurrence
					if err := tx.Where("user_id=? AND id=?", s.uid, v.OccurrenceID).First(&actual).Error; err != nil {
						return err
					}
					v.Sense, v.Clue = actual.Sense, actual.Clue
				} else {
					v.Sense, v.Clue = a.Sense, a.Clue
				}
			}
			return nil
		}); err != nil {
			return fmt.Errorf("保存义项: %w", err)
		}
	}
	return nil
}
