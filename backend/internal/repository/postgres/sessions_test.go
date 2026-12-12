package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func testSessionRepository(t *testing.T) (*SessionRepository, *UserRepository) {
	t.Helper()

	userRepo := testUserRepository(t)

	return NewSessionRepository(userRepo.pool), userRepo
}

func createTestSession(t *testing.T, repo *SessionRepository, userRepo *UserRepository) (*Session, []byte, []byte) {
	t.Helper()

	ctx := context.Background()

	username := "session_" + uuid.NewString()[:8]

	user, err := userRepo.Create(ctx, username, "Session Test User", "test-password-hash")
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	// Deleting the user cascades to credentials, devices, sessions, and
	// refresh-token history, keeping the shared test database clean.
	t.Cleanup(func() {
		_, err := userRepo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		)
		if err != nil {
			t.Errorf("cleanup session test user: %v", err)
		}
	})

	accessHash := make([]byte, 32)
	refreshHash := make([]byte, 32)

	if _, err := rand.Read(accessHash); err != nil {
		t.Fatalf("generate access hash: %v", err)
	}

	if _, err := rand.Read(refreshHash); err != nil {
		t.Fatalf("generate refresh hash: %v", err)
	}

	now := time.Now()

	session, err := repo.Create(
		ctx,
		user.ID,
		"Integration Test Device",
		"web",
		accessHash,
		refreshHash,
		now.Add(15*time.Minute),
		now.Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}

	return session, accessHash, refreshHash
}

func randomTestHash(t *testing.T) []byte {
	t.Helper()

	hash := make([]byte, 32)

	if _, err := rand.Read(hash); err != nil {
		t.Fatalf("generate test hash: %v", err)
	}

	return hash
}

func TestSessionRepositoryCreateAndGet(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, _, _ := createTestSession(t, repo, userRepo)

	if created.ID == uuid.Nil {
		t.Fatal("Create() returned an empty session ID")
	}

	if created.UserID == uuid.Nil {
		t.Fatal("Create() returned an empty user ID")
	}

	if created.DeviceID == uuid.Nil {
		t.Fatal("Create() returned an empty device ID")
	}

	got, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.ID != created.ID {
		t.Fatal("GetByID() returned the wrong session")
	}

	if got.UserID != created.UserID {
		t.Fatal("GetByID() returned the wrong user ID")
	}

	if got.DeviceID != created.DeviceID {
		t.Fatal("GetByID() returned the wrong device ID")
	}
}

func TestSessionRepositoryCreateInvalidInput(t *testing.T) {
	repo, _ := testSessionRepository(t)
	ctx := context.Background()

	validHash := make([]byte, 32)
	now := time.Now()

	tests := []struct {
		name             string
		userID           uuid.UUID
		deviceName       string
		platform         string
		accessHash       []byte
		refreshHash      []byte
		expiresAt        time.Time
		refreshExpiresAt time.Time
	}{
		{
			name:             "empty user ID",
			userID:           uuid.Nil,
			deviceName:       "Test Device",
			platform:         "web",
			accessHash:       validHash,
			refreshHash:      validHash,
			expiresAt:        now.Add(time.Minute),
			refreshExpiresAt: now.Add(time.Hour),
		},
		{
			name:             "empty device name",
			userID:           uuid.New(),
			deviceName:       "",
			platform:         "web",
			accessHash:       validHash,
			refreshHash:      validHash,
			expiresAt:        now.Add(time.Minute),
			refreshExpiresAt: now.Add(time.Hour),
		},
		{
			name:             "invalid platform",
			userID:           uuid.New(),
			deviceName:       "Test Device",
			platform:         "unknown",
			accessHash:       validHash,
			refreshHash:      validHash,
			expiresAt:        now.Add(time.Minute),
			refreshExpiresAt: now.Add(time.Hour),
		},
		{
			name:             "invalid access hash length",
			userID:           uuid.New(),
			deviceName:       "Test Device",
			platform:         "web",
			accessHash:       []byte("invalid"),
			refreshHash:      validHash,
			expiresAt:        now.Add(time.Minute),
			refreshExpiresAt: now.Add(time.Hour),
		},
		{
			name:             "invalid refresh expiry",
			userID:           uuid.New(),
			deviceName:       "Test Device",
			platform:         "web",
			accessHash:       validHash,
			refreshHash:      validHash,
			expiresAt:        now.Add(time.Hour),
			refreshExpiresAt: now.Add(time.Minute),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.Create(
				ctx,
				tt.userID,
				tt.deviceName,
				tt.platform,
				tt.accessHash,
				tt.refreshHash,
				tt.expiresAt,
				tt.refreshExpiresAt,
			)

			if !errors.Is(err, ErrInvalidSessionInput) {
				t.Fatalf("expected ErrInvalidSessionInput, got %v", err)
			}
		})
	}
}

