package token

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
)

const (
	TokenLength        = 32
	EncodedTokenLength = 43
)

var ErrInvalidToken = errors.New("invalid token")

// Generate creates a cryptographically secure random token.
func Generate() (string, error) {
	raw := make([]byte, TokenLength)

	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Validate checks whether a token has the expected encoding and length.
func Validate(value string) bool {
	if len(value) != EncodedTokenLength {
		return false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != TokenLength {
		return false
	}

	return base64.RawURLEncoding.EncodeToString(decoded) == value
}

// Hash returns the SHA-256 digest of a token.
func Hash(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

// Verify compares a token with its expected SHA-256 hash.
func Verify(value string, expectedHash []byte) bool {
	if !Validate(value) || len(expectedHash) != sha256.Size {
		return false
	}

	actualHash := Hash(value)

	return subtle.ConstantTimeCompare(
		actualHash[:],
		expectedHash,
	) == 1
}

// DecodeHash decodes a 32-byte hash from its base64 representation.
func DecodeHash(encoded string) ([]byte, error) {
	decoded, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) != sha256.Size {
		return nil, ErrInvalidToken
	}

	return decoded, nil
}
