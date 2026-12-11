
package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/security/token"
	"github.com/google/uuid"
)

type mockSessionRepository struct {
	createdSession *postgres.Session
	createErr      error
	validateErr    error
	rotateErr      error
	revokeErr      error

	called           bool
	receivedUserID   uuid.UUID
	receivedName     string
	receivedPlatform string
	accessHash       []byte
	refreshHash      []byte
	expiresAt        time.Time
	refreshExpiresAt time.Time

	validatedHash      []byte
	rotatedOldHash     []byte
	rotatedAccessHash  []byte
	rotatedRefreshHash []byte

	rotatedAccessExpiry  time.Time
	rotatedRefreshExpiry time.Time

	rotatedSession   *postgres.Session
	revokedUserID    uuid.UUID
	revokedSessionID uuid.UUID
}

func (m *mockSessionRepository) Create(
	ctx context.Context,
	userID uuid.UUID,
	deviceName string,
	platform string,
	accessTokenHash []byte,
	refreshTokenHash []byte,
	expiresAt time.Time,
	refreshExpiresAt time.Time,
) (*postgres.Session, error) {
	m.called = true
	m.receivedUserID = userID
	m.receivedName = deviceName
	m.receivedPlatform = platform
	m.accessHash = append([]byte(nil), accessTokenHash...)
	m.refreshHash = append([]byte(nil), refreshTokenHash...)
	m.expiresAt = expiresAt
	m.refreshExpiresAt = refreshExpiresAt

	if m.createErr != nil {
		return nil, m.createErr
	}

	return m.createdSession, nil
}

func (m *mockSessionRepository) ValidateAccessToken(
	ctx context.Context,
	accessTokenHash []byte,
) (*postgres.Session, error) {
	m.validatedHash = append([]byte(nil), accessTokenHash...)

	if m.validateErr != nil {
		return nil, m.validateErr
	}

	return m.rotatedSession, nil
}

func (m *mockSessionRepository) RotateRefreshToken(
	ctx context.Context,
	oldRefreshTokenHash []byte,
	newAccessTokenHash []byte,
	newRefreshTokenHash []byte,
	accessExpiresAt time.Time,
	refreshExpiresAt time.Time,
) (*postgres.Session, error) {
	m.rotatedOldHash = append([]byte(nil), oldRefreshTokenHash...)
	m.rotatedAccessHash = append([]byte(nil), newAccessTokenHash...)
	m.rotatedRefreshHash = append([]byte(nil), newRefreshTokenHash...)
	m.rotatedAccessExpiry = accessExpiresAt
	m.rotatedRefreshExpiry = refreshExpiresAt

	if m.rotateErr != nil {
		return nil, m.rotateErr
	}

	return m.rotatedSession, nil
}

func (m *mockSessionRepository) Revoke(
	ctx context.Context,
	userID uuid.UUID,
	sessionID uuid.UUID,
) error {
	m.revokedUserID = userID
	m.revokedSessionID = sessionID
	return m.revokeErr
}

func fixedServiceTime() time.Time {
	return time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
}

func generateTestToken(t *testing.T) string {
	t.Helper()

	value, err := token.Generate()
	if err != nil {
		t.Fatalf("token.Generate() error = %v", err)
	}

	return value
}

