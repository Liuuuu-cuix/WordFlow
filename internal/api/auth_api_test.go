package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAuthAPI(t *testing.T) {
	r := newTestRouter(t)

	// 未登录访问受保护接口
	w, env := doJSON(r, http.MethodGet, "/api/v1/auth/me", nil, nil)
	if w.Code != http.StatusUnauthorized || env.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应返回 401，实际 %d %s", w.Code, w.Body.String())
	}

	// 注册
	w, env = doJSON(r, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"username": "dave", "password": "123456", "email": "dave@example.com",
	}, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("注册应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var reg struct {
		Token string `json:"token"`
		User  struct {
			ID       uint   `json:"id"`
			Username string `json:"username"`
		} `json:"user"`
	}
	if err := json.Unmarshal(env.Data, &reg); err != nil || reg.Token == "" {
		t.Fatalf("注册结果格式不正确: %s", env.Data)
	}
	if bytes.Contains(env.Data, []byte("password_hash")) || bytes.Contains(env.Data, []byte("PasswordHash")) {
		t.Errorf("响应中不应出现密码哈希: %s", env.Data)
	}

	// 伪造 token
	w, _ = doJSON(r, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Authorization": "Bearer fake-token"})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("伪造 token 应返回 401，实际 %d", w.Code)
	}

	// 带 token 访问
	w, env = doJSON(r, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Authorization": "Bearer " + reg.Token})
	if w.Code != http.StatusOK {
		t.Fatalf("登录后访问 /auth/me 应返回 200，实际 %d %s", w.Code, w.Body.String())
	}
	var me struct {
		ID       uint   `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(env.Data, &me); err != nil || me.Username != "dave" || me.ID != reg.User.ID {
		t.Fatalf("/auth/me 应返回当前用户，实际: %s", env.Data)
	}

	// 登录
	w, env = doJSON(r, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "dave", "password": "123456"}, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("登录应返回 200，实际 %d %s", w.Code, w.Body.String())
	}

	// 密码错误
	w, env = doJSON(r, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "dave", "password": "wrong"}, nil)
	if w.Code != http.StatusUnauthorized || env.Message != "用户名或密码错误" {
		t.Fatalf("密码错误应返回 401，实际 %d %s", w.Code, w.Body.String())
	}
}
