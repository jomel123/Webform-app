package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const (
	KeyPrefixLength = 8
	BcryptCost      = bcrypt.DefaultCost
)

// HashAPIKey returns a bcrypt hash of the raw API key.
func HashAPIKey(raw string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), BcryptCost)
	if err != nil {
		return "", fmt.Errorf("hash api key: %w", err)
	}
	return string(hash), nil
}

// VerifyAPIKey compares a raw key against a stored bcrypt hash.
func VerifyAPIKey(raw, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw)) == nil
}

// KeyPrefix returns the first N characters used for indexed lookup.
func KeyPrefix(raw string) string {
	if len(raw) <= KeyPrefixLength {
		return raw
	}
	return raw[:KeyPrefixLength]
}

// GenerateAPIKey creates a cryptographically random API key with the given prefix label.
func GenerateAPIKey(label string) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}
	return fmt.Sprintf("%s_%s", label, hex.EncodeToString(b)), nil
}

// LookupDigest returns a SHA-256 hex digest for constant-time indexed lookup.
func LookupDigest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
