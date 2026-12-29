package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	"wordflow/internal/model"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

type fixture struct {
	db     *gorm.DB
	docs   *repository.DocumentRepository
	tasks  *repository.TaskRepository
	chunks *repository.ChunkRepository
	dir    string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := testutil.NewDB(t)
	return fixture{
		db:     db,
		docs:   repository.NewDocumentRepository(db),
		tasks:  repository.NewTaskRepository(db),
		chunks: repository.NewChunkRepository(db),
		dir:    t.TempDir(),
	}
}

// createDocument 写入文件并创建文档记录与待处理任务。
func (f fixture) createDocument(t *testing.T, name, content string) *model.Document {
	t.Helper()
	path := filepath.Join(f.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := &model.Document{UserID: 1, Filename: name, StoragePath: path, FileType: "txt", Status: model.StatusPending}
	if err := f.docs.CreateWithTask(doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func (f fixture) loadTask(t *testing.T, documentID uint) model.DocumentTask {
	t.Helper()
	var task model.DocumentTask
	if err := f.db.Where("document_id = ?", documentID).First(&task).Error; err != nil {
		t.Fatal(err)
	}
	return task
}

// fakeProcessor 按预设返回结果，并记录被调用的任务 ID。
type fakeProcessor struct {
	calls []uint
	err   error
}

func (p *fakeProcessor) Process(_ context.Context, taskID uint) error {
	p.calls = append(p.calls, taskID)
	return p.err
}

func TestPollCompletesPendingTask(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "a.txt", "The results have improved.\n\nSecond paragraph.")

	w := New(f.tasks, NewDocumentProcessor(f.tasks, f.docs, f.chunks, nil), nil)
	w.Poll(context.Background())
	w.wg.Wait()

	task := f.loadTask(t, doc.ID)
	if task.Status != model.StatusCompleted {
		t.Fatalf("任务应完成，实际状态 %s，原因: %s", task.Status, task.ErrorMessage)
	}
	if task.Attempts != 1 {
		t.Errorf("成功处理一次后 attempts 应为 1，实际 %d", task.Attempts)
	}
	saved, err := f.docs.FindForUser(doc.ID, 1)
	if err != nil || saved.Status != model.StatusCompleted {
		t.Fatalf("文档状态应完成，实际 %+v err=%v", saved, err)
	}
	chunks, err := f.chunks.ListForDocument(doc.ID)
	if err != nil || len(chunks) != 1 {
		t.Fatalf("应保存 1 个文本块，实际 %d 个 err=%v", len(chunks), err)
	}
	if chunks[0].Content != "The results have improved.\n\nSecond paragraph." {
		t.Errorf("文本块内容不符: %q", chunks[0].Content)
	}
}

func TestRetryReusesSavedChunkIDs(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "retry.txt", "First part.\n\nSecond part.")
	var attempts [][]model.DocumentChunk
	step := StepFunc(func(_ context.Context, _ *model.Document, chunks []model.DocumentChunk) error {
		attempts = append(attempts, chunks)
		if len(attempts) == 1 {
			return errors.New("向量已写入，回填失败")
		}
		return nil
	})
	processor := NewDocumentProcessor(f.tasks, f.docs, f.chunks, []Step{step})
	processor.maxChunkChars = 12
	w := New(f.tasks, processor, nil)
	w.Poll(context.Background())
	w.WaitIdle()
	// 模拟原文件不可用，确认重试直接读取已保存的块。
	if err := os.Remove(doc.StoragePath); err != nil {
		t.Fatal(err)
	}
	w.Poll(context.Background())
	w.WaitIdle()

	if task := f.loadTask(t, doc.ID); task.Status != model.StatusCompleted || task.Attempts != 2 {
		t.Fatalf("重试后应完成，实际: %+v", task)
	}
	if len(attempts) != 2 || len(attempts[0]) != 2 || len(attempts[1]) != 2 {
		t.Fatalf("两次处理都应收到两个文本块，实际: %+v", attempts)
	}
	for i, first := range attempts[0] {
		retry := attempts[1][i]
		if first.ID == 0 || retry.ID != first.ID || retry.Content != first.Content {
			t.Fatalf("重试应复用原文本块，首次 %+v，重试 %+v", first, retry)
		}
	}
}

// 同一任务不会被处理两次：第二次轮询时它已不是 pending。
func TestPollDoesNotProcessTwice(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "a2.txt", "Some text.")
	proc := &fakeProcessor{}

	w := New(f.tasks, proc, nil)
	w.Poll(context.Background())
	w.wg.Wait()
	w.Poll(context.Background())
	w.wg.Wait()

	if len(proc.calls) != 1 {
		t.Fatalf("任务只应被处理 1 次，实际 %d 次", len(proc.calls))
	}
	// fakeProcessor 不会更新状态，任务会停留在 processing。
	if task := f.loadTask(t, doc.ID); task.Status != model.StatusProcessing {
		t.Errorf("任务状态应保持 processing，实际 %s", task.Status)
	}
}

