package postgres

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func testMessageRepository(t *testing.T) (*MessageRepository, *ConversationRepository) {
	t.Helper()

	conversationRepo := testConversationRepository(t)
	return NewMessageRepository(conversationRepo.pool), conversationRepo
}

func createTestDirectConversation(
	t *testing.T,
	repo *ConversationRepository,
) (*Conversation, *User, *User) {
	t.Helper()

	ctx := context.Background()

	sender := createConversationTestUser(t, repo)
	recipient := createConversationTestUser(t, repo)

	conversation, err := repo.CreateDirect(ctx, sender.ID, recipient.ID)
	if err != nil {
		t.Fatalf("create direct conversation: %v", err)
	}

	return conversation, sender, recipient
}

func TestMessageRepositoryCreate(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	clientMessageID := uuid.New()
	payload := []byte("encrypted-payload")

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		payload,
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if message.ID == uuid.Nil {
		t.Fatal("message ID is nil")
	}

	if message.SenderMembershipID == uuid.Nil {
		t.Fatal("sender membership ID is nil")
	}

	if message.Sequence != 1 {
		t.Fatalf("sequence = %d, want 1", message.Sequence)
	}

	if !bytes.Equal(message.Payload, payload) {
		t.Fatal("stored payload does not match")
	}

	if message.SenderID != sender.ID {
		t.Fatalf("sender ID = %s, want %s", message.SenderID, sender.ID)
	}

	if message.ConversationID != conversation.ID {
		t.Fatal("conversation ID does not match")
	}

	var receiptCount int

	err = conversationRepo.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM message_receipts
		WHERE message_id = $1
		  AND user_id = $2
	`, message.ID, recipient.ID).Scan(&receiptCount)

	if err != nil {
		t.Fatalf("count receipts: %v", err)
	}

	if receiptCount != 1 {
		t.Fatalf("receipt count = %d, want 1", receiptCount)
	}
}

func TestMessageRepositoryCreateIsIdempotent(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	clientMessageID := uuid.New()
	payload := []byte("encrypted-payload")

	first, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		payload,
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	second, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		payload,
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("second Create() error = %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("message IDs differ: %s != %s", first.ID, second.ID)
	}

	if first.Sequence != second.Sequence {
		t.Fatalf("sequences differ: %d != %d", first.Sequence, second.Sequence)
	}

	var messageCount int

	err = conversationRepo.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM messages
		WHERE conversation_id = $1
		  AND sender_id = $2
		  AND client_message_id = $3
	`, conversation.ID, sender.ID, clientMessageID).Scan(&messageCount)

	if err != nil {
		t.Fatalf("count messages: %v", err)
	}

	if messageCount != 1 {
		t.Fatalf("message count = %d, want 1", messageCount)
	}
}

func TestMessageRepositoryCreateRejectsIdempotencyConflict(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	clientMessageID := uuid.New()

	_, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		[]byte("first-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	_, err = repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		[]byte("different-payload"),
		1,
		MessageContentText,
	)

	if !errors.Is(err, ErrMessageConflict) {
		t.Fatalf("error = %v, want ErrMessageConflict", err)
	}
}

func TestMessageRepositoryCreateRejectsInvalidInput(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	tests := []struct {
		name            string
		conversationID  uuid.UUID
		senderID        uuid.UUID
		clientMessageID uuid.UUID
		payload         []byte
		payloadVersion  int16
		contentType     string
	}{
		{
			name:            "nil conversation",
			conversationID:  uuid.Nil,
			senderID:        sender.ID,
			clientMessageID: uuid.New(),
			payload:         []byte("payload"),
			payloadVersion:  1,
			contentType:     MessageContentText,
		},
		{
			name:            "nil sender",
			conversationID:  conversation.ID,
			senderID:        uuid.Nil,
			clientMessageID: uuid.New(),
			payload:         []byte("payload"),
			payloadVersion:  1,
			contentType:     MessageContentText,
		},
		{
			name:            "empty payload",
			conversationID:  conversation.ID,
			senderID:        sender.ID,
			clientMessageID: uuid.New(),
			payload:         nil,
			payloadVersion:  1,
			contentType:     MessageContentText,
		},
		{
			name:            "invalid version",
			conversationID:  conversation.ID,
			senderID:        sender.ID,
			clientMessageID: uuid.New(),
			payload:         []byte("payload"),
			payloadVersion:  0,
			contentType:     MessageContentText,
		},
		{
			name:            "invalid content type",
			conversationID:  conversation.ID,
			senderID:        sender.ID,
			clientMessageID: uuid.New(),
			payload:         []byte("payload"),
			payloadVersion:  1,
			contentType:     "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.Create(
				ctx,
				tt.conversationID,
				tt.senderID,
				tt.clientMessageID,
				tt.payload,
				tt.payloadVersion,
				tt.contentType,
			)

			if !errors.Is(err, ErrInvalidMessageInput) {
				t.Fatalf("error = %v, want ErrInvalidMessageInput", err)
			}
		})
	}
}

