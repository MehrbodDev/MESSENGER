package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/messaging"
	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

const maxMessageRequestBodySize = 14 << 20

// MessagingService is the authenticated application boundary for
// conversations, messages, and receipts.
type MessagingService interface {
	CreateDirect(
		ctx context.Context,
		actorID uuid.UUID,
		otherUserID uuid.UUID,
	) (*postgres.Conversation, error)

	CreateGroup(
		ctx context.Context,
		ownerID uuid.UUID,
		memberIDs []uuid.UUID,
	) (*postgres.Conversation, error)

	ListConversations(
		ctx context.Context,
		actorID uuid.UUID,
	) ([]*postgres.Conversation, error)

	GetConversation(
		ctx context.Context,
		actorID uuid.UUID,
		conversationID uuid.UUID,
	) (*postgres.Conversation, error)

	AddMember(
		ctx context.Context,
		actorID uuid.UUID,
		conversationID uuid.UUID,
		memberID uuid.UUID,
		role string,
	) error

	RemoveMember(
		ctx context.Context,
		actorID uuid.UUID,
		conversationID uuid.UUID,
		memberID uuid.UUID,
	) error

	SendTextMessage(
		ctx context.Context,
		senderID uuid.UUID,
		conversationID uuid.UUID,
		clientMessageID uuid.UUID,
		payload []byte,
		payloadVersion int16,
	) (*postgres.Message, error)

	ListMessages(
		ctx context.Context,
		actorID uuid.UUID,
		conversationID uuid.UUID,
		beforeSequence int64,
		limit int,
	) ([]postgres.Message, error)

	MarkMessageDelivered(
		ctx context.Context,
		actorID uuid.UUID,
		messageID uuid.UUID,
	) error

	MarkMessageRead(
		ctx context.Context,
		actorID uuid.UUID,
		messageID uuid.UUID,
	) error

	DeleteMessage(
		ctx context.Context,
		actorID uuid.UUID,
		messageID uuid.UUID,
	) error
}

type MessagingHandler struct {
	messaging MessagingService
}

func NewMessagingHandler(service MessagingService) *MessagingHandler {
	return &MessagingHandler{
		messaging: service,
	}
}

type createDirectConversationRequest struct {
	OtherUserID uuid.UUID `json:"other_user_id"`
}

type createGroupConversationRequest struct {
	MemberIDs []uuid.UUID `json:"member_ids"`
}

type addGroupMemberRequest struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

type sendTextMessageRequest struct {
	ClientMessageID uuid.UUID `json:"client_message_id"`
	Payload         string    `json:"payload"`
	PayloadVersion  int16     `json:"payload_version"`
}

type conversationResponse struct {
	ID                  uuid.UUID `json:"id"`
	Type                string    `json:"type"`
	NextMessageSequence int64     `json:"next_message_sequence"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type conversationListResponse struct {
	Conversations []conversationResponse `json:"conversations"`
}

type messageResponse struct {
	ID              uuid.UUID  `json:"id"`
	ConversationID  uuid.UUID  `json:"conversation_id"`
	SenderID        uuid.UUID  `json:"sender_id"`
	Sequence        int64      `json:"sequence"`
	ClientMessageID uuid.UUID  `json:"client_message_id"`
	Payload         string     `json:"payload,omitempty"`
	PayloadVersion  int16      `json:"payload_version"`
	ContentType     string     `json:"content_type"`
	CreatedAt       time.Time  `json:"created_at"`
	EditedAt        *time.Time `json:"edited_at,omitempty"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}

type messageListResponse struct {
	Messages           []messageResponse `json:"messages"`
	NextBeforeSequence *int64            `json:"next_before_sequence"`
}

