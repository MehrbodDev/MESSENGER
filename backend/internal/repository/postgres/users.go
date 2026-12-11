package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrUsernameTaken    = errors.New("username already taken")
	ErrInvalidUserInput = errors.New("invalid user input")
)

const (
	minUsernameLength = 3
	maxUsernameLength = 32
	maxDisplayNameLen = 64
)

type User struct {
	ID          uuid.UUID
	Username    string
	DisplayName string
	Status      string
}

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func normalizeUsername(username string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))

	if len(username) < minUsernameLength ||
		len(username) > maxUsernameLength {
		return "", ErrInvalidUserInput
	}

	for _, ch := range username {
		if (ch >= 'a' && ch <= 'z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '_' {
			continue
		}

		return "", ErrInvalidUserInput
	}

	return username, nil
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == "23505" &&
		pgErr.ConstraintName == constraint
}

func (r *UserRepository) Create(
	ctx context.Context,
	username string,
	displayName string,
	passwordHash string,
) (*User, error) {
	username, err := normalizeUsername(username)
	if err != nil {
		return nil, err
	}

	displayName = strings.TrimSpace(displayName)

	if len(displayName) == 0 ||
		len(displayName) > maxDisplayNameLen ||
		passwordHash == "" {
		return nil, ErrInvalidUserInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin user creation: %w", err)
	}
	defer tx.Rollback(ctx)

	var user User

	err = tx.QueryRow(ctx, `
		INSERT INTO users (username, display_name)
		VALUES ($1, $2)
		RETURNING id, username, display_name, status
	`, username, displayName).Scan(
		&user.ID,
		&user.Username,
		&user.DisplayName,
		&user.Status,
	)
	if err != nil {
		if isUniqueViolation(err, "users_username_lower_unique") {
			return nil, ErrUsernameTaken
		}

		return nil, fmt.Errorf("insert user: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO user_credentials (user_id, password_hash)
		VALUES ($1, $2)
	`, user.ID, passwordHash)
	if err != nil {
		return nil, fmt.Errorf("insert user credentials: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit user creation: %w", err)
	}

	return &user, nil
}

func (r *UserRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*User, error) {
	var user User

	err := r.pool.QueryRow(ctx, `
		SELECT id, username, display_name, status
		FROM users
		WHERE id = $1
		  AND deleted_at IS NULL
	`, id).Scan(
		&user.ID,
		&user.Username,
		&user.DisplayName,
		&user.Status,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user by ID: %w", err)
	}

	return &user, nil
}

func (r *UserRepository) GetByUsername(
	ctx context.Context,
	username string,
) (*User, error) {
	username, err := normalizeUsername(username)
	if err != nil {
		return nil, err
	}

	var user User

	err = r.pool.QueryRow(ctx, `
		SELECT id, username, display_name, status
		FROM users
		WHERE username = $1
		  AND deleted_at IS NULL
	`, username).Scan(
		&user.ID,
		&user.Username,
		&user.DisplayName,
		&user.Status,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user by username: %w", err)
	}

	return &user, nil
}

func (r *UserRepository) GetPasswordHash(
	ctx context.Context,
	userID uuid.UUID,
) (string, error) {
	var passwordHash string

	err := r.pool.QueryRow(ctx, `
		SELECT uc.password_hash
		FROM user_credentials uc
		INNER JOIN users u ON u.id = uc.user_id
		WHERE uc.user_id = $1
		  AND u.deleted_at IS NULL
		  AND u.status = 'active'
	`, userID).Scan(&passwordHash)

	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUserNotFound
	}

	if err != nil {
		return "", fmt.Errorf("get password hash: %w", err)
	}

	return passwordHash, nil
}
