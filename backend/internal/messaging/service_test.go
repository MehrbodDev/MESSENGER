package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

type mockConversationRepository struct {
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
	addMemberFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		string,
	) error
	removeMemberFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) error
	getByIDFunc func(
		context.Context,
		uuid.UUID,
	) (*postgres.Conversation, error)
	getMemberFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (*postgres.ConversationMember, error)
	listByUserIDFunc func(
		context.Context,
		uuid.UUID,
	) ([]*postgres.Conversation, error)
}

func (m *mockConversationRepository) CreateDirect(
	ctx context.Context,
	userA uuid.UUID,
	userB uuid.UUID,
) (*postgres.Conversation, error) {
	if m.createDirectFunc == nil {
		return nil, errors.New("unexpected CreateDirect call")
	}

	return m.createDirectFunc(ctx, userA, userB)
}

func (m *mockConversationRepository) CreateGroup(
	ctx context.Context,
	ownerID uuid.UUID,
	memberIDs []uuid.UUID,
) (*postgres.Conversation, error) {
	if m.createGroupFunc == nil {
		return nil, errors.New("unexpected CreateGroup call")
	}

	return m.createGroupFunc(ctx, ownerID, memberIDs)
}

func (m *mockConversationRepository) AddMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
	role string,
) error {
	if m.addMemberFunc == nil {
		return errors.New("unexpected AddMember call")
	}

	return m.addMemberFunc(ctx, conversationID, userID, role)
}

func (m *mockConversationRepository) RemoveMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) error {
	if m.removeMemberFunc == nil {
		return errors.New("unexpected RemoveMember call")
	}

	return m.removeMemberFunc(ctx, conversationID, userID)
}

func (m *mockConversationRepository) GetByID(
	ctx context.Context,
	conversationID uuid.UUID,
) (*postgres.Conversation, error) {
	if m.getByIDFunc == nil {
		return nil, errors.New("unexpected GetByID call")
	}

	return m.getByIDFunc(ctx, conversationID)
}

func (m *mockConversationRepository) GetMember(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
) (*postgres.ConversationMember, error) {
	if m.getMemberFunc == nil {
		return nil, errors.New("unexpected GetMember call")
	}

	return m.getMemberFunc(ctx, conversationID, userID)
}

func (m *mockConversationRepository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
) ([]*postgres.Conversation, error) {
	if m.listByUserIDFunc == nil {
		return nil, errors.New("unexpected ListByUserID call")
	}

	return m.listByUserIDFunc(ctx, userID)
}

type mockMessageRepository struct {
	createFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
		[]byte,
		int16,
		string,
	) (*postgres.Message, error)
	getByIDFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (*postgres.Message, error)
	listByConversationFunc func(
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
	deleteFunc func(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) error
}

func (m *mockMessageRepository) Create(
	ctx context.Context,
	conversationID uuid.UUID,
	senderID uuid.UUID,
	clientMessageID uuid.UUID,
	payload []byte,
	payloadVersion int16,
	contentType string,
) (*postgres.Message, error) {
	if m.createFunc == nil {
		return nil, errors.New("unexpected Create call")
	}

	return m.createFunc(
		ctx,
		conversationID,
		senderID,
		clientMessageID,
		payload,
		payloadVersion,
		contentType,
	)
}

func (m *mockMessageRepository) GetByID(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) (*postgres.Message, error) {
	if m.getByIDFunc == nil {
		return nil, errors.New("unexpected GetByID call")
	}

	return m.getByIDFunc(ctx, messageID, userID)
}

func (m *mockMessageRepository) ListByConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
	beforeSequence int64,
	limit int,
) ([]postgres.Message, error) {
	if m.listByConversationFunc == nil {
		return nil, errors.New("unexpected ListByConversation call")
	}

	return m.listByConversationFunc(
		ctx,
		conversationID,
		userID,
		beforeSequence,
		limit,
	)
}

func (m *mockMessageRepository) MarkDelivered(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) error {
	if m.markDeliveredFunc == nil {
		return errors.New("unexpected MarkDelivered call")
	}

	return m.markDeliveredFunc(ctx, messageID, userID)
}

func (m *mockMessageRepository) MarkRead(
	ctx context.Context,
	messageID uuid.UUID,
	userID uuid.UUID,
) error {
	if m.markReadFunc == nil {
		return errors.New("unexpected MarkRead call")
	}

	return m.markReadFunc(ctx, messageID, userID)
}

func (m *mockMessageRepository) Delete(
	ctx context.Context,
	messageID uuid.UUID,
	senderID uuid.UUID,
) error {
	if m.deleteFunc == nil {
		return errors.New("unexpected Delete call")
	}

	return m.deleteFunc(ctx, messageID, senderID)
}

func activeMember(
	conversationID uuid.UUID,
	userID uuid.UUID,
	role string,
) *postgres.ConversationMember {
	return &postgres.ConversationMember{
		ID:             uuid.New(),
		ConversationID: conversationID,
		UserID:         userID,
		Role:           role,
		JoinedAt:       time.Now().UTC(),
	}
}

func groupConversation(conversationID uuid.UUID) *postgres.Conversation {
	return &postgres.Conversation{
		ID:                  conversationID,
		Type:                postgres.ConversationTypeGroup,
		NextMessageSequence: 1,
	}
}

func TestServiceRejectsMissingRepositories(t *testing.T) {
	service := NewService(nil, nil)

	if _, err := service.CreateDirect(
		context.Background(),
		uuid.New(),
		uuid.New(),
	); !errors.Is(err, ErrInvalidService) {
		t.Fatalf("expected ErrInvalidService, got %v", err)
	}
}

