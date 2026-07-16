package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jomel/webform/internal/config"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	cfg, err := config.Load()
	require.Error(t, err)
	assert.Nil(t, cfg)
}

func TestLoadWithValidConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/testdb?sslmode=disable")
	t.Setenv("APP_ENV", "test")
	t.Setenv("PORT", "9090")
	t.Setenv("RATE_LIMIT_REQUESTS", "50")

	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, "test", cfg.App.Env)
	assert.Equal(t, "9090", cfg.App.Port)
	assert.Equal(t, 50, cfg.Security.RateLimitRequests)
}

func TestValidateRejectsInvalidRateLimit(t *testing.T) {
	cfg := &config.Config{
		Database: config.DatabaseConfig{URL: "postgres://localhost/test"},
		Security: config.SecurityConfig{
			RateLimitRequests:   0,
			MaxRequestBodyBytes: 2048,
		},
	}
	assert.Error(t, cfg.Validate())
}

func TestIsDevelopment(t *testing.T) {
	cfg := &config.Config{App: config.AppConfig{Env: "development"}}
	assert.True(t, cfg.IsDevelopment())

	cfg.App.Env = "production"
	assert.False(t, cfg.IsDevelopment())
}

func TestParseCSVOrigins(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000, https://app.example.com")

	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Len(t, cfg.Security.CORSAllowedOrigins, 2)
}
