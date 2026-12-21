package service

import (
	"context"
	"testing"

	"wordflow/internal/model"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

// 删除文档时清理数据库记录、磁盘文件，并删除向量。
func TestDeleteDocumentCleansVectors(t *testing.T) {
	db := testutil.NewDB(t)
	docs := repository.NewDocumentRepository(db)
	store := &fakeVectorStore{}
	svc := NewDocumentService(docs, UploadSettings{Dir: t.TempDir(), MaxSizeBytes: 1 << 20}, nil, store)

	doc := &model.Document{UserID: 3, Filename: "a.txt", FileType: "txt", Status: model.StatusCompleted}
	if err := docs.CreateWithTask(doc); err != nil {
		t.Fatal(err)
	}

	if err := svc.Delete(context.Background(), 3, doc.ID); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 {
		t.Fatalf("删除文档应触发 1 次向量清理，实际 %d 次", len(store.deleted))
	}
	// 文档记录应已被删除
	if _, err := docs.FindForUser(doc.ID, 3); err == nil {
		t.Fatal("删除后文档应不存在")
	}
}
