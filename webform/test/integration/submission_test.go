//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/jomel/webform/internal/api"
	"github.com/jomel/webform/internal/config"
	"github.com/jomel/webform/internal/domain"
	"github.com/jomel/webform/internal/platform/crypto"
	"github.com/jomel/webform/internal/platform/logger"
	"github.com/jomel/webform/internal/repository/postgres"
)

func demoAPIKey() string {
	if k := os.Getenv("DEMO_API_KEY"); k != "" {
		return k
	}
	if k := os.Getenv("API_KEY"); k != "" {
		return k
	}
	return "demo-api-key-change-in-production"
}

func demoAccountID() string {
	if id := os.Getenv("DEMO_ACCOUNT_ID"); id != "" {
		return id
	}
	return "00000000-0000-0000-0000-000000000001"
}

func TestSubmissionIntegrityUnderVersionChange(t *testing.T) {
	pool := setupDB(t)
	cfg := testConfig()
	router := api.NewRouter(cfg, postgres.New(pool), logger.New("error", "test"))
	server := httptest.NewServer(router)
	defer server.Close()

	formID := createForm(t, server.URL, map[string]any{
		"name": "Version Test Form",
		"definition": map[string]any{
			"fields": []map[string]any{
				{"id": "email", "type": "email", "label": "Email", "required": true},
				{"id": "plan", "type": "select", "label": "Plan", "options": []string{"free", "pro"}, "required": true},
			},
		},
	})

	version1 := publishForm(t, server.URL, formID)

	sub1 := submitForm(t, server.URL, formID, map[string]any{
		"email": "v1@example.com",
		"plan":  "free",
	})
	require.Equal(t, version1, sub1["form_version_id"])

	updateForm(t, server.URL, formID, map[string]any{
		"name": "Version Test Form",
		"definition": map[string]any{
			"fields": []map[string]any{
				{"id": "email", "type": "email", "label": "Email", "required": true},
				{"id": "plan", "type": "select", "label": "Plan", "options": []string{"starter", "enterprise"}, "required": true},
				{"id": "company", "type": "text", "label": "Company", "required": true},
			},
		},
	})

	version2 := publishForm(t, server.URL, formID)
	require.NotEqual(t, version1, version2)

	store := postgres.New(pool)
	v1Count, err := store.CountSubmissionsByVersion(context.Background(), uuid.MustParse(version1))
	require.NoError(t, err)
	require.Equal(t, 1, v1Count)

	sub2 := submitForm(t, server.URL, formID, map[string]any{
		"email":   "v2@example.com",
		"plan":    "starter",
		"company": "Acme Inc",
	})
	require.Equal(t, version2, sub2["form_version_id"])

	v1, err := store.GetFormVersion(context.Background(), uuid.MustParse(version1))
	require.NoError(t, err)
	errs := domain.ValidateSubmission(v1.Definition, map[string]any{"email": "v1@example.com", "plan": "free"})
	require.Empty(t, errs)

	v2, err := store.GetFormVersion(context.Background(), uuid.MustParse(version2))
	require.NoError(t, err)
	errs = domain.ValidateSubmission(v2.Definition, map[string]any{"email": "v1@example.com", "plan": "free"})
	require.NotEmpty(t, errs)
}

func TestServerSideValidationFromDynamicDefinition(t *testing.T) {
	pool := setupDB(t)
	cfg := testConfig()
	router := api.NewRouter(cfg, postgres.New(pool), logger.New("error", "test"))
	server := httptest.NewServer(router)
	defer server.Close()

	formID := createForm(t, server.URL, map[string]any{
		"name": "Validation Form",
		"definition": map[string]any{
			"fields": []map[string]any{
				{"id": "email", "type": "email", "label": "Email", "required": true},
				{"id": "age", "type": "number", "label": "Age", "validation": map[string]any{"min": 18, "max": 120}},
			},
		},
	})
	publishForm(t, server.URL, formID)

	status, body := postJSON(server.URL+"/public/forms/"+formID+"/submit", map[string]any{
		"email": "not-email",
		"age":   5,
	})
	require.Equal(t, http.StatusUnprocessableEntity, status)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(body, &resp))
	errs, ok := resp["errors"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, errs)

	status, body = postJSON(server.URL+"/public/forms/"+formID+"/submit", map[string]any{
		"email": "valid@example.com",
		"age":   25,
	})
	require.Equal(t, http.StatusCreated, status)
}

