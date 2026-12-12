package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/messaging"
	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

type mockMessagingService struct {
	createDirectFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (*postgres.Conversation, error)
	createGroupFunc func(
		context.Context,
		uuid.UUID,
		[]uuid.UUID,
	) (*postgres.Conversation, error)
	listConversationsFunc func(
		context.Context,
		uuid.UUID,
	) ([]*postgres.Conversation, error)
	getConversationFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (*postgres.Conversation, error)
	addMemberFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
		string,
	) error
	removeMemberFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
	) error
	sendTextMessageFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
		[]byte,
		int16,
	) (*postgres.Message, error)
	listMessagesFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		int64,
		int,
	) ([]postgres.Message, error)
	markDeliveredFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) error
	markReadFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) error
	deleteMessageFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) error
}

func (m *mockMessagingService) CreateDirect(
	ctx context.Context,
	actorID uuid.UUID,
	otherUserID uuid.UUID,
) (*postgres.Conversation, error) {
	if m.createDirectFunc == nil {
		return nil, errors.New("unexpected CreateDirect call")
	}

	return m.createDirectFunc(ctx, actorID, otherUserID)
}

func (m *mockMessagingService) CreateGroup(
	ctx context.Context,
	ownerID uuid.UUID,
	memberIDs []uuid.UUID,
) (*postgres.Conversation, error) {
	if m.createGroupFunc == nil {
		return nil, errors.New("unexpected CreateGroup call")
	}

	return m.createGroupFunc(ctx, ownerID, memberIDs)
}

func (m *mockMessagingService) ListConversations(
	ctx context.Context,
	actorID uuid.UUID,
) ([]*postgres.Conversation, error) {
	if m.listConversationsFunc == nil {
		return nil, errors.New("unexpected ListConversations call")
	}

	return m.listConversationsFunc(ctx, actorID)
}

func (m *mockMessagingService) GetConversation(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
) (*postgres.Conversation, error) {
	if m.getConversationFunc == nil {
		return nil, errors.New("unexpected GetConversation call")
	}

	return m.getConversationFunc(ctx, actorID, conversationID)
}

func (m *mockMessagingService) AddMember(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	memberID uuid.UUID,
	role string,
) error {
	if m.addMemberFunc == nil {
		return errors.New("unexpected AddMember call")
	}

	return m.addMemberFunc(ctx, actorID, conversationID, memberID, role)
}

func (m *mockMessagingService) RemoveMember(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	memberID uuid.UUID,
) error {
	if m.removeMemberFunc == nil {
		return errors.New("unexpected RemoveMember call")
	}

	return m.removeMemberFunc(ctx, actorID, conversationID, memberID)
}

func (m *mockMessagingService) SendTextMessage(
	ctx context.Context,
	senderID uuid.UUID,
	conversationID uuid.UUID,
	clientMessageID uuid.UUID,
	payload []byte,
	payloadVersion int16,
) (*postgres.Message, error) {
	if m.sendTextMessageFunc == nil {
		return nil, errors.New("unexpected SendTextMessage call")
	}

	return m.sendTextMessageFunc(
		ctx,
		senderID,
		conversationID,
		clientMessageID,
		payload,
		payloadVersion,
	)
}

func (m *mockMessagingService) ListMessages(
	ctx context.Context,
	actorID uuid.UUID,
	conversationID uuid.UUID,
	beforeSequence int64,
	limit int,
) ([]postgres.Message, error) {
	if m.listMessagesFunc == nil {
		return nil, errors.New("unexpected ListMessages call")
	}

	return m.listMessagesFunc(
		ctx,
		actorID,
		conversationID,
		beforeSequence,
		limit,
	)
}

func (m *mockMessagingService) MarkMessageDelivered(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	if m.markDeliveredFunc == nil {
		return errors.New("unexpected MarkMessageDelivered call")
	}

	return m.markDeliveredFunc(ctx, actorID, messageID)
}

