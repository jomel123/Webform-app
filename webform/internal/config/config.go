package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Security SecurityConfig
	Demo     DemoConfig
}

type AppConfig struct {
	Env      string
	Name     string
	Port     string
	LogLevel string
}

type DatabaseConfig struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

type SecurityConfig struct {
	CORSAllowedOrigins  []string
	RateLimitRequests   int
	RateLimitWindow     time.Duration
	MaxRequestBodyBytes int64
}

type DemoConfig struct {
	AccountID string
	APIKey    string
}

// Load reads configuration from environment variables.
// It attempts to load a .env file if present (ignored in production).
func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		App: AppConfig{
			Env:      envOr("APP_ENV", "development"),
			Name:     envOr("APP_NAME", "webform"),
			Port:     envOr("PORT", "8080"),
			LogLevel: envOr("LOG_LEVEL", "info"),
		},
		Database: DatabaseConfig{
			URL:             mustEnv("DATABASE_URL"),
			MaxConns:        int32(envInt("DB_MAX_CONNS", 25)),
			MinConns:        int32(envInt("DB_MIN_CONNS", 5)),
			MaxConnLifetime: time.Duration(envInt("DB_MAX_CONN_LIFETIME_SEC", 1800)) * time.Second,
			MaxConnIdleTime: time.Duration(envInt("DB_MAX_CONN_IDLE_SEC", 300)) * time.Second,
		},
		Security: SecurityConfig{
			CORSAllowedOrigins:  parseCSV(envOr("CORS_ALLOWED_ORIGINS", "*")),
			RateLimitRequests:   envInt("RATE_LIMIT_REQUESTS", 100),
			RateLimitWindow:     time.Duration(envInt("RATE_LIMIT_WINDOW_SECONDS", 60)) * time.Second,
			MaxRequestBodyBytes: int64(envInt("MAX_REQUEST_BODY_BYTES", 1<<20)),
		},
		Demo: DemoConfig{
			AccountID: envOr("DEMO_ACCOUNT_ID", "00000000-0000-0000-0000-000000000001"),
			APIKey:    envOr("DEMO_API_KEY", ""),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate checks that required configuration is present and sane.
func (c *Config) Validate() error {
	if c.Database.URL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.Security.RateLimitRequests < 1 {
		return fmt.Errorf("RATE_LIMIT_REQUESTS must be at least 1")
	}
	if c.Security.MaxRequestBodyBytes < 1024 {
		return fmt.Errorf("MAX_REQUEST_BODY_BYTES must be at least 1024")
	}
	return nil
}

func (c *Config) IsDevelopment() bool {
	return c.App.Env == "development" || c.App.Env == "dev"
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		return ""
	}
	return v
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func parseCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
