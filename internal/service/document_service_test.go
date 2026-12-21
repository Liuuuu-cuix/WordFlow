package service

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"wordflow/internal/apperr"
)

func TestValidateFile(t *testing.T) {
	const mb = 1 << 20
	cases := []struct {
		name     string
		filename string
		size     int64
		wantType string
		wantCode int
	}{
		{"TXT 文件", "article.txt", 100, "txt", 0},
		{"大写扩展名", "Article.TXT", 100, "txt", 0},
		{"PDF 文件", "article.pdf", 100, "pdf", 0},
		{"不支持的类型", "article.docx", 100, "", http.StatusBadRequest},
		{"没有扩展名", "article", 100, "", http.StatusBadRequest},
		{"空文件", "article.txt", 0, "", http.StatusBadRequest},
		{"超过大小限制", "article.txt", 2 * mb, "", http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fileType, err := validateFile(c.filename, c.size, mb)
			if c.wantCode == 0 {
				if err != nil || fileType != c.wantType {
					t.Fatalf("应通过校验且类型为 %s，实际 type=%q err=%v", c.wantType, fileType, err)
				}
				return
			}
			var be *apperr.Error
			if !errors.As(err, &be) || be.Status != c.wantCode {
				t.Fatalf("应返回 %d，实际: %v", c.wantCode, err)
			}
		})
	}
}

func TestCheckContent(t *testing.T) {
	cases := []struct {
		name    string
		fileTyp string
		content string
		ok      bool
	}{
		{"合法 PDF", "pdf", "%PDF-1.4\n1 0 obj\n", true},
		{"改了扩展名的 PDF", "pdf", "<html>not a pdf</html>", false},
		{"普通 TXT", "txt", "The results have improved.", true},
		{"带 BOM 的 TXT", "txt", "\ufeffThe results have improved.", true},
		{"只有空白的 TXT", "txt", "  \n\t ", false},
		{"非 UTF-8 的 TXT", "txt", "\xc4\xe3\xba\xc3", false},
		{"含 NUL 字节", "txt", "ab\x00cd", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkContent(c.fileTyp, []byte(c.content))
			if c.ok && err != nil {
				t.Fatalf("应通过校验，实际: %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("应校验失败")
			}
		})
	}
}

// 上传目录不能由用户的文件名决定。
func TestStoragePathIgnoresUserFilename(t *testing.T) {
	dir := t.TempDir()
	svc := NewDocumentService(nil, UploadSettings{Dir: dir, MaxSizeBytes: 1 << 20}, nil, nil)
	path, err := svc.saveFile(7, "txt", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(path, "..") || !strings.HasPrefix(path, dir) {
		t.Errorf("存储路径应位于上传目录内: %s", path)
	}
	if !strings.HasSuffix(path, ".txt") {
		t.Errorf("存储路径应以随机 ID 和固定扩展名结尾: %s", path)
	}
}
