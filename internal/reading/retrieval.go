package reading

import (
	"fmt"
	"slices"
	"strings"

	"wordflow/internal/apperr"
	"wordflow/internal/model"
	"wordflow/internal/qdrant"
)

// Qdrant 只提供候选 ID。原文和所属文档必须由 MySQL 复核。
func hitID(v any) uint {
	switch n := v.(type) {
	case float64:
		if n > 0 && n == float64(uint(n)) {
			return uint(n)
		}
	case uint:
		return n
	case uint64:
		return uint(n)
	case int:
		if n > 0 {
			return uint(n)
		}
	}
	return 0
}
func (s *session) search(ids []uint, vec []float32, profiles bool, limit int) ([]qdrant.Hit, error) {
	must := []map[string]any{
		{"key": "user_id", "match": map[string]any{"value": s.uid}},
		{"key": "document_id", "match": map[string]any{"any": ids}},
	}
	filter := map[string]any{}
	if profiles {
		must = append(must, map[string]any{"key": "article_vector", "match": map[string]any{"value": true}})
	} else {
		filter["must_not"] = []map[string]any{{"key": "level", "match": map[string]any{"value": "article"}}}
	}
	filter["must"] = must
	return s.vectors.Search(s.ctx, vec, filter, limit)
}

type candidate struct {
	doc    uint
	chunks []uint
}

func (s *session) retrieve(ids []uint, query string, expressions bool) ([]candidate, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	unavailable := apperr.New(503, "语义检索暂时不可用。可以手动选择文章对读，或使用本地词频与句式检索。")
	if s.embed == nil || s.vectors == nil {
		return nil, unavailable
	}
	if err := s.recheck(); err != nil {
		return nil, err
	}
	vec, err := s.embed.Embed(s.ctx, query)
	if err != nil || len(vec) == 0 {
		return nil, unavailable
	}
	groups := map[uint]*candidate{}
	var order []uint
	add := func(h qdrant.Hit, profile bool) {
		uid, did, cid := hitID(h.Payload["user_id"]), hitID(h.Payload["document_id"]), hitID(h.Payload["chunk_id"])
		if uid != s.uid || !slices.Contains(ids, did) || h.Score < s.minScore || (!profile && cid == 0) {
			return
		}
		if groups[did] == nil {
			groups[did] = &candidate{doc: did}
			order = append(order, did)
		}
		c := groups[did]
		if cid != 0 && len(c.chunks) < 2 && !slices.Contains(c.chunks, cid) {
			c.chunks = append(c.chunks, cid)
		}
	}
	// 新文档先按篇章向量召回，旧文档仍通过原段落索引参加候选。
	if !expressions {
		hits, err := s.search(ids, vec, true, 5)
		if err != nil {
			return nil, unavailable
		}
		for _, h := range hits {
			add(h, true)
		}
	}
	hits, err := s.search(ids, vec, false, 60)
	if err != nil {
		return nil, unavailable
	}
	for _, h := range hits {
		add(h, false)
	}
	var result []candidate
	for _, id := range order[:min(len(order), 6)] {
		c := groups[id]
		if len(c.chunks) == 0 {
			perDoc, err := s.search([]uint{id}, vec, false, 2)
			if err != nil {
				return nil, unavailable
			}
			for _, h := range perDoc {
				if hitID(h.Payload["document_id"]) == id {
					add(h, false)
				}
			}
		}
		if len(c.chunks) > 0 {
			result = append(result, *c)
		}
	}
	s.step("按篇归并语义检索结果，保留 %d 份候选", len(result))
	return result, nil
}

// 短篇保留上下文；长篇优先正文中命中的片段和首尾，引用按真实句序返回。
func (s *session) evidence(c candidate) ([]Source, error) {
	q := s.sources().Where("sentences.document_id=?", c.doc)
	var rows []Source
	if len(c.chunks) > 0 {
		var count int64
		if err := s.db.Model(&model.DocumentChunk{}).Where("user_id=? AND document_id=? AND id IN ?", s.uid, c.doc, c.chunks).Count(&count).Error; err != nil {
			return nil, err
		}
		if count != int64(len(c.chunks)) {
			return nil, nil
		}
	}
	if err := q.Order("sentences.number").Limit(41).Find(&rows).Error; err != nil {
		return nil, err
	}
	total := 0
	for _, r := range rows {
		total += len(r.Text)
	}
	if total <= 5600 && len(rows) <= 40 {
		return rows, nil
	}
	var focus, tail []Source
	if len(c.chunks) > 0 {
		if err := s.sources().Where("sentences.document_id=? AND sentences.chunk_id IN ?", c.doc, c.chunks).Order("sentences.number").Limit(30).Find(&focus).Error; err != nil {
			return nil, err
		}
	}
	if err := s.sources().Where("sentences.document_id=?", c.doc).Order("sentences.number DESC").Limit(6).Find(&tail).Error; err != nil {
		return nil, err
	}
	seen := map[uint]bool{}
	var keep []Source
	total = 0
	for _, r := range append(append(focus, tail...), rows...) {
		if seen[r.ID] || total+len(r.Text) > 5600 {
			continue
		}
		total += len(r.Text)
		keep = append(keep, r)
		seen[r.ID] = true
	}
	slices.SortFunc(keep, func(a, b Source) int { return a.Number - b.Number })
	s.note("长文采用节选，结论仅覆盖所列证据。")
	return keep, nil
}

type finding struct {
	Ref      int    `json:"ref"`
	Relation string `json:"relation"`
	Quote    string `json:"quote"`
	Reason   string `json:"reason"`
}

