package reading

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wordflow/internal/model"
	"wordflow/internal/qdrant"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
	"wordflow/internal/vocab"
)

type answerer func(string, string) string

func (a answerer) CompleteJSON(_ context.Context, sys, input string, out any) error {
	return json.Unmarshal([]byte(a(sys, input)), out)
}

type fakeVector struct {
	hits    []qdrant.Hit
	filters []map[string]any
}

func (f *fakeVector) Embed(context.Context, string) ([]float32, error) { return []float32{1, 0}, nil }
func (f *fakeVector) Search(_ context.Context, _ []float32, filter map[string]any, _ int) ([]qdrant.Hit, error) {
	f.filters = append(f.filters, filter)
	return f.hits, nil
}
func (*fakeVector) Upsert(context.Context, []qdrant.Point) error { return nil }
func (*fakeVector) Delete(context.Context, map[string]any) error { return nil }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func call(t *testing.T, l *Library, r Request) *Result {
	t.Helper()
	if r.Scope == "" {
		r.Scope = "all"
	}
	got, err := l.Query(t.Context(), 19, r)
	must(t, err)
	return got
}
func fixture(t *testing.T) (*Library, []model.DocumentChunk) {
	db := testutil.NewDB(t)
	word := model.Word{Word: "address", Level: "cet4"}
	must(t, db.Create(&word).Error)
	v := &fakeVector{}
	l := New(db, vocab.NewBank([]model.Word{word}), nil, v, v, 0.5)
	names, err := filepath.Glob("../../docs/examples/reading/*.txt")
	must(t, err)
	if len(names) != 4 {
		t.Fatal("expected four reading fixtures")
	}
	var chunks []model.DocumentChunk
	for _, name := range names {
		data, err := os.ReadFile(name)
		must(t, err)
		doc := model.Document{UserID: 19, Filename: filepath.Base(name), Status: model.StatusCompleted, FileType: "txt"}
		must(t, db.Create(&doc).Error)
		chunk := model.DocumentChunk{DocumentID: doc.ID, UserID: 19, Content: strings.TrimSpace(string(data))}
		must(t, db.Create(&chunk).Error)
		chunks = append(chunks, chunk)
	}
	return l, chunks
}

func TestIndexAndScope(t *testing.T) {
	l, c := fixture(t)
	got := call(t, l, Request{Action: "word", Word: "Address"})
	if got.Total != 5 || len(got.Frequencies) != 3 || got.Frequencies[0].Words != 44 || got.Frequencies[0].Count != 3 || len(got.Sources) != 5 {
		t.Fatalf("wrong frequency: %+v", got)
	}
	for _, v := range got.Sources {
		if v.Before+v.Form+v.After != v.Text || v.OccurrenceID == 0 || v.ID == 0 || v.Filename == "" {
			t.Fatalf("bad position %+v", v)
		}
	}
	if o := call(t, l, Request{Action: "word", Word: "address", Exact: true}); o.Total != 3 || len(o.Frequencies) != 2 {
		t.Fatal(o)
	}
	ids := []uint{c[0].DocumentID, c[1].DocumentID}
	if o := call(t, l, Request{Action: "word", Word: "addresses", Scope: "selected", Documents: ids}); o.Total != 3 {
		t.Fatal(o)
	}
	for _, r := range []Request{{Scope: "selected"}, {Scope: "all", Documents: ids}, {Scope: "selected", Documents: []uint{ids[0], ids[0]}}, {Scope: "selected", Documents: []uint{ids[0], 9999999}}} {
		r.Action = "word"
		r.Word = "address"
		if _, err := l.Query(t.Context(), 19, r); err == nil {
			t.Fatal("invalid scope accepted")
		}
	}
	if _, err := l.Query(t.Context(), 42, Request{Action: "sentences", Scope: "selected", Documents: ids}); err == nil {
		t.Fatal("foreign data")
	}
	if _, err := l.Query(t.Context(), 19, Request{Action: "syntax", Scope: "selected", Documents: ids, Sentence: got.Sources[0].ID}); err == nil {
		t.Fatal("out-of-scope sentence")
	}
	doc := model.Document{ID: ids[0], UserID: 19}
	must(t, l.Run(t.Context(), &doc, c[:1]))
	if o := call(t, l, Request{Action: "word", Word: "address"}); o.Total != 5 {
		t.Fatal(o)
	}
	_, err := repository.NewDocumentRepository(l.db).DeleteForUser(doc.ID, 19)
	must(t, err)
	if o := call(t, l, Request{Action: "word", Word: "address"}); o.Total != 2 {
		t.Fatal(o)
	}
	for _, table := range []any{&model.WordOccurrence{}, &model.Sentence{}} {
		var n int64
		must(t, l.db.Model(table).Where("document_id=?", doc.ID).Count(&n).Error)
		if n != 0 {
			t.Fatal("deleted evidence remained")
		}
	}
}

