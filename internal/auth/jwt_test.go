package auth

import (
	"testing"
	"time"
)

func TestGenerateAndParse(t *testing.T) {
	m := NewManager("secret-1", time.Hour)
	token, expiresAt, err := m.Generate(42)
	if err != nil {
		t.Fatalf("Generate 返回错误: %v", err)
	}
	if time.Until(expiresAt) <= 59*time.Minute {
		t.Errorf("过期时间应约为 1 小时后，实际 %v", expiresAt)
	}
	claims, err := m.Parse(token)
	if err != nil {
		t.Fatalf("Parse 返回错误: %v", err)
	}
	if claims.UserID != 42 {
		t.Errorf("UserID 应为 42，实际 %d", claims.UserID)
	}
}

func TestParseRejectsInvalidTokens(t *testing.T) {
	m := NewManager("secret-1", time.Hour)
	token, _, err := m.Generate(1)
	if err != nil {
		t.Fatal(err)
	}

	expired := NewManager("secret-1", -time.Minute)
	expiredToken, _, _ := expired.Generate(1)

	cases := map[string]string{
		"空字符串":   "",
		"乱码":     "not-a-token",
		"被篡改":    token[:len(token)-3] + "abc",
		"其他密钥签发": mustGenerate(t, NewManager("secret-2", time.Hour)),
		"已过期":    expiredToken,
	}
	for name, tk := range cases {
		if _, err := m.Parse(tk); err == nil {
			t.Errorf("%s 的 token 不应通过校验", name)
		}
	}
}

func mustGenerate(t *testing.T, m *Manager) string {
	t.Helper()
	token, _, err := m.Generate(1)
	if err != nil {
		t.Fatal(err)
	}
	return token
}
