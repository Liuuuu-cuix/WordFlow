package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

const samplePDF = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n"

type documentJSON struct {
	ID       uint   `json:"id"`
	Filename string `json:"filename"`
	FileType string `json:"file_type"`
	Status   string `json:"status"`
}

func TestDocumentAPI(t *testing.T) {
	r := newTestRouter(t)
	userA := registerAndLogin(t, r, "doc_user_a")

	// 上传 TXT
	w, env := doUpload(r, "../../etc/passwd.txt", "The results have significantly improved.", userA)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("上传 TXT 应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var doc documentJSON
	if err := json.Unmarshal(env.Data, &doc); err != nil {
		t.Fatalf("返回格式不正确: %s", env.Data)
	}
	if doc.Status != "pending" || doc.FileType != "txt" {
		t.Errorf("新文档应为 pending 的 txt，实际: %+v", doc)
	}
	if doc.Filename != "passwd.txt" {
		t.Errorf("文件名不应包含路径部分，实际: %q", doc.Filename)
	}

	// 上传 PDF
	w, _ = doUpload(r, "reading.pdf", samplePDF, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("上传 PDF 应返回 200，实际 %d %s", w.Code, w.Body.String())
	}

	// 不支持的类型、伪装的 PDF、空文件
	for name, c := range map[string][2]string{
		"不支持的 docx": {"a.docx", "hello"},
		"伪装的 PDF":   {"a.pdf", "just text"},
		"空文件":       {"a.txt", ""},
	} {
		w, _ = doUpload(r, c[0], c[1], userA)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s 应返回 400，实际 %d %s", name, w.Code, w.Body.String())
		}
	}

	// 列表只包含自己的文档
	w, env = doJSON(r, http.MethodGet, "/api/v1/documents", nil, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("查询列表应返回 200，实际 %d", w.Code)
	}
	var docs []documentJSON
	if err := json.Unmarshal(env.Data, &docs); err != nil || len(docs) != 2 {
		t.Fatalf("应有 2 个文档，实际: %s", env.Data)
	}

	// 详情与状态
	path := "/api/v1/documents/" + strconv.FormatUint(uint64(doc.ID), 10)
	w, env = doJSON(r, http.MethodGet, path, nil, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("查询详情应返回 200，实际 %d", w.Code)
	}
	w, env = doJSON(r, http.MethodGet, path+"/status", nil, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("查询状态应返回 200，实际 %d", w.Code)
	}
	var status struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(env.Data, &status); err != nil || status.Status != "pending" {
		t.Fatalf("任务状态应为 pending，实际: %s", env.Data)
	}

	// 用户 B 不能查看、也不能删除用户 A 的文档
	userB := registerAndLogin(t, r, "doc_user_b")
	if w, _ = doJSON(r, http.MethodGet, path, nil, userB); w.Code != http.StatusNotFound {
		t.Errorf("用户 B 查看用户 A 的文档应返回 404，实际 %d", w.Code)
	}
	if w, _ = doJSON(r, http.MethodGet, path+"/status", nil, userB); w.Code != http.StatusNotFound {
		t.Errorf("用户 B 查询用户 A 的任务状态应返回 404，实际 %d", w.Code)
	}
	if w, _ = doJSON(r, http.MethodDelete, path, nil, userB); w.Code != http.StatusNotFound {
		t.Errorf("用户 B 删除用户 A 的文档应返回 404，实际 %d", w.Code)
	}
	if w, _ = doJSON(r, http.MethodGet, path, nil, userA); w.Code != http.StatusOK {
		t.Fatalf("用户 B 的删除操作不应影响用户 A 的文档，实际 %d", w.Code)
	}

	// 未登录不能上传
	if w, _ = doUpload(r, "a.txt", "hello", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("未登录上传应返回 401，实际 %d", w.Code)
	}

	// 删除
	w, _ = doJSON(r, http.MethodDelete, path, nil, userA)
	if w.Code != http.StatusOK {
		t.Fatalf("删除应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	if w, _ = doJSON(r, http.MethodGet, path, nil, userA); w.Code != http.StatusNotFound {
		t.Errorf("删除后应返回 404，实际 %d", w.Code)
	}
	if w, _ = doJSON(r, http.MethodDelete, path, nil, userA); w.Code != http.StatusNotFound {
		t.Errorf("重复删除应返回 404，实际 %d", w.Code)
	}

	// 无效 ID
	if w, _ = doJSON(r, http.MethodGet, "/api/v1/documents/abc", nil, userA); w.Code != http.StatusBadRequest {
		t.Errorf("无效 ID 应返回 400，实际 %d", w.Code)
	}
}
