package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// 处理失败的文档可以重新排队：失败 → 重试 → 修复文件 → 处理成功。
func TestDocumentRetryAfterFailure(t *testing.T) {
	application, uploadDir := testAppWithDir(t)
	r := application.Engine
	user := registerAndLogin(t, r, "retry_user")

	w, env := doUpload(r, "retry.txt", "Valid english text.", user)
	if w.Code != http.StatusOK {
		t.Fatalf("上传应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var doc documentJSON
	if err := json.Unmarshal(env.Data, &doc); err != nil {
		t.Fatal(err)
	}

	// 还没失败时不能重试。
	path := "/api/v1/documents/" + strconv.FormatUint(uint64(doc.ID), 10)
	if w, _ = doJSON(r, http.MethodPost, path+"/retry", nil, user); w.Code != http.StatusConflict {
		t.Fatalf("处理中的文档重试应返回 409，实际 %d", w.Code)
	}

	// 把磁盘上的文件改成无法解析的内容，让任务失败。
	files, err := filepath.Glob(filepath.Join(uploadDir, "*", "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("应只有一个已保存的上传文件，实际 %v err=%v", files, err)
	}
	if err := os.WriteFile(files[0], []byte("\xc4\xe3\xba\xc3"), 0o644); err != nil {
		t.Fatal(err)
	}

	application.Worker.Poll(context.Background())
	application.Worker.WaitIdle()

	type statusJSON struct {
		Status       string `json:"status"`
		ErrorMessage string `json:"error_message"`
		Attempts     int    `json:"attempts"`
	}
	_, env = doJSON(r, http.MethodGet, path+"/status", nil, user)
	var status statusJSON
	if err := json.Unmarshal(env.Data, &status); err != nil {
		t.Fatal(err)
	}
	if status.Status != "failed" || status.ErrorMessage == "" || status.Attempts != 1 {
		t.Fatalf("任务应失败并记录原因，实际: %+v", status)
	}

	// 重试
	w, env = doJSON(r, http.MethodPost, path+"/retry", nil, user)
	if w.Code != http.StatusOK {
		t.Fatalf("重试应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(env.Data, &status); err != nil || status.Status != "pending" {
		t.Fatalf("重试后任务应为 pending，实际: %s", env.Data)
	}
	if w, _ = doJSON(r, http.MethodPost, path+"/retry", nil, user); w.Code != http.StatusConflict {
		t.Fatalf("排队中的文档再次重试应返回 409，实际 %d", w.Code)
	}

	// 修复文件后处理成功
	if err := os.WriteFile(files[0], []byte("Now the file is valid english text."), 0o644); err != nil {
		t.Fatal(err)
	}
	application.Worker.Poll(context.Background())
	application.Worker.WaitIdle()

	_, env = doJSON(r, http.MethodGet, path, nil, user)
	var detail documentJSON
	if err := json.Unmarshal(env.Data, &detail); err != nil || detail.Status != "completed" {
		t.Fatalf("修复后文档应处理完成，实际: %s", env.Data)
	}
	_, env = doJSON(r, http.MethodGet, path+"/status", nil, user)
	status = statusJSON{}
	if err := json.Unmarshal(env.Data, &status); err != nil || status.Attempts != 2 || status.ErrorMessage != "" {
		t.Fatalf("重试后 attempts 应为 2 且没有错误信息，实际: %s", env.Data)
	}
}
