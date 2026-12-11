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
	ErrInvalidMessageInput = errors.New("invalid message input")
	ErrMessageNotFound     = errors.New("message not found")
	ErrMessageConflict     = errors.New("message idempotency conflict")
	ErrReceiptNotFound     = errors.New("message receipt not found")
)

const (
	MessageContentText   = "text"
	MessageContentImage  = "image"
	MessageContentVideo  = "video"
	MessageContentAudio  = "audio"
	MessageContentFile   = "file"
	MessageContentSystem = "system"

	maxMessagePayloadSize = 10 * 1024 * 1024
	maxMessageListLimit   = 100
)

type Message struct {
	ID                 uuid.UUID
	ConversationID     uuid.UUID
	SenderID           uuid.UUID
	SenderMembershipID uuid.UUID
	Sequence           int64
	ClientMessageID    uuid.UUID
	Payload            []byte
	PayloadVersion     int16
	ContentType        string
	CreatedAt          time.Time
	EditedAt           *time.Time
	DeletedAt          *time.Time
}

type MessageRepository struct {
	pool *pgxpool.Pool
}

func NewMessageRepository(pool *pgxpool.Pool) *MessageRepository {
	return &MessageRepository{pool: pool}
}

func validMessageContentType(contentType string) bool {
	switch contentType {
	case MessageContentText,
		MessageContentImage,
		MessageContentVideo,
		MessageContentAudio,
		MessageContentFile,
		MessageContentSystem:
		return true
	default:
		return false
	}
}

func validateMessageInput(
	conversationID uuid.UUID,
	senderID uuid.UUID,
	clientMessageID uuid.UUID,
	payload []byte,
	payloadVersion int16,
	contentType string,
) error {
	if conversationID == uuid.Nil ||
		senderID == uuid.Nil ||
		clientMessageID == uuid.Nil ||
		len(payload) == 0 ||
		len(payload) > maxMessagePayloadSize ||
		payloadVersion < 1 ||
		!validMessageContentType(contentType) {
		return ErrInvalidMessageInput
	}

	return nil
}

const messageColumns = `
	id,
	conversation_id,
	sender_id,
	sender_membership_id,
	sequence,
	client_message_id,
	payload,
	payload_version,
	content_type,
	created_at,
	edited_at,
	deleted_at
`

func scanMessage(row pgx.Row) (*Message, error) {
	var message Message

	err := row.Scan(
		&message.ID,
		&message.ConversationID,
		&message.SenderID,
		&message.SenderMembershipID,
		&message.Sequence,
		&message.ClientMessageID,
		&message.Payload,
		&message.PayloadVersion,
		&message.ContentType,
		&message.CreatedAt,
		&message.EditedAt,
		&message.DeletedAt,
	)
	if err != nil {
		return nil, err
	}

	return &message, nil
}