func TestMessageRepositoryGetByID(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	created, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.GetByID(ctx, created.ID, recipient.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if got.ID != created.ID {
		t.Fatalf("message ID = %s, want %s", got.ID, created.ID)
	}

	if !bytes.Equal(got.Payload, created.Payload) {
		t.Fatal("payload does not match")
	}

	unknownUser := uuid.New()

	_, err = repo.GetByID(ctx, created.ID, unknownUser)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("error = %v, want ErrMessageNotFound", err)
	}
}

func TestMessageRepositoryListByConversation(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	for i := 0; i < 3; i++ {
		_, err := repo.Create(
			ctx,
			conversation.ID,
			sender.ID,
			uuid.New(),
			[]byte("encrypted-payload"),
			1,
			MessageContentText,
		)
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
	}

	messages, err := repo.ListByConversation(
		ctx,
		conversation.ID,
		recipient.ID,
		0,
		2,
	)
	if err != nil {
		t.Fatalf("ListByConversation() error = %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}

	if messages[0].Sequence <= messages[1].Sequence {
		t.Fatal("messages are not ordered by descending sequence")
	}

	older, err := repo.ListByConversation(
		ctx,
		conversation.ID,
		recipient.ID,
		messages[1].Sequence,
		10,
	)
	if err != nil {
		t.Fatalf("ListByConversation() with cursor error = %v", err)
	}

	if len(older) != 1 {
		t.Fatalf("older message count = %d, want 1", len(older))
	}
}

func TestMessageRepositoryMarkDeliveredAndRead(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := repo.MarkDelivered(ctx, message.ID, recipient.ID); err != nil {
		t.Fatalf("MarkDelivered() error = %v", err)
	}

	if err := repo.MarkRead(ctx, message.ID, recipient.ID); err != nil {
		t.Fatalf("MarkRead() error = %v", err)
	}

	var deliveredAt, readAt *string

	err = conversationRepo.pool.QueryRow(ctx, `
		SELECT
			delivered_at::text,
			read_at::text
		FROM message_receipts
		WHERE message_id = $1
		  AND user_id = $2
	`, message.ID, recipient.ID).Scan(&deliveredAt, &readAt)

	if err != nil {
		t.Fatalf("get receipt timestamps: %v", err)
	}

	if deliveredAt == nil || readAt == nil {
		t.Fatal("expected both delivery and read timestamps")
	}
}

func TestMessageRepositoryDelete(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := repo.Delete(ctx, message.ID, sender.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	got, err := repo.GetByID(ctx, message.ID, recipient.ID)
	if err != nil {
		t.Fatalf("GetByID() after delete error = %v", err)
	}

	if got.DeletedAt == nil {
		t.Fatal("DeletedAt is nil after logical deletion")
	}

	err = repo.Delete(ctx, message.ID, sender.ID)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("second Delete() error = %v, want ErrMessageNotFound", err)
	}
}

func TestMessageRepositorySequenceIncrements(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	first, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("first"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	second, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("second"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("second Create() error = %v", err)
	}

	if second.Sequence != first.Sequence+1 {
		t.Fatalf("second sequence = %d, want %d",
			second.Sequence, first.Sequence+1)
	}
}

func TestMessageRepositoryRemovedMemberCannotRetryMessage(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	owner := createConversationTestUser(t, conversationRepo)
	sender := createConversationTestUser(t, conversationRepo)

	conversation, err := conversationRepo.CreateGroup(
		ctx,
		owner.ID,
		[]uuid.UUID{sender.ID},
	)
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}

	clientMessageID := uuid.New()
	payload := []byte("encrypted-payload")

	_, err = repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		payload,
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	err = conversationRepo.RemoveMember(ctx, conversation.ID, sender.ID)
	if err != nil {
		t.Fatalf("RemoveMember() error = %v", err)
	}

	_, err = repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		clientMessageID,
		payload,
		1,
		MessageContentText,
	)

	if !errors.Is(err, ErrConversationMemberMissing) {
		t.Fatalf("retry error = %v, want ErrConversationMemberMissing", err)
	}
}

func TestMessageRepositoryRejectsSystemMessage(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	_, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("system-payload"),
		1,
		MessageContentSystem,
	)

	if !errors.Is(err, ErrInvalidMessageInput) {
		t.Fatalf("error = %v, want ErrInvalidMessageInput", err)
	}
}

func TestMessageRepositoryDisabledUserCannotReadMessages(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	_, err = conversationRepo.pool.Exec(ctx, `
		UPDATE users
		SET status = 'disabled'
		WHERE id = $1
	`, recipient.ID)
	if err != nil {
		t.Fatalf("disable recipient: %v", err)
	}

	_, err = repo.GetByID(ctx, message.ID, recipient.ID)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("GetByID() error = %v, want ErrMessageNotFound", err)
	}

	messages, err := repo.ListByConversation(
		ctx,
		conversation.ID,
		recipient.ID,
		0,
		10,
	)
	if err != nil {
		t.Fatalf("ListByConversation() error = %v", err)
	}

	if len(messages) != 0 {
		t.Fatalf("message count = %d, want 0", len(messages))
	}
}

