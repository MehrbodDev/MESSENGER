package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidConversationInput  = errors.New("invalid conversation input")
	ErrConversationNotFound      = errors.New("conversation not found")
	ErrConversationMemberExists  = errors.New("conversation member already exists")
	ErrConversationMemberMissing = errors.New("conversation member missing")
	ErrInvalidConversationType   = errors.New("invalid conversation type")
	ErrCannotRemoveOwner         = errors.New("cannot remove conversation owner")
)

const (
	ConversationTypeDirect = "direct"
	ConversationTypeGroup  = "group"

	ConversationRoleOwner  = "owner"
	ConversationRoleAdmin  = "admin"
	ConversationRoleMember = "member"
)

type Conversation struct {
	ID                  uuid.UUID
	Type                string
	NextMessageSequence int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type ConversationMember struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	UserID         uuid.UUID
	Role           string
	JoinedAt       time.Time
	LeftAt         *time.Time
}

type ConversationRepository struct {
	pool *pgxpool.Pool
}

func NewConversationRepository(pool *pgxpool.Pool) *ConversationRepository {
	return &ConversationRepository{pool: pool}
}

func validConversationID(id uuid.UUID) bool {
	return id != uuid.Nil
}

func isConversationUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func scanConversation(row pgx.Row) (*Conversation, error) {
	var conversation Conversation

	err := row.Scan(
		&conversation.ID,
		&conversation.Type,
		&conversation.NextMessageSequence,
		&conversation.CreatedAt,
		&conversation.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return &conversation, nil
}

func getConversationQuery() string {
	return `
		SELECT
			id,
			type,
			next_message_sequence,
			created_at,
			updated_at
		FROM conversations
	`
}

func validateActiveUsers(
	ctx context.Context,
	tx pgx.Tx,
	userIDs []uuid.UUID,
) error {
	if len(userIDs) == 0 {
		return ErrInvalidConversationInput
	}

	var count int

	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM users
		WHERE status = 'active'
		  AND id = ANY($1::uuid[])
	`, userIDs).Scan(&count)
	if err != nil {
		return err
	}

	if count != len(userIDs) {
		return ErrInvalidConversationInput
	}

	return nil
}

func (r *ConversationRepository) CreateDirect(
	ctx context.Context,
	userA uuid.UUID,
	userB uuid.UUID,
) (*Conversation, error) {
	if !validConversationID(userA) ||
		!validConversationID(userB) ||
		userA == userB {
		return nil, ErrInvalidConversationInput
	}

	low, high := userA, userB
	if bytes.Compare(low[:], high[:]) > 0 {
		low, high = high, low
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	lockKey := low.String() + ":" + high.String()

	_, err = tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, lockKey)
	if err != nil {
		return nil, err
	}

	if err := validateActiveUsers(ctx, tx, []uuid.UUID{low, high}); err != nil {
		return nil, ErrInvalidConversationInput
	}

	var conversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT conversation_id
		FROM direct_conversation_pairs
		WHERE user_low_id = $1
		  AND user_high_id = $2
	`, low, high).Scan(&conversationID)

	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO conversations (type)
			VALUES ($1)
			RETURNING id
		`, ConversationTypeDirect).Scan(&conversationID)
		if err != nil {
			return nil, err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO direct_conversation_pairs (
				conversation_id,
				user_low_id,
				user_high_id
			)
			VALUES ($1, $2, $3)
		`, conversationID, low, high)
		if err != nil {
			return nil, err
		}
	}

	if err := ensureActiveDirectMembership(ctx, tx, conversationID, low); err != nil {
		return nil, err
	}

	if err := ensureActiveDirectMembership(ctx, tx, conversationID, high); err != nil {
		return nil, err
	}

	conversation, err := scanConversation(
		tx.QueryRow(
			ctx,
			getConversationQuery()+` WHERE id = $1`,
			conversationID,
		),
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return conversation, nil
}