// Create stores an opaque encrypted payload.
//
// The conversation row serializes sequence allocation.
// The sender must have an active membership and account.
// Client message IDs make retries idempotent.
func (r *MessageRepository) Create(
	ctx context.Context,
	conversationID uuid.UUID,
	senderID uuid.UUID,
	clientMessageID uuid.UUID,
	payload []byte,
	payloadVersion int16,
	contentType string,
) (*Message, error) {
	if err := validateMessageInput(
		conversationID,
		senderID,
		clientMessageID,
		payload,
		payloadVersion,
		contentType,
	); err != nil {
		return nil, err
	}

	// System messages must be created through a separate privileged path.
	if contentType == MessageContentSystem {
		return nil, ErrInvalidMessageInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin message creation: %w", err)
	}
	defer tx.Rollback(ctx)

	// Serialize message creation within this conversation.
	var nextSequence int64

	err = tx.QueryRow(ctx, `
		SELECT next_message_sequence
		FROM conversations
		WHERE id = $1
		FOR UPDATE
	`, conversationID).Scan(&nextSequence)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock conversation: %w", err)
	}

	// Validate sender membership before checking idempotency.
	var senderMembershipID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT cm.id
		FROM conversation_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.conversation_id = $1
		  AND cm.user_id = $2
		  AND cm.left_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
		FOR UPDATE OF cm, u
	`, conversationID, senderID).Scan(&senderMembershipID)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationMemberMissing
	}
	if err != nil {
		return nil, fmt.Errorf("validate sender membership: %w", err)
	}

	// Check idempotency after authorization.
	existing, err := scanMessage(tx.QueryRow(ctx, `
		SELECT `+messageColumns+`
		FROM messages
		WHERE conversation_id = $1
		  AND sender_id = $2
		  AND client_message_id = $3
	`, conversationID, senderID, clientMessageID))

	if err == nil {
		if !bytes.Equal(existing.Payload, payload) ||
			existing.PayloadVersion != payloadVersion ||
			existing.ContentType != contentType {
			return nil, ErrMessageConflict
		}

		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit idempotent message lookup: %w", err)
		}

		return existing, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check existing message: %w", err)
	}

	// Advance sequence while the conversation row is locked.
	_, err = tx.Exec(ctx, `
		UPDATE conversations
		SET next_message_sequence = next_message_sequence + 1,
		    updated_at = NOW()
		WHERE id = $1
	`, conversationID)

	if err != nil {
		return nil, fmt.Errorf("advance message sequence: %w", err)
	}

	message, err := scanMessage(tx.QueryRow(ctx, `
		INSERT INTO messages (
			conversation_id,
			sender_id,
			sender_membership_id,
			sequence,
			client_message_id,
			payload,
			payload_version,
			content_type
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+messageColumns,
		conversationID,
		senderID,
		senderMembershipID,
		nextSequence,
		clientMessageID,
		payload,
		payloadVersion,
		contentType,
	))

	if err != nil {
		return nil, fmt.Errorf("insert message: %w", err)
	}

	// Lock active recipient memberships before creating receipts.
	rows, err := tx.Query(ctx, `
		SELECT cm.id, cm.user_id
		FROM conversation_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.conversation_id = $1
		  AND cm.user_id <> $2
		  AND cm.left_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
		ORDER BY cm.id
		FOR SHARE OF cm, u
	`, conversationID, senderID)

	if err != nil {
		return nil, fmt.Errorf("lock recipient memberships: %w", err)
	}

	type recipient struct {
		membershipID uuid.UUID
		userID       uuid.UUID
	}

	recipients := make([]recipient, 0)

	for rows.Next() {
		var recipientItem recipient

		if err := rows.Scan(
			&recipientItem.membershipID,
			&recipientItem.userID,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan recipient membership: %w", err)
		}

		recipients = append(recipients, recipientItem)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate recipient memberships: %w", err)
	}

	rows.Close()

	// Insert one receipt per active recipient membership period.
	for _, recipientItem := range recipients {
		_, err = tx.Exec(ctx, `
			INSERT INTO message_receipts (
				message_id,
				conversation_id,
				user_id,
				recipient_membership_id
			)
			VALUES ($1, $2, $3, $4)
		`,
			message.ID,
			conversationID,
			recipientItem.userID,
			recipientItem.membershipID,
		)

		if err != nil {
			return nil, fmt.Errorf("create message receipt: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit message creation: %w", err)
	}

	return message, nil
}

// GetByID returns a message only to a user with an active membership
// and an active account.
func (r *MessageRepository) GetByID(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) (*Message, error) {
	if messageID == uuid.Nil || userID == uuid.Nil {
		return nil, ErrInvalidMessageInput
	}

	message, err := scanMessage(r.pool.QueryRow(ctx, `
		SELECT `+messageColumns+`
		FROM messages m
		WHERE m.id = $1
		  AND EXISTS (
			SELECT 1
			FROM conversation_members cm
			JOIN users u ON u.id = cm.user_id
			WHERE cm.conversation_id = m.conversation_id
			  AND cm.user_id = $2
			  AND cm.left_at IS NULL
			  AND u.status = 'active'
			  AND u.deleted_at IS NULL
		  )
	`, messageID, userID))

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}

	return message, nil
}

// ListByConversation returns messages in descending sequence order.
// beforeSequence == 0 means no cursor is applied.
func (r *MessageRepository) ListByConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
	beforeSequence int64,
	limit int,
) ([]Message, error) {
	if conversationID == uuid.Nil ||
		userID == uuid.Nil ||
		beforeSequence < 0 ||
		limit < 1 ||
		limit > maxMessageListLimit {
		return nil, ErrInvalidMessageInput
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+messageColumns+`
		FROM messages m
		WHERE m.conversation_id = $1
		  AND ($3 = 0 OR m.sequence < $3)
		  AND EXISTS (
			SELECT 1
			FROM conversation_members cm
			JOIN users u ON u.id = cm.user_id
			WHERE cm.conversation_id = m.conversation_id
			  AND cm.user_id = $2
			  AND cm.left_at IS NULL
			  AND u.status = 'active'
			  AND u.deleted_at IS NULL
		  )
		ORDER BY m.sequence DESC
		LIMIT $4
	`, conversationID, userID, beforeSequence, limit)

	if err != nil {
		return nil, fmt.Errorf("list conversation messages: %w", err)
	}
	defer rows.Close()

	messages := make([]Message, 0, limit)

	for rows.Next() {
		message, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan conversation message: %w", err)
		}

		messages = append(messages, *message)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate conversation messages: %w", err)
	}

	return messages, nil
}

