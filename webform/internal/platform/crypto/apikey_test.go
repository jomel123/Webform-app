package crypto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jomel/webform/internal/platform/crypto"
)

func TestHashAndVerifyAPIKey(t *testing.T) {
	raw := "test-api-key-12345"
	hash, err := crypto.HashAPIKey(raw)
	require.NoError(t, err)
	assert.True(t, crypto.VerifyAPIKey(raw, hash))
	assert.False(t, crypto.VerifyAPIKey("wrong-key", hash))
}

func TestKeyPrefix(t *testing.T) {
	assert.Equal(t, "demo-api", crypto.KeyPrefix("demo-api-key-change-in-production"))
	assert.Equal(t, "short", crypto.KeyPrefix("short"))
}

func TestLookupDigestIsDeterministic(t *testing.T) {
	raw := "demo-api-key-change-in-production"
	d1 := crypto.LookupDigest(raw)
	d2 := crypto.LookupDigest(raw)
	assert.Equal(t, d1, d2)
	assert.NotEqual(t, d1, crypto.LookupDigest("other-key"))
}

func TestGenerateAPIKey(t *testing.T) {
	key, err := crypto.GenerateAPIKey("wf_test")
	require.NoError(t, err)
	assert.Contains(t, key, "wf_test_")
}
