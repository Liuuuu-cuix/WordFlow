package router

import (
	"github.com/gin-gonic/gin"

	"wordflow/config"
	"wordflow/internal/auth"
	"wordflow/internal/handler"
	"wordflow/internal/middleware"
)

type Handlers struct {
	Health   *handler.HealthHandler
	Auth     *handler.AuthHandler
	Document *handler.DocumentHandler
	Word     *handler.WordHandler
	AI       *handler.AIHandler
	Reading  *handler.ReadingHandler
	Review   *handler.ReviewHandler
	Stats    *handler.StatisticsHandler
}

func New(cfg *config.Config, jwt *auth.Manager, h Handlers) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), middleware.RequestLogger(), middleware.CORS(cfg.Server.CORSAllowOrigin))

	v1 := r.Group("/api/v1")
	v1.GET("/health", h.Health.Check)

	authGroup := v1.Group("/auth")
	authGroup.POST("/register", h.Auth.Register)
	authGroup.POST("/login", h.Auth.Login)

	// 以下路由必须登录
	authorized := v1.Group("", middleware.Auth(jwt))
	authorized.GET("/auth/me", h.Auth.Me)

	documents := authorized.Group("/documents")
	{
		documents.POST("", h.Document.Upload)
		documents.GET("", h.Document.List)
		documents.GET("/:id", h.Document.Get)
		documents.GET("/:id/status", h.Document.Status)
		documents.POST("/:id/retry", h.Document.Retry)
		documents.DELETE("/:id", h.Document.Delete)
		documents.GET("/:id/words", h.Word.Candidates)
	}

	words := authorized.Group("/words")
	{
		words.GET("", h.Word.Search)
		words.GET("/:id", h.Word.Get)
		words.POST("/:id/learn", h.Word.Learn)
		words.DELETE("/:id/learn", h.Word.Unlearn)
	}
	authorized.GET("/user/words", h.Word.Notebook)
	authorized.POST("/reading/query", h.Reading.Query)
	authorized.POST("/reading/submit", h.Reading.Submit)

	ai := authorized.Group("/ai")
	ai.POST("/chat", h.AI.Chat)
	ai.POST("/agent", h.AI.Study)
	aiWords := ai.Group("/words")
	{
		aiWords.POST("/:id/explain", h.AI.Explain)
		aiWords.POST("/:id/examples", h.AI.Examples)
		aiWords.POST("/:id/compare", h.AI.Compare)
		aiWords.POST("/:id/mnemonic", h.AI.Mnemonic)
	}

	reviews := authorized.Group("/reviews")
	{
		reviews.GET("/today", h.Review.Today)
		reviews.POST("/submit", h.Review.Submit)
	}

	statistics := authorized.Group("/statistics")
	{
		statistics.GET("/overview", h.Stats.Overview)
		statistics.GET("/daily", h.Stats.Daily)
		statistics.GET("/review", h.Stats.Review)
	}

	return r
}