// updateReceipt updates a receipt within a transaction.
// It uses the same conversation-first lock order as membership operations.
func (r *MessageRepository) updateReceipt(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
	markRead bool,
) error {
	if messageID == uuid.Nil || userID == uuid.Nil {
		return ErrInvalidMessageInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin receipt update: %w", err)
	}
	defer tx.Rollback(ctx)

	var conversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT m.conversation_id
		FROM messages m
		JOIN message_receipts mr ON mr.message_id = m.id
		WHERE mr.message_id = $1
		  AND mr.user_id = $2
	`, messageID, userID).Scan(&conversationID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReceiptNotFound
	}
	if err != nil {
		return fmt.Errorf("find receipt conversation: %w", err)
	}

	var lockedConversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT id
		FROM conversations
		WHERE id = $1
		FOR UPDATE
	`, conversationID).Scan(&lockedConversationID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReceiptNotFound
	}
	if err != nil {
		return fmt.Errorf("lock receipt conversation: %w", err)
	}

	var membershipID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT cm.id
		FROM message_receipts mr
		JOIN conversation_members cm
		  ON cm.id = mr.recipient_membership_id
		 AND cm.conversation_id = mr.conversation_id
		 AND cm.user_id = mr.user_id
		JOIN users u ON u.id = cm.user_id
		WHERE mr.message_id = $1
		  AND mr.user_id = $2
		  AND mr.conversation_id = $3
		  AND cm.left_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
		FOR UPDATE OF cm, u
	`, messageID, userID, conversationID).Scan(&membershipID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReceiptNotFound
	}
	if err != nil {
		return fmt.Errorf("validate receipt membership: %w", err)
	}

	var tag pgconn.CommandTag

	if markRead {
		tag, err = tx.Exec(ctx, `
			UPDATE message_receipts
			SET delivered_at = COALESCE(delivered_at, NOW()),
			    read_at = COALESCE(read_at, NOW())
			WHERE message_id = $1
			  AND recipient_membership_id = $2
		`, messageID, membershipID)
	} else {
		tag, err = tx.Exec(ctx, `
			UPDATE message_receipts
			SET delivered_at = COALESCE(delivered_at, NOW())
			WHERE message_id = $1
			  AND recipient_membership_id = $2
		`, messageID, membershipID)
	}

	if err != nil {
		return fmt.Errorf("update message receipt: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrReceiptNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit receipt update: %w", err)
	}

	return nil
}

// MarkDelivered records delivery for the user's active membership period.
func (r *MessageRepository) MarkDelivered(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) error {
	return r.updateReceipt(ctx, messageID, userID, false)
}

// MarkRead records delivery and read timestamps atomically.
func (r *MessageRepository) MarkRead(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) error {
	return r.updateReceipt(ctx, messageID, userID, true)
}

// Delete performs a logical deletion by the original sender.
// The sender must have an active membership and account.
func (r *MessageRepository) Delete(
	ctx context.Context,
	messageID uuid.UUID,
	senderID uuid.UUID,
) error {
	if messageID == uuid.Nil || senderID == uuid.Nil {
		return ErrInvalidMessageInput
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin message deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var conversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT conversation_id
		FROM messages
		WHERE id = $1
		  AND sender_id = $2
		  AND deleted_at IS NULL
	`, messageID, senderID).Scan(&conversationID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMessageNotFound
	}
	if err != nil {
		return fmt.Errorf("find message conversation: %w", err)
	}

	var lockedConversationID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT id
		FROM conversations
		WHERE id = $1
		FOR UPDATE
	`, conversationID).Scan(&lockedConversationID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMessageNotFound
	}
	if err != nil {
		return fmt.Errorf("lock message conversation: %w", err)
	}

	var membershipID uuid.UUID

	err = tx.QueryRow(ctx, `
		SELECT cm.id
		FROM conversation_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.conversation_id = $1
		  AND cm.user_id = $2
		  AND cm.left_at IS NULL
		  AND u.status = 'active'
		  AND u.deleted_at IS NULL
		FOR UPDATE OF cm, u
	`, conversationID, senderID).Scan(&membershipID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMessageNotFound
	}
	if err != nil {
		return fmt.Errorf("validate message sender: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE messages
		SET deleted_at = NOW()
		WHERE id = $1
		  AND sender_id = $2
		  AND deleted_at IS NULL
	`, messageID, senderID)

	if err != nil {
		return fmt.Errorf("delete message: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrMessageNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit message deletion: %w", err)
	}

	return nil
}
