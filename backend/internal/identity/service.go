package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/security/password"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput   = errors.New("invalid registration input")
	ErrUsernameTaken  = errors.New("username is already taken")
	ErrInvalidLogin   = errors.New("invalid username or password")
	ErrInvalidService = errors.New("identity service is not configured")
)

const (
	minDisplayNameLength = 1
	maxDisplayNameLength = 64
	maxPasswordLength    = 1024
)

type UserRepository interface {
	Create(
		ctx context.Context,
		username string,
		displayName string,
		passwordHash string,
	) (*postgres.User, error)

	GetByUsername(
		ctx context.Context,
		username string,
	) (*postgres.User, error)

	GetPasswordHash(
		ctx context.Context,
		userID uuid.UUID,
	) (string, error)
}

type Service struct {
	users UserRepository
}

func NewService(users UserRepository) *Service {
	return &Service{
		users: users,
	}
}

type RegisterInput struct {
	Username    string
	DisplayName string
	Password    string
}

type LoginInput struct {
	Username string
	Password string
}

func (s *Service) validateRepository() error {
	if s == nil || s.users == nil {
		return ErrInvalidService
	}

	return nil
}

func (s *Service) Register(
	ctx context.Context,
	input RegisterInput,
) (*postgres.User, error) {
	if err := s.validateRepository(); err != nil {
		return nil, err
	}

	username := strings.TrimSpace(input.Username)
	displayName := strings.TrimSpace(input.DisplayName)

	if len(username) < 3 || len(username) > 32 {
		return nil, ErrInvalidInput
	}

	if len(displayName) < minDisplayNameLength ||
		len(displayName) > maxDisplayNameLength {
		return nil, ErrInvalidInput
	}

	if input.Password == "" || len(input.Password) > maxPasswordLength {
		return nil, ErrInvalidInput
	}

	passwordHash, err := password.Hash(input.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.users.Create(
		ctx,
		username,
		displayName,
		passwordHash,
	)
	if err != nil {
		if errors.Is(err, postgres.ErrUsernameTaken) {
			return nil, ErrUsernameTaken
		}

		if errors.Is(err, postgres.ErrInvalidUserInput) {
			return nil, ErrInvalidInput
		}

		return nil, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

func (s *Service) Login(
	ctx context.Context,
	input LoginInput,
) (*postgres.User, error) {
	if err := s.validateRepository(); err != nil {
		return nil, err
	}

	username := strings.TrimSpace(input.Username)

	if username == "" ||
		input.Password == "" ||
		len(input.Password) > maxPasswordLength {
		return nil, ErrInvalidLogin
	}

	user, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, postgres.ErrUserNotFound) ||
			errors.Is(err, postgres.ErrInvalidUserInput) {
			return nil, ErrInvalidLogin
		}

		return nil, fmt.Errorf("get user: %w", err)
	}

	if user == nil || user.Status != "active" {
		return nil, ErrInvalidLogin
	}

	passwordHash, err := s.users.GetPasswordHash(ctx, user.ID)
	if err != nil {
		if errors.Is(err, postgres.ErrUserNotFound) {
			return nil, ErrInvalidLogin
		}

		return nil, fmt.Errorf("get password hash: %w", err)
	}

	valid, err := password.Verify(input.Password, passwordHash)
	if err != nil {
		return nil, fmt.Errorf("verify password: %w", err)
	}

	if !valid {
		return nil, ErrInvalidLogin
	}

	return user, nil
}
