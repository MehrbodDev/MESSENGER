package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
	"github.com/google/uuid"
)

type mockSessionLifecycle struct {
	createFunc   func(context.Context, session.CreateInput) (*session.TokenPair, error)
	refreshFunc  func(context.Context, string) (*session.TokenPair, error)
	validateFunc func(context.Context, string) (*postgres.Session, error)
	revokeFunc   func(context.Context, uuid.UUID, uuid.UUID) error
}

func (m *mockSessionLifecycle) Create(
	ctx context.Context,
	input session.CreateInput,
) (*session.TokenPair, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, input)
	}
	return nil, errors.New("unexpected Create call")
}

func (m *mockSessionLifecycle) Refresh(
	ctx context.Context,
	refreshToken string,
) (*session.TokenPair, error) {
	if m.refreshFunc != nil {
		return m.refreshFunc(ctx, refreshToken)
	}
	return nil, errors.New("unexpected Refresh call")
}

func (m *mockSessionLifecycle) ValidateAccessToken(
	ctx context.Context,
	accessToken string,
) (*postgres.Session, error) {
	if m.validateFunc != nil {
		return m.validateFunc(ctx, accessToken)
	}
	return nil, errors.New("unexpected ValidateAccessToken call")
}

func (m *mockSessionLifecycle) Revoke(
	ctx context.Context,
	userID uuid.UUID,
	sessionID uuid.UUID,
) error {
	if m.revokeFunc != nil {
		return m.revokeFunc(ctx, userID, sessionID)
	}
	return errors.New("unexpected Revoke call")
}

func newLifecycleTestHandler(
	lifecycle *mockSessionLifecycle,
) http.Handler {
	mux := http.NewServeMux()

	handler := NewAuthHandler(
		&mockIdentityService{},
		lifecycle,
	)

	handler.RegisterRoutes(mux)

	return mux
}

func TestRefreshSuccess(t *testing.T) {
	expected := &session.TokenPair{
		AccessToken:  "new-access-token",
		RefreshToken: "new-refresh-token",
	}

	mock := &mockSessionLifecycle{
		refreshFunc: func(
			_ context.Context,
			refreshToken string,
		) (*session.TokenPair, error) {
			if refreshToken != "old-refresh-token" {
				t.Fatalf("unexpected refresh token: %s", refreshToken)
			}
			return expected, nil
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		bytes.NewBufferString(`{"refresh_token":"old-refresh-token"}`),
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusOK, rec.Code, rec.Body.String())
	}

	var response loginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.AccessToken != expected.AccessToken {
		t.Fatalf("unexpected access token: %s", response.AccessToken)
	}

	if response.RefreshToken != expected.RefreshToken {
		t.Fatalf("unexpected refresh token: %s", response.RefreshToken)
	}
}

func TestRefreshInvalidToken(t *testing.T) {
	mock := &mockSessionLifecycle{
		refreshFunc: func(
			_ context.Context,
			_ string,
		) (*session.TokenPair, error) {
			return nil, postgres.ErrRefreshTokenNotFound
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		bytes.NewBufferString(`{"refresh_token":"invalid-token"}`),
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, rec.Code)
	}
}

func TestRefreshExpiredToken(t *testing.T) {
	mock := &mockSessionLifecycle{
		refreshFunc: func(
			_ context.Context,
			_ string,
		) (*session.TokenPair, error) {
			return nil, postgres.ErrRefreshTokenExpired
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		bytes.NewBufferString(`{"refresh_token":"expired-token"}`),
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, rec.Code)
	}
}

func TestRefreshMissingToken(t *testing.T) {
	mock := &mockSessionLifecycle{}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		bytes.NewBufferString(`{}`),
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d",
			http.StatusBadRequest, rec.Code)
	}
}

func TestRefreshInvalidJSON(t *testing.T) {
	mock := &mockSessionLifecycle{}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		bytes.NewBufferString(`{"refresh_token":`),
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d",
			http.StatusBadRequest, rec.Code)
	}
}

func TestLogoutSuccess(t *testing.T) {
	userID := uuid.New()
	sessionID := uuid.New()

	mock := &mockSessionLifecycle{
		validateFunc: func(
			_ context.Context,
			accessToken string,
		) (*postgres.Session, error) {
			if accessToken != "valid-access-token" {
				t.Fatalf("unexpected access token: %s", accessToken)
			}

			return &postgres.Session{
				ID:     sessionID,
				UserID: userID,
			}, nil
		},
		revokeFunc: func(
			_ context.Context,
			gotUserID uuid.UUID,
			gotSessionID uuid.UUID,
		) error {
			if gotUserID != userID {
				t.Fatalf("unexpected user ID: %s", gotUserID)
			}

			if gotSessionID != sessionID {
				t.Fatalf("unexpected session ID: %s", gotSessionID)
			}

			return nil
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)
	req.Header.Set("Authorization", "Bearer valid-access-token")

	rec := httptest.NewRecorder()
	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusNoContent, rec.Code, rec.Body.String())
	}
}

func TestLogoutMissingAuthorization(t *testing.T) {
	mock := &mockSessionLifecycle{}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)
	rec := httptest.NewRecorder()

	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, rec.Code)
	}
}

func TestLogoutInvalidBearerFormat(t *testing.T) {
	mock := &mockSessionLifecycle{}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)
	req.Header.Set("Authorization", "Invalid token")

	rec := httptest.NewRecorder()
	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, rec.Code)
	}
}

func TestLogoutInvalidAccessToken(t *testing.T) {
	mock := &mockSessionLifecycle{
		validateFunc: func(
			_ context.Context,
			_ string,
		) (*postgres.Session, error) {
			return nil, postgres.ErrAccessTokenInvalid
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)
	req.Header.Set("Authorization", "Bearer invalid-token")

	rec := httptest.NewRecorder()
	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, rec.Code)
	}
}

func TestLogoutRevokeError(t *testing.T) {
	mock := &mockSessionLifecycle{
		validateFunc: func(
			_ context.Context,
			_ string,
		) (*postgres.Session, error) {
			return &postgres.Session{
				ID:     uuid.New(),
				UserID: uuid.New(),
			}, nil
		},
		revokeFunc: func(
			_ context.Context,
			_ uuid.UUID,
			_ uuid.UUID,
		) error {
			return errors.New("database error")
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)
	req.Header.Set("Authorization", "Bearer valid-token")

	rec := httptest.NewRecorder()
	newLifecycleTestHandler(mock).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d",
			http.StatusInternalServerError, rec.Code)
	}
}

func TestAuthRoutesRegisterRefreshAndLogout(t *testing.T) {
	mock := &mockSessionLifecycle{}
	handler := newLifecycleTestHandler(mock)

	tests := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/register"},
		{http.MethodPost, "/api/v1/auth/refresh"},
		{http.MethodPost, "/api/v1/auth/logout"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code == http.StatusNotFound {
				t.Fatalf("route %s is not registered", test.path)
			}
		})
	}
}
