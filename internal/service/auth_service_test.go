package service

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"wordflow/internal/apperr"
	"wordflow/internal/auth"
	"wordflow/internal/repository"
	"wordflow/internal/testutil"
)

func newAuthService(t *testing.T) (*AuthService, *repository.UserRepository) {
	t.Helper()
	db := testutil.NewDB(t)
	users := repository.NewUserRepository(db)
	return NewAuthService(users, auth.NewManager("test-secret", time.Hour)), users
}

func statusOf(t *testing.T, err error) int {
	t.Helper()
	var be *apperr.Error
	if !errors.As(err, &be) {
		t.Fatalf("应当返回业务错误，实际: %v", err)
	}
	return be.Status
}

func TestRegisterLoginFlow(t *testing.T) {
	svc, users := newAuthService(t)

	result, err := svc.Register("alice", "123456", "alice@example.com")
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if result.Token == "" || result.ExpiresAt.Before(time.Now()) {
		t.Fatal("注册后应返回有效的 token")
	}
	claims, err := auth.NewManager("test-secret", time.Hour).Parse(result.Token)
	if err != nil || claims.UserID == 0 {
		t.Fatalf("注册返回的 token 应能解析出用户 ID，err=%v claims=%+v", err, claims)
	}

	stored, err := users.FindByUsername("alice")
	if err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash == "123456" || len(stored.PasswordHash) < 20 {
		t.Errorf("数据库中应保存密码哈希而不是明文")
	}

	login, err := svc.Login("alice", "123456")
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	loginClaims, err := auth.NewManager("test-secret", time.Hour).Parse(login.Token)
	if err != nil || loginClaims.UserID != claims.UserID {
		t.Fatalf("登录 token 的用户应与注册一致，err=%v 注册=%d 登录=%d", err, claims.UserID, loginClaims.UserID)
	}
}

func TestRegisterRejectsBadInput(t *testing.T) {
	svc, _ := newAuthService(t)

	cases := []struct {
		name, username, password, email string
	}{
		{"用户名太短", "ab", "123456", ""},
		{"用户名含非法字符", "a b", "123456", ""},
		{"用户名为空", "  ", "123456", ""},
		{"密码太短", "alice", "12345", ""},
		{"邮箱格式错误", "alice", "123456", "not-an-email"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := svc.Register(c.username, c.password, c.email)
			if err == nil || statusOf(t, err) != http.StatusBadRequest {
				t.Errorf("应返回 400，实际: %v", err)
			}
		})
	}
}

func TestRegisterDuplicateUsername(t *testing.T) {
	svc, _ := newAuthService(t)
	if _, err := svc.Register("bob", "123456", ""); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Register("bob", "654321", "")
	if err == nil || statusOf(t, err) != http.StatusConflict {
		t.Errorf("重复用户名应返回 409，实际: %v", err)
	}
}

func TestLoginWrongCredentials(t *testing.T) {
	svc, _ := newAuthService(t)
	if _, err := svc.Register("carol", "123456", ""); err != nil {
		t.Fatal(err)
	}

	cases := []struct{ username, password string }{
		{"carol", "wrong-pass"},
		{"nobody", "123456"},
	}
	for _, c := range cases {
		_, err := svc.Login(c.username, c.password)
		if err == nil || statusOf(t, err) != http.StatusUnauthorized {
			t.Errorf("登录 %q/%q 应返回 401，实际: %v", c.username, c.password, err)
		}
	}

	if _, err := svc.Login("", "123456"); err == nil || statusOf(t, err) != http.StatusBadRequest {
		t.Errorf("用户名为空应返回 400，实际: %v", err)
	}
}

func TestGetUserUnknownID(t *testing.T) {
	svc, _ := newAuthService(t)
	_, err := svc.GetUser(99999)
	if err == nil || statusOf(t, err) != http.StatusUnauthorized {
		t.Errorf("不存在的用户应返回 401，实际: %v", err)
	}
}
