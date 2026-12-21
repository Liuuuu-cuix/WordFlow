// Package api 存放走完整路由的 HTTP 接口测试，使用真实 MySQL 测试库。
package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"wordflow/config"
	"wordflow/internal/app"
	"wordflow/internal/testutil"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// testApp 用真实 MySQL 和临时上传目录搭建完整应用，与 main.go 使用同一套装配代码。
// 返回的 App 只启用 HTTP 路由，不启动后台 Worker，需要时由测试主动触发。
func testApp(t *testing.T) *app.App {
	t.Helper()
	cfg := &config.Config{
		Server: config.Server{CORSAllowOrigin: "http://localhost:5173"},
		Upload: config.Upload{MaxSizeMB: 10},
		JWT:    config.JWT{Secret: "test-secret", ExpireHours: 1},
	}
	return app.New(cfg, testutil.NewDB(t), &app.Options{UploadDir: t.TempDir()})
}

func newTestRouter(t *testing.T) *gin.Engine {
	return testApp(t).Engine
}

// testAppWithDir 与 testApp 相同，同时返回上传目录，便于测试修改磁盘上的文件。
func testAppWithDir(t *testing.T) (*app.App, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := testConfig()
	return app.New(cfg, testutil.NewDB(t), &app.Options{UploadDir: dir}), dir
}

func testConfig() *config.Config {
	return &config.Config{
		Server: config.Server{CORSAllowOrigin: "http://localhost:5173"},
		Upload: config.Upload{MaxSizeMB: 10},
		JWT:    config.JWT{Secret: "test-secret", ExpireHours: 1},
	}
}

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// doJSON 发送 JSON 请求并解析统一响应结构。
func doJSON(r *gin.Engine, method, path string, body any, headers map[string]string) (*httptest.ResponseRecorder, envelope) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var env envelope
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return w, env
}

// doUpload 以 multipart/form-data 上传内容，字段名为 file。
func doUpload(r *gin.Engine, filename, content string, headers map[string]string) (*httptest.ResponseRecorder, envelope) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", filename)
	_, _ = part.Write([]byte(content))
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var env envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

// registerAndLogin 注册一个新用户并返回带 Authorization 头的 map。
func registerAndLogin(t *testing.T, r *gin.Engine, username string) map[string]string {
	t.Helper()
	_, env := doJSON(r, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": username, "password": "123456",
	}, nil)
	var result struct {
		Token string `json:"token"`
		User  struct {
			ID uint `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(env.Data, &result); err != nil || result.Token == "" {
		t.Fatalf("注册失败: code=%d msg=%s data=%s", env.Code, env.Message, env.Data)
	}
	return map[string]string{"Authorization": "Bearer " + result.Token}
}
