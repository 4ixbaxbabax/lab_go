package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"laba8/internal/api"
	"laba8/internal/config"
	"laba8/internal/model"
	"laba8/internal/store"
)

func main() {
	cfg := config.Load()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	st, err := store.OpenSQLite(cfg.DBPath)
	if err != nil {
		logger.Error("cannot open database", "path", cfg.DBPath, "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := st.Close(); err != nil {
			logger.Error("cannot close database", "error", err)
		}
	}()

	if cfg.Seed {
		if err := seedDemoUsers(context.Background(), st, logger); err != nil {
			logger.Error("cannot seed demo users", "error", err)
			os.Exit(1)
		}
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(st, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server started", "addr", cfg.Addr, "db", cfg.DBPath)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining connections")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			_ = srv.Close()
		}
		logger.Info("server stopped")
	}
}

func seedDemoUsers(ctx context.Context, st *store.SQLiteStore, logger *slog.Logger) error {
	_, total, err := st.List(ctx, store.ListParams{Page: 1, Limit: 1, Sort: "id", Order: "asc"})
	if err != nil {
		return err
	}
	if total > 0 {
		logger.Info("seed skipped: database already contains users", "count", total)
		return nil
	}

	demo := []model.User{
		{Name: "Alice Johnson", Email: "alice@example.com", Age: 28},
		{Name: "Bob Smith", Email: "bob@example.com", Age: 35},
		{Name: "Maria Garcia", Email: "maria@example.com", Age: 24},
		{Name: "Dmitry Ivanov", Email: "dmitry@example.com", Age: 31},
		{Name: "Anna Petrova", Email: "anna@example.com", Age: 19},
		{Name: "John Brown", Email: "john@example.com", Age: 42},
		{Name: "Elena Smirnova", Email: "elena@example.com", Age: 27},
		{Name: "Michael Davis", Email: "michael@example.com", Age: 51},
		{Name: "Olga Kuznetsova", Email: "olga@example.com", Age: 22},
		{Name: "Sergey Popov", Email: "sergey@example.com", Age: 38},
		{Name: "Emily Wilson", Email: "emily@example.com", Age: 45},
		{Name: "Ivan Sokolov", Email: "ivan@example.com", Age: 60},
	}

	for i := range demo {
		if err := st.Create(ctx, &demo[i]); err != nil {
			return fmt.Errorf("insert %q: %w", demo[i].Email, err)
		}
	}
	logger.Info("demo users inserted", "count", len(demo))
	return nil
}