func TestCreateDirectUsesAuthenticatedActor(t *testing.T) {
	actorID := uuid.New()
	otherUserID := uuid.New()
	expected := &postgres.Conversation{
		ID:   uuid.New(),
		Type: postgres.ConversationTypeDirect,
	}

	conversationRepo := &mockConversationRepository{
		createDirectFunc: func(
			_ context.Context,
			userA uuid.UUID,
			userB uuid.UUID,
		) (*postgres.Conversation, error) {
			if userA != actorID {
				t.Fatalf("userA = %s, want actor %s", userA, actorID)
			}
			if userB != otherUserID {
				t.Fatalf("userB = %s, want %s", userB, otherUserID)
			}
			return expected, nil
		},
	}

	service := NewService(conversationRepo, &mockMessageRepository{})

	conversation, err := service.CreateDirect(
		context.Background(),
		actorID,
		otherUserID,
	)
	if err != nil {
		t.Fatalf("CreateDirect() error = %v", err)
	}
	if conversation != expected {
		t.Fatal("unexpected conversation")
	}
}

func TestCreateDirectRejectsInvalidParticipants(t *testing.T) {
	actorID := uuid.New()

	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	tests := []struct {
		name  string
		actor uuid.UUID
		other uuid.UUID
	}{
		{name: "zero actor", actor: uuid.Nil, other: uuid.New()},
		{name: "zero other", actor: actorID, other: uuid.Nil},
		{name: "same user", actor: actorID, other: actorID},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateDirect(
				context.Background(),
				test.actor,
				test.other,
			)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestCreateGroupCreatesOwnedGroup(t *testing.T) {
	ownerID := uuid.New()
	memberID := uuid.New()
	expected := groupConversation(uuid.New())

	var gotOwner uuid.UUID
	var gotMembers []uuid.UUID

	conversationRepo := &mockConversationRepository{
		createGroupFunc: func(
			_ context.Context,
			owner uuid.UUID,
			members []uuid.UUID,
		) (*postgres.Conversation, error) {
			gotOwner = owner
			gotMembers = append([]uuid.UUID(nil), members...)
			return expected, nil
		},
	}

	service := NewService(conversationRepo, &mockMessageRepository{})

	conversation, err := service.CreateGroup(
		context.Background(),
		ownerID,
		[]uuid.UUID{memberID},
	)
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}
	if conversation != expected {
		t.Fatal("unexpected conversation")
	}
	if gotOwner != ownerID {
		t.Fatalf("owner = %s, want %s", gotOwner, ownerID)
	}
	if len(gotMembers) != 1 || gotMembers[0] != memberID {
		t.Fatalf("members = %v, want [%s]", gotMembers, memberID)
	}
}

func TestCreateGroupRejectsDuplicateOrInvalidMembers(t *testing.T) {
	ownerID := uuid.New()
	memberID := uuid.New()

	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	tests := []struct {
		name    string
		owner   uuid.UUID
		members []uuid.UUID
	}{
		{name: "zero owner", owner: uuid.Nil, members: nil},
		{
			name:    "owner included",
			owner:   ownerID,
			members: []uuid.UUID{ownerID},
		},
		{
			name:    "duplicate member",
			owner:   ownerID,
			members: []uuid.UUID{memberID, memberID},
		},
		{
			name:    "zero member",
			owner:   ownerID,
			members: []uuid.UUID{uuid.Nil},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateGroup(
				context.Background(),
				test.owner,
				test.members,
			)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestListConversationsUsesAuthenticatedUser(t *testing.T) {
	actorID := uuid.New()
	expected := []*postgres.Conversation{
		{ID: uuid.New(), Type: postgres.ConversationTypeDirect},
	}

	conversationRepo := &mockConversationRepository{
		listByUserIDFunc: func(
			_ context.Context,
			userID uuid.UUID,
		) ([]*postgres.Conversation, error) {
			if userID != actorID {
				t.Fatalf("userID = %s, want %s", userID, actorID)
			}
			return expected, nil
		},
	}

	service := NewService(conversationRepo, &mockMessageRepository{})

	conversations, err := service.ListConversations(
		context.Background(),
		actorID,
	)
	if err != nil {
		t.Fatalf("ListConversations() error = %v", err)
	}
	if len(conversations) != 1 || conversations[0] != expected[0] {
		t.Fatal("unexpected conversations")
	}
}

func TestGetConversationRequiresActiveMembership(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	conversation := groupConversation(conversationID)

	t.Run("non-member is forbidden", func(t *testing.T) {
		getByIDCalled := false

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return nil, postgres.ErrConversationMemberMissing
			},
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
			) (*postgres.Conversation, error) {
				getByIDCalled = true
				return conversation, nil
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		_, err := service.GetConversation(
			context.Background(),
			actorID,
			conversationID,
		)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if getByIDCalled {
			t.Fatal("conversation must not be fetched before authorization")
		}
	})

	t.Run("member can retrieve", func(t *testing.T) {
		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				gotConversationID uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				if gotConversationID != conversationID {
					t.Fatalf("conversation ID = %s, want %s", gotConversationID, conversationID)
				}
				return activeMember(
					conversationID,
					userID,
					postgres.ConversationRoleMember,
				), nil
			},
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
			) (*postgres.Conversation, error) {
				return conversation, nil
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		got, err := service.GetConversation(
			context.Background(),
			actorID,
			conversationID,
		)
		if err != nil {
			t.Fatalf("GetConversation() error = %v", err)
		}
		if got != conversation {
			t.Fatal("unexpected conversation")
		}
	})
}

func TestAddMemberRequiresGroupManager(t *testing.T) {
	conversationID := uuid.New()
	conversation := groupConversation(conversationID)
	memberID := uuid.New()

	tests := []struct {
		name        string
		role        string
		wantErr     error
		wantAddCall bool
	}{
		{
			name:        "owner may add",
			role:        postgres.ConversationRoleOwner,
			wantAddCall: true,
		},
		{
			name:        "admin may add",
			role:        postgres.ConversationRoleAdmin,
			wantAddCall: true,
		},
		{
			name:    "member may not add",
			role:    postgres.ConversationRoleMember,
			wantErr: ErrForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actorID := uuid.New()
			addCalled := false

			conversationRepo := &mockConversationRepository{
				getMemberFunc: func(
					_ context.Context,
					_ uuid.UUID,
					_ uuid.UUID,
				) (*postgres.ConversationMember, error) {
					return activeMember(conversationID, actorID, test.role), nil
				},
				getByIDFunc: func(
					_ context.Context,
					_ uuid.UUID,
				) (*postgres.Conversation, error) {
					return conversation, nil
				},
				addMemberFunc: func(
					_ context.Context,
					gotConversationID uuid.UUID,
					gotMemberID uuid.UUID,
					role string,
				) error {
					addCalled = true
					if gotConversationID != conversationID {
						t.Fatalf("conversation ID = %s, want %s", gotConversationID, conversationID)
					}
					if gotMemberID != memberID {
						t.Fatalf("member ID = %s, want %s", gotMemberID, memberID)
					}
					if role != postgres.ConversationRoleMember {
						t.Fatalf("role = %q, want member", role)
					}
					return nil
				},
			}

			service := NewService(conversationRepo, &mockMessageRepository{})

			err := service.AddMember(
				context.Background(),
				actorID,
				conversationID,
				memberID,
				"",
			)

			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("error = %v, want %v", err, test.wantErr)
				}
			} else if err != nil {
				t.Fatalf("AddMember() error = %v", err)
			}

			if addCalled != test.wantAddCall {
				t.Fatalf("AddMember called = %v, want %v", addCalled, test.wantAddCall)
			}
		})
	}
}