func TestCreateSuccess(t *testing.T) {
	userID := uuid.New()
	sessionID := uuid.New()

	mock := &mockSessionRepository{
		createdSession: &postgres.Session{
			ID:     sessionID,
			UserID: userID,
		},
	}

	service := NewService(mock)
	now := fixedServiceTime()
	service.now = func() time.Time { return now }

	result, err := service.Create(context.Background(), CreateInput{
		UserID:     userID,
		DeviceName: "Test Device",
		Platform:   "web",
	})

	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if result == nil {
		t.Fatal("Create() returned nil")
	}

	if result.SessionID != sessionID {
		t.Fatal("Create() returned the wrong session ID")
	}

	if !token.Validate(result.AccessToken) || !token.Validate(result.RefreshToken) {
		t.Fatal("Create() returned an invalid token")
	}

	if result.AccessToken == result.RefreshToken {
		t.Fatal("access and refresh tokens must be different")
	}

	if !mock.called {
		t.Fatal("repository Create() was not called")
	}

	if mock.receivedUserID != userID {
		t.Fatal("wrong user ID passed to repository")
	}

	if mock.receivedName != "Test Device" {
		t.Fatal("wrong device name passed to repository")
	}

	if mock.receivedPlatform != "web" {
		t.Fatal("wrong platform passed to repository")
	}

	if !token.Verify(result.AccessToken, mock.accessHash) {
		t.Fatal("access token hash does not match")
	}

	if !token.Verify(result.RefreshToken, mock.refreshHash) {
		t.Fatal("refresh token hash does not match")
	}

	if mock.expiresAt.Sub(now) != AccessTokenTTL {
		t.Fatal("incorrect access token expiration")
	}

	if mock.refreshExpiresAt.Sub(now) != RefreshTokenTTL {
		t.Fatal("incorrect refresh token expiration")
	}
}

