package reading

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"wordflow/internal/apperr"
	"wordflow/internal/model"
)

// 规划器只选任务和参数。文档、来源以及用户身份均由已授权的 session 约束。
type plan struct {
	Tool     string `json:"tool"`
	Word     string `json:"word"`
	Days     int    `json:"days"`
	Limit    int    `json:"limit"`
	Quiz     bool   `json:"quiz"`
	Repeat   bool   `json:"repeat"`
	Polysemy bool   `json:"polysemy"`
	Grammar  string `json:"grammar"`
}

func (s *session) agent() error {
	r := s.req
	p := plan{Tool: r.Action, Word: r.Word, Limit: 5, Days: 7, Quiz: true}
	if r.Action == "agent" {
		if r.Question == "" {
			return apperr.BadRequest("请输入学习目标")
		}
		p = plan{}
		if err := s.ask(`按学习目标选择一个工具，限定当前资料范围，不执行任何写操作。输出 {"tool":"weak","word":"","days":7,"limit":5,"quiz":true,"repeat":false,"polysemy":false}。tool 仅可为 weak(最近忘记或模糊、跨篇高频薄弱词)，practice(指定一个单词的跨篇语境辨析或练习，word 必填)，frequency(指定词频)，compare(对比主题、观点或跨篇提问)，similar(查找长难句、跨篇相似句式或语法结构对比，无需事先选句)，expressions(已选词在其他文章的近义表达)，unsupported。若用户要求特定语法，在 grammar 填 concession、relative、conditional、participle、passive 之一，没有指定就空字符串。仅在用户需要练习、测试、出题时 quiz=true。仅明确反复忘记时 repeat=true。仅明确要求不同义项时 polysemy=true。days 只支持今天1、近7或30天，默认7；limit 为题目数量 1–10，默认5。不要将材料范围外的问题转换为其他任务。`, map[string]any{"goal": r.Question, "has_sentence": r.Sentence != 0, "has_occurrence": r.Occurrence != 0}, &p); err != nil {
			return err
		}
		if p.Limit == 0 {
			p.Limit = 5
		}
		if p.Days == 0 {
			p.Days = 7
		}
		if p.Limit < 1 || p.Limit > 10 || !slices.Contains([]int{1, 7, 30}, p.Days) {
			return apperr.BadRequest("请使用今天、近 7 天或近 30 天，题数为 1–10")
		}
		s.step("根据学习目标选择工具")
	}
	switch p.Tool {
	case "frequency":
		s.req.Word = p.Word
		s.out.Action = "word"
		return s.words(false)
	case "compare":
		s.out.Action = "compare"
		return s.compare(false)
	case "similar":
		focus, ok := grammarTargets[p.Grammar]
		if !ok {
			return apperr.BadRequest("请选择让步、定语、条件、非谓语或被动结构")
		}
		if r.Sentence == 0 {
			// 模型只可请求结构种类，由服务端在可见资料中选择跨篇可比的原句。
			var best model.Sentence
			q := s.sentences().Where("pattern<>0 AND words>=10 AND LENGTH(text)<=2000")
			if focus.mask != 0 {
				q = q.Where("(pattern & ?)<>0", focus.mask)
			}
			if r.Document != 0 {
				q = q.Where("document_id=?", r.Document)
			}
			err := q.Order("BIT_COUNT(pattern) DESC, words DESC, id").Take(&best).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				s.note("没有符合要求的长难句。")
				return nil
			}
			if err != nil {
				return err
			}
			s.req.Sentence = best.ID
			s.step("按结构标签选取第 %d 句作为对比起点", best.Number)
		}
		s.out.Action = "similar"
		return s.syntax(true, focus)
	case "expressions":
		if r.Occurrence == 0 {
			s.note("请先查词，再从对应原句中选择「其他说法」。")
			return nil
		}
		s.out.Action = "expressions"
		return s.compare(true)
	case "practice", "weak":
	default:
		s.note("可以查词频、比较观点、辨析指定词，或用近期薄弱词出题。")
		return nil
	}
	var words []string
	if p.Tool == "weak" {
		var err error
		words, err = s.weak(p)
		if err != nil {
			return err
		}
		if len(words) == 0 {
			s.note("当前范围没有符合条件且在多篇资料中出现的薄弱词。可以改为指定单词练习。")
			return nil
		}
	} else {
		s.req.Word = p.Word
		_, w, err := s.wordFilter()
		if err != nil {
			return err
		}
		words = []string{w}
		s.out.Word = w
		if r.Occurrence != 0 {
			var origin Source
			if err := s.occurrences().Where("o.id=? AND o.lemma=?", r.Occurrence, s.lemma(w)).Take(&origin).Error; err != nil {
				return err
			}
			if len(origin.Text) > 1200 || (r.Exact && !strings.EqualFold(origin.Form, w)) {
				return apperr.BadRequest("请重新选择适合练习的词形和原句")
			}
		}
		if !p.Quiz {
			s.out.Action = "senses"
			return s.words(true)
		}
	}
	batches := make([][]Source, 0, len(words))
	var pending []Source
	for _, w := range words {
		rows, err := s.alternatives(w)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		batches = append(batches, rows)
		pending = append(pending, rows...)
	}
	if len(pending) == 0 {
		s.note("没有可用于练习的原句。")
		return nil
	}
	s.step("找到 %d 个词的 %d 条语境，优先选择不同文章与未练原句", len(batches), len(pending))
	// 快捷换篇练习可直接用缓存或填空，不强制解释。综合任务才按需批量判义。
	if r.Action != "practice" {
		if err := s.annotate(pending); err != nil {
			var e *apperr.Error
			if !errors.As(err, &e) || e.Status != 502 {
				return err
			}
			s.note("辨义服务暂时不可用，使用已保存的义项及原文。")
		}
	}
	var queues [][]Quiz
	var examples []Source
	for _, batch := range batches {
		rows := pending[:len(batch)]
		pending = pending[len(batch):]
		options := []string{}
		for _, v := range rows {
			if v.Sense != "" && !slices.Contains(options, v.Sense) {
				options = append(options, v.Sense)
			}
		}
		if p.Polysemy && len(options) < 2 {
			continue
		}
		// 至少保留一篇讲解，优先把另一篇未练过的句子作为测试。出题不复用同句。
		teaching := rows[len(rows)-1]
		if s.req.Occurrence != 0 {
			for _, v := range rows {
				if v.OccurrenceID == s.req.Occurrence {
					teaching = v
					break
				}
			}
		}
		examples = append(examples, teaching)
		// 展示同篇的其他义项，但整篇都不进入练习。不同篇的答案留到提交后展示。
		if p.Quiz {
			shown := map[string]bool{teaching.Sense: true}
			for _, v := range rows {
				if v.DocumentID == teaching.DocumentID && v.Sense != "" && !shown[v.Sense] {
					examples = append(examples, v)
					shown[v.Sense] = true
				}
			}
		}
		var questions []Quiz
		seen := map[uint]bool{}
		for _, v := range rows {
			if v.DocumentID == teaching.DocumentID || v.Text == teaching.Text || seen[v.ID] || !p.Quiz {
				if !p.Quiz && v.ID != teaching.ID {
					examples = append(examples, v)
				}
				continue
			}
			if p.Polysemy && v.Sense == "" {
				continue
			}
			q := Quiz{Source: v, Kind: "cloze", Question: v.Before + "____" + v.After}
			if len(options) > 1 && v.Sense != "" {
				q.Kind = "sense"
				q.Question = v.Text
				q.Options = slices.Clone(options)
				rand.Shuffle(len(q.Options), func(i, j int) { q.Options[i], q.Options[j] = q.Options[j], q.Options[i] })
			} else if containsForm(v.Before, v.Form) || containsForm(v.After, v.Form) {
				continue
			}
			questions = append(questions, q)
			seen[v.ID] = true
		}
		queues = append(queues, questions)
	}
	s.out.Sources = examples
	s.step("按原句核对词形及义项，保留 %d 条讲解", len(examples))
	if !p.Quiz {
		if len(examples) == 0 {
			s.note("没有足够的不同义项可供对比。")
		}
		return nil
	}
	used := map[uint]bool{}
	for _, v := range examples {
		used[v.ID] = true
	}
	for round := 0; round < 12 && len(s.out.Quiz) < p.Limit; round++ {
		for _, qs := range queues {
			if round >= len(qs) || len(s.out.Quiz) >= p.Limit {
				continue
			}
			q := qs[round]
			if used[q.Source.ID] {
				continue
			}
			used[q.Source.ID] = true
			s.out.Quiz = append(s.out.Quiz, q)
		}
	}
	s.step("从讲解以外的文章生成 %d 道练习", len(s.out.Quiz))
	if len(s.out.Quiz) == 0 {
		s.note("缺少可用的另一篇原句或不同义项，未生成练习。")
	} else if r.Action != "practice" && len(s.out.Quiz) < p.Limit {
		s.note(fmt.Sprintf("符合条件的原句只够生成 %d 题。", len(s.out.Quiz)))
	}
	return nil
}
func containsForm(text, form string) bool {
	for _, t := range token.FindAllString(text, -1) {
		if strings.EqualFold(t, form) {
			return true
		}
	}
	return false
}

