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

	"laba10/internal/api"
	"laba10/internal/auth"
	"laba10/internal/config"
	"laba10/internal/model"
	"laba10/internal/store"
	"laba10/internal/token"
)

const (
	demoAdminEmail    = "admin@example.com"
	demoAdminPassword = "admin123"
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
		if err := seedDemoData(context.Background(), st, logger); err != nil {
			logger.Error("cannot seed demo data", "error", err)
			os.Exit(1)
		}
	}

	jwtSecret := []byte(cfg.JWTSecret)
	if len(jwtSecret) == 0 {
		generated, err := token.GenerateSecret()
		if err != nil {
			logger.Error("cannot generate JWT secret", "error", err)
			os.Exit(1)
		}
		jwtSecret = []byte(generated)
		logger.Warn("JWT_SECRET is not set: generated an ephemeral secret; tokens will not survive a restart")
	} else if len(jwtSecret) < token.MinSecretLength {
		logger.Error("JWT_SECRET is too short", "min_bytes", token.MinSecretLength, "got", len(jwtSecret))
		os.Exit(1)
	}

	apiServer, err := api.NewWithOptions(st, logger, api.Options{
		TokenTTL:      cfg.TokenTTL,
		JWTSecret:     jwtSecret,
		CSRFSecret:    []byte(cfg.CSRFSecret),
		SecureCookies: cfg.SecureCookies,
	})
	if err != nil {
		logger.Error("cannot configure API security", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server started",
			"addr", cfg.Addr,
			"db", cfg.DBPath,
			"token_ttl", cfg.TokenTTL.String(),
			"jwt_signing", "HS256",
			"csrf", "double-submit cookie",
		)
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

func seedDemoData(ctx context.Context, st *store.SQLiteStore, logger *slog.Logger) error {
	if err := seedDemoAdmin(ctx, st, logger); err != nil {
		return err
	}
	return seedDemoUsers(ctx, st, logger)
}

func seedDemoAdmin(ctx context.Context, st *store.SQLiteStore, logger *slog.Logger) error {
	_, err := st.GetAccountByEmail(ctx, demoAdminEmail)
	switch {
	case err == nil:
		logger.Info("seed skipped: demo admin already exists", "email", demoAdminEmail)
		return nil
	case !errors.Is(err, store.ErrAccountNotFound):
		return err
	}

	hash, err := auth.HashPassword(demoAdminPassword)
	if err != nil {
		return fmt.Errorf("hash demo admin password: %w", err)
	}

	admin := &model.Account{
		Name:         "Demo Admin",
		Email:        demoAdminEmail,
		PasswordHash: hash,
		Role:         model.RoleAdmin,
	}
	if err := st.CreateAccount(ctx, admin); err != nil {
		return fmt.Errorf("create demo admin: %w", err)
	}

	logger.Warn("demo admin account created",
		"email", demoAdminEmail,
		"password", demoAdminPassword,
		"hint", "change it for real deployments",
	)
	return nil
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