func TestAddMemberRejectsOwnerRoleAndConflicts(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	conversation := groupConversation(conversationID)
	memberID := uuid.New()

	t.Run("owner role cannot be assigned", func(t *testing.T) {
		service := NewService(
			&mockConversationRepository{},
			&mockMessageRepository{},
		)

		err := service.AddMember(
			context.Background(),
			actorID,
			conversationID,
			memberID,
			postgres.ConversationRoleOwner,
		)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("duplicate member is a conflict", func(t *testing.T) {
		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return activeMember(
					conversationID,
					actorID,
					postgres.ConversationRoleOwner,
				), nil
			},
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
			) (*postgres.Conversation, error) {
				return conversation, nil
			},
			addMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
				_ string,
			) error {
				return postgres.ErrConversationMemberExists
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		err := service.AddMember(
			context.Background(),
			actorID,
			conversationID,
			memberID,
			postgres.ConversationRoleMember,
		)
		if !errors.Is(err, ErrMemberExists) {
			t.Fatalf("expected ErrMemberExists, got %v", err)
		}
	})
}

func TestRemoveMemberAuthorizationAndOwnerProtection(t *testing.T) {
	conversationID := uuid.New()
	conversation := groupConversation(conversationID)

	t.Run("non-manager cannot remove", func(t *testing.T) {
		actorID := uuid.New()

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return activeMember(
					conversationID,
					actorID,
					postgres.ConversationRoleMember,
				), nil
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		err := service.RemoveMember(
			context.Background(),
			actorID,
			conversationID,
			uuid.New(),
		)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
	})

	t.Run("owner cannot be removed", func(t *testing.T) {
		actorID := uuid.New()
		ownerID := uuid.New()
		removeCalled := false

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				if userID == actorID {
					return activeMember(
						conversationID,
						actorID,
						postgres.ConversationRoleAdmin,
					), nil
				}
				return activeMember(
					conversationID,
					ownerID,
					postgres.ConversationRoleOwner,
				), nil
			},
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
			) (*postgres.Conversation, error) {
				return conversation, nil
			},
			removeMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) error {
				removeCalled = true
				return nil
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		err := service.RemoveMember(
			context.Background(),
			actorID,
			conversationID,
			ownerID,
		)
		if !errors.Is(err, ErrCannotRemoveOwner) {
			t.Fatalf("expected ErrCannotRemoveOwner, got %v", err)
		}
		if removeCalled {
			t.Fatal("repository RemoveMember must not be called for the owner")
		}
	})

	t.Run("admin may remove a member", func(t *testing.T) {
		actorID := uuid.New()
		memberID := uuid.New()
		removeCalled := false

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				if userID == actorID {
					return activeMember(
						conversationID,
						actorID,
						postgres.ConversationRoleAdmin,
					), nil
				}
				return activeMember(
					conversationID,
					memberID,
					postgres.ConversationRoleMember,
				), nil
			},
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
			) (*postgres.Conversation, error) {
				return conversation, nil
			},
			removeMemberFunc: func(
				_ context.Context,
				gotConversationID uuid.UUID,
				gotMemberID uuid.UUID,
			) error {
				removeCalled = true
				if gotConversationID != conversationID || gotMemberID != memberID {
					t.Fatal("unexpected remove member arguments")
				}
				return nil
			},
		}

		service := NewService(conversationRepo, &mockMessageRepository{})

		err := service.RemoveMember(
			context.Background(),
			actorID,
			conversationID,
			memberID,
		)
		if err != nil {
			t.Fatalf("RemoveMember() error = %v", err)
		}
		if !removeCalled {
			t.Fatal("expected repository RemoveMember call")
		}
	})
}