func (s *session) weak(p plan) ([]string, error) {
	loc := time.Local
	if s.req.Timezone != "" {
		var err error
		loc, err = time.LoadLocation(s.req.Timezone)
		if err != nil {
			return nil, apperr.BadRequest("时区无效")
		}
	}
	now := time.Now().In(loc)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1-p.Days)
	feedback := []string{model.FeedbackForgot, model.FeedbackVague}
	needed := 1
	if p.Repeat {
		feedback = feedback[:1]
		needed = 2
	}
	reviews := s.db.Table("review_records AS r").Joins("JOIN user_words u ON u.id=r.user_word_id AND u.user_id=r.user_id").
		Joins("JOIN words w ON w.id=u.word_id").Where("r.user_id=? AND r.feedback IN ? AND r.reviewed_at>=? AND r.reviewed_at<=?", s.uid, feedback, from, now).
		Select("w.word AS word, COUNT(*) AS mistakes").Group("w.word").Having("COUNT(*)>=?", needed)
	var words []string
	err := s.db.Table("word_occurrences AS o").Joins("JOIN (?) AS weak ON weak.word=o.lemma", reviews).
		Where("o.user_id=? AND o.document_id IN ?", s.uid, s.ids).Group("o.lemma").Having("COUNT(DISTINCT o.document_id)>=2").
		Order("MAX(weak.mistakes) DESC, COUNT(DISTINCT o.document_id) DESC, COUNT(*) DESC, o.lemma").Limit(p.Limit).Pluck("o.lemma", &words).Error
	s.step("近 %d 天 · %d 个跨篇薄弱词", p.Days, len(words))
	return words, err
}

