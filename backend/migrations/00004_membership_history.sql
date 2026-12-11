
-- +goose Up

-- Remove the old sender membership foreign key.
ALTER TABLE messages
    DROP CONSTRAINT messages_sender_membership_fk;

-- Give every membership period its own identity.
ALTER TABLE conversation_members
    ADD COLUMN id UUID NOT NULL DEFAULT gen_random_uuid();

ALTER TABLE conversation_members
    DROP CONSTRAINT conversation_members_pkey;

ALTER TABLE conversation_members
    ADD CONSTRAINT conversation_members_pkey
    PRIMARY KEY (id);

-- Support composite foreign keys to a specific membership period.
ALTER TABLE conversation_members
    ADD CONSTRAINT conversation_members_identity_unique
    UNIQUE (id, conversation_id, user_id);

-- A user can have only one active membership in a conversation.
CREATE UNIQUE INDEX conversation_members_active_unique
    ON conversation_members (conversation_id, user_id)
    WHERE left_at IS NULL;

-- Link each message to the exact membership period of its sender.
ALTER TABLE messages
    ADD COLUMN sender_membership_id UUID;

-- Existing version 3 data has at most one membership row per user
-- and conversation, so no time-range matching is necessary.
UPDATE messages AS m
SET sender_membership_id = cm.id
FROM conversation_members AS cm
WHERE cm.conversation_id = m.conversation_id
  AND cm.user_id = m.sender_id;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM messages
        WHERE sender_membership_id IS NULL
    ) THEN
        RAISE EXCEPTION
            'Migration 00004: unresolved sender membership';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE messages
    ALTER COLUMN sender_membership_id SET NOT NULL;

-- Required for the composite message foreign key used by receipts.
ALTER TABLE messages
    ADD CONSTRAINT messages_id_conversation_id_unique
    UNIQUE (id, conversation_id);

ALTER TABLE messages
    ADD CONSTRAINT messages_sender_membership_fk
    FOREIGN KEY (sender_membership_id, conversation_id, sender_id)
    REFERENCES conversation_members (id, conversation_id, user_id)
    ON DELETE RESTRICT;

-- Link each receipt to a specific recipient membership period.
ALTER TABLE message_receipts
    ADD COLUMN conversation_id UUID;

ALTER TABLE message_receipts
    ADD COLUMN recipient_membership_id UUID;

-- Backfill existing receipts using the original membership rows.
UPDATE message_receipts AS mr
SET
    conversation_id = m.conversation_id,
    recipient_membership_id = cm.id
FROM messages AS m,
     conversation_members AS cm
WHERE mr.message_id = m.id
  AND cm.conversation_id = m.conversation_id
  AND cm.user_id = mr.user_id;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM message_receipts
        WHERE conversation_id IS NULL
           OR recipient_membership_id IS NULL
    ) THEN
        RAISE EXCEPTION
            'Migration 00004: unresolved receipt membership';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE message_receipts
    ALTER COLUMN conversation_id SET NOT NULL;

ALTER TABLE message_receipts
    ALTER COLUMN recipient_membership_id SET NOT NULL;

-- Replace the old receipt key so a user can have a separate
-- receipt for each membership period.
ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_pkey;

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_pkey
    PRIMARY KEY (message_id, recipient_membership_id);

-- Replace the old foreign keys with membership-aware constraints.
ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_message_id_fkey;

ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_user_id_fkey;

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_message_conversation_fk
    FOREIGN KEY (message_id, conversation_id)
    REFERENCES messages (id, conversation_id)
    ON DELETE CASCADE;

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_recipient_membership_fk
    FOREIGN KEY (recipient_membership_id, conversation_id, user_id)
    REFERENCES conversation_members (id, conversation_id, user_id)
    ON DELETE CASCADE;

CREATE INDEX message_receipts_recipient_membership_idx
    ON message_receipts (recipient_membership_id, message_id);


-- +goose Down

-- The old schema permits only one membership row per user
-- and conversation. Refuse rollback if membership history exists.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM conversation_members
        GROUP BY conversation_id, user_id
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION
            'Migration 00004: cannot rollback while membership history exists';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP INDEX message_receipts_recipient_membership_idx;

ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_message_conversation_fk;

ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_recipient_membership_fk;

-- Restore the original receipt primary key and foreign keys.
ALTER TABLE message_receipts
    DROP CONSTRAINT message_receipts_pkey;

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_pkey
    PRIMARY KEY (message_id, user_id);

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_message_id_fkey
    FOREIGN KEY (message_id)
    REFERENCES messages (id)
    ON DELETE CASCADE;

ALTER TABLE message_receipts
    ADD CONSTRAINT message_receipts_user_id_fkey
    FOREIGN KEY (user_id)
    REFERENCES users (id)
    ON DELETE CASCADE;

ALTER TABLE message_receipts
    DROP COLUMN recipient_membership_id;

ALTER TABLE message_receipts
    DROP COLUMN conversation_id;

-- Restore the original message sender relationship.
ALTER TABLE messages
    DROP CONSTRAINT messages_sender_membership_fk;

ALTER TABLE messages
    DROP CONSTRAINT messages_id_conversation_id_unique;

ALTER TABLE messages
    DROP COLUMN sender_membership_id;

-- Restore the original conversation membership primary key.
DROP INDEX conversation_members_active_unique;

ALTER TABLE conversation_members
    DROP CONSTRAINT conversation_members_identity_unique;

ALTER TABLE conversation_members
    DROP CONSTRAINT conversation_members_pkey;

ALTER TABLE conversation_members
    DROP COLUMN id;

ALTER TABLE conversation_members
    ADD CONSTRAINT conversation_members_pkey
    PRIMARY KEY (conversation_id, user_id);

-- Restore the original sender foreign key.
ALTER TABLE messages
    ADD CONSTRAINT messages_sender_membership_fk
    FOREIGN KEY (conversation_id, sender_id)
    REFERENCES conversation_members (conversation_id, user_id)
    ON DELETE RESTRICT;