func TestTenantIsolation(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()

	otherKey, err := crypto.GenerateAPIKey("test")
	require.NoError(t, err)
	hash, err := crypto.HashAPIKey(otherKey)
	require.NoError(t, err)

	var otherAccountID uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO accounts (name, status) VALUES ('Other', 'active') RETURNING id
	`).Scan(&otherAccountID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO api_keys (account_id, label, key_prefix, key_hash, lookup_digest)
		VALUES ($1, 'test', $2, $3, $4)
	`, otherAccountID, crypto.KeyPrefix(otherKey), hash, crypto.LookupDigest(otherKey))
	require.NoError(t, err)

	store := postgres.New(pool)
	form, err := store.CreateForm(ctx, uuid.MustParse(demoAccountID()), "Isolated", domain.FormDefinition{
		Fields: []domain.FieldDefinition{{ID: "x", Type: domain.FieldTypeText, Label: "X"}},
	})
	require.NoError(t, err)

	_, err = store.GetForm(ctx, form.ID, otherAccountID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestHealthAndReadyEndpoints(t *testing.T) {
	pool := setupDB(t)
	cfg := testConfig()
	router := api.NewRouter(cfg, postgres.New(pool), logger.New("error", "test"))
	server := httptest.NewServer(router)
	defer server.Close()

	resp, err := http.Get(server.URL + "/health")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	resp, err = http.Get(server.URL + "/ready")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set — skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	return pool
}

func testConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{Env: "test", LogLevel: "error"},
		Security: config.SecurityConfig{
			CORSAllowedOrigins:  []string{"*"},
			RateLimitRequests:   1000,
			RateLimitWindow:     time.Minute,
			MaxRequestBodyBytes: 1 << 20,
		},
	}
}

func createForm(t *testing.T, baseURL string, body map[string]any) string {
	t.Helper()
	status, resp := authedPost(baseURL+"/api/v1/forms", body)
	require.Equal(t, http.StatusCreated, status)
	var form map[string]any
	require.NoError(t, json.Unmarshal(resp, &form))
	return form["id"].(string)
}

func updateForm(t *testing.T, baseURL, formID string, body map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, baseURL+"/api/v1/forms/"+formID, jsonBody(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", demoAPIKey())
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func publishForm(t *testing.T, baseURL, formID string) string {
	t.Helper()
	status, resp := authedPost(baseURL+"/api/v1/forms/"+formID+"/publish", nil)
	require.Equal(t, http.StatusOK, status)
	var version map[string]any
	require.NoError(t, json.Unmarshal(resp, &version))
	return version["id"].(string)
}

func submitForm(t *testing.T, baseURL, formID string, data map[string]any) map[string]any {
	t.Helper()
	status, body := postJSON(baseURL+"/public/forms/"+formID+"/submit", data)
	require.Equal(t, http.StatusCreated, status)
	var sub map[string]any
	require.NoError(t, json.Unmarshal(body, &sub))
	return sub
}

func authedPost(url string, body map[string]any) (int, []byte) {
	req, _ := http.NewRequest(http.MethodPost, url, jsonBody(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", demoAPIKey())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

func postJSON(url string, body map[string]any) (int, []byte) {
	resp, err := http.Post(url, "application/json", jsonBody(body))
	if err != nil {
		panic(fmt.Sprintf("post failed: %v", err))
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

func jsonBody(v map[string]any) *bytes.Buffer {
	if v == nil {
		return bytes.NewBuffer(nil)
	}
	b, _ := json.Marshal(v)
	return bytes.NewBuffer(b)
}
