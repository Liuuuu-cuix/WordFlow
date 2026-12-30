package reading

import (
	"context"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"wordflow/internal/model"
)

const indexVersion = 1

var (
	token        = regexp.MustCompile(`[A-Za-z]+(?:'[A-Za-z]+)?`)
	wordInput    = regexp.MustCompile(`^[A-Za-z]+(?:'[A-Za-z]+)?$`)
	boundary     = regexp.MustCompile(`[.!?]+["')\]”’]*[ \t\r\n]+|\n+`)
	abbreviation = regexp.MustCompile(`(?i)(?:\b(?:mr|ms|mrs|dr|prof|vs|e\.g|i\.e)|\b[A-Z])\.$`)
)

// 保留原词形。只合并词库能确认的屈折变化，不把 -ly、-er 等派生词并入词频。
func (l *Library) lemma(form string) string {
	lower := strings.ToLower(form)
	if _, ok := l.bank.WordID(lower); ok {
		return lower
	}
	for _, suffix := range []string{"ied", "ies", "ing", "ed", "es", "s"} {
		base, ok := strings.CutSuffix(lower, suffix)
		if !ok || len(base) < 2 {
			continue
		}
		variants := []string{base, base + "e"}
		if suffix == "ied" || suffix == "ies" {
			variants = []string{base + "y"}
		}
		if (suffix == "ed" || suffix == "ing") && base[len(base)-1] == base[len(base)-2] {
			variants = append(variants, base[:len(base)-1])
		}
		for _, v := range variants {
			if _, ok := l.bank.WordID(v); ok {
				return v
			}
		}
	}
	return lower
}

// 分句保留最后一段没有标点的文本以及引号，常用缩写和小数点不构成句末。
func split(text string) []string {
	var parts []string
	appendText := func(t string) {
		if t = strings.TrimSpace(t); t != "" {
			parts = append(parts, t)
		}
	}
	from := 0
	for _, pos := range boundary.FindAllStringIndex(text, -1) {
		if text[pos[0]] == '.' && abbreviation.MatchString(text[from:pos[0]+1]) {
			continue
		}
		appendText(text[from:pos[1]])
		from = pos[1]
	}
	appendText(text[from:])
	return parts
}

// Run 在后台上传步骤和旧文档首次查询时复用，文档锁防止重复发布、删除后重建。
func (l *Library) Run(ctx context.Context, doc *model.Document, chunks []model.DocumentChunk) error {
	if len(chunks) == 0 {
		return nil
	}
	return l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked model.Document
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND user_id=?", doc.ID, doc.UserID).First(&locked).Error; err != nil {
			return err
		}
		if locked.ReadingVersion == indexVersion {
			return nil
		}
		// 首次建索引没有旧行。避免并发 Worker 在相同的空索引范围内先删除再插入。
		if locked.ReadingVersion != 0 {
			for _, table := range []any{&model.WordOccurrence{}, &model.Sentence{}} {
				if err := tx.Where("document_id=? AND user_id=?", doc.ID, doc.UserID).Delete(table).Error; err != nil {
					return err
				}
			}
		}
		count, number := 0, 0
		var batch []model.Sentence
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			if err := tx.CreateInBatches(&batch, 100).Error; err != nil {
				return err
			}
			occ := make([]model.WordOccurrence, 0, 500)
			write := func() error {
				if len(occ) == 0 {
					return nil
				}
				if err := tx.CreateInBatches(&occ, 500).Error; err != nil {
					return err
				}
				occ = occ[:0]
				return nil
			}
			for _, s := range batch {
				for _, loc := range token.FindAllStringIndex(s.Text, -1) {
					from, to := loc[0], loc[1]
					if to-from > 128 {
						continue
					}
					form := s.Text[from:to]
					occ = append(occ, model.WordOccurrence{UserID: doc.UserID, DocumentID: doc.ID, SentenceID: s.ID, Start: from, End: to, Form: form, Lemma: l.lemma(form)})
					if len(occ) == cap(occ) {
						if err := write(); err != nil {
							return err
						}
					}
				}
			}
			batch = batch[:0]
			return write()
		}
		for _, chunk := range chunks {
			for _, text := range split(chunk.Content) {
				n := len(token.FindAllStringIndex(text, -1))
				if n == 0 {
					continue
				}
				count += n
				number++
				batch = append(batch, model.Sentence{UserID: doc.UserID, DocumentID: doc.ID, ChunkID: chunk.ID, Number: number, Words: n, Text: text, Pattern: pattern(text)})
				if len(batch) >= 100 {
					if err := flush(); err != nil {
						return err
					}
				}
			}
		}
		if err := flush(); err != nil {
			return err
		}
		return tx.Model(&locked).Updates(map[string]any{"reading_version": indexVersion, "word_count": count}).Error
	})
}