func TestSendTextMessageRequiresActiveMembership(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	clientMessageID := uuid.New()
	payload := []byte("opaque-text-payload")

	t.Run("non-member cannot send", func(t *testing.T) {
		createCalled := false

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return nil, postgres.ErrConversationMemberMissing
			},
		}
		messageRepo := &mockMessageRepository{
			createFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
				_ uuid.UUID,
				_ []byte,
				_ int16,
				_ string,
			) (*postgres.Message, error) {
				createCalled = true
				return nil, nil
			},
		}

		service := NewService(conversationRepo, messageRepo)

		_, err := service.SendTextMessage(
			context.Background(),
			actorID,
			conversationID,
			clientMessageID,
			payload,
			1,
		)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if createCalled {
			t.Fatal("message must not be created for a non-member")
		}
	})

	t.Run("member sends an idempotent text message", func(t *testing.T) {
		expected := &postgres.Message{
			ID:             uuid.New(),
			ConversationID: conversationID,
			SenderID:       actorID,
			Sequence:       1,
			Payload:        payload,
			PayloadVersion: 1,
			ContentType:    postgres.MessageContentText,
		}

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return activeMember(
					conversationID,
					userID,
					postgres.ConversationRoleMember,
				), nil
			},
		}
		messageRepo := &mockMessageRepository{
			createFunc: func(
				_ context.Context,
				gotConversationID uuid.UUID,
				gotSenderID uuid.UUID,
				gotClientMessageID uuid.UUID,
				gotPayload []byte,
				gotPayloadVersion int16,
				contentType string,
			) (*postgres.Message, error) {
				if gotConversationID != conversationID {
					t.Fatal("unexpected conversation ID")
				}
				if gotSenderID != actorID {
					t.Fatal("unexpected sender ID")
				}
				if gotClientMessageID != clientMessageID {
					t.Fatal("unexpected client message ID")
				}
				if string(gotPayload) != string(payload) {
					t.Fatal("unexpected payload")
				}
				if gotPayloadVersion != 1 {
					t.Fatalf("payload version = %d, want 1", gotPayloadVersion)
				}
				if contentType != postgres.MessageContentText {
					t.Fatalf("content type = %q, want text", contentType)
				}
				return expected, nil
			},
		}

		service := NewService(conversationRepo, messageRepo)

		message, err := service.SendTextMessage(
			context.Background(),
			actorID,
			conversationID,
			clientMessageID,
			payload,
			1,
		)
		if err != nil {
			t.Fatalf("SendTextMessage() error = %v", err)
		}
		if message != expected {
			t.Fatal("unexpected message")
		}
	})
}

func TestSendTextMessageValidatesAndMapsConflicts(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	clientMessageID := uuid.New()

	t.Run("empty payload is rejected before repository access", func(t *testing.T) {
		service := NewService(
			&mockConversationRepository{},
			&mockMessageRepository{},
		)

		_, err := service.SendTextMessage(
			context.Background(),
			actorID,
			conversationID,
			clientMessageID,
			nil,
			1,
		)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("idempotency conflict is exposed", func(t *testing.T) {
		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return activeMember(
					conversationID,
					userID,
					postgres.ConversationRoleMember,
				), nil
			},
		}
		messageRepo := &mockMessageRepository{
			createFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
				_ uuid.UUID,
				_ []byte,
				_ int16,
				_ string,
			) (*postgres.Message, error) {
				return nil, postgres.ErrMessageConflict
			},
		}

		service := NewService(conversationRepo, messageRepo)

		_, err := service.SendTextMessage(
			context.Background(),
			actorID,
			conversationID,
			clientMessageID,
			[]byte("different-payload"),
			1,
		)
		if !errors.Is(err, ErrMessageConflict) {
			t.Fatalf("expected ErrMessageConflict, got %v", err)
		}
	})
}

func TestListMessagesAuthorizationAndPagination(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	expected := []postgres.Message{{ID: uuid.New(), Sequence: 10}}

	t.Run("non-member cannot list", func(t *testing.T) {
		listCalled := false

		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return nil, postgres.ErrConversationMemberMissing
			},
		}
		messageRepo := &mockMessageRepository{
			listByConversationFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
				_ int64,
				_ int,
			) ([]postgres.Message, error) {
				listCalled = true
				return nil, nil
			},
		}

		service := NewService(conversationRepo, messageRepo)

		_, err := service.ListMessages(
			context.Background(),
			actorID,
			conversationID,
			0,
			0,
		)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
		if listCalled {
			t.Fatal("repository must not be called for a non-member")
		}
	})

	t.Run("pagination values are forwarded with a default limit", func(t *testing.T) {
		conversationRepo := &mockConversationRepository{
			getMemberFunc: func(
				_ context.Context,
				_ uuid.UUID,
				userID uuid.UUID,
			) (*postgres.ConversationMember, error) {
				return activeMember(
					conversationID,
					userID,
					postgres.ConversationRoleMember,
				), nil
			},
		}
		messageRepo := &mockMessageRepository{
			listByConversationFunc: func(
				_ context.Context,
				gotConversationID uuid.UUID,
				gotUserID uuid.UUID,
				beforeSequence int64,
				limit int,
			) ([]postgres.Message, error) {
				if gotConversationID != conversationID || gotUserID != actorID {
					t.Fatal("unexpected list scope")
				}
				if beforeSequence != 25 {
					t.Fatalf("beforeSequence = %d, want 25", beforeSequence)
				}
				if limit != DefaultMessageListLimit {
					t.Fatalf("limit = %d, want %d", limit, DefaultMessageListLimit)
				}
				return expected, nil
			},
		}

		service := NewService(conversationRepo, messageRepo)

		messages, err := service.ListMessages(
			context.Background(),
			actorID,
			conversationID,
			25,
			0,
		)
		if err != nil {
			t.Fatalf("ListMessages() error = %v", err)
		}
		if len(messages) != 1 || messages[0].ID != expected[0].ID {
			t.Fatal("unexpected messages")
		}
	})
}

