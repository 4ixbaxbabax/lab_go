package config

import (
	"flag"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr          string
	DBPath        string
	Seed          bool
	TokenTTL      time.Duration
	JWTSecret     string
	CSRFSecret    string
	SecureCookies bool
}

func Load() Config {
	var cfg Config
	flag.StringVar(&cfg.Addr, "addr", env("ADDR", ":8080"), "HTTP listen address")
	flag.StringVar(&cfg.DBPath, "db", env("DB_PATH", "users.db"), "path to the SQLite database file")
	flag.BoolVar(&cfg.Seed, "seed", envBool("SEED", false), "insert demo users and an admin account if the database is empty")
	flag.DurationVar(&cfg.TokenTTL, "token-ttl", envDuration("TOKEN_TTL", 24*time.Hour), "JWT/session lifetime, e.g. 24h or 30m")
	flag.StringVar(&cfg.JWTSecret, "jwt-secret", env("JWT_SECRET", ""), "HS256 JWT signing secret (min 32 bytes; generated when empty)")
	flag.StringVar(&cfg.CSRFSecret, "csrf-secret", env("CSRF_SECRET", ""), "CSRF HMAC secret (min 32 bytes; derived from JWT secret when empty)")
	flag.BoolVar(&cfg.SecureCookies, "cookie-secure", envBool("COOKIE_SECURE", false), "set the Secure attribute on session/CSRF cookies")
	flag.Parse()
	return cfg
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
