package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
	"github.com/google/uuid"
)

type mockAccessTokenValidator struct {
	validateFunc func(context.Context, string) (*postgres.Session, error)
}

func (m *mockAccessTokenValidator) ValidateAccessToken(
	ctx context.Context,
	accessToken string,
) (*postgres.Session, error) {
	if m.validateFunc == nil {
		return nil, errors.New("unexpected ValidateAccessToken call")
	}

	return m.validateFunc(ctx, accessToken)
}

func TestAuthMiddlewareRejectsInvalidBearerRequests(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		validate   func(context.Context, string) (*postgres.Session, error)
		wantStatus int
	}{
		{
			name:       "missing header",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong scheme",
			header:     "Basic token",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty token",
			header:     "Bearer ",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "too many fields",
			header:     "Bearer one two",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "invalid access token",
			header: "Bearer invalid-token",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return nil, postgres.ErrAccessTokenInvalid
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "revoked or missing session",
			header: "Bearer revoked-token",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return nil, postgres.ErrSessionNotFound
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "malformed token input",
			header: "Bearer malformed-token",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return nil, session.ErrInvalidInput
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "nil session",
			header: "Bearer nil-session",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return nil, nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "nil user identity",
			header: "Bearer nil-user",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return &postgres.Session{ID: uuid.New()}, nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "nil session identity",
			header: "Bearer nil-session",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return &postgres.Session{UserID: uuid.New()}, nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "repository failure",
			header: "Bearer database-error",
			validate: func(
				context.Context,
				string,
			) (*postgres.Session, error) {
				return nil, errors.New("database unavailable")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var validator *mockAccessTokenValidator
			if test.validate != nil {
				validator = &mockAccessTokenValidator{
					validateFunc: test.validate,
				}
			} else {
				validator = &mockAccessTokenValidator{}
			}

			nextCalled := false
			next := http.HandlerFunc(func(
				http.ResponseWriter,
				*http.Request,
			) {
				nextCalled = true
			})

			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if test.header != "" {
				req.Header.Set("Authorization", test.header)
			}

			rec := httptest.NewRecorder()
			NewAuthMiddleware(validator).Require(next).ServeHTTP(rec, req)

			if rec.Code != test.wantStatus {
				t.Fatalf(
					"status = %d, want %d: %s",
					rec.Code,
					test.wantStatus,
					rec.Body.String(),
				)
			}
			if nextCalled {
				t.Fatal("protected handler must not be called")
			}
		})
	}
}

func TestAuthMiddlewareInjectsAuthenticatedIdentity(t *testing.T) {
	userID := uuid.New()
	sessionID := uuid.New()
	accessToken := "valid-access-token"

	validator := &mockAccessTokenValidator{
		validateFunc: func(
			_ context.Context,
			gotToken string,
		) (*postgres.Session, error) {
			if gotToken != accessToken {
				t.Fatalf("token = %q, want %q", gotToken, accessToken)
			}

			return &postgres.Session{
				ID:     sessionID,
				UserID: userID,
			}, nil
		},
	}

	nextCalled := false
	next := http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		nextCalled = true

		gotUserID, ok := AuthenticatedUserID(r.Context())
		if !ok {
			t.Fatal("authenticated user ID missing from context")
		}
		if gotUserID != userID {
			t.Fatalf("user ID = %s, want %s", gotUserID, userID)
		}

		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	NewAuthMiddleware(validator).Require(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if !nextCalled {
		t.Fatal("protected handler was not called")
	}
}

func TestAuthenticatedUserIDRejectsMissingContext(t *testing.T) {
	if _, ok := AuthenticatedUserID(context.Background()); ok {
		t.Fatal("expected no authenticated user")
	}

	if _, ok := AuthenticatedUserID(nil); ok {
		t.Fatal("expected no authenticated user for a nil context")
	}
}

func TestAuthMiddlewareRejectsNilConfiguration(t *testing.T) {
	nextCalled := false
	next := http.HandlerFunc(func(
		http.ResponseWriter,
		*http.Request,
	) {
		nextCalled = true
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	rec := httptest.NewRecorder()

	(*AuthMiddleware)(nil).Require(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if nextCalled {
		t.Fatal("protected handler must not be called")
	}
}