func senses(sys, in string) string {
	var x struct{ Contexts map[int]map[string]string }
	_ = json.Unmarshal([]byte(in), &x)
	var rows []senseAnswer
	for i, v := range x.Contexts {
		m := "处理"
		if strings.Contains(v["context"], "the 【address】 of") {
			m = "地址"
		}
		if strings.Contains(v["context"], "【addressed】 parents") {
			m = "向……讲话"
		}
		rows = append(rows, senseAnswer{Ref: i, Sense: m, Clue: "搭配"})
	}
	b, _ := json.Marshal(map[string]any{"items": rows})
	return string(b)
}
func TestSensesAgentAndPractice(t *testing.T) {
	l, c := fixture(t)
	n := 0
	l.ai = answerer(func(sys, in string) string {
		if strings.Contains(sys, "选择一个工具") {
			return `{"tool":"weak","quiz":true,"days":7,"limit":5,"repeat":true,"polysemy":true}`
		}
		n++
		return senses(sys, in)
	})
	for range 2 {
		got := call(t, l, Request{Action: "senses", Word: "address"})
		if got.Analyzed != 5 || len(got.Senses) != 3 || got.Senses[0].Count != 3 {
			t.Fatalf("%+v", got)
		}
	}
	if n != 1 {
		t.Fatal("cached senses recomputed")
	}
	word := model.Word{}
	must(t, l.db.First(&word).Error)
	u := model.UserWord{WordID: word.ID, UserID: 19, Status: "LEARNING", NextReviewAt: time.Now()}
	must(t, l.db.Create(&u).Error)
	var got *Result
	for i := range 2 {
		rr := model.ReviewRecord{UserID: 19, UserWordID: u.ID, ReviewedAt: time.Now().Add(-time.Minute), NextReviewAt: time.Now(), Feedback: model.FeedbackForgot, RequestID: fmt.Sprintf("id-%d", i)}
		must(t, l.db.Create(&rr).Error)
		got = call(t, l, Request{Action: "agent", Question: "近七天反复忘记的多义词换篇练习", Timezone: "Asia/Shanghai"})
		if i == 0 && len(got.Quiz) != 0 {
			t.Fatal("one mistake counted twice")
		}
	}
	if len(got.Quiz) == 0 || len(got.Sources) == 0 || got.Quiz[0].Kind != "sense" {
		t.Fatalf("agent: %+v", got)
	}
	q := got.Quiz[0]
	if q.Source.DocumentID == got.Sources[0].DocumentID {
		t.Fatal("answer leaked into the teaching article")
	}
	in := Answer{Occurrence: q.Source.OccurrenceID, Kind: q.Kind, Value: q.Source.Sense, RequestID: "attempt-0001"}
	for range 2 {
		ok, err := l.Submit(t.Context(), 19, in)
		must(t, err)
		if !ok {
			t.Fatal("valid answer marked wrong")
		}
	}
	if _, err := l.Submit(t.Context(), 50, in); err == nil {
		t.Fatal("foreign attempt")
	}
	var count int64
	must(t, l.db.Model(&model.ReadingAttempt{}).Count(&count).Error)
	if count != 1 {
		t.Fatal("duplicate submission")
	}
	o := call(t, l, Request{Action: "practice", Word: "address", Scope: "selected", Documents: []uint{c[0].DocumentID}})
	if len(o.Quiz) > 0 {
		t.Fatal("single article returned cross-document quiz")
	}
}

func TestStructureAndComparison(t *testing.T) {
	l, c := fixture(t)
	list := call(t, l, Request{Action: "sentences", Document: c[0].DocumentID})
	if len(list.Sources) != 3 {
		t.Fatalf("sentence list %+v", list)
	}
	a := list.Sources[0]
	got := call(t, l, Request{Action: "similar", Sentence: a.ID})
	if len(got.Sources) < 2 || got.Sources[1].DocumentID != c[3].DocumentID {
		t.Fatalf("syntax: %+v", got)
	}
	l.ai = answerer(func(sys, in string) string {
		if strings.Contains(sys, "逐句拆解") {
			return `{"items":[{"ref":1,"subject":"a city","predicate":"must also protect","parts":[{"label":"让步","text":"fabricated"}]},{"ref":2,"subject":"a school","predicate":"must also teach","match":true}]}`
		}
		return `{"items":[{"ref":1,"relation":"参照文章","reason":"A"},{"ref":5,"relation":"主旨相近","reason":"B"},{"ref":8,"relation":"同题异见","reason":"C"},{"ref":9999,"relation":"主旨相近","reason":"invented"}]}`
	})
	got = call(t, l, Request{Action: "similar", Sentence: a.ID})
	if len(got.Sources) != 2 || len(got.Sources[0].Parts) != 2 {
		t.Fatalf("unverified parts %+v", got)
	}
	got = call(t, l, Request{Action: "compare", Scope: "selected", Document: c[0].DocumentID, Documents: []uint{c[0].DocumentID, c[1].DocumentID, c[2].DocumentID}})
	if len(got.Sources) != 3 || got.Sources[1].Title != "主旨相近" || got.Sources[2].Title != "同题异见" {
		t.Fatalf("comparison: %+v", got)
	}
	if len(l.vectors.(*fakeVector).filters) != 0 {
		t.Fatal("direct comparison should read selected documents")
	}
}