func TestListMessagesRedactsDeletedPayloads(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	deletedAt := time.Now().UTC()
	livePayload := []byte("live-payload")
	deletedPayload := []byte("deleted-secret")

	conversationRepo := &mockConversationRepository{
		getMemberFunc: func(
			_ context.Context,
			_ uuid.UUID,
			userID uuid.UUID,
		) (*postgres.ConversationMember, error) {
			return activeMember(
				conversationID,
				userID,
				postgres.ConversationRoleMember,
			), nil
		},
	}
	messageRepo := &mockMessageRepository{
		listByConversationFunc: func(
			_ context.Context,
			gotConversationID uuid.UUID,
			gotUserID uuid.UUID,
			_ int64,
			_ int,
		) ([]postgres.Message, error) {
			if gotConversationID != conversationID || gotUserID != actorID {
				t.Fatal("unexpected list scope")
			}

			return []postgres.Message{
				{
					ID:        uuid.New(),
					Sequence:  2,
					Payload:   livePayload,
					DeletedAt: nil,
				},
				{
					ID:        uuid.New(),
					Sequence:  1,
					Payload:   deletedPayload,
					DeletedAt: &deletedAt,
				},
			}, nil
		},
	}

	service := NewService(conversationRepo, messageRepo)

	messages, err := service.ListMessages(
		context.Background(),
		actorID,
		conversationID,
		0,
		10,
	)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}

	if string(messages[0].Payload) != string(livePayload) {
		t.Fatal("live message payload was changed")
	}
	if len(messages[1].Payload) != 0 {
		t.Fatal("deleted message payload must be redacted")
	}
	if messages[1].DeletedAt == nil {
		t.Fatal("deleted message must retain its deletion timestamp")
	}
	if messages[1].Sequence != 1 {
		t.Fatalf("deleted message sequence = %d, want 1", messages[1].Sequence)
	}
}

func TestSendTextMessageRedactsDeletedIdempotentPayload(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	clientMessageID := uuid.New()
	deletedAt := time.Now().UTC()

	conversationRepo := &mockConversationRepository{
		getMemberFunc: func(
			_ context.Context,
			_ uuid.UUID,
			userID uuid.UUID,
		) (*postgres.ConversationMember, error) {
			return activeMember(
				conversationID,
				userID,
				postgres.ConversationRoleMember,
			), nil
		},
	}
	messageRepo := &mockMessageRepository{
		createFunc: func(
			_ context.Context,
			_ uuid.UUID,
			_ uuid.UUID,
			_ uuid.UUID,
			_ []byte,
			_ int16,
			_ string,
		) (*postgres.Message, error) {
			return &postgres.Message{
				ID:              uuid.New(),
				ConversationID:  conversationID,
				SenderID:        actorID,
				Sequence:        3,
				ClientMessageID: clientMessageID,
				Payload:         []byte("deleted-secret"),
				PayloadVersion:  1,
				ContentType:     postgres.MessageContentText,
				DeletedAt:       &deletedAt,
			}, nil
		},
	}

	service := NewService(conversationRepo, messageRepo)

	message, err := service.SendTextMessage(
		context.Background(),
		actorID,
		conversationID,
		clientMessageID,
		[]byte("deleted-secret"),
		1,
	)
	if err != nil {
		t.Fatalf("SendTextMessage() error = %v", err)
	}
	if len(message.Payload) != 0 {
		t.Fatal("deleted message payload must be redacted")
	}
	if message.DeletedAt == nil {
		t.Fatal("deleted message must retain its deletion timestamp")
	}
	if message.Sequence != 3 {
		t.Fatalf("sequence = %d, want 3", message.Sequence)
	}
}