func (m *mockMessagingService) MarkMessageRead(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	if m.markReadFunc == nil {
		return errors.New("unexpected MarkMessageRead call")
	}

	return m.markReadFunc(ctx, actorID, messageID)
}

func (m *mockMessagingService) DeleteMessage(
	ctx context.Context,
	actorID uuid.UUID,
	messageID uuid.UUID,
) error {
	if m.deleteMessageFunc == nil {
		return errors.New("unexpected DeleteMessage call")
	}

	return m.deleteMessageFunc(ctx, actorID, messageID)
}

func newMessagingTestMux(
	service MessagingService,
	userID uuid.UUID,
) http.Handler {
	mux := http.NewServeMux()

	validator := &mockAccessTokenValidator{
		validateFunc: func(
			_ context.Context,
			_ string,
		) (*postgres.Session, error) {
			return &postgres.Session{
				ID:     uuid.New(),
				UserID: userID,
			}, nil
		},
	}

	NewMessagingHandler(service).RegisterRoutes(
		mux,
		NewAuthMiddleware(validator).Require,
	)

	return mux
}

func authenticatedRequest(
	method string,
	path string,
	body string,
) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}

	req.Header.Set("Authorization", "Bearer test-access-token")
	return req
}

func TestMessagingRoutesRequireAuthentication(t *testing.T) {
	conversationID := uuid.New()
	messageID := uuid.New()
	userID := uuid.New()

	service := &mockMessagingService{}
	mux := http.NewServeMux()

	validator := &mockAccessTokenValidator{
		validateFunc: func(
			context.Context,
			string,
		) (*postgres.Session, error) {
			return nil, errors.New("validator must not be called without a token")
		},
	}

	NewMessagingHandler(service).RegisterRoutes(
		mux,
		NewAuthMiddleware(validator).Require,
	)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/conversations/direct"},
		{http.MethodPost, "/api/v1/conversations/groups"},
		{http.MethodGet, "/api/v1/conversations"},
		{
			http.MethodGet,
			"/api/v1/conversations/" + conversationID.String(),
		},
		{
			http.MethodPost,
			"/api/v1/conversations/" + conversationID.String() + "/members",
		},
		{
			http.MethodDelete,
			"/api/v1/conversations/" + conversationID.String() +
				"/members/" + userID.String(),
		},
		{
			http.MethodPost,
			"/api/v1/conversations/" + conversationID.String() + "/messages",
		},
		{
			http.MethodGet,
			"/api/v1/conversations/" + conversationID.String() + "/messages",
		},
		{
			http.MethodPost,
			"/api/v1/messages/" + messageID.String() + "/delivered",
		},
		{
			http.MethodPost,
			"/api/v1/messages/" + messageID.String() + "/read",
		},
		{
			http.MethodDelete,
			"/api/v1/messages/" + messageID.String(),
		},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf(
					"status = %d, want 401: %s",
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestCreateConversationHandlersUseAuthenticatedActor(t *testing.T) {
	actorID := uuid.New()
	otherUserID := uuid.New()
	memberID := uuid.New()
	now := time.Now().UTC()

	service := &mockMessagingService{
		createDirectFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotOtherUserID uuid.UUID,
		) (*postgres.Conversation, error) {
			if gotActorID != actorID {
				t.Fatalf("actor = %s, want %s", gotActorID, actorID)
			}
			if gotOtherUserID != otherUserID {
				t.Fatalf("other user = %s, want %s", gotOtherUserID, otherUserID)
			}

			return &postgres.Conversation{
				ID:                  uuid.New(),
				Type:                postgres.ConversationTypeDirect,
				NextMessageSequence: 1,
				CreatedAt:           now,
				UpdatedAt:           now,
			}, nil
		},
		createGroupFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			memberIDs []uuid.UUID,
		) (*postgres.Conversation, error) {
			if gotActorID != actorID {
				t.Fatalf("owner = %s, want %s", gotActorID, actorID)
			}
			if len(memberIDs) != 1 || memberIDs[0] != memberID {
				t.Fatalf("members = %v, want [%s]", memberIDs, memberID)
			}

			return &postgres.Conversation{
				ID:                  uuid.New(),
				Type:                postgres.ConversationTypeGroup,
				NextMessageSequence: 1,
				CreatedAt:           now,
				UpdatedAt:           now,
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	t.Run("direct conversation", func(t *testing.T) {
		body := `{"other_user_id":"` + otherUserID.String() + `"}`
		req := authenticatedRequest(
			http.MethodPost,
			"/api/v1/conversations/direct",
			body,
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
		}

		var response conversationResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.Type != postgres.ConversationTypeDirect {
			t.Fatalf("type = %q, want direct", response.Type)
		}
	})

	t.Run("group conversation", func(t *testing.T) {
		body := `{"member_ids":["` + memberID.String() + `"]}`
		req := authenticatedRequest(
			http.MethodPost,
			"/api/v1/conversations/groups",
			body,
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestSendTextMessageHandler(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	clientMessageID := uuid.New()
	payload := []byte{0x01, 0x02, 0xff, 't', 'e', 'x', 't'}
	now := time.Now().UTC()

	service := &mockMessagingService{
		sendTextMessageFunc: func(
			_ context.Context,
			gotSenderID uuid.UUID,
			gotConversationID uuid.UUID,
			gotClientMessageID uuid.UUID,
			gotPayload []byte,
			gotPayloadVersion int16,
		) (*postgres.Message, error) {
			if gotSenderID != actorID {
				t.Fatalf("sender = %s, want %s", gotSenderID, actorID)
			}
			if gotConversationID != conversationID {
				t.Fatalf("conversation = %s, want %s", gotConversationID, conversationID)
			}
			if gotClientMessageID != clientMessageID {
				t.Fatalf(
					"client message ID = %s, want %s",
					gotClientMessageID,
					clientMessageID,
				)
			}
			if string(gotPayload) != string(payload) {
				t.Fatal("payload was not decoded correctly")
			}
			if gotPayloadVersion != 3 {
				t.Fatalf("payload version = %d, want 3", gotPayloadVersion)
			}

			return &postgres.Message{
				ID:              uuid.New(),
				ConversationID:  conversationID,
				SenderID:        actorID,
				Sequence:        7,
				ClientMessageID: clientMessageID,
				Payload:         payload,
				PayloadVersion:  3,
				ContentType:     postgres.MessageContentText,
				CreatedAt:       now,
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	body := `{
		"client_message_id":"` + clientMessageID.String() + `",
		"payload":"` + base64.StdEncoding.EncodeToString(payload) + `",
		"payload_version":3
	}`

	req := authenticatedRequest(
		http.MethodPost,
		"/api/v1/conversations/"+conversationID.String()+"/messages",
		body,
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	var response messageResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Sequence != 7 {
		t.Fatalf("sequence = %d, want 7", response.Sequence)
	}
	if response.ContentType != postgres.MessageContentText {
		t.Fatalf("content type = %q, want text", response.ContentType)
	}
	if response.ClientMessageID != clientMessageID {
		t.Fatal("unexpected client message ID")
	}

	decodedPayload, err := base64.StdEncoding.DecodeString(response.Payload)
	if err != nil {
		t.Fatalf("decode response payload: %v", err)
	}
	if string(decodedPayload) != string(payload) {
		t.Fatal("unexpected response payload")
	}
}

func TestSendTextMessageHandlerRejectsInvalidPayload(t *testing.T) {
	service := &mockMessagingService{}
	mux := newMessagingTestMux(service, uuid.New())

	body := `{
		"client_message_id":"` + uuid.New().String() + `",
		"payload":"not-base64"
	}`

	req := authenticatedRequest(
		http.MethodPost,
		"/api/v1/conversations/"+uuid.New().String()+"/messages",
		body,
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestListMessagesHandlerPagination(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	payload := []byte("message")

	service := &mockMessagingService{
		listMessagesFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
			beforeSequence int64,
			limit int,
		) ([]postgres.Message, error) {
			if gotActorID != actorID || gotConversationID != conversationID {
				t.Fatal("unexpected list scope")
			}
			if beforeSequence != 40 {
				t.Fatalf("beforeSequence = %d, want 40", beforeSequence)
			}
			if limit != 2 {
				t.Fatalf("limit = %d, want 2", limit)
			}

			return []postgres.Message{
				{
					ID:             uuid.New(),
					ConversationID: conversationID,
					SenderID:       uuid.New(),
					Sequence:       39,
					Payload:        payload,
					PayloadVersion: 1,
					ContentType:    postgres.MessageContentText,
					CreatedAt:      time.Now().UTC(),
				},
				{
					ID:             uuid.New(),
					ConversationID: conversationID,
					SenderID:       uuid.New(),
					Sequence:       38,
					Payload:        payload,
					PayloadVersion: 1,
					ContentType:    postgres.MessageContentText,
					CreatedAt:      time.Now().UTC(),
				},
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations/"+conversationID.String()+
			"/messages?before_sequence=40&limit=2",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var response messageListResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(response.Messages))
	}
	if response.NextBeforeSequence == nil ||
		*response.NextBeforeSequence != 38 {
		t.Fatal("unexpected next pagination cursor")
	}
}

func TestListMessagesHandlerOmitsDeletedPayload(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	deletedAt := time.Now().UTC()
	secret := []byte("deleted-secret")

	service := &mockMessagingService{
		listMessagesFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
			_ int64,
			_ int,
		) ([]postgres.Message, error) {
			if gotActorID != actorID || gotConversationID != conversationID {
				t.Fatal("unexpected list scope")
			}

			return []postgres.Message{
				{
					ID:             uuid.New(),
					ConversationID: conversationID,
					SenderID:       uuid.New(),
					Sequence:       9,
					Payload:        secret,
					PayloadVersion: 1,
					ContentType:    postgres.MessageContentText,
					CreatedAt:      time.Now().UTC(),
					DeletedAt:      &deletedAt,
				},
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations/"+conversationID.String()+"/messages",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	if strings.Contains(body, `"payload":`) {
		t.Fatal("deleted message response must not include a payload field")
	}
	if !strings.Contains(body, `"deleted_at":`) {
		t.Fatal("deleted message response must include deleted_at")
	}

	var response messageListResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(response.Messages))
	}
	if response.Messages[0].Payload != "" {
		t.Fatal("deleted message payload must be empty")
	}
	if response.Messages[0].Sequence != 9 {
		t.Fatalf("sequence = %d, want 9", response.Messages[0].Sequence)
	}
}

func TestMembershipAndReceiptHandlers(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	memberID := uuid.New()
	messageID := uuid.New()

	var (
		addedRole          string
		removedMemberID    uuid.UUID
		deliveredMessageID uuid.UUID
		readMessageID      uuid.UUID
		deletedMessageID   uuid.UUID
	)

	service := &mockMessagingService{
		addMemberFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
			gotMemberID uuid.UUID,
			role string,
		) error {
			if gotActorID != actorID || gotConversationID != conversationID {
				t.Fatal("unexpected add member scope")
			}
			if gotMemberID != memberID {
				t.Fatal("unexpected added member")
			}
			addedRole = role
			return nil
		},
		removeMemberFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
			gotMemberID uuid.UUID,
		) error {
			if gotActorID != actorID || gotConversationID != conversationID {
				t.Fatal("unexpected remove member scope")
			}
			removedMemberID = gotMemberID
			return nil
		},
		markDeliveredFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotMessageID uuid.UUID,
		) error {
			if gotActorID != actorID {
				t.Fatal("unexpected delivery actor")
			}
			deliveredMessageID = gotMessageID
			return nil
		},
		markReadFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotMessageID uuid.UUID,
		) error {
			if gotActorID != actorID {
				t.Fatal("unexpected read actor")
			}
			readMessageID = gotMessageID
			return nil
		},
		deleteMessageFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotMessageID uuid.UUID,
		) error {
			if gotActorID != actorID {
				t.Fatal("unexpected delete actor")
			}
			deletedMessageID = gotMessageID
			return nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	t.Run("add member", func(t *testing.T) {
		body := `{"user_id":"` + memberID.String() + `","role":"admin"}`
		req := authenticatedRequest(
			http.MethodPost,
			"/api/v1/conversations/"+conversationID.String()+"/members",
			body,
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if addedRole != postgres.ConversationRoleAdmin {
			t.Fatalf("role = %q, want admin", addedRole)
		}
	})

	t.Run("remove member", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodDelete,
			"/api/v1/conversations/"+conversationID.String()+
				"/members/"+memberID.String(),
			"",
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if removedMemberID != memberID {
			t.Fatal("unexpected removed member")
		}
	})

	t.Run("delivered", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodPost,
			"/api/v1/messages/"+messageID.String()+"/delivered",
			"",
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if deliveredMessageID != messageID {
			t.Fatal("unexpected delivered message")
		}
	})

	t.Run("read", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodPost,
			"/api/v1/messages/"+messageID.String()+"/read",
			"",
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if readMessageID != messageID {
			t.Fatal("unexpected read message")
		}
	})

	t.Run("delete message", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodDelete,
			"/api/v1/messages/"+messageID.String(),
			"",
		)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
		}
		if deletedMessageID != messageID {
			t.Fatal("unexpected deleted message")
		}
	})
}

func TestMessagingHandlerMapsServiceErrors(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()

	tests := []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{
			name:       "invalid input",
			serviceErr: messaging.ErrInvalidInput,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "forbidden",
			serviceErr: messaging.ErrForbidden,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "owner removal",
			serviceErr: messaging.ErrCannotRemoveOwner,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "not found",
			serviceErr: messaging.ErrConversationNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "member exists",
			serviceErr: messaging.ErrMemberExists,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "message conflict",
			serviceErr: messaging.ErrMessageConflict,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "internal error",
			serviceErr: errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &mockMessagingService{
				getConversationFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
				) (*postgres.Conversation, error) {
					return nil, test.serviceErr
				},
			}

			mux := newMessagingTestMux(service, actorID)

			req := authenticatedRequest(
				http.MethodGet,
				"/api/v1/conversations/"+conversationID.String(),
				"",
			)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != test.wantStatus {
				t.Fatalf(
					"status = %d, want %d: %s",
					rec.Code,
					test.wantStatus,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestListConversationsHandler(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	now := time.Now().UTC()

	service := &mockMessagingService{
		listConversationsFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
		) ([]*postgres.Conversation, error) {
			if gotActorID != actorID {
				t.Fatalf("actor = %s, want %s", gotActorID, actorID)
			}

			return []*postgres.Conversation{
				{
					ID:                  conversationID,
					Type:                postgres.ConversationTypeDirect,
					NextMessageSequence: 3,
					CreatedAt:           now,
					UpdatedAt:           now,
				},
				nil,
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var response conversationListResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Conversations) != 1 {
		t.Fatalf("conversations = %d, want 1", len(response.Conversations))
	}
	if response.Conversations[0].ID != conversationID {
		t.Fatal("unexpected conversation ID")
	}
	if response.Conversations[0].Type != postgres.ConversationTypeDirect {
		t.Fatal("unexpected conversation type")
	}
}

func TestListConversationsHandlerReturnsEmptyArray(t *testing.T) {
	actorID := uuid.New()

	service := &mockMessagingService{
		listConversationsFunc: func(
			context.Context,
			uuid.UUID,
		) ([]*postgres.Conversation, error) {
			return nil, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"conversations":[]`) {
		t.Fatalf("expected empty conversations array, got %s", rec.Body.String())
	}
}

func TestGetConversationHandler(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	now := time.Now().UTC()

	service := &mockMessagingService{
		getConversationFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
		) (*postgres.Conversation, error) {
			if gotActorID != actorID {
				t.Fatalf("actor = %s, want %s", gotActorID, actorID)
			}
			if gotConversationID != conversationID {
				t.Fatalf(
					"conversation = %s, want %s",
					gotConversationID,
					conversationID,
				)
			}

			return &postgres.Conversation{
				ID:                  conversationID,
				Type:                postgres.ConversationTypeGroup,
				NextMessageSequence: 9,
				CreatedAt:           now,
				UpdatedAt:           now,
			}, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations/"+conversationID.String(),
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var response conversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ID != conversationID {
		t.Fatal("unexpected conversation ID")
	}
	if response.NextMessageSequence != 9 {
		t.Fatalf(
			"next sequence = %d, want 9",
			response.NextMessageSequence,
		)
	}
}

func TestListMessagesHandlerDefaultsZeroLimit(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	now := time.Now().UTC()

	messages := make([]postgres.Message, messaging.DefaultMessageListLimit)

	for i := range messages {
		messages[i] = postgres.Message{
			ID:             uuid.New(),
			ConversationID: conversationID,
			SenderID:       uuid.New(),
			Sequence:       int64(len(messages) - i),
			Payload:        []byte("payload"),
			PayloadVersion: 1,
			ContentType:    postgres.MessageContentText,
			CreatedAt:      now,
		}
	}

	service := &mockMessagingService{
		listMessagesFunc: func(
			_ context.Context,
			gotActorID uuid.UUID,
			gotConversationID uuid.UUID,
			beforeSequence int64,
			limit int,
		) ([]postgres.Message, error) {
			if gotActorID != actorID || gotConversationID != conversationID {
				t.Fatal("unexpected list scope")
			}
			if beforeSequence != 0 {
				t.Fatalf("beforeSequence = %d, want 0", beforeSequence)
			}
			if limit != messaging.DefaultMessageListLimit {
				t.Fatalf(
					"limit = %d, want %d",
					limit,
					messaging.DefaultMessageListLimit,
				)
			}

			return messages, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations/"+conversationID.String()+
			"/messages?limit=0",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var response messageListResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Messages) != messaging.DefaultMessageListLimit {
		t.Fatalf(
			"messages = %d, want %d",
			len(response.Messages),
			messaging.DefaultMessageListLimit,
		)
	}
	if response.NextBeforeSequence == nil ||
		*response.NextBeforeSequence != 1 {
		t.Fatal("unexpected next pagination cursor")
	}
}

func TestListMessagesHandlerRejectsMalformedPagination(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()

	service := &mockMessagingService{}
	mux := newMessagingTestMux(service, actorID)

	queries := []string{
		"?limit=not-a-number",
		"?before_sequence=not-a-number",
		"?limit=1.5",
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			req := authenticatedRequest(
				http.MethodGet,
				"/api/v1/conversations/"+conversationID.String()+
					"/messages"+query,
				"",
			)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf(
					"status = %d, want 400: %s",
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestMessagingHandlerRejectsInvalidPathIdentifier(t *testing.T) {
	actorID := uuid.New()
	service := &mockMessagingService{
		getConversationFunc: func(
			context.Context,
			uuid.UUID,
			uuid.UUID,
		) (*postgres.Conversation, error) {
			t.Fatal("service must not be called for an invalid path identifier")
			return nil, nil
		},
	}

	mux := newMessagingTestMux(service, actorID)

	req := authenticatedRequest(
		http.MethodGet,
		"/api/v1/conversations/not-a-uuid",
		"",
	)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}