func TestSessionRepositoryValidateAccessToken(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, accessHash, _ := createTestSession(t, repo, userRepo)

	got, err := repo.ValidateAccessToken(ctx, accessHash)
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}

	if got.ID != created.ID {
		t.Fatal("ValidateAccessToken() returned the wrong session")
	}
}

func TestSessionRepositoryValidateAccessTokenInvalid(t *testing.T) {
	repo, _ := testSessionRepository(t)
	ctx := context.Background()

	_, err := repo.ValidateAccessToken(ctx, []byte("invalid"))

	if !errors.Is(err, ErrAccessTokenInvalid) {
		t.Fatalf("expected ErrAccessTokenInvalid, got %v", err)
	}
}

func TestSessionRepositoryValidateAccessTokenExpired(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, accessHash, _ := createTestSession(t, repo, userRepo)

	_, err := repo.pool.Exec(ctx, `
		UPDATE sessions
		SET expires_at = NOW() - INTERVAL '1 minute'
		WHERE id = $1
	`, created.ID)
	if err != nil {
		t.Fatalf("expire access token: %v", err)
	}

	_, err = repo.ValidateAccessToken(ctx, accessHash)

	if !errors.Is(err, ErrAccessTokenInvalid) {
		t.Fatalf("expected ErrAccessTokenInvalid, got %v", err)
	}
}