func TestListMessagesRejectsInvalidPagination(t *testing.T) {
	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	tests := []struct {
		name   string
		cursor int64
		limit  int
	}{
		{name: "negative cursor", cursor: -1, limit: 10},
		{name: "negative limit", cursor: 0, limit: -1},
		{name: "limit too large", cursor: 0, limit: MaxMessageListLimit + 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.ListMessages(
				context.Background(),
				uuid.New(),
				uuid.New(),
				test.cursor,
				test.limit,
			)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestMessageReceiptsRequireMembershipAndReceipt(t *testing.T) {
	actorID := uuid.New()
	messageID := uuid.New()

	t.Run("non-member cannot update a receipt", func(t *testing.T) {
		markReadCalled := false

		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return nil, postgres.ErrMessageNotFound
			},
			markReadFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) error {
				markReadCalled = true
				return nil
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		err := service.MarkMessageRead(
			context.Background(),
			actorID,
			messageID,
		)
		if !errors.Is(err, ErrMessageNotFound) {
			t.Fatalf("expected ErrMessageNotFound, got %v", err)
		}
		if markReadCalled {
			t.Fatal("receipt must not be updated for a non-member")
		}
	})

	t.Run("sender is not a receipt recipient", func(t *testing.T) {
		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return &postgres.Message{ID: messageID}, nil
			},
			markDeliveredFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) error {
				return postgres.ErrReceiptNotFound
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		err := service.MarkMessageDelivered(
			context.Background(),
			actorID,
			messageID,
		)
		if !errors.Is(err, ErrMessageNotFound) {
			t.Fatalf("expected ErrMessageNotFound, got %v", err)
		}
	})

	t.Run("recipient marks delivery and read", func(t *testing.T) {
		var delivered, read bool

		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return &postgres.Message{ID: messageID}, nil
			},
			markDeliveredFunc: func(
				_ context.Context,
				gotMessageID uuid.UUID,
				gotUserID uuid.UUID,
			) error {
				delivered = true
				if gotMessageID != messageID || gotUserID != actorID {
					t.Fatal("unexpected delivery receipt arguments")
				}
				return nil
			},
			markReadFunc: func(
				_ context.Context,
				gotMessageID uuid.UUID,
				gotUserID uuid.UUID,
			) error {
				read = true
				if gotMessageID != messageID || gotUserID != actorID {
					t.Fatal("unexpected read receipt arguments")
				}
				return nil
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		if err := service.MarkMessageDelivered(
			context.Background(),
			actorID,
			messageID,
		); err != nil {
			t.Fatalf("MarkMessageDelivered() error = %v", err)
		}
		if err := service.MarkMessageRead(
			context.Background(),
			actorID,
			messageID,
		); err != nil {
			t.Fatalf("MarkMessageRead() error = %v", err)
		}

		if !delivered || !read {
			t.Fatal("expected both receipt updates")
		}
	})
}

func TestServiceRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	_, err := service.CreateDirect(ctx, uuid.New(), uuid.New())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestCreateDirectMapsRepositoryResults(t *testing.T) {
	actorID := uuid.New()
	otherUserID := uuid.New()

	tests := []struct {
		name          string
		result        *postgres.Conversation
		repositoryErr error
		wantSentinel  error
	}{
		{
			name:          "invalid input",
			repositoryErr: postgres.ErrInvalidConversationInput,
			wantSentinel:  ErrInvalidInput,
		},
		{
			name:         "nil result",
			wantSentinel: ErrInvalidServiceResult,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conversationRepo := &mockConversationRepository{
				createDirectFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
				) (*postgres.Conversation, error) {
					return test.result, test.repositoryErr
				},
			}

			service := NewService(
				conversationRepo,
				&mockMessageRepository{},
			)

			_, err := service.CreateDirect(
				context.Background(),
				actorID,
				otherUserID,
			)
			if !errors.Is(err, test.wantSentinel) {
				t.Fatalf("expected %v, got %v", test.wantSentinel, err)
			}
		})
	}
}

func TestCreateGroupMapsRepositoryResults(t *testing.T) {
	ownerID := uuid.New()

	tests := []struct {
		name          string
		result        *postgres.Conversation
		repositoryErr error
		wantSentinel  error
	}{
		{
			name:          "invalid input",
			repositoryErr: postgres.ErrInvalidConversationInput,
			wantSentinel:  ErrInvalidInput,
		},
		{
			name:         "nil result",
			wantSentinel: ErrInvalidServiceResult,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conversationRepo := &mockConversationRepository{
				createGroupFunc: func(
					context.Context,
					uuid.UUID,
					[]uuid.UUID,
				) (*postgres.Conversation, error) {
					return test.result, test.repositoryErr
				},
			}

			service := NewService(
				conversationRepo,
				&mockMessageRepository{},
			)

			_, err := service.CreateGroup(
				context.Background(),
				ownerID,
				nil,
			)
			if !errors.Is(err, test.wantSentinel) {
				t.Fatalf("expected %v, got %v", test.wantSentinel, err)
			}
		})
	}
}

func TestGetConversationMapsRepositoryResults(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	conversation := groupConversation(conversationID)

	tests := []struct {
		name            string
		memberErr       error
		conversation    *postgres.Conversation
		conversationErr error
		wantSentinel    error
		wantLookup      bool
	}{
		{
			name:         "invalid membership input",
			memberErr:    postgres.ErrInvalidConversationInput,
			wantSentinel: ErrInvalidInput,
		},
		{
			name:            "conversation not found",
			conversationErr: postgres.ErrConversationNotFound,
			wantSentinel:    ErrConversationNotFound,
			wantLookup:      true,
		},
		{
			name:            "invalid conversation input",
			conversationErr: postgres.ErrInvalidConversationInput,
			wantSentinel:    ErrInvalidInput,
			wantLookup:      true,
		},
		{
			name:         "nil conversation result",
			wantSentinel: ErrInvalidServiceResult,
			wantLookup:   true,
		},
		{
			name:         "conversation returned",
			conversation: conversation,
			wantLookup:   true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lookupCalled := false

			conversationRepo := &mockConversationRepository{
				getMemberFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
				) (*postgres.ConversationMember, error) {
					if test.memberErr != nil {
						return nil, test.memberErr
					}

					return activeMember(
						conversationID,
						actorID,
						postgres.ConversationRoleMember,
					), nil
				},
				getByIDFunc: func(
					context.Context,
					uuid.UUID,
				) (*postgres.Conversation, error) {
					lookupCalled = true
					return test.conversation, test.conversationErr
				},
			}

			service := NewService(
				conversationRepo,
				&mockMessageRepository{},
			)

			got, err := service.GetConversation(
				context.Background(),
				actorID,
				conversationID,
			)

			if test.wantSentinel != nil {
				if !errors.Is(err, test.wantSentinel) {
					t.Fatalf("expected %v, got %v", test.wantSentinel, err)
				}
			} else if err != nil {
				t.Fatalf("GetConversation() error = %v", err)
			}

			if test.wantSentinel == nil && got != test.conversation {
				t.Fatal("unexpected conversation result")
			}

			if lookupCalled != test.wantLookup {
				t.Fatalf(
					"conversation lookup = %v, want %v",
					lookupCalled,
					test.wantLookup,
				)
			}
		})
	}
}

