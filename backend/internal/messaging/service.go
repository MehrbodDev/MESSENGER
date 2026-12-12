package messaging

import (
	"context"
	"errors"
	"fmt"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

const (
	// DefaultMessageListLimit is used when no limit is requested.
	DefaultMessageListLimit = 50

	// MaxMessageListLimit is the largest page a caller may request.
	MaxMessageListLimit = 100

	// MaxMessagePayloadSize mirrors the repository's encrypted payload limit.
	MaxMessagePayloadSize = 10 * 1024 * 1024
)

var (
	ErrInvalidInput         = errors.New("invalid messaging input")
	ErrInvalidService       = errors.New("messaging service is not configured")
	ErrInvalidServiceResult = errors.New("invalid messaging service result")
	ErrForbidden            = errors.New("messaging operation forbidden")
	ErrConversationNotFound = errors.New("conversation not found")
	ErrMessageNotFound      = errors.New("message not found")
	ErrMemberNotFound       = errors.New("conversation member not found")
	ErrMemberExists         = errors.New("conversation member already exists")
	ErrMessageConflict      = errors.New("message idempotency conflict")
	ErrCannotRemoveOwner    = errors.New("cannot remove conversation owner")
)

// ConversationRepository is the persistence boundary used by the messaging
// service. Authorization is enforced here before these methods are called.
type ConversationRepository interface {
	CreateDirect(
		ctx context.Context,
		userA uuid.UUID,
		userB uuid.UUID,
	) (*postgres.Conversation, error)

	CreateGroup(
		ctx context.Context,
		ownerID uuid.UUID,
		memberIDs []uuid.UUID,
	) (*postgres.Conversation, error)

	AddMember(
		ctx context.Context,
		conversationID uuid.UUID,
		userID uuid.UUID,
		role string,
	) error

	RemoveMember(
		ctx context.Context,
		conversationID uuid.UUID,
		userID uuid.UUID,
	) error

	GetByID(
		ctx context.Context,
		conversationID uuid.UUID,
	) (*postgres.Conversation, error)

	GetMember(
		ctx context.Context,
		conversationID uuid.UUID,
		userID uuid.UUID,
	) (*postgres.ConversationMember, error)

	ListByUserID(
		ctx context.Context,
		userID uuid.UUID,
	) ([]*postgres.Conversation, error)
}

// MessageRepository is the persistence boundary used by the messaging
// service. The repository still performs its own final authorization checks.
type MessageRepository interface {
	Create(
		ctx context.Context,
		conversationID uuid.UUID,
		senderID uuid.UUID,
		clientMessageID uuid.UUID,
		payload []byte,
		payloadVersion int16,
		contentType string,
	) (*postgres.Message, error)

	GetByID(
		ctx context.Context,
		messageID uuid.UUID,
		userID uuid.UUID,
	) (*postgres.Message, error)

	ListByConversation(
		ctx context.Context,
		conversationID uuid.UUID,
		userID uuid.UUID,
		beforeSequence int64,
		limit int,
	) ([]postgres.Message, error)

	MarkDelivered(
		ctx context.Context,
		messageID uuid.UUID,
		userID uuid.UUID,
	) error

	MarkRead(
		ctx context.Context,
		messageID uuid.UUID,
		userID uuid.UUID,
	) error

	Delete(
		ctx context.Context,
		messageID uuid.UUID,
		senderID uuid.UUID,
	) error
}

type Service struct {
	conversations ConversationRepository
	messages      MessageRepository
}

func NewService(
	conversations ConversationRepository,
	messages MessageRepository,
) *Service {
	return &Service{
		conversations: conversations,
		messages:      messages,
	}
}

func (s *Service) validate() error {
	if s == nil || s.conversations == nil || s.messages == nil {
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

func validIDs(ids ...uuid.UUID) bool {
	for _, id := range ids {
		if id == uuid.Nil {
			return false
		}
	}

	return true
}

func validManagerRole(role string) bool {
	return role == postgres.ConversationRoleOwner ||
		role == postgres.ConversationRoleAdmin
}

func validAssignableRole(role string) bool {
	return role == postgres.ConversationRoleMember ||
		role == postgres.ConversationRoleAdmin
}

// redactDeletedPayload removes the stored payload from any message that has
// been logically deleted. The repository retains the payload for idempotency
// checks, but callers must never receive it after deletion.
func redactDeletedPayload(message *postgres.Message) {
	if message != nil && message.DeletedAt != nil {
		message.Payload = nil
	}
}

// requireMember rejects callers who do not have an active membership.
func (s *Service) requireMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) (*postgres.ConversationMember, error) {
	member, err := s.conversations.GetMember(ctx, conversationID, userID)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationMemberMissing),
			errors.Is(err, postgres.ErrConversationNotFound):
			// Do not disclose whether a conversation the caller cannot
			// access exists.
			return nil, ErrForbidden
		default:
			return nil, fmt.Errorf("authorize conversation member: %w", err)
		}
	}

	if member == nil ||
		member.ConversationID != conversationID ||
		member.UserID != userID ||
		member.LeftAt != nil {
		return nil, ErrInvalidServiceResult
	}

	return member, nil
}