func TestCreateInvalidUserID(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	_, err := service.Create(context.Background(), CreateInput{
		UserID: uuid.Nil,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if mock.called {
		t.Fatal("repository called with invalid user ID")
	}
}

func TestCreateRepositoryError(t *testing.T) {
	repositoryError := errors.New("database unavailable")
	mock := &mockSessionRepository{
		createErr: repositoryError,
	}

	service := NewService(mock)

	_, err := service.Create(context.Background(), CreateInput{
		UserID:     uuid.New(),
		DeviceName: "Test Device",
		Platform:   "web",
	})

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestCreateNilRepositoryResult(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	_, err := service.Create(context.Background(), CreateInput{
		UserID: uuid.New(),
	})

	if !errors.Is(err, ErrInvalidSessionResult) {
		t.Fatalf("expected ErrInvalidSessionResult, got %v", err)
	}
}

func TestValidateAccessTokenSuccess(t *testing.T) {
	rawToken := generateTestToken(t)

	expectedSession := &postgres.Session{
		ID:     uuid.New(),
		UserID: uuid.New(),
	}

	mock := &mockSessionRepository{
		rotatedSession: expectedSession,
	}

	service := NewService(mock)

	result, err := service.ValidateAccessToken(
		context.Background(),
		rawToken,
	)
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}

	if result != expectedSession {
		t.Fatal("ValidateAccessToken() returned the wrong session")
	}

	expectedHash := token.Hash(rawToken)

	if !token.Verify(rawToken, mock.validatedHash) {
		t.Fatal("repository received an incorrect token hash")
	}

	if len(mock.validatedHash) != len(expectedHash) {
		t.Fatal("incorrect access token hash length")
	}
}

func TestValidateAccessTokenInvalidInput(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	invalidTokens := []string{
		"",
		"test-access-token",
		"invalid-token",
	}

	for _, value := range invalidTokens {
		_, err := service.ValidateAccessToken(context.Background(), value)

		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput for %q, got %v", value, err)
		}
	}

	if mock.validatedHash != nil {
		t.Fatal("repository should not be called")
	}
}

func TestValidateAccessTokenRepositoryError(t *testing.T) {
	rawToken := generateTestToken(t)
	repositoryError := postgres.ErrAccessTokenInvalid

	mock := &mockSessionRepository{
		validateErr: repositoryError,
	}

	service := NewService(mock)

	_, err := service.ValidateAccessToken(
		context.Background(),
		rawToken,
	)

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestValidateAccessTokenNilRepositoryResult(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	_, err := service.ValidateAccessToken(
		context.Background(),
		generateTestToken(t),
	)

	if !errors.Is(err, ErrInvalidSessionResult) {
		t.Fatalf("expected ErrInvalidSessionResult, got %v", err)
	}
}

func TestRefreshSuccess(t *testing.T) {
	oldRefreshToken := generateTestToken(t)
	sessionID := uuid.New()

	mock := &mockSessionRepository{
		rotatedSession: &postgres.Session{
			ID: sessionID,
		},
	}

	service := NewService(mock)
	now := fixedServiceTime()
	service.now = func() time.Time { return now }

	result, err := service.Refresh(
		context.Background(),
		oldRefreshToken,
	)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	if result == nil {
		t.Fatal("Refresh() returned nil")
	}

	if result.SessionID != sessionID {
		t.Fatal("Refresh() returned the wrong session ID")
	}

	if !token.Validate(result.AccessToken) || !token.Validate(result.RefreshToken) {
		t.Fatal("Refresh() returned invalid tokens")
	}

	if result.AccessToken == result.RefreshToken {
		t.Fatal("access and refresh tokens must be different")
	}

	if result.RefreshToken == oldRefreshToken {
		t.Fatal("refresh token was not rotated")
	}

	if !token.Verify(oldRefreshToken, mock.rotatedOldHash) {
		t.Fatal("old refresh token hash does not match")
	}

	if !token.Verify(result.AccessToken, mock.rotatedAccessHash) {
		t.Fatal("new access token hash does not match")
	}

	if !token.Verify(result.RefreshToken, mock.rotatedRefreshHash) {
		t.Fatal("new refresh token hash does not match")
	}

	if mock.rotatedAccessExpiry.Sub(now) != AccessTokenTTL {
		t.Fatal("incorrect access token expiration")
	}

	if mock.rotatedRefreshExpiry.Sub(now) != RefreshTokenTTL {
		t.Fatal("incorrect refresh token expiration")
	}
}

func TestRefreshInvalidInput(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	invalidTokens := []string{
		"",
		"old-refresh-token",
		"invalid-token",
	}

	for _, value := range invalidTokens {
		_, err := service.Refresh(context.Background(), value)

		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput for %q, got %v", value, err)
		}
	}

	if mock.rotatedOldHash != nil {
		t.Fatal("repository should not be called")
	}
}

func TestRefreshReplayError(t *testing.T) {
	refreshToken := generateTestToken(t)

	mock := &mockSessionRepository{
		rotateErr: postgres.ErrRefreshTokenReuse,
	}

	service := NewService(mock)

	_, err := service.Refresh(
		context.Background(),
		refreshToken,
	)

	if !errors.Is(err, postgres.ErrRefreshTokenReuse) {
		t.Fatalf("expected ErrRefreshTokenReuse, got %v", err)
	}
}

func TestRefreshExpiredError(t *testing.T) {
	refreshToken := generateTestToken(t)

	mock := &mockSessionRepository{
		rotateErr: postgres.ErrRefreshTokenExpired,
	}

	service := NewService(mock)

	_, err := service.Refresh(
		context.Background(),
		refreshToken,
	)

	if !errors.Is(err, postgres.ErrRefreshTokenExpired) {
		t.Fatalf("expected ErrRefreshTokenExpired, got %v", err)
	}
}

func TestRefreshRepositoryError(t *testing.T) {
	refreshToken := generateTestToken(t)
	repositoryError := errors.New("database unavailable")

	mock := &mockSessionRepository{
		rotateErr: repositoryError,
	}

	service := NewService(mock)

	_, err := service.Refresh(
		context.Background(),
		refreshToken,
	)

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestRefreshNilRepositoryResult(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	_, err := service.Refresh(
		context.Background(),
		generateTestToken(t),
	)

	if !errors.Is(err, ErrInvalidSessionResult) {
		t.Fatalf("expected ErrInvalidSessionResult, got %v", err)
	}
}

func TestRevokeSuccess(t *testing.T) {
	userID := uuid.New()
	sessionID := uuid.New()

	mock := &mockSessionRepository{}
	service := NewService(mock)

	err := service.Revoke(context.Background(), userID, sessionID)
	if err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}

	if mock.revokedUserID != userID {
		t.Fatal("wrong user ID passed to repository")
	}

	if mock.revokedSessionID != sessionID {
		t.Fatal("wrong session ID passed to repository")
	}
}

func TestRevokeInvalidInput(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	err := service.Revoke(context.Background(), uuid.Nil, uuid.New())

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if mock.revokedUserID != uuid.Nil {
		t.Fatal("repository should not be called")
	}
}

func TestRevokeRepositoryError(t *testing.T) {
	repositoryError := errors.New("database unavailable")

	mock := &mockSessionRepository{
		revokeErr: repositoryError,
	}

	service := NewService(mock)

	err := service.Revoke(context.Background(), uuid.New(), uuid.New())

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestServiceWithoutRepository(t *testing.T) {
	service := NewService(nil)
	ctx := context.Background()

	if _, err := service.Create(ctx, CreateInput{UserID: uuid.New()}); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Create(): expected ErrInvalidService, got %v", err)
	}

	if _, err := service.ValidateAccessToken(ctx, generateTestToken(t)); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateAccessToken(): expected ErrInvalidService, got %v", err)
	}

	if _, err := service.Refresh(ctx, generateTestToken(t)); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Refresh(): expected ErrInvalidService, got %v", err)
	}

	if err := service.Revoke(ctx, uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Revoke(): expected ErrInvalidService, got %v", err)
	}
}

