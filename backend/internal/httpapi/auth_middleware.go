package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
	"github.com/google/uuid"
)

type authenticatedIdentity struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

type authenticatedIdentityKey struct{}

// AuthMiddleware validates opaque bearer access tokens through the session
// service and injects the authenticated user into the request context.
type AuthMiddleware struct {
	validator SessionValidator
}

func NewAuthMiddleware(validator SessionValidator) *AuthMiddleware {
	return &AuthMiddleware{
		validator: validator,
	}
}

// Require rejects requests without a valid access token and calls next with
// the authenticated user and session IDs in the request context.
func (m *AuthMiddleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m == nil || m.validator == nil || next == nil {
			writeError(w, http.StatusInternalServerError, "authentication is unavailable")
			return
		}

		accessToken, ok := bearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "missing or invalid authorization token")
			return
		}

		currentSession, err := m.validator.ValidateAccessToken(
			r.Context(),
			accessToken,
		)
		if err != nil {
			switch {
			case errors.Is(err, postgres.ErrAccessTokenInvalid),
				errors.Is(err, postgres.ErrSessionNotFound),
				errors.Is(err, session.ErrInvalidInput),
				errors.Is(err, session.ErrInvalidSessionResult):
				writeError(w, http.StatusUnauthorized, "invalid or expired access token")
			default:
				writeError(w, http.StatusInternalServerError, "session validation failed")
			}
			return
		}

		if currentSession == nil ||
			currentSession.UserID == uuid.Nil ||
			currentSession.ID == uuid.Nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired access token")
			return
		}

		identity := authenticatedIdentity{
			UserID:    currentSession.UserID,
			SessionID: currentSession.ID,
		}

		ctx := context.WithValue(
			r.Context(),
			authenticatedIdentityKey{},
			identity,
		)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// AuthenticatedUserID returns the authenticated user ID attached by
// AuthMiddleware. Handlers must never use a user ID supplied in a request body
// for actor identity.
func AuthenticatedUserID(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}

	identity, ok := ctx.Value(authenticatedIdentityKey{}).(authenticatedIdentity)
	if !ok || identity.UserID == uuid.Nil {
		return uuid.Nil, false
	}

	return identity.UserID, true
}