func TestListConversationsMapsRepositoryResults(t *testing.T) {
	t.Run("zero user is rejected", func(t *testing.T) {
		service := NewService(
			&mockConversationRepository{},
			&mockMessageRepository{},
		)

		_, err := service.ListConversations(context.Background(), uuid.Nil)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("repository invalid input is exposed", func(t *testing.T) {
		conversationRepo := &mockConversationRepository{
			listByUserIDFunc: func(
				context.Context,
				uuid.UUID,
			) ([]*postgres.Conversation, error) {
				return nil, postgres.ErrInvalidConversationInput
			},
		}

		service := NewService(
			conversationRepo,
			&mockMessageRepository{},
		)

		_, err := service.ListConversations(context.Background(), uuid.New())
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})
}

func TestAddMemberRejectsDirectConversation(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	memberID := uuid.New()
	addCalled := false

	conversationRepo := &mockConversationRepository{
		getMemberFunc: func(
			context.Context,
			uuid.UUID,
			uuid.UUID,
		) (*postgres.ConversationMember, error) {
			return activeMember(
				conversationID,
				actorID,
				postgres.ConversationRoleAdmin,
			), nil
		},
		getByIDFunc: func(
			context.Context,
			uuid.UUID,
		) (*postgres.Conversation, error) {
			return &postgres.Conversation{
				ID:   conversationID,
				Type: postgres.ConversationTypeDirect,
			}, nil
		},
		addMemberFunc: func(
			context.Context,
			uuid.UUID,
			uuid.UUID,
			string,
		) error {
			addCalled = true
			return nil
		},
	}

	service := NewService(conversationRepo, &mockMessageRepository{})

	err := service.AddMember(
		context.Background(),
		actorID,
		conversationID,
		memberID,
		postgres.ConversationRoleMember,
	)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if addCalled {
		t.Fatal("direct conversations cannot accept group membership changes")
	}
}

func TestRemoveMemberRejectsMissingTarget(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	memberID := uuid.New()
	removeCalled := false

	conversationRepo := &mockConversationRepository{
		getMemberFunc: func(
			_ context.Context,
			_ uuid.UUID,
			userID uuid.UUID,
		) (*postgres.ConversationMember, error) {
			if userID == actorID {
				return activeMember(
					conversationID,
					actorID,
					postgres.ConversationRoleOwner,
				), nil
			}

			return nil, postgres.ErrConversationMemberMissing
		},
		getByIDFunc: func(
			context.Context,
			uuid.UUID,
		) (*postgres.Conversation, error) {
			return groupConversation(conversationID), nil
		},
		removeMemberFunc: func(
			context.Context,
			uuid.UUID,
			uuid.UUID,
		) error {
			removeCalled = true
			return nil
		},
	}

	service := NewService(conversationRepo, &mockMessageRepository{})

	err := service.RemoveMember(
		context.Background(),
		actorID,
		conversationID,
		memberID,
	)
	if !errors.Is(err, ErrMemberNotFound) {
		t.Fatalf("expected ErrMemberNotFound, got %v", err)
	}
	if removeCalled {
		t.Fatal("missing members must not be removed")
	}
}

func TestSendTextMessageRejectsInvalidFields(t *testing.T) {
	validActor := uuid.New()
	validConversation := uuid.New()
	validClientMessage := uuid.New()
	validPayload := []byte("payload")
	tooLargePayload := make([]byte, MaxMessagePayloadSize+1)

	tests := []struct {
		name            string
		actor           uuid.UUID
		conversation    uuid.UUID
		clientMessageID uuid.UUID
		payload         []byte
		version         int16
	}{
		{name: "zero sender", actor: uuid.Nil, conversation: validConversation, clientMessageID: validClientMessage, payload: validPayload, version: 1},
		{name: "zero conversation", actor: validActor, conversation: uuid.Nil, clientMessageID: validClientMessage, payload: validPayload, version: 1},
		{name: "zero client message", actor: validActor, conversation: validConversation, clientMessageID: uuid.Nil, payload: validPayload, version: 1},
		{name: "empty payload", actor: validActor, conversation: validConversation, clientMessageID: validClientMessage, payload: nil, version: 1},
		{name: "oversized payload", actor: validActor, conversation: validConversation, clientMessageID: validClientMessage, payload: tooLargePayload, version: 1},
		{name: "zero payload version", actor: validActor, conversation: validConversation, clientMessageID: validClientMessage, payload: validPayload, version: 0},
		{name: "negative payload version", actor: validActor, conversation: validConversation, clientMessageID: validClientMessage, payload: validPayload, version: -1},
	}

	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.SendTextMessage(
				context.Background(),
				test.actor,
				test.conversation,
				test.clientMessageID,
				test.payload,
				test.version,
			)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestSendTextMessageMapsRepositoryResults(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()
	clientMessageID := uuid.New()

	tests := []struct {
		name          string
		repositoryErr error
		result        *postgres.Message
		wantSentinel  error
	}{
		{
			name:          "invalid message input",
			repositoryErr: postgres.ErrInvalidMessageInput,
			wantSentinel:  ErrInvalidInput,
		},
		{
			name:          "conversation not found",
			repositoryErr: postgres.ErrConversationNotFound,
			wantSentinel:  ErrConversationNotFound,
		},
		{
			name:          "membership removed concurrently",
			repositoryErr: postgres.ErrConversationMemberMissing,
			wantSentinel:  ErrForbidden,
		},
		{
			name:         "nil result",
			wantSentinel: ErrInvalidServiceResult,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conversationRepo := &mockConversationRepository{
				getMemberFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
				) (*postgres.ConversationMember, error) {
					return activeMember(
						conversationID,
						actorID,
						postgres.ConversationRoleMember,
					), nil
				},
			}
			messageRepo := &mockMessageRepository{
				createFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
					uuid.UUID,
					[]byte,
					int16,
					string,
				) (*postgres.Message, error) {
					return test.result, test.repositoryErr
				},
			}

			service := NewService(conversationRepo, messageRepo)

			_, err := service.SendTextMessage(
				context.Background(),
				actorID,
				conversationID,
				clientMessageID,
				[]byte("payload"),
				1,
			)
			if !errors.Is(err, test.wantSentinel) {
				t.Fatalf("expected %v, got %v", test.wantSentinel, err)
			}
		})
	}
}