func TestSessionRepositoryRotateRefreshToken(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, oldAccessHash, oldRefreshHash := createTestSession(t, repo, userRepo)

	newAccessHash := randomTestHash(t)
	newRefreshHash := randomTestHash(t)

	now := time.Now()

	rotated, err := repo.RotateRefreshToken(
		ctx,
		oldRefreshHash,
		newAccessHash,
		newRefreshHash,
		now.Add(15*time.Minute),
		now.Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("RotateRefreshToken() error = %v", err)
	}

	if rotated.ID != created.ID {
		t.Fatal("RotateRefreshToken() returned the wrong session")
	}

	if rotated.LastUsedAt == nil {
		t.Fatal("RotateRefreshToken() did not update last_used_at")
	}

	if _, err := repo.ValidateAccessToken(ctx, oldAccessHash); !errors.Is(err, ErrAccessTokenInvalid) {
		t.Fatalf("expected old access token to be invalid, got %v", err)
	}

	got, err := repo.ValidateAccessToken(ctx, newAccessHash)
	if err != nil {
		t.Fatalf("ValidateAccessToken() with new hash error = %v", err)
	}

	if got.ID != created.ID {
		t.Fatal("new access token belongs to the wrong session")
	}

	var historyExists bool

	err = repo.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM session_refresh_tokens
			WHERE session_id = $1
			  AND token_hash = $2
			  AND consumed_at IS NULL
		)
	`, created.ID, newRefreshHash).Scan(&historyExists)

	if err != nil {
		t.Fatalf("check replacement refresh token history: %v", err)
	}

	if !historyExists {
		t.Fatal("replacement refresh token was not recorded")
	}
}

func TestSessionRepositoryRefreshTokenReuseRevokesSession(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, _, oldRefreshHash := createTestSession(t, repo, userRepo)

	newAccessHash := randomTestHash(t)
	newRefreshHash := randomTestHash(t)

	now := time.Now()

	_, err := repo.RotateRefreshToken(
		ctx,
		oldRefreshHash,
		newAccessHash,
		newRefreshHash,
		now.Add(15*time.Minute),
		now.Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("first token rotation: %v", err)
	}

	_, err = repo.RotateRefreshToken(
		ctx,
		oldRefreshHash,
		randomTestHash(t),
		randomTestHash(t),
		now.Add(15*time.Minute),
		now.Add(30*24*time.Hour),
	)

	if !errors.Is(err, ErrRefreshTokenReuse) {
		t.Fatalf("expected ErrRefreshTokenReuse, got %v", err)
	}

	_, err = repo.GetByID(ctx, created.ID)

	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected revoked session to be unavailable, got %v", err)
	}
}

func TestSessionRepositoryExpiredRefreshToken(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, _, refreshHash := createTestSession(t, repo, userRepo)

	_, err := repo.pool.Exec(ctx, `
		UPDATE session_refresh_tokens
		SET expires_at = NOW() - INTERVAL '1 minute'
		WHERE session_id = $1
		  AND token_hash = $2
	`, created.ID, refreshHash)
	if err != nil {
		t.Fatalf("expire refresh token: %v", err)
	}

	_, err = repo.RotateRefreshToken(
		ctx,
		refreshHash,
		randomTestHash(t),
		randomTestHash(t),
		time.Now().Add(15*time.Minute),
		time.Now().Add(30*24*time.Hour),
	)

	if !errors.Is(err, ErrRefreshTokenExpired) {
		t.Fatalf("expected ErrRefreshTokenExpired, got %v", err)
	}
}

func TestSessionRepositoryRevoke(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, accessHash, _ := createTestSession(t, repo, userRepo)

	err := repo.Revoke(ctx, created.UserID, created.ID)
	if err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}

	_, err = repo.GetByID(ctx, created.ID)

	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after revoke, got %v", err)
	}

	_, err = repo.ValidateAccessToken(ctx, accessHash)

	if !errors.Is(err, ErrAccessTokenInvalid) {
		t.Fatalf("expected access token to be invalid after revoke, got %v", err)
	}
}

func TestSessionRepositoryRevokeWrongUser(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, _, _ := createTestSession(t, repo, userRepo)

	err := repo.Revoke(ctx, uuid.New(), created.ID)

	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestSessionRepositoryConcurrentRefreshTokenRotation(t *testing.T) {
	repo, userRepo := testSessionRepository(t)
	ctx := context.Background()

	created, _, oldRefreshHash := createTestSession(t, repo, userRepo)

	const workers = 2

	type result struct {
		err error
	}

	start := make(chan struct{})
	results := make(chan result, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			newAccessHash := randomTestHash(t)
			newRefreshHash := randomTestHash(t)

			<-start

			now := time.Now()

			_, err := repo.RotateRefreshToken(
				ctx,
				oldRefreshHash,
				newAccessHash,
				newRefreshHash,
				now.Add(15*time.Minute),
				now.Add(30*24*time.Hour),
			)

			results <- result{err: err}
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	var (
		successCount int
		reuseCount   int
	)

	for result := range results {
		switch {
		case result.err == nil:
			successCount++

		case errors.Is(result.err, ErrRefreshTokenReuse):
			reuseCount++

		default:
			t.Fatalf("unexpected concurrent rotation error: %v", result.err)
		}
	}

	if successCount != 1 {
		t.Fatalf("expected exactly one successful rotation, got %d", successCount)
	}

	if reuseCount != 1 {
		t.Fatalf("expected exactly one replay detection, got %d", reuseCount)
	}

	_, err := repo.GetByID(ctx, created.ID)

	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected session to be revoked after concurrent reuse, got %v", err)
	}
}
