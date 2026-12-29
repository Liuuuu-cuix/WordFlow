package config

import (
	"strings"
	"testing"
	"time"
)

func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, key := range []string{"DB_PASSWORD", "JWT_SECRET", "AI_API_KEY", "AI_MODEL", "RAG_MIN_SCORE", "EMBEDDING_DIMENSION", "AI_TIMEOUT_SECONDS", "LOG_LEVEL"} {
		t.Setenv(key, "")
	}
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func validEnv() map[string]string {
	return map[string]string{"DB_PASSWORD": "pw", "JWT_SECRET": "secret", "AI_API_KEY": "key"}
}

func TestLoadReportsMissingRequired(t *testing.T) {
	setEnv(t, map[string]string{"DB_PASSWORD": "pw"})
	_, err := Load()
	if err == nil {
		t.Fatal("缺少 JWT_SECRET 和 AI_API_KEY 时应当报错")
	}
	for _, want := range []string{"JWT_SECRET", "AI_API_KEY"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息应当包含 %s，实际: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "DB_PASSWORD") {
		t.Errorf("DB_PASSWORD 已设置，不应出现在缺失列表中: %v", err)
	}
}

func TestLoadUsesDefaults(t *testing.T) {
	setEnv(t, validEnv())
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load 返回错误: %v", err)
	}
	if cfg.Server.Port != "8080" || cfg.Database.Port != "3307" {
		t.Errorf("默认端口不符: %+v %+v", cfg.Server, cfg.Database)
	}
	if cfg.AI.Timeout != 60*time.Second {
		t.Errorf("AI 超时默认应为 60s，实际 %v", cfg.AI.Timeout)
	}
	if cfg.AI.RAGMinScore != 0.7 {
		t.Errorf("RAG 默认最低相似度应为 0.7，实际 %v", cfg.AI.RAGMinScore)
	}
	if cfg.Embedding.Dimension != 1024 {
		t.Errorf("Embedding 维度默认应为 1024，实际 %d", cfg.Embedding.Dimension)
	}
	if cfg.AI.Model != "Qwen/Qwen2.5-7B-Instruct" {
		t.Errorf("默认模型不符: %s", cfg.AI.Model)
	}
}

func TestLoadReadsOverrides(t *testing.T) {
	env := validEnv()
	env["AI_TIMEOUT_SECONDS"] = "5"
	env["RAG_MIN_SCORE"] = "0.55"
	env["EMBEDDING_DIMENSION"] = "768"
	env["LOG_LEVEL"] = "debug"
	setEnv(t, env)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load 返回错误: %v", err)
	}
	if cfg.AI.Timeout != 5*time.Second || cfg.AI.RAGMinScore != 0.55 || cfg.Embedding.Dimension != 768 {
		t.Errorf("覆盖值未生效: %+v %+v", cfg.AI, cfg.Embedding)
	}
	if cfg.Server.SlogLevel() != -4 {
		t.Errorf("LOG_LEVEL=debug 时日志级别应为 Debug")
	}
}

func TestLoadRejectsInvalidRAGMinScore(t *testing.T) {
	setEnv(t, validEnv())
	for _, v := range []string{"abc", "NaN", "+Inf", "-1.01", "1.01"} {
		t.Setenv("RAG_MIN_SCORE", v)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "RAG_MIN_SCORE") {
			t.Errorf("应拒绝 RAG_MIN_SCORE=%q，实际错误为 %v", v, err)
		}
	}
}
