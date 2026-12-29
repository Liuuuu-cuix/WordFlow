package config

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Server    Server
	Database  Database
	JWT       JWT
	Upload    Upload
	AI        AI
	Embedding Embedding
	Qdrant    Qdrant
}

type Server struct {
	Port            string
	LogLevel        string
	CORSAllowOrigin string
}

type Database struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
}

type JWT struct {
	Secret      string
	ExpireHours int
}

type Upload struct {
	Dir       string
	MaxSizeMB int64
}

type AI struct {
	BaseURL     string
	APIKey      string
	Model       string
	RAGModel    string
	RAGMinScore float32
	Timeout     time.Duration
}

type Embedding struct {
	Model     string
	Dimension int
}

type Qdrant struct {
	Host       string
	Port       string
	APIKey     string
	Collection string
}

// Load 读取 .env（存在时）和环境变量，并校验必填项。
func Load() (*Config, error) {
	_ = godotenv.Load()

	minScore, err := strconv.ParseFloat(getenv("RAG_MIN_SCORE", "0.7"), 64)
	if err != nil || math.IsNaN(minScore) || minScore < -1 || minScore > 1 {
		return nil, fmt.Errorf("RAG_MIN_SCORE 必须是 -1 到 1 之间的余弦相似度")
	}

	cfg := &Config{
		Server: Server{
			Port:            getenv("SERVER_PORT", "8080"),
			LogLevel:        getenv("LOG_LEVEL", "info"),
			CORSAllowOrigin: getenv("CORS_ALLOW_ORIGIN", "http://localhost:5173"),
		},
		Database: Database{
			Host:     getenv("DB_HOST", "127.0.0.1"),
			Port:     getenv("DB_PORT", "3307"),
			User:     getenv("DB_USER", "root"),
			Password: os.Getenv("DB_PASSWORD"),
			Name:     getenv("DB_NAME", "wordflow"),
		},
		JWT: JWT{
			Secret:      os.Getenv("JWT_SECRET"),
			ExpireHours: getenvInt("JWT_EXPIRE_HOURS", 72),
		},
		Upload: Upload{
			Dir:       getenv("UPLOAD_DIR", "./uploads"),
			MaxSizeMB: int64(getenvInt("UPLOAD_MAX_SIZE_MB", 10)),
		},
		AI: AI{
			BaseURL:     getenv("AI_BASE_URL", "https://api.siliconflow.cn/v1"),
			APIKey:      os.Getenv("AI_API_KEY"),
			Model:       getenv("AI_MODEL", "Qwen/Qwen2.5-7B-Instruct"),
			RAGModel:    getenv("AI_RAG_MODEL", "Qwen/Qwen2.5-72B-Instruct"),
			RAGMinScore: float32(minScore),
			Timeout:     time.Duration(getenvInt("AI_TIMEOUT_SECONDS", 60)) * time.Second,
		},
		Embedding: Embedding{
			Model:     getenv("EMBEDDING_MODEL", "BAAI/bge-m3"),
			Dimension: getenvInt("EMBEDDING_DIMENSION", 1024),
		},
		Qdrant: Qdrant{
			Host:       getenv("QDRANT_HOST", "127.0.0.1"),
			Port:       getenv("QDRANT_PORT", "6333"),
			APIKey:     os.Getenv("QDRANT_API_KEY"),
			Collection: getenv("QDRANT_COLLECTION", "wordflow"),
		},
	}

	var missing []string
	if cfg.Database.Password == "" {
		missing = append(missing, "DB_PASSWORD")
	}
	if cfg.JWT.Secret == "" {
		missing = append(missing, "JWT_SECRET")
	}
	if cfg.AI.APIKey == "" {
		missing = append(missing, "AI_API_KEY")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("缺少必填环境变量: %v（请检查 .env 文件）", missing)
	}
	return cfg, nil
}

// DSN 返回 GORM 连接 MySQL 使用的 DSN。
func (d Database) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		d.User, d.Password, d.Host, d.Port, d.Name)
}

func (s Server) SlogLevel() slog.Level {
	if s.LogLevel == "debug" {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		panic(fmt.Sprintf("环境变量 %s=%q 不是整数", key, v))
	}
	return n
}
