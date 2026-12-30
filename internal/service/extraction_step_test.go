package service

import (
	"context"
	"errors"
	"testing"

	"wordflow/internal/ai"
	"wordflow/internal/model"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
	"wordflow/internal/vocab"
)

type fakeExtractor struct {
	calls    int
	lastText string
	words    []ai.ExtractedWord
	err      error
}

func (f *fakeExtractor) Extract(_ context.Context, text string, candidates []ai.Candidate) ([]ai.ExtractedWord, error) {
	f.calls++
	f.lastText = text
	if f.err != nil {
		return nil, f.err
	}
	var out []ai.ExtractedWord
	for _, c := range candidates {
		for _, w := range f.words {
			if w.Word == c.Lemma {
				out = append(out, w)
			}
		}
	}
	return out, nil
}

type extractionFixture struct {
	step      *ExtractionStep
	contexts  *repository.ContextRepository
	extractor *fakeExtractor
	doc       *model.Document
	improveID uint
	studyID   uint
}

func newExtractionFixture(t *testing.T) extractionFixture {
	t.Helper()
	db := testutil.NewDB(t)
	words := []model.Word{
		{Word: "improve", Level: model.LevelCET4},
		{Word: "study", Level: model.LevelCET4},
		{Word: "considerable", Level: model.LevelCET6},
	}
	for i := range words {
		if err := db.Create(&words[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	doc := &model.Document{UserID: 5, Filename: "a.txt", FileType: "txt", Status: model.StatusProcessing}
	if err := db.Create(doc).Error; err != nil {
		t.Fatal(err)
	}
	extractor := &fakeExtractor{}
	contexts := repository.NewContextRepository(db)
	return extractionFixture{
		step:      NewExtractionStep(contexts, extractor, vocab.NewBank(words)),
		contexts:  contexts,
		extractor: extractor,
		doc:       doc,
		improveID: words[0].ID,
		studyID:   words[1].ID,
	}
}

func TestExtractionStepSavesCandidates(t *testing.T) {
	f := newExtractionFixture(t)
	chunk := model.DocumentChunk{DocumentID: f.doc.ID, UserID: f.doc.UserID, ChunkIndex: 0,
		Content: "The results have improved.\n\nStudies show it is considerable."}
	f.extractor.words = []ai.ExtractedWord{
		{Word: "improve", ContextMeaning: "改善了", Importance: "high", Explanation: "完成时"},
		{Word: "considerable", ContextMeaning: "相当大的", Importance: "medium"},
	}

	if err := f.step.Run(context.Background(), f.doc, []model.DocumentChunk{chunk}); err != nil {
		t.Fatalf("提取步骤应成功: %v", err)
	}

	if f.extractor.calls != 1 {
		t.Fatalf("应调用 1 次 AI 提取，实际 %d 次", f.extractor.calls)
	}
	saved, err := f.contexts.ListForDocument(f.doc.ID)
	if err != nil || len(saved) != 2 {
		t.Fatalf("应保存 2 条候选词汇，实际 %d 条 err=%v", len(saved), err)
	}
	var improve model.WordContext
	for _, c := range saved {
		if c.WordID == f.improveID {
			improve = c
		}
	}
	if improve.Sentence != "The results have improved." || improve.Form != "improved" || improve.UserID != 5 {
		t.Errorf("候选词汇应记录原文句子、文中形式和用户 ID，实际 %+v", improve)
	}
}

func TestExtractionDeduplicatesAcrossChunks(t *testing.T) {
	f := newExtractionFixture(t)
	f.extractor.words = []ai.ExtractedWord{{Word: "improve", Importance: "high"}}
	rows := []model.DocumentChunk{{ID: 101, Content: "We improved."}, {ID: 102, Content: "We improve again."}}
	if err := f.step.Run(t.Context(), f.doc, rows); err != nil {
		t.Fatal(err)
	}
	saved, err := f.contexts.ListForDocument(f.doc.ID)
	if err != nil || len(saved) != 1 || saved[0].ChunkID != 101 {
		t.Fatalf("候选词应保留首次有效语境 %v %v", saved, err)
	}
}

// AI 没有返回某个候选词时，该词不保存；重新处理不会产生重复记录。
func TestExtractionStepIsIdempotent(t *testing.T) {
	f := newExtractionFixture(t)
	chunk := model.DocumentChunk{DocumentID: f.doc.ID, UserID: f.doc.UserID, Content: "Studies show it. The results improved."}
	f.extractor.words = []ai.ExtractedWord{{Word: "study", Importance: "low"}}

	for i := 0; i < 2; i++ {
		if err := f.step.Run(context.Background(), f.doc, []model.DocumentChunk{chunk}); err != nil {
			t.Fatal(err)
		}
	}
	saved, _ := f.contexts.ListForDocument(f.doc.ID)
	if len(saved) != 1 || saved[0].WordID != f.studyID {
		t.Fatalf("重复处理后应只有 1 条 study 的记录，实际 %+v", saved)
	}

	// AI 这次什么都不返回，旧记录应被清掉。
	f.extractor.words = nil
	if err := f.step.Run(context.Background(), f.doc, []model.DocumentChunk{chunk}); err != nil {
		t.Fatal(err)
	}
	saved, _ = f.contexts.ListForDocument(f.doc.ID)
	if len(saved) != 0 {
		t.Fatalf("没有提取结果时不应保留旧记录，实际 %+v", saved)
	}
}

func TestExtractionStepWithoutCandidatesSkipsAI(t *testing.T) {
	f := newExtractionFixture(t)
	chunk := model.DocumentChunk{DocumentID: f.doc.ID, UserID: f.doc.UserID, Content: "Nothing relevant in this line."}
	if err := f.step.Run(context.Background(), f.doc, []model.DocumentChunk{chunk}); err != nil {
		t.Fatal(err)
	}
	if f.extractor.calls != 0 {
		t.Errorf("没有四六级词汇时不应调用 AI，实际调用了 %d 次", f.extractor.calls)
	}
}

func TestExtractionStepPropagatesAIError(t *testing.T) {
	f := newExtractionFixture(t)
	f.extractor.err = errors.New("rate limited")
	chunk := model.DocumentChunk{DocumentID: f.doc.ID, UserID: f.doc.UserID, Content: "The results improved."}
	if err := f.step.Run(context.Background(), f.doc, []model.DocumentChunk{chunk}); err == nil {
		t.Fatal("AI 调用失败时步骤应返回错误，让任务重试")
	}
}