func TestMessageRepositoryDisabledUserCannotUpdateReceipt(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, recipient := createTestDirectConversation(
		t,
		conversationRepo,
	)

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	_, err = conversationRepo.pool.Exec(ctx, `
		UPDATE users
		SET status = 'disabled'
		WHERE id = $1
	`, recipient.ID)
	if err != nil {
		t.Fatalf("disable recipient: %v", err)
	}

	err = repo.MarkDelivered(ctx, message.ID, recipient.ID)
	if !errors.Is(err, ErrReceiptNotFound) {
		t.Fatalf("MarkDelivered() error = %v, want ErrReceiptNotFound", err)
	}

	err = repo.MarkRead(ctx, message.ID, recipient.ID)
	if !errors.Is(err, ErrReceiptNotFound) {
		t.Fatalf("MarkRead() error = %v, want ErrReceiptNotFound", err)
	}
}

func TestMessageRepositoryDeleteDoesNotModifyEditedAt(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	message, err := repo.Create(
		ctx,
		conversation.ID,
		sender.ID,
		uuid.New(),
		[]byte("encrypted-payload"),
		1,
		MessageContentText,
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err = repo.Delete(ctx, message.ID, sender.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	var editedAtIsNull bool

	err = conversationRepo.pool.QueryRow(ctx, `
		SELECT edited_at IS NULL
		FROM messages
		WHERE id = $1
	`, message.ID).Scan(&editedAtIsNull)

	if err != nil {
		t.Fatalf("query edited_at: %v", err)
	}

	if !editedAtIsNull {
		t.Fatal("edited_at changed after message deletion")
	}
}

func TestMessageRepositoryConcurrentCreateSequence(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	const workers = 20

	type result struct {
		message *Message
		err     error
	}

	results := make(chan result, workers)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			message, err := repo.Create(
				ctx,
				conversation.ID,
				sender.ID,
				uuid.New(),
				[]byte("concurrent-payload"),
				1,
				MessageContentText,
			)

			results <- result{
				message: message,
				err:     err,
			}
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	sequences := make(map[int64]bool)
	messageIDs := make(map[uuid.UUID]bool)

	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent Create() error = %v", result.err)
		}

		if result.message == nil {
			t.Fatal("concurrent Create() returned nil message")
		}

		if sequences[result.message.Sequence] {
			t.Fatalf("duplicate sequence: %d", result.message.Sequence)
		}

		if messageIDs[result.message.ID] {
			t.Fatalf("duplicate message ID: %s", result.message.ID)
		}

		sequences[result.message.Sequence] = true
		messageIDs[result.message.ID] = true
	}

	if len(sequences) != workers {
		t.Fatalf("unique sequences = %d, want %d", len(sequences), workers)
	}

	if len(messageIDs) != workers {
		t.Fatalf("unique message IDs = %d, want %d", len(messageIDs), workers)
	}

	var messageCount int

	err := conversationRepo.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM messages
		WHERE conversation_id = $1
		  AND sender_id = $2
	`, conversation.ID, sender.ID).Scan(&messageCount)

	if err != nil {
		t.Fatalf("count messages: %v", err)
	}

	if messageCount != workers {
		t.Fatalf("message count = %d, want %d", messageCount, workers)
	}
}

func TestMessageRepositoryConcurrentIdempotency(t *testing.T) {
	repo, conversationRepo := testMessageRepository(t)
	ctx := context.Background()

	conversation, sender, _ := createTestDirectConversation(
		t,
		conversationRepo,
	)

	const workers = 10

	clientMessageID := uuid.New()
	payload := []byte("same-concurrent-payload")

	type result struct {
		message *Message
		err     error
	}

	results := make(chan result, workers)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			message, err := repo.Create(
				ctx,
				conversation.ID,
				sender.ID,
				clientMessageID,
				payload,
				1,
				MessageContentText,
			)

			results <- result{
				message: message,
				err:     err,
			}
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var firstMessage *Message

	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent Create() error = %v", result.err)
		}

		if result.message == nil {
			t.Fatal("concurrent Create() returned nil message")
		}

		if firstMessage == nil {
			firstMessage = result.message
			continue
		}

		if result.message.ID != firstMessage.ID {
			t.Fatalf(
				"message IDs differ: %s != %s",
				result.message.ID,
				firstMessage.ID,
			)
		}

		if result.message.Sequence != firstMessage.Sequence {
			t.Fatalf(
				"sequences differ: %d != %d",
				result.message.Sequence,
				firstMessage.Sequence,
			)
		}
	}

	var messageCount int

	err := conversationRepo.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM messages
		WHERE conversation_id = $1
		  AND sender_id = $2
		  AND client_message_id = $3
	`, conversation.ID, sender.ID, clientMessageID).Scan(&messageCount)

	if err != nil {
		t.Fatalf("count idempotent messages: %v", err)
	}

	if messageCount != 1 {
		t.Fatalf("message count = %d, want 1", messageCount)
	}
}
