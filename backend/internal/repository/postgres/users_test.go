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
		t.Fatal("MESSENGER_TEST_DATABASE_URL must be set")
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

	var databaseName string
	if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		pool.Close()
		t.Fatalf("get test database name: %v", err)
	}

	if !strings.HasSuffix(databaseName, "_test") {
		pool.Close()
		t.Fatalf(
			"refusing to run integration tests against non-test database %q",
			databaseName,
		)
	}

	t.Cleanup(pool.Close)

	return NewUserRepository(pool)
}

func createTestUsername() string {
	return "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
}

func TestUserRepositoryCreateAndGet(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := createTestUsername()
	displayName := "Test User"
	passwordHash := "test-password-hash"

	user, err := repo.Create(ctx, username, displayName, passwordHash)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if user == nil {
		t.Fatal("expected user, got nil")
	}

	if user.Username != username {
		t.Errorf("username = %q, want %q", user.Username, username)
	}

	if user.DisplayName != displayName {
		t.Errorf("display name = %q, want %q", user.DisplayName, displayName)
	}

	if user.Status != "active" {
		t.Errorf("status = %q, want %q", user.Status, "active")
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		)
		if err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	foundByUsername, err := repo.GetByUsername(ctx, username)
	if err != nil {
		t.Fatalf("get user by username: %v", err)
	}

	if foundByUsername.ID != user.ID {
		t.Errorf("user ID = %v, want %v", foundByUsername.ID, user.ID)
	}

	foundByID, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("get user by ID: %v", err)
	}

	if foundByID.Username != username {
		t.Errorf("username = %q, want %q", foundByID.Username, username)
	}

	foundPasswordHash, err := repo.GetPasswordHash(ctx, user.ID)
	if err != nil {
		t.Fatalf("get password hash: %v", err)
	}

	if foundPasswordHash != passwordHash {
		t.Error("password hash does not match")
	}
}

func TestUserRepositoryCreateRejectsInvalidInput(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	tests := []struct {
		name         string
		username     string
		displayName  string
		passwordHash string
	}{
		{
			name:         "empty username",
			username:     "",
			displayName:  "Test User",
			passwordHash: "hash",
		},
		{
			name:         "short username",
			username:     "ab",
			displayName:  "Test User",
			passwordHash: "hash",
		},
		{
			name:         "invalid username characters",
			username:     "test-user",
			displayName:  "Test User",
			passwordHash: "hash",
		},
		{
			name:         "empty display name",
			username:     createTestUsername(),
			displayName:  "",
			passwordHash: "hash",
		},
		{
			name:         "empty password hash",
			username:     createTestUsername(),
			displayName:  "Test User",
			passwordHash: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.Create(
				ctx,
				tt.username,
				tt.displayName,
				tt.passwordHash,
			)

			if !errors.Is(err, ErrInvalidUserInput) {
				t.Fatalf("error = %v, want %v", err, ErrInvalidUserInput)
			}
		})
	}
}

func TestUserRepositoryDuplicateUsername(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := createTestUsername()

	user, err := repo.Create(ctx, username, "First User", "hash")
	if err != nil {
		t.Fatalf("create first user: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		)
		if err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	_, err = repo.Create(ctx, username, "Second User", "another-hash")
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("error = %v, want %v", err, ErrUsernameTaken)
	}
}

func TestUserRepositoryGetNotFound(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	_, err := repo.GetByUsername(ctx, createTestUsername())
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("GetByUsername error = %v, want %v", err, ErrUserNotFound)
	}

	_, err = repo.GetByID(ctx, uuid.New())
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("GetByID error = %v, want %v", err, ErrUserNotFound)
	}

	_, err = repo.GetPasswordHash(ctx, uuid.New())
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("GetPasswordHash error = %v, want %v", err, ErrUserNotFound)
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
			name:  "valid username",
			input: "mehrbod_123",
			want:  "mehrbod_123",
		},
		{
			name:  "uppercase username",
			input: "Mehrbod",
			want:  "mehrbod",
		},
		{
			name:  "trim whitespace",
			input: "  mehrbod  ",
			want:  "mehrbod",
		},
		{
			name:    "empty username",
			input:   "",
			wantErr: true,
		},
		{
			name:    "too short",
			input:   "ab",
			wantErr: true,
		},
		{
			name:    "invalid characters",
			input:   "user-name",
			wantErr: true,
		},
		{
			name:    "unicode username",
			input:   "کاربر",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeUsername(tt.input)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidUserInput) {
					t.Fatalf("error = %v, want %v", err, ErrInvalidUserInput)
				}
				return
			}

			if err != nil {
				t.Fatalf("normalizeUsername() error = %v", err)
			}

			if got != tt.want {
				t.Errorf("normalizeUsername() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUserRepositoryCreateNormalizesUsername(t *testing.T) {
	repo := testUserRepository(t)
	ctx := context.Background()

	username := "Norm_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]

	user, err := repo.Create(
		ctx,
		"  "+strings.ToUpper(username)+"  ",
		"Test User",
		"hash",
	)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		)
		if err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	want := strings.ToLower(username)
	if user.Username != want {
		t.Fatalf("username = %q, want %q", user.Username, want)
	}

	got, err := repo.GetByUsername(ctx, "  "+strings.ToUpper(username)+"  ")
	if err != nil {
		t.Fatalf("get user by username: %v", err)
	}

	if got.ID != user.ID {
		t.Fatal("GetByUsername returned the wrong user")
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
				t.Fatalf("error = %v, want %v", err, ErrInvalidUserInput)
			}
		})
	}
}
