package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/identity"
	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/session"
	"github.com/google/uuid"
)

type IdentityService interface {
	Register(
		ctx context.Context,
		input identity.RegisterInput,
	) (*postgres.User, error)

	Login(
		ctx context.Context,
		input identity.LoginInput,
	) (*postgres.User, error)
}

type SessionService interface {
	Create(
		ctx context.Context,
		input session.CreateInput,
	) (*session.TokenPair, error)
}

type SessionRefresher interface {
	Refresh(
		ctx context.Context,
		refreshToken string,
	) (*session.TokenPair, error)
}

type SessionValidator interface {
	ValidateAccessToken(
		ctx context.Context,
		accessToken string,
	) (*postgres.Session, error)
}

type SessionRevoker interface {
	Revoke(
		ctx context.Context,
		userID uuid.UUID,
		sessionID uuid.UUID,
	) error
}

type AuthHandler struct {
	identity IdentityService
	sessions SessionService
}

func NewAuthHandler(
	identityService IdentityService,
	sessionService SessionService,
) *AuthHandler {
	return &AuthHandler{
		identity: identityService,
		sessions: sessionService,
	}
}

type registerRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type userResponse struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
}

type loginResponse struct {
	SessionID      uuid.UUID `json:"session_id"`
	AccessToken    string    `json:"access_token"`
	RefreshToken   string    `json:"refresh_token"`
	TokenType      string    `json:"token_type"`
	ExpiresAt      time.Time `json:"expires_at"`
	RefreshExpires time.Time `json:"refresh_expires_at"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *AuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", h.Register)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.Refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", h.Logout)
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var input registerRequest

	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.identity.Register(r.Context(), identity.RegisterInput{
		Username:    input.Username,
		DisplayName: input.DisplayName,
		Password:    input.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid registration input")
		case errors.Is(err, identity.ErrUsernameTaken):
			writeError(w, http.StatusConflict, "username already taken")
		default:
			writeError(w, http.StatusInternalServerError, "registration failed")
		}
		return
	}

	writeJSON(w, http.StatusCreated, userResponse{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var input loginRequest

	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	validPlatform := input.Platform == "web" ||
		input.Platform == "desktop" ||
		input.Platform == "mobile"

	if strings.TrimSpace(input.DeviceName) == "" ||
		len(input.DeviceName) > 100 ||
		!validPlatform {
		writeError(w, http.StatusBadRequest, "invalid device information")
		return
	}

	user, err := h.identity.Login(r.Context(), identity.LoginInput{
		Username: input.Username,
		Password: input.Password,
	})
	if err != nil {
		if errors.Is(err, identity.ErrInvalidLogin) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}

		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	tokens, err := h.sessions.Create(r.Context(), session.CreateInput{
		UserID:     user.ID,
		DeviceName: input.DeviceName,
		Platform:   input.Platform,
	})
	if err != nil {
		if errors.Is(err, session.ErrInvalidInput) ||
			errors.Is(err, postgres.ErrInvalidSessionInput) {
			writeError(w, http.StatusBadRequest, "invalid device information")
			return
		}

		writeError(w, http.StatusInternalServerError, "session creation failed")
		return
	}

	writeTokenResponse(w, tokens)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	refresher, ok := h.sessions.(SessionRefresher)
	if !ok {
		writeError(w, http.StatusNotImplemented, "refresh is unavailable")
		return
	}

	var input refreshRequest

	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if strings.TrimSpace(input.RefreshToken) == "" {
		writeError(w, http.StatusBadRequest, "refresh token is required")
		return
	}

	tokens, err := refresher.Refresh(r.Context(), input.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, session.ErrInvalidInput),
			errors.Is(err, postgres.ErrRefreshTokenNotFound),
			errors.Is(err, postgres.ErrRefreshTokenExpired),
			errors.Is(err, postgres.ErrRefreshTokenReuse),
			errors.Is(err, postgres.ErrSessionNotFound):
			writeError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		default:
			writeError(w, http.StatusInternalServerError, "token refresh failed")
		}
		return
	}

	writeTokenResponse(w, tokens)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	validator, ok := h.sessions.(SessionValidator)
	if !ok {
		writeError(w, http.StatusNotImplemented, "session validation is unavailable")
		return
	}

	revoker, ok := h.sessions.(SessionRevoker)
	if !ok {
		writeError(w, http.StatusNotImplemented, "session revocation is unavailable")
		return
	}

	accessToken, ok := bearerToken(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing or invalid authorization token")
		return
	}

	currentSession, err := validator.ValidateAccessToken(r.Context(), accessToken)
	if err != nil {
		if errors.Is(err, postgres.ErrAccessTokenInvalid) ||
			errors.Is(err, session.ErrInvalidInput) {
			writeError(w, http.StatusUnauthorized, "invalid or expired access token")
			return
		}

		writeError(w, http.StatusInternalServerError, "session validation failed")
		return
	}

	err = revoker.Revoke(
		r.Context(),
		currentSession.UserID,
		currentSession.ID,
	)
	if err != nil {
		if errors.Is(err, postgres.ErrSessionNotFound) {
			writeError(w, http.StatusUnauthorized, "session is no longer available")
			return
		}

		writeError(w, http.StatusInternalServerError, "logout failed")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	parts := strings.Fields(header)

	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}

	if parts[1] == "" {
		return "", false
	}

	return parts[1], true
}

func writeTokenResponse(w http.ResponseWriter, tokens *session.TokenPair) {
	writeJSON(w, http.StatusOK, loginResponse{
		SessionID:      tokens.SessionID,
		AccessToken:    tokens.AccessToken,
		RefreshToken:   tokens.RefreshToken,
		TokenType:      "Bearer",
		ExpiresAt:      tokens.AccessExpires.UTC(),
		RefreshExpires: tokens.RefreshExpires.UTC(),
	})
}

func decodeJSON(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
) error {
	return decodeJSONLimit(w, r, destination, 1<<20)
}

func decodeJSONLimit(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
	maxBytes int64,
) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return errors.New("request must contain exactly one JSON value")
	}

	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{
		Error: strings.TrimSpace(message),
	})
}
