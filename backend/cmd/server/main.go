package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/api"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/crdt"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/limit"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/store"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

func main() {
	if os.Getenv("ENV") != "production" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	if err := run(); err != nil {
		log.Fatal().Err(err).Msg("server failed")
	}
}

func run() error {
	proxies, err := limit.ParseProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	db, err := store.Open(getEnv("DB_PATH", "data/collab.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		if secret, err = store.Secret(db); err != nil {
			return err
		}
	}
	authService, err := auth.NewService(db, secret, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	roomService := room.NewService(db)
	hub := ws.NewHub(authService, roomService, crdt.NewLog(db))

	srv := &http.Server{
		Addr:              ":" + getEnv("PORT", "8080"),
		Handler:           api.NewHandler(authService, roomService, hub, proxies).Router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() {
		log.Info().Str("addr", srv.Addr).Msg("server listening")
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	log.Info().Msg("shutting down")
	hub.Shutdown()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
