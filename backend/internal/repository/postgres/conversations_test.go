package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

const testConversationPasswordHash = "test-password-hash"

func testConversationRepository(t *testing.T) *ConversationRepository {
	t.Helper()

	userRepo := testUserRepository(t)
	return NewConversationRepository(userRepo.pool)
}

func createConversationTestUser(
	t *testing.T,
	repo *ConversationRepository,
) *User {
	t.Helper()

	userRepo := NewUserRepository(repo.pool)

	user, err := userRepo.Create(
		context.Background(),
		createTestUsername(),
		"Conversation Test User",
		testConversationPasswordHash,
	)
	if err != nil {
		t.Fatalf("create conversation test user: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()

		_, err := repo.pool.Exec(ctx, `
			DELETE FROM message_receipts
			WHERE conversation_id IN (
				SELECT id
				FROM conversations
				WHERE id IN (
					SELECT conversation_id
					FROM conversation_members
					WHERE user_id = $1
				)
			)
		`, user.ID)
		if err != nil {
			t.Errorf("cleanup message receipts: %v", err)
			return
		}

		_, err = repo.pool.Exec(ctx, `
			DELETE FROM messages
			WHERE conversation_id IN (
				SELECT conversation_id
				FROM conversation_members
				WHERE user_id = $1
			)
		`, user.ID)
		if err != nil {
			t.Errorf("cleanup messages: %v", err)
			return
		}

		_, err = repo.pool.Exec(ctx, `
			DELETE FROM conversations
			WHERE id IN (
				SELECT conversation_id
				FROM conversation_members
				WHERE user_id = $1
			)
		`, user.ID)
		if err != nil {
			t.Errorf("cleanup conversations: %v", err)
			return
		}

		_, err = repo.pool.Exec(ctx, `
			DELETE FROM users
			WHERE id = $1
		`, user.ID)
		if err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})

	return user
}

func TestCreateDirectConversation(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)

	conversation, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("CreateDirect: %v", err)
	}

	if conversation == nil {
		t.Fatal("expected conversation, got nil")
	}

	if conversation.Type != ConversationTypeDirect {
		t.Fatalf(
			"expected type %q, got %q",
			ConversationTypeDirect,
			conversation.Type,
		)
	}

	for _, user := range []*User{userA, userB} {
		member, err := repo.GetMember(ctx, conversation.ID, user.ID)
		if err != nil {
			t.Fatalf("GetMember(%s): %v", user.ID, err)
		}

		if member.Role != ConversationRoleMember {
			t.Errorf("expected member role, got %q", member.Role)
		}

		if member.ID == uuid.Nil {
			t.Error("expected membership ID to be non-zero")
		}
	}
}

func TestCreateDirectConversationIsIdempotent(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)

	first, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("first CreateDirect: %v", err)
	}

	second, err := repo.CreateDirect(ctx, userB.ID, userA.ID)
	if err != nil {
		t.Fatalf("second CreateDirect: %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf(
			"expected same conversation ID, got %s and %s",
			first.ID,
			second.ID,
		)
	}
}

func TestCreateDirectConversationRejectsInvalidUsers(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	user := createConversationTestUser(t, repo)

	tests := []struct {
		name string
		a    uuid.UUID
		b    uuid.UUID
	}{
		{
			name: "zero first user",
			a:    uuid.Nil,
			b:    user.ID,
		},
		{
			name: "zero second user",
			a:    user.ID,
			b:    uuid.Nil,
		},
		{
			name: "same user",
			a:    user.ID,
			b:    user.ID,
		},
		{
			name: "unknown users",
			a:    uuid.New(),
			b:    uuid.New(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.CreateDirect(ctx, tt.a, tt.b)
			if !errors.Is(err, ErrInvalidConversationInput) {
				t.Fatalf(
					"expected ErrInvalidConversationInput, got %v",
					err,
				)
			}
		})
	}
}

