package config

import (
	"flag"
	"os"
	"strconv"
)

type Config struct {
	Addr   string
	DBPath string
	Seed   bool
}

func Load() Config {
	var cfg Config
	flag.StringVar(&cfg.Addr, "addr", env("ADDR", ":8080"), "HTTP listen address")
	flag.StringVar(&cfg.DBPath, "db", env("DB_PATH", "users.db"), "path to the SQLite database file")
	flag.BoolVar(&cfg.Seed, "seed", envBool("SEED", false), "insert demo users if the database is empty")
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