func TestExpressionEvidence(t *testing.T) {
	l, c := fixture(t)
	hit := func(user, doc, chunk uint) qdrant.Hit {
		return qdrant.Hit{Score: .85, Payload: map[string]any{"user_id": user, "document_id": doc, "chunk_id": chunk, "content": "foreign text"}}
	}
	v := l.vectors.(*fakeVector)
	v.hits = []qdrant.Hit{hit(42, c[2].DocumentID, c[2].ID), hit(19, c[0].DocumentID, c[0].ID), hit(19, c[1].DocumentID, c[1].ID)}
	l.ai = answerer(func(sys, in string) string {
		if strings.Contains(in, "foreign text") || !strings.Contains(in, "tackle the danger") || strings.Contains(in, "entire cooling budget") {
			t.Fatal("unscoped evidence")
		}
		return `{"items":[{"ref":2,"quote":"tackle","reason":"应对高温"},{"ref":1,"quote":"made up","reason":"bad"}]}`
	})
	got := call(t, l, Request{Action: "word", Word: "address"})
	var id uint
	for _, row := range got.Sources {
		if row.DocumentID == c[0].DocumentID && row.Number == 1 {
			id = row.OccurrenceID
		}
	}
	result := call(t, l, Request{Action: "expressions", Occurrence: id})
	if len(result.Sources) != 2 || result.Sources[1].Title != "tackle" || len(v.filters) != 1 {
		t.Fatalf("%+v", result)
	}
	filters, _ := json.Marshal(v.filters)
	if !strings.Contains(string(filters), "user_id") || !strings.Contains(string(filters), "document_id") {
		t.Fatal("unsafe filter")
	}
	v.hits = nil
	got = call(t, l, Request{Action: "compare", Question: "具体门牌号是什么？"})
	if len(got.Sources) > 0 || got.Message == "" {
		t.Fatal(got)
	}
}

func TestSplitAndPatterns(t *testing.T) {
	parts := split("Dr. Li was here. “She left at 3.5.”\nWithout a period")
	if len(parts) != 3 {
		t.Fatal(parts)
	}
	base := Source{Sentence: model.Sentence{Pattern: pattern("Although trees help, a town that invests in them must also prepare.")}}
	match := Source{Sentence: model.Sentence{Pattern: pattern("Although books help, a teacher who teaches well must explain things.")}}
	noise := Source{Sentence: model.Sentence{Pattern: pattern("We must plant trees.")}}
	if similarity(base, match) <= similarity(base, noise) {
		t.Fatal("structure mismatch")
	}
	a := Source{Sentence: model.Sentence{Text: "It is raining."}}
	if applyAnalysis(&a, analysis{Subject: "They", Predicate: "are"}) {
		t.Fatal("invented syntax")
	}
}

func TestHistoryPaginationAndAutomaticSyntax(t *testing.T) {
	l, c := fixture(t)
	doc := model.Document{UserID: 19, Status: model.StatusCompleted, Filename: "repeated.txt"}
	must(t, l.db.Create(&doc).Error)
	for i := range 2 {
		chunk := model.DocumentChunk{DocumentID: doc.ID, UserID: 19, ChunkIndex: i, Content: strings.Repeat("We address and address the issue. ", 5)}
		must(t, l.db.Create(&chunk).Error)
	}
	q := Request{Scope: "selected", Documents: []uint{doc.ID}, Action: "word", Word: "address"}
	page := call(t, l, q)
	if !page.More || len(page.Sources) != 12 || page.Total != 20 || page.Sources[0].Before == page.Sources[1].Before {
		t.Fatal("missing repeated occurrences")
	}
	q.Offset = 12
	next := call(t, l, q)
	if next.More || len(next.Sources) != 8 || page.Sources[11].OccurrenceID == next.Sources[0].OccurrenceID {
		t.Fatal("lost page boundary")
	}
	// 与 D1 共享关系修饰和情态谓语，但不含用户指定的让步从句。
	noise := "A library that hopes to help local children must also provide books."
	must(t, l.db.Create(&model.Sentence{UserID: 19, DocumentID: doc.ID, Number: 11, Text: noise, Words: 12, Pattern: pattern(noise)}).Error)
	l.ai = answerer(func(sys, in string) string {
		if strings.Contains(sys, "选择一个工具") {
			return `{"tool":"similar","grammar":"concession"}`
		}
		if strings.Contains(in, noise) || !strings.Contains(sys, "让步从句") {
			t.Fatal("grammar constraints lost during comparison")
		}
		return `{"items":[{"ref":1,"subject":"a school","predicate":"must also teach","match":true},{"ref":2,"subject":"a city","predicate":"must also protect","match":true}]}`
	})
	got := call(t, l, Request{Action: "agent", Document: c[3].DocumentID, Question: "比较让步从句"})
	if len(got.Sources) != 2 || got.Sources[1].DocumentID != c[0].DocumentID {
		t.Fatalf("automatic structure: %+v", got)
	}
}
