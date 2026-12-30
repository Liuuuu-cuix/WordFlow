// Package app 负责把配置、数据库和各个 Handler/Service 组装到一起。
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"wordflow/config"
	"wordflow/internal/ai"
	"wordflow/internal/auth"
	"wordflow/internal/handler"
	"wordflow/internal/qdrant"
	"wordflow/internal/reading"
	"wordflow/internal/repository"
	"wordflow/internal/router"
	"wordflow/internal/service"
	"wordflow/internal/vocab"
	"wordflow/internal/worker"
)

type App struct {
	Engine *gin.Engine
	Worker *worker.Worker
}

// Options 用于在测试中替换部分依赖，为空的字段使用配置文件中的值。
type Options struct {
	UploadDir string
	// AIBaseURL 替换 AI 接口地址，测试时指向本地假服务。
	AIBaseURL string
	// VectorStore 注入向量数据库实现；为 nil 时使用配置文件中的 Qdrant。
	VectorStore service.VectorStore
}

// New 创建路由和后台 Worker。opts 为 nil 时全部使用配置文件中的值。
func New(cfg *config.Config, db *gorm.DB, opts *Options) *App {
	jwt := auth.NewManager(cfg.JWT.Secret, time.Duration(cfg.JWT.ExpireHours)*time.Hour)

	uploadDir := cfg.Upload.Dir
	aiBaseURL := cfg.AI.BaseURL
	if opts != nil {
		if opts.UploadDir != "" {
			uploadDir = opts.UploadDir
		}
		if opts.AIBaseURL != "" {
			aiBaseURL = opts.AIBaseURL
		}
	}

	// 上传后通过这个通道立即唤醒 Worker 处理新任务。
	taskCh := make(chan uint, 64)

	// 向量库：生产环境（opts 为 nil）用 Qdrant；测试通过 Options.VectorStore 注入，未注入时跳过向量化。
	var vectorStore service.VectorStore
	switch {
	case opts != nil && opts.VectorStore != nil:
		vectorStore = opts.VectorStore
	case opts == nil:
		qd := qdrant.New(cfg.Qdrant.Host, cfg.Qdrant.Port, cfg.Qdrant.APIKey, cfg.Qdrant.Collection)
		ensureCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := qd.EnsureCollection(ensureCtx, cfg.Embedding.Dimension); err != nil {
			slog.Warn("初始化 Qdrant 集合失败，向量检索不可用", "err", err)
		}
		cancel()
		vectorStore = qd
	}

	docRepo := repository.NewDocumentRepository(db)
	docService := service.NewDocumentService(
		docRepo,
		service.UploadSettings{Dir: uploadDir, MaxSizeBytes: cfg.Upload.MaxSizeMB << 20},
		taskCh,
		vectorStore,
	)

	wordRepo := repository.NewWordRepository(db)
	bank := loadBank(wordRepo)

	client := ai.NewClient(aiBaseURL, cfg.AI.APIKey, cfg.AI.Model, cfg.Embedding.Model, cfg.AI.Timeout)

	// RAG 问答用单独配置的大模型，避免拖慢词汇提取、也能回答得更准确。
	ragClient := ai.NewClient(aiBaseURL, cfg.AI.APIKey, cfg.AI.RAGModel, cfg.Embedding.Model, cfg.AI.Timeout)

	// 文档解析完成后依次执行的步骤。
	library := reading.New(db, bank, ragClient, client, vectorStore, cfg.AI.RAGMinScore)
	steps := []worker.Step{library}
	if bank.Len() == 0 {
		slog.Warn("词库为空，不会提取词汇；请先运行 go run ./cmd/wordbank import")
	} else {
		steps = append(steps, service.NewExtractionStep(repository.NewContextRepository(db), ai.NewWordExtractor(client), bank))
	}
	if vectorStore != nil {
		steps = append(steps, service.NewEmbeddingStep(client, vectorStore, repository.NewChunkRepository(db)))
	}
	slog.Info("word bank loaded", "size", bank.Len())

	processor := worker.NewDocumentProcessor(repository.NewTaskRepository(db), docRepo, repository.NewChunkRepository(db), steps)

	wordService := service.NewWordService(
		wordRepo,
		repository.NewContextRepository(db),
		repository.NewUserWordRepository(db),
		docRepo,
	)

	aiService := service.NewAIService(
		wordRepo,
		repository.NewContextRepository(db),
		repository.NewWordAIContentRepository(db),
		ai.NewAssistant(client),
	)

	ragService := service.NewRAGService(docRepo, client, vectorStore, ai.NewAssistant(ragClient), cfg.AI.RAGMinScore).WithShortText(repository.NewChunkRepository(db).ShortText)
	studyAgent := service.NewStudyAgent(repository.NewStudyRepository(db), client)

	reviewService := service.NewReviewService(
		repository.NewUserWordRepository(db),
		repository.NewReviewRepository(db),
		wordRepo,
	)

	statsService := service.NewStatisticsService(repository.NewStatisticsRepository(db))

	return &App{
		Engine: router.New(cfg, jwt, router.Handlers{
			Health:   handler.NewHealthHandler(func() error { return ping(db) }),
			Auth:     handler.NewAuthHandler(service.NewAuthService(repository.NewUserRepository(db), jwt)),
			Document: handler.NewDocumentHandler(docService, cfg.Upload.MaxSizeMB<<20),
			Word:     handler.NewWordHandler(wordService),
			AI:       handler.NewAIHandler(aiService, ragService, studyAgent),
			Reading:  &handler.ReadingHandler{Library: library},
			Review:   handler.NewReviewHandler(reviewService),
			Stats:    handler.NewStatisticsHandler(statsService),
		}),
		Worker: worker.New(repository.NewTaskRepository(db), processor, taskCh),
	}
}

// loadBank 在启动时把整个词库读入内存。读取失败时返回空词库，服务仍可启动，只是不提取词汇。
func loadBank(repo *repository.WordRepository) *vocab.Bank {
	words, err := repo.LoadAll()
	if err != nil {
		slog.Error("load word bank failed", "err", err)
		return vocab.NewBank(nil)
	}
	return vocab.NewBank(words)
}

func ping(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}