func (s *Service) requireGroupManager(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) (*postgres.ConversationMember, error) {
	member, err := s.requireMember(ctx, conversationID, userID)
	if err != nil {
		return nil, err
	}

	if !validManagerRole(member.Role) {
		return nil, ErrForbidden
	}

	conversation, err := s.conversations.GetByID(ctx, conversationID)
	if err != nil {
		if errors.Is(err, postgres.ErrConversationNotFound) {
			return nil, ErrConversationNotFound
		}
		if errors.Is(err, postgres.ErrInvalidConversationInput) {
			return nil, ErrInvalidInput
		}

		return nil, fmt.Errorf("get conversation: %w", err)
	}

	if conversation == nil {
		return nil, ErrInvalidServiceResult
	}

	if conversation.Type != postgres.ConversationTypeGroup {
		return nil, ErrInvalidInput
	}

	return member, nil
}

// CreateDirect creates or returns the direct conversation between the
// authenticated actor and one other user.
func (s *Service) CreateDirect(
	ctx context.Context,
	actorID uuid.UUID,
	otherUserID uuid.UUID,
) (*postgres.Conversation, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !validIDs(actorID, otherUserID) || actorID == otherUserID {
		return nil, ErrInvalidInput
	}

	conversation, err := s.conversations.CreateDirect(ctx, actorID, otherUserID)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		default:
			return nil, fmt.Errorf("create direct conversation: %w", err)
		}
	}

	if conversation == nil {
		return nil, ErrInvalidServiceResult
	}

	return conversation, nil
}

// CreateGroup creates a group owned by the authenticated actor.
func (s *Service) CreateGroup(
	ctx context.Context,
	ownerID uuid.UUID,
	memberIDs []uuid.UUID,
) (*postgres.Conversation, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !validIDs(ownerID) {
		return nil, ErrInvalidInput
	}

	seen := map[uuid.UUID]struct{}{
		ownerID: {},
	}

	for _, memberID := range memberIDs {
		if !validIDs(memberID) {
			return nil, ErrInvalidInput
		}
		if _, exists := seen[memberID]; exists {
			return nil, ErrInvalidInput
		}

		seen[memberID] = struct{}{}
	}

	conversation, err := s.conversations.CreateGroup(ctx, ownerID, memberIDs)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		default:
			return nil, fmt.Errorf("create group conversation: %w", err)
		}
	}

	if conversation == nil {
		return nil, ErrInvalidServiceResult
	}

	return conversation, nil
}

// ListConversations returns conversations with an active membership for the
// authenticated user.
func (s *Service) ListConversations(
	ctx context.Context,
	actorID uuid.UUID,
) ([]*postgres.Conversation, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !validIDs(actorID) {
		return nil, ErrInvalidInput
	}

	conversations, err := s.conversations.ListByUserID(ctx, actorID)
	if err != nil {
		if errors.Is(err, postgres.ErrInvalidConversationInput) {
			return nil, ErrInvalidInput
		}

		return nil, fmt.Errorf("list conversations: %w", err)
	}

	return conversations, nil
}