func TestPollRetriesThenFails(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "b.txt", "Some text here.")
	proc := &fakeProcessor{err: errors.New("llm unavailable")}

	w := New(f.tasks, proc, nil)
	for i := 0; i < 5; i++ {
		w.Poll(context.Background())
		w.wg.Wait()
	}

	if len(proc.calls) != w.maxAttempts {
		t.Fatalf("最多应尝试 %d 次，实际 %d 次", w.maxAttempts, len(proc.calls))
	}
	task := f.loadTask(t, doc.ID)
	if task.Status != model.StatusFailed || task.Attempts != w.maxAttempts || !strings.Contains(task.ErrorMessage, "llm unavailable") {
		t.Errorf("任务应最终失败并记录原因，实际: %+v", task)
	}
	saved, _ := f.docs.FindForUser(doc.ID, 1)
	if saved.Status != model.StatusFailed {
		t.Errorf("文档状态应为 failed，实际 %s", saved.Status)
	}
}

func TestPermanentErrorFailsImmediately(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "c.txt", "x")
	// 模拟磁盘上的文件变成非 UTF-8 内容。
	if err := os.WriteFile(doc.StoragePath, []byte("\xc4\xe3\xba\xc3"), 0o644); err != nil {
		t.Fatal(err)
	}

	w := New(f.tasks, NewDocumentProcessor(f.tasks, f.docs, f.chunks, nil), nil)
	w.Poll(context.Background())
	w.wg.Wait()

	task := f.loadTask(t, doc.ID)
	if task.Status != model.StatusFailed || task.Attempts != 1 {
		t.Errorf("文件内容错误不应重试，应直接失败，实际: %+v", task)
	}
}

// 服务重启后，卡在 processing 的任务应被重新排队；已删除文档的任务不应再被处理。
func TestRequeueStuckSkipsDeletedDocuments(t *testing.T) {
	f := newFixture(t)
	doc := f.createDocument(t, "d.txt", "text")
	deleted := f.createDocument(t, "e.txt", "text")
	if err := f.db.Model(&model.DocumentTask{}).
		Where("document_id IN ?", []uint{doc.ID, deleted.ID}).
		Update("status", model.StatusProcessing).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.docs.DeleteForUser(deleted.ID, 1); err != nil {
		t.Fatal(err)
	}

	if err := f.tasks.RequeueStuck(); err != nil {
		t.Fatal(err)
	}
	pending, err := f.tasks.FindPending(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].DocumentID != doc.ID {
		t.Fatalf("应只找回 1 个未删除文档的任务，实际 %+v", pending)
	}
}

func TestTruncateMessageKeepsChineseIntact(t *testing.T) {
	msg := TruncateMessage(strings.Repeat("错", 600))
	if runes := []rune(msg); len(runes) != 500 {
		t.Errorf("应截断为 500 个字符，实际 %d", len(runes))
	}
}