func ensureActiveDirectMembership(
	ctx context.Context,
	tx pgx.Tx,
	conversationID uuid.UUID,
	userID uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO conversation_members (
			conversation_id,
			user_id,
			role
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (conversation_id, user_id)
		WHERE left_at IS NULL
		DO NOTHING
	`, conversationID, userID, ConversationRoleMember)

	return err
}

func (r *ConversationRepository) CreateGroup(
	ctx context.Context,
	ownerID uuid.UUID,
	memberIDs []uuid.UUID,
) (*Conversation, error) {
	if !validConversationID(ownerID) {
		return nil, ErrInvalidConversationInput
	}

	seen := map[uuid.UUID]struct{}{
		ownerID: {},
	}

	allUsers := []uuid.UUID{ownerID}

	for _, memberID := range memberIDs {
		if !validConversationID(memberID) {
			return nil, ErrInvalidConversationInput
		}

		if _, exists := seen[memberID]; exists {
			return nil, ErrInvalidConversationInput
		}

		seen[memberID] = struct{}{}
		allUsers = append(allUsers, memberID)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := validateActiveUsers(ctx, tx, allUsers); err != nil {
		return nil, ErrInvalidConversationInput
	}

	var conversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		INSERT INTO conversations (type)
		VALUES ($1)
		RETURNING id
	`, ConversationTypeGroup).Scan(&conversationID)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO conversation_members (
			conversation_id,
			user_id,
			role
		)
		VALUES ($1, $2, $3)
	`, conversationID, ownerID, ConversationRoleOwner)
	if err != nil {
		return nil, err
	}

	for _, memberID := range memberIDs {
		_, err = tx.Exec(ctx, `
			INSERT INTO conversation_members (
				conversation_id,
				user_id,
				role
			)
			VALUES ($1, $2, $3)
		`, conversationID, memberID, ConversationRoleMember)
		if err != nil {
			return nil, err
		}
	}

	conversation, err := scanConversation(
		tx.QueryRow(
			ctx,
			getConversationQuery()+` WHERE id = $1`,
			conversationID,
		),
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return conversation, nil
}

func (r *ConversationRepository) AddMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
	role string,
) error {
	if !validConversationID(conversationID) ||
		!validConversationID(userID) {
		return ErrInvalidConversationInput
	}

	if role != ConversationRoleMember &&
		role != ConversationRoleAdmin {
		return ErrInvalidConversationInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var conversationType string

	err = tx.QueryRow(ctx, `
		SELECT type
		FROM conversations
		WHERE id = $1
		FOR UPDATE
	`, conversationID).Scan(&conversationType)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConversationNotFound
	}
	if err != nil {
		return err
	}

	if conversationType != ConversationTypeGroup {
		return ErrInvalidConversationType
	}

	if err := validateActiveUsers(ctx, tx, []uuid.UUID{userID}); err != nil {
		return ErrInvalidConversationInput
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO conversation_members (
			conversation_id,
			user_id,
			role
		)
		VALUES ($1, $2, $3)
	`, conversationID, userID, role)

	if isConversationUniqueViolation(err) {
		return ErrConversationMemberExists
	}
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE conversations
		SET updated_at = NOW()
		WHERE id = $1
	`, conversationID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *ConversationRepository) RemoveMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) error {
	if !validConversationID(conversationID) ||
		!validConversationID(userID) {
		return ErrInvalidConversationInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var conversationType string

	err = tx.QueryRow(ctx, `
		SELECT type
		FROM conversations
		WHERE id = $1
		FOR UPDATE
	`, conversationID).Scan(&conversationType)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConversationNotFound
	}
	if err != nil {
		return err
	}

	var role string

	err = tx.QueryRow(ctx, `
		SELECT role
		FROM conversation_members
		WHERE conversation_id = $1
		  AND user_id = $2
		  AND left_at IS NULL
		FOR UPDATE
	`, conversationID, userID).Scan(&role)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConversationMemberMissing
	}
	if err != nil {
		return err
	}

	if role == ConversationRoleOwner {
		return ErrCannotRemoveOwner
	}

	_, err = tx.Exec(ctx, `
		UPDATE conversation_members
		SET left_at = NOW()
		WHERE conversation_id = $1
		  AND user_id = $2
		  AND left_at IS NULL
	`, conversationID, userID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE conversations
		SET updated_at = NOW()
		WHERE id = $1
	`, conversationID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *ConversationRepository) GetByID(
	ctx context.Context,
	conversationID uuid.UUID,
) (*Conversation, error) {
	if !validConversationID(conversationID) {
		return nil, ErrInvalidConversationInput
	}

	conversation, err := scanConversation(
		r.pool.QueryRow(
			ctx,
			getConversationQuery()+` WHERE id = $1`,
			conversationID,
		),
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationNotFound
	}
	if err != nil {
		return nil, err
	}

	return conversation, nil
}

func (r *ConversationRepository) GetMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) (*ConversationMember, error) {
	if !validConversationID(conversationID) ||
		!validConversationID(userID) {
		return nil, ErrInvalidConversationInput
	}

	var member ConversationMember

	err := r.pool.QueryRow(ctx, `
		SELECT
			id,
			conversation_id,
			user_id,
			role,
			joined_at,
			left_at
		FROM conversation_members
		WHERE conversation_id = $1
		  AND user_id = $2
		  AND left_at IS NULL
	`, conversationID, userID).Scan(
		&member.ID,
		&member.ConversationID,
		&member.UserID,
		&member.Role,
		&member.JoinedAt,
		&member.LeftAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationMemberMissing
	}
	if err != nil {
		return nil, err
	}

	return &member, nil
}

func (r *ConversationRepository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
) ([]*Conversation, error) {
	if !validConversationID(userID) {
		return nil, ErrInvalidConversationInput
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			c.id,
			c.type,
			c.next_message_sequence,
			c.created_at,
			c.updated_at
		FROM conversations AS c
		INNER JOIN conversation_members AS cm
			ON cm.conversation_id = c.id
		WHERE cm.user_id = $1
		  AND cm.left_at IS NULL
		ORDER BY c.updated_at DESC, c.id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	conversations := make([]*Conversation, 0)

	for rows.Next() {
		conversation, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}

		conversations = append(conversations, conversation)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}

	return conversations, nil
}
