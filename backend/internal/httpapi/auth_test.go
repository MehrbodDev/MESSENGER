package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/identity"
	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
	"github.com/google/uuid"
)

type mockIdentityService struct {
	registerUser *postgres.User
	loginUser    *postgres.User
	registerErr  error
	loginErr     error
}

func (m *mockIdentityService) Register(
	_ context.Context,
	_ identity.RegisterInput,
) (*postgres.User, error) {
	return m.registerUser, m.registerErr
}

func (m *mockIdentityService) Login(
	_ context.Context,
	_ identity.LoginInput,
) (*postgres.User, error) {
	return m.loginUser, m.loginErr
}

type mockSessionService struct {
	tokens *session.TokenPair
	err    error
	calls  int
}

func (m *mockSessionService) Create(
	_ context.Context,
	_ session.CreateInput,
) (*session.TokenPair, error) {
	m.calls++
	return m.tokens, m.err
}

func newTestHandler(
	identityService *mockIdentityService,
	sessionService *mockSessionService,
) *AuthHandler {
	return NewAuthHandler(identityService, sessionService)
}

func TestRegisterSuccess(t *testing.T) {
	userID := uuid.New()

	identityService := &mockIdentityService{
		registerUser: &postgres.User{
			ID:          userID,
			Username:    "test_user",
			DisplayName: "Test User",
			Status:      "active",
		},
	}

	handler := newTestHandler(
		identityService,
		&mockSessionService{},
	)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	body := `{
		"username": "test_user",
		"display_name": "Test User",
		"password": "TestPassword_2026!"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		strings.NewReader(body),
	)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var response userResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ID != userID {
		t.Fatal("unexpected user ID")
	}

	if response.Username != "test_user" {
		t.Fatal("unexpected username")
	}

	if strings.Contains(rec.Body.String(), "password") {
		t.Fatal("response must not expose password information")
	}
}

func TestRegisterUsernameTaken(t *testing.T) {
	identityService := &mockIdentityService{
		registerErr: identity.ErrUsernameTaken,
	}

	handler := newTestHandler(
		identityService,
		&mockSessionService{},
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		strings.NewReader(`{
			"username":"existing_user",
			"display_name":"Existing User",
			"password":"TestPassword_2026!"
		}`),
	)

	rec := httptest.NewRecorder()
	handler.Register(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", rec.Code)
	}
}

func TestRegisterInvalidJSON(t *testing.T) {
	handler := newTestHandler(
		&mockIdentityService{},
		&mockSessionService{},
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		strings.NewReader(`{"username":`),
	)

	rec := httptest.NewRecorder()
	handler.Register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
}

func TestRegisterUnknownField(t *testing.T) {
	handler := newTestHandler(
		&mockIdentityService{},
		&mockSessionService{},
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		strings.NewReader(`{
			"username":"test_user",
			"display_name":"Test User",
			"password":"TestPassword_2026!",
			"admin":true
		}`),
	)

	rec := httptest.NewRecorder()
	handler.Register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
}

func TestLoginSuccess(t *testing.T) {
	userID := uuid.New()
	sessionID := uuid.New()

	identityService := &mockIdentityService{
		loginUser: &postgres.User{
			ID:       userID,
			Username: "test_user",
			Status:   "active",
		},
	}

	now := time.Now().UTC()

	sessionService := &mockSessionService{
		tokens: &session.TokenPair{
			SessionID:     sessionID,
			AccessToken:   "test-access-token",
			RefreshToken:  "test-refresh-token",
			AccessExpires: now.Add(15 * time.Minute),
			RefreshExpires: now.Add(
				30 * 24 * time.Hour,
			),
		},
	}

	handler := newTestHandler(
		identityService,
		sessionService,
	)

	body := `{
		"username":"test_user",
		"password":"TestPassword_2026!",
		"device_name":"Test Device",
		"platform":"web"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		strings.NewReader(body),
	)

	rec := httptest.NewRecorder()
	handler.Login(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var response loginResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.SessionID != sessionID {
		t.Fatal("unexpected session ID")
	}

	if response.TokenType != "Bearer" {
		t.Fatal("unexpected token type")
	}

	if response.AccessToken == "" || response.RefreshToken == "" {
		t.Fatal("expected both tokens")
	}

	if sessionService.calls != 1 {
		t.Fatalf("expected one session creation, got %d", sessionService.calls)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	identityService := &mockIdentityService{
		loginErr: identity.ErrInvalidLogin,
	}

	sessionService := &mockSessionService{}

	handler := newTestHandler(
		identityService,
		sessionService,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		strings.NewReader(`{
			"username":"test_user",
			"password":"wrong",
			"device_name":"Test Device",
			"platform":"web"
		}`),
	)

	rec := httptest.NewRecorder()
	handler.Login(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}

	if sessionService.calls != 0 {
		t.Fatal("session must not be created for invalid credentials")
	}
}

func TestLoginInvalidDevice(t *testing.T) {
	identityService := &mockIdentityService{
		loginUser: &postgres.User{
			ID:       uuid.New(),
			Username: "test_user",
			Status:   "active",
		},
	}

	sessionService := &mockSessionService{}

	handler := newTestHandler(
		identityService,
		sessionService,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		strings.NewReader(`{
			"username":"test_user",
			"password":"TestPassword_2026!",
			"device_name":"Test Device",
			"platform":"invalid"
		}`),
	)

	rec := httptest.NewRecorder()
	handler.Login(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	if sessionService.calls != 0 {
		t.Fatal("session must not be created for invalid device")
	}
}

func TestLoginSessionCreationError(t *testing.T) {
	identityService := &mockIdentityService{
		loginUser: &postgres.User{
			ID:       uuid.New(),
			Username: "test_user",
			Status:   "active",
		},
	}

	sessionService := &mockSessionService{
		err: errors.New("database unavailable"),
	}

	handler := newTestHandler(
		identityService,
		sessionService,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		strings.NewReader(`{
			"username":"test_user",
			"password":"TestPassword_2026!",
			"device_name":"Test Device",
			"platform":"web"
		}`),
	)

	rec := httptest.NewRecorder()
	handler.Login(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}
}
