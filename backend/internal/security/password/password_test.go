package password

import (
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	password := "Correct-Horse-Battery-42!"

	hash, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatal("Hash() did not produce an Argon2id hash")
	}

	ok, err := Verify(password, hash)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	if !ok {
		t.Fatal("Verify() rejected the correct password")
	}
}

func TestVerifyWrongPassword(t *testing.T) {
	hash, err := Hash("Correct-Horse-Battery-42!")
	if err != nil {
		t.Fatal(err)
	}

	ok, err := Verify("Wrong-Password-123!", hash)
	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("Verify() accepted an incorrect password")
	}
}

func TestDifferentSalts(t *testing.T) {
	password := "Correct-Horse-Battery-42!"

	hash1, err := Hash(password)
	if err != nil {
		t.Fatal(err)
	}

	hash2, err := Hash(password)
	if err != nil {
		t.Fatal(err)
	}

	if hash1 == hash2 {
		t.Fatal("identical hashes generated for the same password")
	}
}

func TestEmptyPassword(t *testing.T) {
	_, err := Hash("")
	if !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("expected ErrEmptyPassword, got %v", err)
	}
}

func TestMalformedHash(t *testing.T) {
	_, err := Verify("some-password", "invalid-hash")
	if !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("expected ErrInvalidHash, got %v", err)
	}
}

func TestPasswordTooLong(t *testing.T) {
	password := strings.Repeat("a", maxPasswordBytes+1)

	_, err := Hash(password)
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}
