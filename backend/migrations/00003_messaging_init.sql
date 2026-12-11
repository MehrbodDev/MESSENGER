
-- +goose Up

-- Conversations
CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    type VARCHAR(16) NOT NULL,

    next_message_sequence BIGINT NOT NULL DEFAULT 1,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT conversations_type_valid
        CHECK (type IN ('direct', 'group')),

    CONSTRAINT conversations_sequence_valid
        CHECK (next_message_sequence >= 1)
);

-- Conversation members
CREATE TABLE conversation_members (
    conversation_id UUID NOT NULL
        REFERENCES conversations(id) ON DELETE CASCADE,

    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    role VARCHAR(16) NOT NULL DEFAULT 'member',

    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    left_at TIMESTAMPTZ,

    PRIMARY KEY (conversation_id, user_id),

    CONSTRAINT conversation_members_role_valid
        CHECK (role IN ('owner', 'admin', 'member')),

    CONSTRAINT conversation_members_leave_valid
        CHECK (left_at IS NULL OR left_at >= joined_at)
);

CREATE INDEX conversation_members_user_id_idx
    ON conversation_members(user_id, conversation_id);

-- Direct conversation pairs.
-- Canonical UUID ordering guarantees one direct conversation per pair.
CREATE TABLE direct_conversation_pairs (
    conversation_id UUID PRIMARY KEY
        REFERENCES conversations(id) ON DELETE CASCADE,

    user_low_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    user_high_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    CONSTRAINT direct_conversation_pair_order
        CHECK (user_low_id < user_high_id),

    CONSTRAINT direct_conversation_pair_unique
        UNIQUE (user_low_id, user_high_id)
);

-- Encrypted messages.
CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    conversation_id UUID NOT NULL,
    sender_id UUID NOT NULL,

    sequence BIGINT NOT NULL,

    client_message_id UUID NOT NULL,

    payload BYTEA NOT NULL,
    payload_version SMALLINT NOT NULL DEFAULT 1,

    content_type VARCHAR(32) NOT NULL DEFAULT 'text',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    edited_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,

    CONSTRAINT messages_sequence_valid
        CHECK (sequence >= 1),

    CONSTRAINT messages_payload_version_valid
        CHECK (payload_version >= 1),

    CONSTRAINT messages_payload_not_empty
        CHECK (octet_length(payload) > 0),

    CONSTRAINT messages_content_type_valid
        CHECK (
            content_type IN (
                'text',
                'image',
                'video',
                'audio',
                'file',
                'system'
            )
        ),

    CONSTRAINT messages_conversation_sequence_unique
        UNIQUE (conversation_id, sequence),

    CONSTRAINT messages_client_id_unique
        UNIQUE (conversation_id, sender_id, client_message_id),

    CONSTRAINT messages_sender_membership_fk
        FOREIGN KEY (conversation_id, sender_id)
        REFERENCES conversation_members(conversation_id, user_id)
);

CREATE INDEX messages_conversation_created_idx
    ON messages(conversation_id, sequence DESC);

CREATE INDEX messages_sender_idx
    ON messages(sender_id, created_at DESC);

-- Delivery and read receipts.
CREATE TABLE message_receipts (
    message_id UUID NOT NULL
        REFERENCES messages(id) ON DELETE CASCADE,

    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    delivered_at TIMESTAMPTZ,
    read_at TIMESTAMPTZ,

    PRIMARY KEY (message_id, user_id),

    CONSTRAINT message_receipts_read_requires_delivery
        CHECK (read_at IS NULL OR delivered_at IS NOT NULL)
);

CREATE INDEX message_receipts_user_id_idx
    ON message_receipts(user_id, message_id);

-- +goose Down

DROP TABLE IF EXISTS message_receipts;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS direct_conversation_pairs;
DROP TABLE IF EXISTS conversation_members;
DROP TABLE IF EXISTS conversations;