// RegisterRoutes adds authenticated messaging routes to mux. requireAuth must
// be the bearer-auth middleware; no messaging route is registered without it.
func (h *MessagingHandler) RegisterRoutes(
	mux *http.ServeMux,
	requireAuth func(http.Handler) http.Handler,
) {
	protected := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, requireAuth(handler))
	}

	protected("POST /api/v1/conversations/direct", h.CreateDirectConversation)
	protected("POST /api/v1/conversations/groups", h.CreateGroupConversation)
	protected("GET /api/v1/conversations", h.ListConversations)
	protected("GET /api/v1/conversations/{conversationID}", h.GetConversation)
	protected(
		"POST /api/v1/conversations/{conversationID}/members",
		h.AddGroupMember,
	)
	protected(
		"DELETE /api/v1/conversations/{conversationID}/members/{userID}",
		h.RemoveGroupMember,
	)
	protected(
		"POST /api/v1/conversations/{conversationID}/messages",
		h.SendTextMessage,
	)
	protected(
		"GET /api/v1/conversations/{conversationID}/messages",
		h.ListMessages,
	)
	protected("POST /api/v1/messages/{messageID}/delivered", h.MarkDelivered)
	protected("POST /api/v1/messages/{messageID}/read", h.MarkRead)
	protected("DELETE /api/v1/messages/{messageID}", h.DeleteMessage)
}

func authenticatedActor(
	w http.ResponseWriter,
	r *http.Request,
) (uuid.UUID, bool) {
	actorID, ok := AuthenticatedUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication is required")
		return uuid.Nil, false
	}

	return actorID, true
}

func parsePathUUID(
	w http.ResponseWriter,
	r *http.Request,
	name string,
) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid identifier")
		return uuid.Nil, false
	}

	return id, true
}

