
-- +goose Up

-- Stores refresh-token history to detect token reuse.
CREATE TABLE session_refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    session_id UUID NOT NULL
        REFERENCES sessions(id) ON DELETE CASCADE,

    token_hash BYTEA NOT NULL UNIQUE,

    issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,

    consumed_at TIMESTAMPTZ,
    replaced_by_hash BYTEA,

    CONSTRAINT session_refresh_tokens_hash_length
        CHECK (octet_length(token_hash) = 32),

    CONSTRAINT session_refresh_tokens_replacement_length
        CHECK (
            replaced_by_hash IS NULL
            OR octet_length(replaced_by_hash) = 32
        )
);

CREATE INDEX session_refresh_tokens_session_id_idx
    ON session_refresh_tokens(session_id);

CREATE INDEX session_refresh_tokens_active_idx
    ON session_refresh_tokens(session_id, expires_at)
    WHERE consumed_at IS NULL;

-- +goose Down

DROP TABLE IF EXISTS session_refresh_tokens;
