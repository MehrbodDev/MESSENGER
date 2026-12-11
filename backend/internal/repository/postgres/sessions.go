package postgres

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidSessionInput = errors.New("invalid session input")
	ErrSessionNotFound     = errors.New("session not found")

	ErrAccessTokenInvalid   = errors.New("invalid access token")
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
	ErrRefreshTokenExpired  = errors.New("refresh token expired")
	ErrRefreshTokenReuse    = errors.New("refresh token reuse detected")
)

type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	DeviceID         uuid.UUID
	CreatedAt        time.Time
	ExpiresAt        time.Time
	RefreshExpiresAt time.Time
	LastUsedAt       *time.Time
	RevokedAt        *time.Time
}

type SessionRepository struct {
	pool *pgxpool.Pool
}

func NewSessionRepository(pool *pgxpool.Pool) *SessionRepository {
	return &SessionRepository{
		pool: pool,
	}
}

// Create creates a device and its session in one transaction.
// Only token hashes are persisted.
func (r *SessionRepository) Create(
	ctx context.Context,
	userID uuid.UUID,
	deviceName string,
	platform string,
	accessTokenHash []byte,
	refreshTokenHash []byte,
	expiresAt time.Time,
	refreshExpiresAt time.Time,
) (*Session, error) {
	deviceName = strings.TrimSpace(deviceName)
	platform = strings.TrimSpace(platform)

	if userID == uuid.Nil ||
		deviceName == "" ||
		len(deviceName) > 100 ||
		(platform != "web" && platform != "desktop" && platform != "mobile") ||
		len(accessTokenHash) != 32 ||
		len(refreshTokenHash) != 32 ||
		!refreshExpiresAt.After(expiresAt) {
		return nil, ErrInvalidSessionInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin session creation: %w", err)
	}
	defer tx.Rollback(ctx)

	var deviceID uuid.UUID

	err = tx.QueryRow(ctx, `
		INSERT INTO devices (user_id, device_name, platform)
		SELECT id, $2, $3
		FROM users
		WHERE id = $1
		  AND status = 'active'
		  AND deleted_at IS NULL
		RETURNING id
	`, userID, deviceName, platform).Scan(&deviceID)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("create device: %w", err)
	}

	var created Session

	err = tx.QueryRow(ctx, `
		INSERT INTO sessions (
			user_id,
			device_id,
			access_token_hash,
			refresh_token_hash,
			expires_at,
			refresh_expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING
			id,
			user_id,
			device_id,
			created_at,
			expires_at,
			refresh_expires_at
	`,
		userID,
		deviceID,
		accessTokenHash,
		refreshTokenHash,
		expiresAt,
		refreshExpiresAt,
	).Scan(
		&created.ID,
		&created.UserID,
		&created.DeviceID,
		&created.CreatedAt,
		&created.ExpiresAt,
		&created.RefreshExpiresAt,
	)

	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	// Record the initial refresh token hash.
	_, err = tx.Exec(ctx, `
		INSERT INTO session_refresh_tokens (
			session_id,
			token_hash,
			expires_at
		)
		VALUES ($1, $2, $3)
	`, created.ID, refreshTokenHash, refreshExpiresAt)

	if err != nil {
		return nil, fmt.Errorf("record initial refresh token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit session creation: %w", err)
	}

	return &created, nil
}