func TestCreateGroupConversation(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	memberA := createConversationTestUser(t, repo)
	memberB := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{memberA.ID, memberB.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if conversation.Type != ConversationTypeGroup {
		t.Fatalf(
			"expected type %q, got %q",
			ConversationTypeGroup,
			conversation.Type,
		)
	}

	ownerMembership, err := repo.GetMember(ctx, conversation.ID, owner.ID)
	if err != nil {
		t.Fatalf("get owner membership: %v", err)
	}
	if ownerMembership.Role != ConversationRoleOwner {
		t.Errorf("expected owner role, got %q", ownerMembership.Role)
	}

	for _, user := range []*User{memberA, memberB} {
		member, err := repo.GetMember(ctx, conversation.ID, user.ID)
		if err != nil {
			t.Fatalf("get member %s: %v", user.ID, err)
		}
		if member.Role != ConversationRoleMember {
			t.Errorf("expected member role, got %q", member.Role)
		}
	}
}

func TestCreateGroupRejectsDuplicateMembers(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	_, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID, member.ID},
	)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestCreateGroupRejectsOwnerAsMember(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)

	_, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{owner.ID},
	)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestCreateGroupRejectsUnknownUser(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)

	_, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{uuid.New()},
	)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestAddMember(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	newMember := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(ctx, owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = repo.AddMember(
		ctx,
		conversation.ID,
		newMember.ID,
		ConversationRoleMember,
	)
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	member, err := repo.GetMember(ctx, conversation.ID, newMember.ID)
	if err != nil {
		t.Fatalf("GetMember: %v", err)
	}

	if member.Role != ConversationRoleMember {
		t.Fatalf("expected member role, got %q", member.Role)
	}
}

func TestAddMemberRejectsDuplicateMember(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = repo.AddMember(
		ctx,
		conversation.ID,
		member.ID,
		ConversationRoleMember,
	)
	if !errors.Is(err, ErrConversationMemberExists) {
		t.Fatalf("expected ErrConversationMemberExists, got %v", err)
	}
}

func TestAddMemberRejectsInvalidRole(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(ctx, owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = repo.AddMember(
		ctx,
		conversation.ID,
		member.ID,
		ConversationRoleOwner,
	)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestAddMemberRejectsDirectConversation(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)
	userC := createConversationTestUser(t, repo)

	conversation, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("CreateDirect: %v", err)
	}

	err = repo.AddMember(
		ctx,
		conversation.ID,
		userC.ID,
		ConversationRoleMember,
	)
	if !errors.Is(err, ErrInvalidConversationType) {
		t.Fatalf("expected ErrInvalidConversationType, got %v", err)
	}
}

func TestRemoveMember(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if err := repo.RemoveMember(ctx, conversation.ID, member.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}

	_, err = repo.GetMember(ctx, conversation.ID, member.ID)
	if !errors.Is(err, ErrConversationMemberMissing) {
		t.Fatalf("expected ErrConversationMemberMissing, got %v", err)
	}
}

func TestRemoveMemberCannotRemoveOwner(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = repo.RemoveMember(ctx, conversation.ID, owner.ID)
	if !errors.Is(err, ErrCannotRemoveOwner) {
		t.Fatalf("expected ErrCannotRemoveOwner, got %v", err)
	}
}

func TestRemoveMemberRejectsMissingMember(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(ctx, owner.ID, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	err = repo.RemoveMember(ctx, conversation.ID, uuid.New())
	if !errors.Is(err, ErrConversationMemberMissing) {
		t.Fatalf("expected ErrConversationMemberMissing, got %v", err)
	}
}

func TestGetMemberReturnsActiveMembership(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	membership, err := repo.GetMember(ctx, conversation.ID, member.ID)
	if err != nil {
		t.Fatalf("GetMember: %v", err)
	}

	if membership.ID == uuid.Nil {
		t.Fatal("expected membership ID")
	}
	if membership.ConversationID != conversation.ID {
		t.Errorf("unexpected conversation ID: %s", membership.ConversationID)
	}
	if membership.UserID != member.ID {
		t.Errorf("unexpected user ID: %s", membership.UserID)
	}
	if membership.LeftAt != nil {
		t.Error("expected active membership")
	}
}

func TestGetMemberDoesNotReturnRemovedMembership(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if err := repo.RemoveMember(ctx, conversation.ID, member.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}

	_, err = repo.GetMember(ctx, conversation.ID, member.ID)
	if !errors.Is(err, ErrConversationMemberMissing) {
		t.Fatalf("expected ErrConversationMemberMissing, got %v", err)
	}
}

func TestGetConversationByID(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)

	created, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("CreateDirect: %v", err)
	}

	found, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}

	if found.ID != created.ID {
		t.Fatalf("expected ID %s, got %s", created.ID, found.ID)
	}
}

func TestGetConversationByIDNotFound(t *testing.T) {
	repo := testConversationRepository(t)

	_, err := repo.GetByID(context.Background(), uuid.New())
	if !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("expected ErrConversationNotFound, got %v", err)
	}
}