// GetConversation returns a conversation only to an active member.
func (s *Service) GetConversation(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
) (*postgres.Conversation, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !validIDs(actorID, conversationID) {
		return nil, ErrInvalidInput
	}

	if _, err := s.requireMember(ctx, conversationID, actorID); err != nil {
		return nil, err
	}

	conversation, err := s.conversations.GetByID(ctx, conversationID)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationNotFound):
			return nil, ErrConversationNotFound
		default:
			return nil, fmt.Errorf("get conversation: %w", err)
		}
	}

	if conversation == nil {
		return nil, ErrInvalidServiceResult
	}

	return conversation, nil
}

// AddMember adds a member to a group. Only the owner or an admin may do so.
func (s *Service) AddMember(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	memberID uuid.UUID,
	role string,
) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := validateContext(ctx); err != nil {
		return err
	}

	if !validIDs(actorID, conversationID, memberID) {
		return ErrInvalidInput
	}

	if role == "" {
		role = postgres.ConversationRoleMember
	}
	if !validAssignableRole(role) {
		return ErrInvalidInput
	}

	if _, err := s.requireGroupManager(ctx, conversationID, actorID); err != nil {
		return err
	}

	if err := s.conversations.AddMember(
		ctx,
		conversationID,
		memberID,
		role,
	); err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput),
			errors.Is(err, postgres.ErrInvalidConversationType):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationNotFound):
			return ErrConversationNotFound
		case errors.Is(err, postgres.ErrConversationMemberExists):
			return ErrMemberExists
		default:
			return fmt.Errorf("add conversation member: %w", err)
		}
	}

	return nil
}

// RemoveMember removes a member from a group. Only the owner or an admin may
// do so, and the owner can never be removed.
func (s *Service) RemoveMember(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	memberID uuid.UUID,
) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := validateContext(ctx); err != nil {
		return err
	}

	if !validIDs(actorID, conversationID, memberID) {
		return ErrInvalidInput
	}

	if _, err := s.requireGroupManager(ctx, conversationID, actorID); err != nil {
		return err
	}

	target, err := s.conversations.GetMember(ctx, conversationID, memberID)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationMemberMissing),
			errors.Is(err, postgres.ErrConversationNotFound):
			return ErrMemberNotFound
		default:
			return fmt.Errorf("get target conversation member: %w", err)
		}
	}

	if target == nil {
		return ErrInvalidServiceResult
	}
	if target.Role == postgres.ConversationRoleOwner {
		return ErrCannotRemoveOwner
	}

	if err := s.conversations.RemoveMember(
		ctx,
		conversationID,
		memberID,
	); err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidConversationInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationNotFound):
			return ErrConversationNotFound
		case errors.Is(err, postgres.ErrConversationMemberMissing):
			return ErrMemberNotFound
		case errors.Is(err, postgres.ErrCannotRemoveOwner):
			return ErrCannotRemoveOwner
		default:
			return fmt.Errorf("remove conversation member: %w", err)
		}
	}

	return nil
}

// SendTextMessage stores an opaque text message payload. Active membership is
// checked before the repository call; the repository rechecks it atomically.
func (s *Service) SendTextMessage(
	ctx context.Context,
	senderID uuid.UUID,
	conversationID uuid.UUID,
	clientMessageID uuid.UUID,
	payload []byte,
	payloadVersion int16,
) (*postgres.Message, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if !validIDs(senderID, conversationID, clientMessageID) ||
		len(payload) == 0 ||
		len(payload) > MaxMessagePayloadSize ||
		payloadVersion < 1 {
		return nil, ErrInvalidInput
	}

	if _, err := s.requireMember(ctx, conversationID, senderID); err != nil {
		return nil, err
	}

	message, err := s.messages.Create(
		ctx,
		conversationID,
		senderID,
		clientMessageID,
		payload,
		payloadVersion,
		postgres.MessageContentText,
	)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput),
			errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationNotFound):
			return nil, ErrConversationNotFound
		case errors.Is(err, postgres.ErrConversationMemberMissing):
			return nil, ErrForbidden
		case errors.Is(err, postgres.ErrMessageConflict):
			return nil, ErrMessageConflict
		default:
			return nil, fmt.Errorf("send text message: %w", err)
		}
	}

	if message == nil {
		return nil, ErrInvalidServiceResult
	}

	redactDeletedPayload(message)

	return message, nil
}