func TestNilService(t *testing.T) {
	var service *Service
	ctx := context.Background()

	if _, err := service.Create(ctx, CreateInput{UserID: uuid.New()}); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Create(): expected ErrInvalidService, got %v", err)
	}

	if _, err := service.ValidateAccessToken(ctx, generateTestToken(t)); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateAccessToken(): expected ErrInvalidService, got %v", err)
	}

	if _, err := service.Refresh(ctx, generateTestToken(t)); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Refresh(): expected ErrInvalidService, got %v", err)
	}

	if err := service.Revoke(ctx, uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidService) {
		t.Errorf("Revoke(): expected ErrInvalidService, got %v", err)
	}
}

func TestCancelledContext(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := service.Create(ctx, CreateInput{UserID: uuid.New()}); !errors.Is(err, context.Canceled) {
		t.Errorf("Create(): expected context.Canceled, got %v", err)
	}

	if _, err := service.ValidateAccessToken(ctx, generateTestToken(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("ValidateAccessToken(): expected context.Canceled, got %v", err)
	}

	if _, err := service.Refresh(ctx, generateTestToken(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("Refresh(): expected context.Canceled, got %v", err)
	}

	if err := service.Revoke(ctx, uuid.New(), uuid.New()); !errors.Is(err, context.Canceled) {
		t.Errorf("Revoke(): expected context.Canceled, got %v", err)
	}

	if mock.called || mock.validatedHash != nil || mock.rotatedOldHash != nil {
		t.Fatal("repository should not be called with a cancelled context")
	}

	if mock.revokedUserID != uuid.Nil {
		t.Fatal("repository Revoke() should not be called")
	}
}

func TestNilContext(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewService(mock)

	if _, err := service.Create(nil, CreateInput{UserID: uuid.New()}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Create(): expected ErrInvalidInput, got %v", err)
	}

	if _, err := service.ValidateAccessToken(nil, generateTestToken(t)); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("ValidateAccessToken(): expected ErrInvalidInput, got %v", err)
	}

	if _, err := service.Refresh(nil, generateTestToken(t)); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Refresh(): expected ErrInvalidInput, got %v", err)
	}

	if err := service.Revoke(nil, uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Revoke(): expected ErrInvalidInput, got %v", err)
	}
}