func (s *session) compare(expressions bool) error {
	ids := slices.Clone(s.ids)
	query := s.req.Question
	var anchor Source
	var docs []candidate
	if expressions {
		if s.req.Occurrence == 0 {
			return apperr.BadRequest("请选中单词的一处用法")
		}
		if err := s.occurrences().Where("o.id=?", s.req.Occurrence).Take(&anchor).Error; err != nil {
			return err
		}
		decorate(&anchor)
		anchor.Title = "目标用法"
		query = anchor.Form + " · " + anchor.Sense + "\n" + anchor.Text
		if len(query) > 4000 {
			return apperr.BadRequest("请选用较短的原句")
		}
		s.out.Sources = append(s.out.Sources, anchor)
		ids = slices.DeleteFunc(ids, func(id uint) bool { return id == anchor.DocumentID })
	} else if s.req.Document != 0 {
		docs = append(docs, candidate{doc: s.req.Document})
		ids = slices.DeleteFunc(ids, func(id uint) bool { return id == s.req.Document })
	}
	direct := !expressions && s.req.Scope == "selected" && len(s.ids) <= 6
	if direct {
		for _, id := range s.req.Documents {
			if id != s.req.Document {
				docs = append(docs, candidate{doc: id})
			}
		}
		s.step("逐篇读取所选资料 · %d 份", len(docs))
	} else {
		if len(ids) == 0 {
			s.note("请再选择一份不同的资料。")
			return nil
		}
		searchText := query
		if len(docs) > 0 {
			var lead []model.Sentence
			if err := s.sentences().Where("document_id=?", s.req.Document).Order("number").Limit(8).Find(&lead).Error; err != nil {
				return err
			}
			for _, v := range lead {
				if len(searchText)+len(v.Text) < 3200 {
					searchText += "\n" + v.Text
				}
			}
		}
		if strings.TrimSpace(searchText) == "" {
			return apperr.BadRequest("请输入主题、问题或选择参照文章")
		}
		found, err := s.retrieve(ids, searchText, expressions)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			s.note("未找到达到相关度要求的其他材料，请换个说法或手动选择文章。")
			return nil
		}
		docs = append(docs, found...)
	}
	type evidence struct {
		Ref  int    `json:"ref"`
		Doc  int    `json:"doc"`
		Text string `json:"text"`
	}
	refs := map[int]Source{}
	passages := []evidence{}
	for i, c := range docs {
		rows, err := s.evidence(c)
		if err != nil {
			return err
		}
		for _, row := range rows {
			id := len(refs) + 1
			refs[id] = row
			passages = append(passages, evidence{id, i + 1, row.Text})
		}
	}
	if len(refs) == 0 {
		s.note("所选范围内缺少可引用的原文。")
		return nil
	}
	if !expressions && query == "" {
		query = "对比各篇文章的主题、主要主张与不同取舍，逐篇引用原文。"
	}
	prompt := `请按提问逐篇比较文章，区分话题、作者主张和论据。若提供参照文章，以它为基准，列出观点相近及同题但主张不同的文章。单篇时可直接回答问题。每项必须给出支持结论的原句编号 ref，relation 取“参照文章”“主旨相近”“同题异见”“相关论据”之一，reason 用中文解释具体主张和依据，引用以 ref 为准。每篇最多两项，不得把转述当作作者立场。无依据或答非所问时 items 为空。`
	input := map[string]any{"question": query, "passages": passages, "has_reference": s.req.Document != 0}
	if expressions {
		input["target"] = anchor.Before + "【" + anchor.Form + "】" + anchor.After
		prompt = `查找其他文章中与【】内单词在当前语境下含义相近、但用词不同的表达。只给确切近义用法。仅话题相近、原词及其屈折变化均排除。quote 必须逐字复制候选原句中的连续英文近义表达。reason 用中文解释替换条件、语气或搭配异同。找不到返回空 items。`
	}
	var res struct {
		Items []finding `json:"items"`
	}
	if err := s.ask(prompt+`只返回 {"items":[{"ref":1,"relation":"","quote":"","reason":""}]}，ref 为输入 passage 中的句子编号，不是文章编号。`, input, &res); err != nil {
		return err
	}
	used := map[int]bool{}
	coverage := map[uint]int{}
	for _, a := range res.Items {
		v, ok := refs[a.Ref]
		if !ok || used[a.Ref] || coverage[v.DocumentID] >= 2 || strings.TrimSpace(a.Reason) == "" {
			continue
		}
		if expressions {
			quote := strings.TrimSpace(a.Quote)
			if quote == "" || !strings.Contains(v.Text, quote) || len(quote) > 300 {
				continue
			}
			repeated := false
			for _, form := range token.FindAllString(quote, -1) {
				if s.lemma(form) == anchor.Lemma {
					repeated = true
				}
			}
			if repeated {
				continue
			}
			v.Title = quote
		} else {
			v.Title = "相关论据"
			if slices.Contains([]string{"主旨相近", "同题异见"}, a.Relation) {
				v.Title = a.Relation
			}
			if v.DocumentID == s.req.Document {
				v.Title = "参照文章"
			}
		}
		v.Note = a.Reason
		used[a.Ref] = true
		coverage[v.DocumentID]++
		s.out.Sources = append(s.out.Sources, v)
	}
	if len(coverage) == 0 {
		s.note("资料中没有足够的原文依据。")
	}
	if direct && len(coverage) < len(docs) {
		s.note(fmt.Sprintf("所选 %d 份资料中有 %d 份没有可核对的相关结论。", len(docs), len(docs)-len(coverage)))
	}
	s.step("已核对 %d 条引用，来自 %d 份资料", len(used), len(coverage))
	return nil
}