// ListMessages returns messages in descending sequence order. A limit of zero
// uses DefaultMessageListLimit.
func (s *Service) ListMessages(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	beforeSequence int64,
	limit int,
) ([]postgres.Message, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}

	if limit == 0 {
		limit = DefaultMessageListLimit
	}

	if !validIDs(actorID, conversationID) ||
		beforeSequence < 0 ||
		limit < 1 ||
		limit > MaxMessageListLimit {
		return nil, ErrInvalidInput
	}

	if _, err := s.requireMember(ctx, conversationID, actorID); err != nil {
		return nil, err
	}

	messages, err := s.messages.ListByConversation(
		ctx,
		conversationID,
		actorID,
		beforeSequence,
		limit,
	)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput),
			errors.Is(err, postgres.ErrInvalidConversationInput):
			return nil, ErrInvalidInput
		case errors.Is(err, postgres.ErrConversationNotFound):
			return nil, ErrConversationNotFound
		case errors.Is(err, postgres.ErrConversationMemberMissing):
			return nil, ErrForbidden
		default:
			return nil, fmt.Errorf("list conversation messages: %w", err)
		}
	}

	for i := range messages {
		redactDeletedPayload(&messages[i])
	}

	return messages, nil
}

func (s *Service) markMessage(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
	markRead bool,
) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := validateContext(ctx); err != nil {
		return err
	}

	if !validIDs(actorID, messageID) {
		return ErrInvalidInput
	}

	// Confirm the caller can see the message before updating a receipt. The
	// repository then verifies that the caller is the actual recipient.
	if _, err := s.messages.GetByID(ctx, messageID, actorID); err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrMessageNotFound):
			return ErrMessageNotFound
		default:
			return fmt.Errorf("get message for receipt: %w", err)
		}
	}

	var err error
	if markRead {
		err = s.messages.MarkRead(ctx, messageID, actorID)
	} else {
		err = s.messages.MarkDelivered(ctx, messageID, actorID)
	}
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrMessageNotFound),
			errors.Is(err, postgres.ErrReceiptNotFound):
			return ErrMessageNotFound
		default:
			return fmt.Errorf("update message receipt: %w", err)
		}
	}

	return nil
}

// MarkMessageDelivered records delivery for the authenticated recipient.
func (s *Service) MarkMessageDelivered(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	return s.markMessage(ctx, actorID, messageID, false)
}

// MarkMessageRead records delivery and read for the authenticated recipient.
func (s *Service) MarkMessageRead(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	return s.markMessage(ctx, actorID, messageID, true)
}

// DeleteMessage logically deletes a message owned by the authenticated user.
func (s *Service) DeleteMessage(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := validateContext(ctx); err != nil {
		return err
	}

	if !validIDs(actorID, messageID) {
		return ErrInvalidInput
	}

	if _, err := s.messages.GetByID(ctx, messageID, actorID); err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrMessageNotFound):
			return ErrMessageNotFound
		default:
			return fmt.Errorf("get message for deletion: %w", err)
		}
	}

	if err := s.messages.Delete(ctx, messageID, actorID); err != nil {
		switch {
		case errors.Is(err, postgres.ErrInvalidMessageInput):
			return ErrInvalidInput
		case errors.Is(err, postgres.ErrMessageNotFound):
			return ErrMessageNotFound
		default:
			return fmt.Errorf("delete message: %w", err)
		}
	}

	return nil
}
