package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/api"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

func main() {
	// Configure structured logging
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	if os.Getenv("ENV") != "production" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	}

	log.Info().Msg("Starting realtime-collab-platform server")

	// Redis client
	rdb := redis.NewClient(&redis.Options{
		Addr:     getEnv("REDIS_URL", "localhost:6379"),
		Password: getEnv("REDIS_PASSWORD", ""),
		DB:       0,
	})

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Warn().Err(err).Msg("Redis connection failed, continuing without pub/sub")
	} else {
		log.Info().Msg("Connected to Redis")
	}

	// Initialize services
	jwtSecret := getEnv("JWT_SECRET", "dev-secret-change-in-production")
	authService := auth.NewService(jwtSecret, auth.OAuthConfig{
		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		RedirectURL:        getEnv("OAUTH_REDIRECT_URL", "http://localhost:8080/api/auth/callback"),
	})

	hub := ws.NewHub(rdb)
	go hub.Run()

	roomService := room.NewService()
	handler := api.NewHandler(authService, roomService, hub)

	// Gin router
	if os.Getenv("ENV") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogger())
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{getEnv("CORS_ORIGIN", "http://localhost:5173")},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "timestamp": time.Now().Unix()})
	})

	r.GET("/ready", func(c *gin.Context) {
		status := "ready"
		if err := rdb.Ping(c.Request.Context()).Err(); err != nil {
			status = "degraded"
		}
		c.JSON(http.StatusOK, gin.H{"status": status})
	})

	// Public routes
	apiGroup := r.Group("/api")
	{
		authGroup := apiGroup.Group("/auth")
		{
			authGroup.POST("/login", handler.Login)
			authGroup.POST("/register", handler.Register)
			authGroup.GET("/google", handler.GoogleOAuth)
			authGroup.GET("/callback", handler.OAuthCallback)
			authGroup.POST("/refresh", handler.RefreshToken)
		}
	}

	// Protected routes
	protected := apiGroup.Group("/")
	protected.Use(auth.JWTMiddleware(jwtSecret))
	{
		// User
		protected.GET("/me", handler.GetCurrentUser)

		// Rooms
		protected.GET("/rooms", handler.ListRooms)
		protected.POST("/rooms", handler.CreateRoom)
		protected.GET("/rooms/:id", handler.GetRoom)
		protected.PUT("/rooms/:id", handler.UpdateRoom)
		protected.DELETE("/rooms/:id", handler.DeleteRoom)

		// Room members
		protected.GET("/rooms/:id/members", handler.ListMembers)
		protected.POST("/rooms/:id/invite", handler.InviteToRoom)

		// Documents
		protected.GET("/rooms/:id/documents", handler.ListDocuments)
		protected.POST("/rooms/:id/documents", handler.CreateDocument)
		protected.GET("/documents/:id/versions", handler.ListVersions)
		protected.POST("/documents/:id/versions", handler.CreateVersion)

		// Files
		protected.POST("/rooms/:id/files", handler.UploadFile)
		protected.GET("/rooms/:id/files", handler.ListFiles)
	}

	// WebSocket endpoint
	r.GET("/ws", func(c *gin.Context) {
		hub.HandleWebSocket(c.Writer, c.Request)
	})

	// Server setup
	port := getEnv("PORT", "8080")
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		log.Info().Str("port", port).Msg("Server listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Server failed")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info().Msg("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	hub.Shutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatal().Err(err).Msg("Server forced shutdown")
	}

	if err := rdb.Close(); err != nil {
		log.Error().Err(err).Msg("Redis close error")
	}

	log.Info().Msg("Server exited")
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info().
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", c.Writer.Status()).
			Dur("latency", time.Since(start)).
			Msg("request")
	}
}