func TestListConversationsByUserID(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)
	userC := createConversationTestUser(t, repo)

	direct, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("CreateDirect: %v", err)
	}

	group, err := repo.CreateGroup(ctx, userA.ID, []uuid.UUID{userC.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	conversations, err := repo.ListByUserID(ctx, userA.ID)
	if err != nil {
		t.Fatalf("ListByUserID: %v", err)
	}

	if len(conversations) != 2 {
		t.Fatalf("expected 2 conversations, got %d", len(conversations))
	}

	found := make(map[uuid.UUID]bool)
	for _, conversation := range conversations {
		found[conversation.ID] = true
	}

	if !found[direct.ID] {
		t.Error("direct conversation missing from list")
	}
	if !found[group.ID] {
		t.Error("group conversation missing from list")
	}
}

func TestListConversationsExcludesRemovedMembership(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, repo)
	member := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{member.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	if err := repo.RemoveMember(ctx, conversation.ID, member.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}

	conversations, err := repo.ListByUserID(ctx, member.ID)
	if err != nil {
		t.Fatalf("ListByUserID: %v", err)
	}

	for _, item := range conversations {
		if item.ID == conversation.ID {
			t.Fatal("removed member should not see conversation")
		}
	}
}

func TestCreateDirectConversationConcurrent(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)

	const workers = 8

	var wg sync.WaitGroup
	ids := make(chan uuid.UUID, workers)
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			conversation, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
			if err != nil {
				errs <- err
				return
			}

			ids <- conversation.ID
		}()
	}

	wg.Wait()
	close(ids)
	close(errs)

	for err := range errs {
		t.Errorf("concurrent CreateDirect: %v", err)
	}

	var expectedID uuid.UUID

	for id := range ids {
		if expectedID == uuid.Nil {
			expectedID = id
			continue
		}

		if id != expectedID {
			t.Fatalf(
				"expected one conversation ID, got %s and %s",
				expectedID,
				id,
			)
		}
	}

	if expectedID == uuid.Nil {
		t.Fatal("no conversation was created")
	}
}

func TestCreateDirectConversationWithReversedArguments(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	userA := createConversationTestUser(t, repo)
	userB := createConversationTestUser(t, repo)

	first, err := repo.CreateDirect(ctx, userA.ID, userB.ID)
	if err != nil {
		t.Fatalf("first CreateDirect: %v", err)
	}

	second, err := repo.CreateDirect(ctx, userB.ID, userA.ID)
	if err != nil {
		t.Fatalf("reversed CreateDirect: %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("expected same conversation, got %s and %s", first.ID, second.ID)
	}
}

func TestConversationRepositoryRejectsZeroIDs(t *testing.T) {
	repo := testConversationRepository(t)
	ctx := context.Background()

	if _, err := repo.GetByID(ctx, uuid.Nil); !errors.Is(err, ErrInvalidConversationInput) {
		t.Errorf("GetByID: expected ErrInvalidConversationInput, got %v", err)
	}

	if _, err := repo.GetMember(ctx, uuid.Nil, uuid.New()); !errors.Is(err, ErrInvalidConversationInput) {
		t.Errorf("GetMember: expected ErrInvalidConversationInput, got %v", err)
	}

	if err := repo.AddMember(ctx, uuid.Nil, uuid.New(), ConversationRoleMember); !errors.Is(err, ErrInvalidConversationInput) {
		t.Errorf("AddMember: expected ErrInvalidConversationInput, got %v", err)
	}

	if err := repo.RemoveMember(ctx, uuid.Nil, uuid.New()); !errors.Is(err, ErrInvalidConversationInput) {
		t.Errorf("RemoveMember: expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestCreateGroupRejectsZeroCreator(t *testing.T) {
	repo := testConversationRepository(t)

	_, err := repo.CreateGroup(context.Background(), uuid.Nil, nil)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestAddMemberRejectsUnknownConversation(t *testing.T) {
	repo := testConversationRepository(t)
	member := createConversationTestUser(t, repo)

	err := repo.AddMember(
		context.Background(),
		uuid.New(),
		member.ID,
		ConversationRoleMember,
	)
	if !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("expected ErrConversationNotFound, got %v", err)
	}
}

func TestRemoveMemberRejectsZeroUserID(t *testing.T) {
	repo := testConversationRepository(t)

	err := repo.RemoveMember(
		context.Background(),
		uuid.New(),
		uuid.Nil,
	)
	if !errors.Is(err, ErrInvalidConversationInput) {
		t.Fatalf("expected ErrInvalidConversationInput, got %v", err)
	}
}

func TestCreateGroupAllowsEmptyMemberList(t *testing.T) {
	repo := testConversationRepository(t)
	owner := createConversationTestUser(t, repo)

	conversation, err := repo.CreateGroup(
		context.Background(),
		owner.ID,
		nil,
	)
	if err != nil {
		t.Fatalf("CreateGroup with owner only: %v", err)
	}

	if conversation.Type != ConversationTypeGroup {
		t.Fatalf("expected group type, got %q", conversation.Type)
	}
}
