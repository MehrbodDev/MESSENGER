package token

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	first, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	second, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if first == "" || second == "" {
		t.Fatal("generated token is empty")
	}

	if first == second {
		t.Fatal("generated tokens should be different")
	}

	if len(first) != EncodedTokenLength {
		t.Fatalf("expected token length %d, got %d", EncodedTokenLength, len(first))
	}

	if !Validate(first) || !Validate(second) {
		t.Fatal("Generate() returned an invalid token")
	}
}

func TestValidate(t *testing.T) {
	validToken, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	if !Validate(validToken) {
		t.Fatal("Validate() rejected a valid token")
	}

	invalidTokens := []string{
		"",
		"test-token",
		strings.Repeat("a", EncodedTokenLength),
		strings.Repeat("!", EncodedTokenLength),
		validToken + "a",
	}

	for _, value := range invalidTokens {
		if Validate(value) {
			t.Errorf("Validate() accepted invalid token %q", value)
		}
	}
}

func TestHash(t *testing.T) {
	value := "test-token"

	first := Hash(value)
	second := Hash(value)

	if first != second {
		t.Fatal("same input should produce the same hash")
	}

	if bytes.Equal(first[:], []byte(value)) {
		t.Fatal("hash must not contain the original token")
	}
}

func TestVerify(t *testing.T) {
	value, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	expectedHash := Hash(value)

	if !Verify(value, expectedHash[:]) {
		t.Fatal("Verify() rejected a valid token")
	}

	wrongToken, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	if Verify(wrongToken, expectedHash[:]) {
		t.Fatal("Verify() accepted an invalid token")
	}
}

func TestVerifyInvalidHash(t *testing.T) {
	value, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	if Verify(value, nil) {
		t.Fatal("Verify() accepted an empty hash")
	}

	if Verify(value, []byte("short")) {
		t.Fatal("Verify() accepted a hash with invalid length")
	}

	if Verify("", make([]byte, 32)) {
		t.Fatal("Verify() accepted an empty token")
	}

	if Verify("test-token", make([]byte, 32)) {
		t.Fatal("Verify() accepted a malformed token")
	}
}

func TestDecodeHash(t *testing.T) {
	value := "test-token"
	expectedHash := Hash(value)

	encoded := base64.RawStdEncoding.EncodeToString(expectedHash[:])

	decoded, err := DecodeHash(encoded)
	if err != nil {
		t.Fatalf("DecodeHash() error = %v", err)
	}

	if !bytes.Equal(decoded, expectedHash[:]) {
		t.Fatal("decoded hash does not match original hash")
	}
}

func TestDecodeHashInvalidInput(t *testing.T) {
	_, err := DecodeHash("invalid-base64-%%%")
	if err == nil {
		t.Fatal("DecodeHash() accepted invalid base64")
	}
}