func (h *MessagingHandler) CreateDirectConversation(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	var input createDirectConversationRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	conversation, err := h.messaging.CreateDirect(
		r.Context(),
		actorID,
		input.OtherUserID,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	writeJSON(
		w,
		http.StatusCreated,
		newConversationResponse(conversation),
	)
}

func (h *MessagingHandler) CreateGroupConversation(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	var input createGroupConversationRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	conversation, err := h.messaging.CreateGroup(
		r.Context(),
		actorID,
		input.MemberIDs,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	writeJSON(
		w,
		http.StatusCreated,
		newConversationResponse(conversation),
	)
}

func (h *MessagingHandler) ListConversations(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversations, err := h.messaging.ListConversations(r.Context(), actorID)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	response := conversationListResponse{
		Conversations: make([]conversationResponse, 0, len(conversations)),
	}

	for _, conversation := range conversations {
		if conversation == nil {
			continue
		}

		response.Conversations = append(
			response.Conversations,
			newConversationResponse(conversation),
		)
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *MessagingHandler) GetConversation(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversationID, ok := parsePathUUID(w, r, "conversationID")
	if !ok {
		return
	}

	conversation, err := h.messaging.GetConversation(
		r.Context(),
		actorID,
		conversationID,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, newConversationResponse(conversation))
}

func (h *MessagingHandler) AddGroupMember(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversationID, ok := parsePathUUID(w, r, "conversationID")
	if !ok {
		return
	}

	var input addGroupMemberRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.messaging.AddMember(
		r.Context(),
		actorID,
		conversationID,
		input.UserID,
		input.Role,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessagingHandler) RemoveGroupMember(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversationID, ok := parsePathUUID(w, r, "conversationID")
	if !ok {
		return
	}

	memberID, ok := parsePathUUID(w, r, "userID")
	if !ok {
		return
	}

	err := h.messaging.RemoveMember(
		r.Context(),
		actorID,
		conversationID,
		memberID,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessagingHandler) SendTextMessage(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversationID, ok := parsePathUUID(w, r, "conversationID")
	if !ok {
		return
	}

	var input sendTextMessageRequest
	if err := decodeJSONLimit(
		w,
		r,
		&input,
		maxMessageRequestBodySize,
	); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if input.PayloadVersion == 0 {
		input.PayloadVersion = 1
	}

	payload, err := base64.StdEncoding.DecodeString(
		strings.TrimSpace(input.Payload),
	)
	if err != nil || len(payload) == 0 {
		writeError(w, http.StatusBadRequest, "payload must be valid base64")
		return
	}

	message, err := h.messaging.SendTextMessage(
		r.Context(),
		actorID,
		conversationID,
		input.ClientMessageID,
		payload,
		input.PayloadVersion,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, newMessageResponse(message))
}

func (h *MessagingHandler) ListMessages(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	conversationID, ok := parsePathUUID(w, r, "conversationID")
	if !ok {
		return
	}

	limit := messaging.DefaultMessageListLimit
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid pagination limit")
			return
		}

		limit = parsedLimit
	}

	if limit == 0 {
		limit = messaging.DefaultMessageListLimit
	}

	var beforeSequence int64
	if rawCursor := r.URL.Query().Get("before_sequence"); rawCursor != "" {
		parsedCursor, err := strconv.ParseInt(rawCursor, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid pagination cursor")
			return
		}

		beforeSequence = parsedCursor
	}

	messageList, err := h.messaging.ListMessages(
		r.Context(),
		actorID,
		conversationID,
		beforeSequence,
		limit,
	)
	if err != nil {
		writeMessagingError(w, err)
		return
	}

	response := messageListResponse{
		Messages: make([]messageResponse, 0, len(messageList)),
	}

	for _, message := range messageList {
		response.Messages = append(
			response.Messages,
			newMessageResponse(&message),
		)
	}

	if limit > 0 && len(messageList) == limit {
		next := messageList[len(messageList)-1].Sequence
		response.NextBeforeSequence = &next
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *MessagingHandler) MarkDelivered(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	messageID, ok := parsePathUUID(w, r, "messageID")
	if !ok {
		return
	}

	if err := h.messaging.MarkMessageDelivered(
		r.Context(),
		actorID,
		messageID,
	); err != nil {
		writeMessagingError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessagingHandler) MarkRead(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	messageID, ok := parsePathUUID(w, r, "messageID")
	if !ok {
		return
	}

	if err := h.messaging.MarkMessageRead(
		r.Context(),
		actorID,
		messageID,
	); err != nil {
		writeMessagingError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MessagingHandler) DeleteMessage(
	w http.ResponseWriter,
	r *http.Request,
) {
	actorID, ok := authenticatedActor(w, r)
	if !ok {
		return
	}

	messageID, ok := parsePathUUID(w, r, "messageID")
	if !ok {
		return
	}

	if err := h.messaging.DeleteMessage(
		r.Context(),
		actorID,
		messageID,
	); err != nil {
		writeMessagingError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func newConversationResponse(
	conversation *postgres.Conversation,
) conversationResponse {
	return conversationResponse{
		ID:                  conversation.ID,
		Type:                conversation.Type,
		NextMessageSequence: conversation.NextMessageSequence,
		CreatedAt:           conversation.CreatedAt.UTC(),
		UpdatedAt:           conversation.UpdatedAt.UTC(),
	}
}

func newMessageResponse(message *postgres.Message) messageResponse {
	var payload string
	if message.DeletedAt == nil {
		payload = base64.StdEncoding.EncodeToString(message.Payload)
	}

	return messageResponse{
		ID:              message.ID,
		ConversationID:  message.ConversationID,
		SenderID:        message.SenderID,
		Sequence:        message.Sequence,
		ClientMessageID: message.ClientMessageID,
		Payload:         payload,
		PayloadVersion:  message.PayloadVersion,
		ContentType:     message.ContentType,
		CreatedAt:       message.CreatedAt.UTC(),
		EditedAt:        message.EditedAt,
		DeletedAt:       message.DeletedAt,
	}
}

func writeMessagingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, messaging.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid messaging request")
	case errors.Is(err, messaging.ErrForbidden),
		errors.Is(err, messaging.ErrCannotRemoveOwner):
		writeError(w, http.StatusForbidden, "not authorized for this operation")
	case errors.Is(err, messaging.ErrConversationNotFound),
		errors.Is(err, messaging.ErrMessageNotFound),
		errors.Is(err, messaging.ErrMemberNotFound):
		writeError(w, http.StatusNotFound, "messaging resource not found")
	case errors.Is(err, messaging.ErrMemberExists):
		writeError(w, http.StatusConflict, "conversation member already exists")
	case errors.Is(err, messaging.ErrMessageConflict):
		writeError(w, http.StatusConflict, "message conflicts with an earlier request")
	default:
		writeError(w, http.StatusInternalServerError, "messaging operation failed")
	}
}