// GetByID returns a session that has not been revoked.
func (r *SessionRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*Session, error) {
	var result Session

	err := r.pool.QueryRow(ctx, `
		SELECT
			id,
			user_id,
			device_id,
			created_at,
			expires_at,
			refresh_expires_at,
			last_used_at,
			revoked_at
		FROM sessions
		WHERE id = $1
		  AND revoked_at IS NULL
	`, id).Scan(
		&result.ID,
		&result.UserID,
		&result.DeviceID,
		&result.CreatedAt,
		&result.ExpiresAt,
		&result.RefreshExpiresAt,
		&result.LastUsedAt,
		&result.RevokedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	return &result, nil
}

// ValidateAccessToken validates an access token hash.
// The caller must hash the raw token before calling this method.
func (r *SessionRepository) ValidateAccessToken(
	ctx context.Context,
	accessTokenHash []byte,
) (*Session, error) {
	if len(accessTokenHash) != 32 {
		return nil, ErrAccessTokenInvalid
	}

	var result Session

	err := r.pool.QueryRow(ctx, `
		SELECT
			s.id,
			s.user_id,
			s.device_id,
			s.created_at,
			s.expires_at,
			s.refresh_expires_at,
			s.last_used_at,
			s.revoked_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		JOIN devices d
		  ON d.id = s.device_id
		 AND d.user_id = s.user_id
		WHERE s.access_token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > NOW()
		  AND d.revoked_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
	`, accessTokenHash).Scan(
		&result.ID,
		&result.UserID,
		&result.DeviceID,
		&result.CreatedAt,
		&result.ExpiresAt,
		&result.RefreshExpiresAt,
		&result.LastUsedAt,
		&result.RevokedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrAccessTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("validate access token: %w", err)
	}

	return &result, nil
}

// RotateRefreshToken atomically consumes an old refresh token
// and replaces both access and refresh token hashes.
func (r *SessionRepository) RotateRefreshToken(
	ctx context.Context,
	oldRefreshTokenHash []byte,
	newAccessTokenHash []byte,
	newRefreshTokenHash []byte,
	accessExpiresAt time.Time,
	refreshExpiresAt time.Time,
) (*Session, error) {
	if len(oldRefreshTokenHash) != 32 ||
		len(newAccessTokenHash) != 32 ||
		len(newRefreshTokenHash) != 32 ||
		!refreshExpiresAt.After(accessExpiresAt) {
		return nil, ErrInvalidSessionInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin token rotation: %w", err)
	}
	defer tx.Rollback(ctx)

	// Lock the refresh token record.
	var (
		sessionID  uuid.UUID
		tokenValid bool
		consumedAt *time.Time
	)

	err = tx.QueryRow(ctx, `
		SELECT
			session_id,
			expires_at > clock_timestamp(),
			consumed_at
		FROM session_refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`, oldRefreshTokenHash).Scan(
		&sessionID,
		&tokenValid,
		&consumedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRefreshTokenNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find refresh token: %w", err)
	}

	// A consumed token being presented again indicates replay.
	if consumedAt != nil {
		_, err = tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = COALESCE(revoked_at, NOW())
			WHERE id = $1
		`, sessionID)

		if err != nil {
			return nil, fmt.Errorf("revoke replayed session: %w", err)
		}

		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit replay revocation: %w", err)
		}

		return nil, ErrRefreshTokenReuse
	}

	if !tokenValid {
		return nil, ErrRefreshTokenExpired
	}

	// Lock the session and verify that the token is still current.
	var (
		result             Session
		currentRefreshHash []byte
		refreshValid       bool
	)

	err = tx.QueryRow(ctx, `
		SELECT
			s.id,
			s.user_id,
			s.device_id,
			s.created_at,
			s.expires_at,
			s.refresh_expires_at,
			s.last_used_at,
			s.revoked_at,
			s.refresh_token_hash,
			s.refresh_expires_at > clock_timestamp()
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		JOIN devices d
		  ON d.id = s.device_id
		 AND d.user_id = s.user_id
		WHERE s.id = $1
		  AND s.revoked_at IS NULL
		  AND d.revoked_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
		FOR UPDATE OF s
	`, sessionID).Scan(
		&result.ID,
		&result.UserID,
		&result.DeviceID,
		&result.CreatedAt,
		&result.ExpiresAt,
		&result.RefreshExpiresAt,
		&result.LastUsedAt,
		&result.RevokedAt,
		&currentRefreshHash,
		&refreshValid,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock session: %w", err)
	}

	if !refreshValid {
		return nil, ErrRefreshTokenExpired
	}

	if subtle.ConstantTimeCompare(
		currentRefreshHash,
		oldRefreshTokenHash,
	) != 1 {
		_, err = tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = COALESCE(revoked_at, NOW())
			WHERE id = $1
		`, sessionID)

		if err != nil {
			return nil, fmt.Errorf("revoke inconsistent session: %w", err)
		}

		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit inconsistent session revocation: %w", err)
		}

		return nil, ErrRefreshTokenReuse
	}

	// Mark the old refresh token as consumed.
	commandTag, err := tx.Exec(ctx, `
		UPDATE session_refresh_tokens
		SET
			consumed_at = NOW(),
			replaced_by_hash = $2
		WHERE token_hash = $1
		  AND consumed_at IS NULL
	`, oldRefreshTokenHash, newRefreshTokenHash)

	if err != nil {
		return nil, fmt.Errorf("consume old refresh token: %w", err)
	}
	if commandTag.RowsAffected() != 1 {
		return nil, ErrRefreshTokenReuse
	}

	// Replace the current session token hashes.
	err = tx.QueryRow(ctx, `
		UPDATE sessions
		SET
			access_token_hash = $2,
			refresh_token_hash = $3,
			expires_at = $4,
			refresh_expires_at = $5,
			last_used_at = NOW()
		WHERE id = $1
		  AND revoked_at IS NULL
		RETURNING
			expires_at,
			refresh_expires_at,
			last_used_at
	`,
		sessionID,
		newAccessTokenHash,
		newRefreshTokenHash,
		accessExpiresAt,
		refreshExpiresAt,
	).Scan(
		&result.ExpiresAt,
		&result.RefreshExpiresAt,
		&result.LastUsedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("update session tokens: %w", err)
	}

	// Record the replacement token.
	_, err = tx.Exec(ctx, `
		INSERT INTO session_refresh_tokens (
			session_id,
			token_hash,
			expires_at
		)
		VALUES ($1, $2, $3)
	`, sessionID, newRefreshTokenHash, refreshExpiresAt)

	if err != nil {
		return nil, fmt.Errorf("record replacement refresh token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit token rotation: %w", err)
	}

	return &result, nil
}

// Revoke revokes a session owned by the specified user.
func (r *SessionRepository) Revoke(
	ctx context.Context,
	userID uuid.UUID,
	sessionID uuid.UUID,
) error {
	commandTag, err := r.pool.Exec(ctx, `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE id = $1
		  AND user_id = $2
		  AND revoked_at IS NULL
	`, sessionID, userID)

	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}

	if commandTag.RowsAffected() == 0 {
		return ErrSessionNotFound
	}

	return nil
}
