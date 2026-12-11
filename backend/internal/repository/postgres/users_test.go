package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testUserRepository(t *testing.T) *UserRepository {
	t.Helper()

	databaseURL := os.Getenv("MESSENGER_TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://messenger:local-dev-change-me@localhost:5432/messenger?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test database: %v", err)
	}

	t.Cleanup(pool.Close)

	return NewUserRepository(pool)
}

func TestUserRepositoryCreateAndGet(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := "test_" + uuid.NewString()[:8]
	passwordHash := "$argon2id$test-hash"

	user, err := repo.Create(ctx, username, "Test User", passwordHash)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if user.ID == uuid.Nil {
		t.Fatal("Create() returned an empty user ID")
	}

	if user.Username != username {
		t.Fatalf("username = %q, want %q", user.Username, username)
	}

	if user.Status != "active" {
		t.Fatalf("status = %q, want active", user.Status)
	}

	gotByID, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if gotByID.ID != user.ID {
		t.Fatal("GetByID() returned the wrong user")
	}

	gotByUsername, err := repo.GetByUsername(ctx, username)
	if err != nil {
		t.Fatalf("GetByUsername() error = %v", err)
	}

	if gotByUsername.ID != user.ID {
		t.Fatal("GetByUsername() returned the wrong user")
	}

	var storedHash string
	err = repo.pool.QueryRow(ctx, `
		SELECT password_hash
		FROM user_credentials
		WHERE user_id = $1
	`, user.ID).Scan(&storedHash)
	if err != nil {
		t.Fatalf("read stored password hash: %v", err)
	}

	if storedHash != passwordHash {
		t.Fatal("stored password hash does not match")
	}
}

func TestUserRepositoryDuplicateUsername(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := "duplicate_" + uuid.NewString()[:8]

	_, err := repo.Create(ctx, username, "First User", "hash-one")
	if err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	_, err = repo.Create(ctx, username, "Second User", "hash-two")
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestUserRepositoryNotFound(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	_, err = repo.GetByUsername(ctx, "missing_"+uuid.NewString()[:8])
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestNormalizeUsername(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "lowercase normalization",
			input: "MehrBod",
			want:  "mehrbod",
		},
		{
			name:  "trim whitespace",
			input: "  mehrbod  ",
			want:  "mehrbod",
		},
		{
			name:  "valid username with numbers and underscore",
			input: "user_123",
			want:  "user_123",
		},
		{
			name:    "too short",
			input:   "ab",
			wantErr: true,
		},
		{
			name:    "too long",
			input:   strings.Repeat("a", 33),
			wantErr: true,
		},
		{
			name:    "internal whitespace",
			input:   "mehr bod",
			wantErr: true,
		},
		{
			name:    "special characters",
			input:   "mehrbod@",
			wantErr: true,
		},
		{
			name:    "unicode characters",
			input:   "mehrböd",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeUsername(tt.input)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidUserInput) {
					t.Fatalf("expected ErrInvalidUserInput, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("normalizeUsername() error = %v", err)
			}

			if got != tt.want {
				t.Fatalf("normalizeUsername() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUserRepositoryCreateNormalizesUsername(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := "Norm_" + uuid.NewString()[:8]

	user, err := repo.Create(
		ctx,
		"  "+strings.ToUpper(username)+"  ",
		"Test User",
		"hash",
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	want := strings.ToLower(username)
	if user.Username != want {
		t.Fatalf("username = %q, want %q", user.Username, want)
	}

	got, err := repo.GetByUsername(ctx, "  "+strings.ToUpper(username)+"  ")
	if err != nil {
		t.Fatalf("GetByUsername() error = %v", err)
	}

	if got.ID != user.ID {
		t.Fatal("GetByUsername() returned the wrong user")
	}
}

func TestUserRepositoryRejectsInvalidUsername(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	invalidUsernames := []string{
		"ab",
		"invalid username",
		"user@name",
		"mehrböd",
		strings.Repeat("a", 33),
	}

	for _, username := range invalidUsernames {
		t.Run(username, func(t *testing.T) {
			_, err := repo.Create(ctx, username, "Test User", "hash")

			if !errors.Is(err, ErrInvalidUserInput) {
				t.Fatalf("expected ErrInvalidUserInput, got %v", err)
			}
		})
	}
}
