
package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/security/token"
	"github.com/google/uuid"
)

const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 30 * 24 * time.Hour
)

var (
	ErrInvalidInput         = errors.New("invalid session input")
	ErrInvalidService       = errors.New("invalid session service")
	ErrInvalidSessionResult = errors.New("invalid session repository result")
)

type Repository interface {
	Create(
		ctx context.Context,
		userID uuid.UUID,
		deviceName string,
		platform string,
		accessTokenHash []byte,
		refreshTokenHash []byte,
		expiresAt time.Time,
		refreshExpiresAt time.Time,
	) (*postgres.Session, error)

	ValidateAccessToken(
		ctx context.Context,
		accessTokenHash []byte,
	) (*postgres.Session, error)

	RotateRefreshToken(
		ctx context.Context,
		oldRefreshTokenHash []byte,
		newAccessTokenHash []byte,
		newRefreshTokenHash []byte,
		accessExpiresAt time.Time,
		refreshExpiresAt time.Time,
	) (*postgres.Session, error)

	Revoke(
		ctx context.Context,
		userID uuid.UUID,
		sessionID uuid.UUID,
	) error
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) *Service {
	return &Service{
		repository: repository,
		now:        time.Now,
	}
}

func (s *Service) validate() error {
	if s == nil || s.repository == nil || s.now == nil {
		return ErrInvalidService
	}

	return nil
}

func validateContext(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidInput
	}

	return ctx.Err()
}

type CreateInput struct {
	UserID     uuid.UUID
	DeviceName string
	Platform   string
}

type TokenPair struct {
	SessionID      uuid.UUID
	AccessToken    string
	RefreshToken   string
	AccessExpires  time.Time
	RefreshExpires time.Time
}

// Create generates a new session and its initial token pair.
func (s *Service) Create(
	ctx context.Context,
	input CreateInput,
) (*TokenPair, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}

	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if input.UserID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	accessToken, err := token.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	refreshToken, err := token.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	now := s.now()
	accessExpires := now.Add(AccessTokenTTL)
	refreshExpires := now.Add(RefreshTokenTTL)

	accessHash := token.Hash(accessToken)
	refreshHash := token.Hash(refreshToken)

	createdSession, err := s.repository.Create(
		ctx,
		input.UserID,
		input.DeviceName,
		input.Platform,
		accessHash[:],
		refreshHash[:],
		accessExpires,
		refreshExpires,
	)
	if err != nil {
		return nil, err
	}

	if createdSession == nil || createdSession.ID == uuid.Nil {
		return nil, ErrInvalidSessionResult
	}

	return &TokenPair{
		SessionID:      createdSession.ID,
		AccessToken:    accessToken,
		RefreshToken:   refreshToken,
		AccessExpires:  accessExpires,
		RefreshExpires: refreshExpires,
	}, nil
}

// ValidateAccessToken validates a raw access token.
// Only its SHA-256 hash is sent to the repository.
func (s *Service) ValidateAccessToken(
	ctx context.Context,
	accessToken string,
) (*postgres.Session, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}

	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !token.Validate(accessToken) {
		return nil, ErrInvalidInput
	}

	hash := token.Hash(accessToken)

	validatedSession, err := s.repository.ValidateAccessToken(ctx, hash[:])
	if err != nil {
		return nil, err
	}

	if validatedSession == nil || validatedSession.ID == uuid.Nil {
		return nil, ErrInvalidSessionResult
	}

	return validatedSession, nil
}

// Refresh consumes the old refresh token and returns a new token pair.
// The repository performs the rotation atomically.
func (s *Service) Refresh(
	ctx context.Context,
	refreshToken string,
) (*TokenPair, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}

	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !token.Validate(refreshToken) {
		return nil, ErrInvalidInput
	}

	newAccessToken, err := token.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	newRefreshToken, err := token.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	now := s.now()
	accessExpires := now.Add(AccessTokenTTL)
	refreshExpires := now.Add(RefreshTokenTTL)

	oldRefreshHash := token.Hash(refreshToken)
	newAccessHash := token.Hash(newAccessToken)
	newRefreshHash := token.Hash(newRefreshToken)

	rotatedSession, err := s.repository.RotateRefreshToken(
		ctx,
		oldRefreshHash[:],
		newAccessHash[:],
		newRefreshHash[:],
		accessExpires,
		refreshExpires,
	)
	if err != nil {
		return nil, err
	}

	if rotatedSession == nil || rotatedSession.ID == uuid.Nil {
		return nil, ErrInvalidSessionResult
	}

	return &TokenPair{
		SessionID:      rotatedSession.ID,
		AccessToken:    newAccessToken,
		RefreshToken:   newRefreshToken,
		AccessExpires:  accessExpires,
		RefreshExpires: refreshExpires,
	}, nil
}

// Revoke revokes a session owned by the specified user.
func (s *Service) Revoke(
	ctx context.Context,
	userID uuid.UUID,
	sessionID uuid.UUID,
) error {
	if err := s.validate(); err != nil {
		return err
	}

	if err := validateContext(ctx); err != nil {
		return err
	}

	if userID == uuid.Nil || sessionID == uuid.Nil {
		return ErrInvalidInput
	}

	return s.repository.Revoke(ctx, userID, sessionID)
}