func (s *session) alternatives(word string) ([]Source, error) {
	col := "o.lemma"
	if s.req.Exact {
		col = "o.form"
	}
	scores := s.db.Model(&model.ReadingAttempt{}).Where("user_id=?", s.uid).Select("occurrence_id, COUNT(*) AS seen").Group("occurrence_id")
	ranked := s.db.Table("word_occurrences AS o").Joins("LEFT JOIN (?) AS a ON a.occurrence_id=o.id", scores).
		Where("o.user_id=? AND o.document_id IN ?", s.uid, s.ids).Where(col+"=?", word).
		Select("o.id, COALESCE(a.seen,0) AS seen, ROW_NUMBER() OVER (PARTITION BY o.document_id ORDER BY COALESCE(a.seen,0),o.id) AS pos")
	var rows []Source
	limit := 12
	if s.req.Action != "practice" && s.out.Word == "" {
		limit = 4
	}
	err := s.occurrences().Joins("JOIN (?) AS ranker ON ranker.id=o.id", ranked).Where("LENGTH(sentences.text)<=1200").
		Order(fmt.Sprintf("(o.id=%d) DESC, ranker.pos, ranker.seen, o.id", s.req.Occurrence)).Limit(limit).Find(&rows).Error
	for i := range rows {
		decorate(&rows[i])
	}
	return rows, err
}

type Answer struct {
	Occurrence uint   `json:"occurrence_id"`
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	RequestID  string `json:"request_id"`
}

func (l *Library) Submit(ctx context.Context, uid uint, in Answer) (bool, error) {
	if in.Occurrence == 0 || !slices.Contains([]string{"cloze", "sense"}, in.Kind) || strings.TrimSpace(in.Value) == "" || len(in.Value) > 400 || len(in.RequestID) < 8 || len(in.RequestID) > 64 {
		return false, apperr.BadRequest("请提交有效答案")
	}
	var correct bool
	err := l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o model.WordOccurrence
		if err := tx.Where("id=? AND user_id=?", in.Occurrence, uid).First(&o).Error; err != nil {
			return err
		}
		var doc model.Document
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND user_id=? AND status=?", o.DocumentID, uid, model.StatusCompleted).First(&doc).Error; err != nil {
			return err
		}
		correct = strings.EqualFold(strings.TrimSpace(in.Value), o.Form)
		if in.Kind == "sense" {
			correct = o.Sense != "" && in.Value == o.Sense
		}
		row := model.ReadingAttempt{UserID: uid, RequestID: in.RequestID, DocumentID: o.DocumentID, OccurrenceID: o.ID, Kind: in.Kind, Sense: o.Sense, Correct: correct}
		if err := tx.Create(&row).Error; err != nil {
			if !errors.Is(err, gorm.ErrDuplicatedKey) {
				return err
			}
			var saved model.ReadingAttempt
			if err := tx.Where("user_id=? AND request_id=?", uid, in.RequestID).First(&saved).Error; err != nil {
				return err
			}
			if saved.OccurrenceID != o.ID || saved.Kind != in.Kind {
				return apperr.Conflict("提交标识已被其他题目使用")
			}
			correct = saved.Correct
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, apperr.NotFound("该原句已不可用")
	}
	return correct, err
}