func TestListMessagesMapsRepositoryResults(t *testing.T) {
	actorID := uuid.New()
	conversationID := uuid.New()

	tests := []struct {
		name          string
		repositoryErr error
		wantSentinel  error
	}{
		{
			name:          "invalid message input",
			repositoryErr: postgres.ErrInvalidMessageInput,
			wantSentinel:  ErrInvalidInput,
		},
		{
			name:          "conversation not found",
			repositoryErr: postgres.ErrConversationNotFound,
			wantSentinel:  ErrConversationNotFound,
		},
		{
			name:          "membership removed concurrently",
			repositoryErr: postgres.ErrConversationMemberMissing,
			wantSentinel:  ErrForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conversationRepo := &mockConversationRepository{
				getMemberFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
				) (*postgres.ConversationMember, error) {
					return activeMember(
						conversationID,
						actorID,
						postgres.ConversationRoleMember,
					), nil
				},
			}
			messageRepo := &mockMessageRepository{
				listByConversationFunc: func(
					context.Context,
					uuid.UUID,
					uuid.UUID,
					int64,
					int,
				) ([]postgres.Message, error) {
					return nil, test.repositoryErr
				},
			}

			service := NewService(conversationRepo, messageRepo)

			_, err := service.ListMessages(
				context.Background(),
				actorID,
				conversationID,
				0,
				10,
			)
			if !errors.Is(err, test.wantSentinel) {
				t.Fatalf("expected %v, got %v", test.wantSentinel, err)
			}
		})
	}
}

func TestReceiptsRejectInvalidIDs(t *testing.T) {
	service := NewService(
		&mockConversationRepository{},
		&mockMessageRepository{},
	)

	if err := service.MarkMessageDelivered(
		context.Background(),
		uuid.Nil,
		uuid.New(),
	); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if err := service.MarkMessageRead(
		context.Background(),
		uuid.New(),
		uuid.Nil,
	); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteMessageRejectsInvalidInput(t *testing.T) {
	actorID := uuid.New()
	messageID := uuid.New()

	t.Run("zero identifiers", func(t *testing.T) {
		service := NewService(
			&mockConversationRepository{},
			&mockMessageRepository{},
		)

		if err := service.DeleteMessage(
			context.Background(),
			uuid.Nil,
			messageID,
		); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("invalid lookup input", func(t *testing.T) {
		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				context.Context,
				uuid.UUID,
				uuid.UUID,
			) (*postgres.Message, error) {
				return nil, postgres.ErrInvalidMessageInput
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		if err := service.DeleteMessage(
			context.Background(),
			actorID,
			messageID,
		); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("invalid delete input", func(t *testing.T) {
		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				context.Context,
				uuid.UUID,
				uuid.UUID,
			) (*postgres.Message, error) {
				return &postgres.Message{ID: messageID}, nil
			},
			deleteFunc: func(
				context.Context,
				uuid.UUID,
				uuid.UUID,
			) error {
				return postgres.ErrInvalidMessageInput
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		if err := service.DeleteMessage(
			context.Background(),
			actorID,
			messageID,
		); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})
}

func TestDeleteMessageRequiresOwnership(t *testing.T) {
	actorID := uuid.New()
	messageID := uuid.New()

	t.Run("non-member is rejected before deletion", func(t *testing.T) {
		deleteCalled := false

		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return nil, postgres.ErrMessageNotFound
			},
			deleteFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) error {
				deleteCalled = true
				return nil
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		err := service.DeleteMessage(
			context.Background(),
			actorID,
			messageID,
		)
		if !errors.Is(err, ErrMessageNotFound) {
			t.Fatalf("expected ErrMessageNotFound, got %v", err)
		}
		if deleteCalled {
			t.Fatal("message must not be deleted for a non-member")
		}
	})

	t.Run("non-sender is rejected by the repository", func(t *testing.T) {
		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return &postgres.Message{ID: messageID}, nil
			},
			deleteFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) error {
				return postgres.ErrMessageNotFound
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		err := service.DeleteMessage(
			context.Background(),
			actorID,
			messageID,
		)
		if !errors.Is(err, ErrMessageNotFound) {
			t.Fatalf("expected ErrMessageNotFound, got %v", err)
		}
	})

	t.Run("sender deletes own message", func(t *testing.T) {
		deleteCalled := false

		messageRepo := &mockMessageRepository{
			getByIDFunc: func(
				_ context.Context,
				_ uuid.UUID,
				_ uuid.UUID,
			) (*postgres.Message, error) {
				return &postgres.Message{ID: messageID, SenderID: actorID}, nil
			},
			deleteFunc: func(
				_ context.Context,
				gotMessageID uuid.UUID,
				gotActorID uuid.UUID,
			) error {
				deleteCalled = true
				if gotMessageID != messageID || gotActorID != actorID {
					t.Fatal("unexpected delete arguments")
				}
				return nil
			},
		}

		service := NewService(&mockConversationRepository{}, messageRepo)

		err := service.DeleteMessage(
			context.Background(),
			actorID,
			messageID,
		)
		if err != nil {
			t.Fatalf("DeleteMessage() error = %v", err)
		}
		if !deleteCalled {
			t.Fatal("expected message deletion")
		}
	})
}
