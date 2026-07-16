package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractAPIKey(t *testing.T) {
	t.Run("X-API-Key header", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-API-Key", "test-key-123")
		assert.Equal(t, "test-key-123", extractAPIKey(r))
	})

	t.Run("Bearer token", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer my-bearer-key")
		assert.Equal(t, "my-bearer-key", extractAPIKey(r))
	})

	t.Run("missing key", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		assert.Equal(t, "", extractAPIKey(r))
	})
}

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:3000", "https://app.example.com"}
	assert.True(t, originAllowed("http://localhost:3000", allowed))
	assert.False(t, originAllowed("http://evil.com", allowed))
}

func TestParsePagination(t *testing.T) {
	page, size := parsePagination("2", "50")
	assert.Equal(t, 2, page)
	assert.Equal(t, 50, size)

	page, size = parsePagination("", "")
	assert.Equal(t, 1, page)
	assert.Equal(t, 20, size)

	page, size = parsePagination("1", "200")
	assert.Equal(t, 1, page)
	assert.Equal(t, 20, size) // capped at 100
}

func TestEscapeCSV(t *testing.T) {
	assert.Equal(t, "hello", escapeCSV("hello"))
	assert.Equal(t, `"say ""hi"", world"`, escapeCSV(`say "hi", world`))
}
