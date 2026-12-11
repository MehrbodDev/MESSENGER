
-- +goose Up

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(32) NOT NULL,
    display_name VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,

    CONSTRAINT users_username_length
        CHECK (char_length(username) BETWEEN 3 AND 32),

    CONSTRAINT users_status_valid
        CHECK (status IN ('active', 'disabled', 'deleted'))
);

CREATE UNIQUE INDEX users_username_lower_unique
    ON users (LOWER(username));

CREATE TABLE user_credentials (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    password_updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_name VARCHAR(100) NOT NULL,
    platform VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    CONSTRAINT devices_platform_valid
        CHECK (platform IN ('web', 'desktop', 'mobile')),

    CONSTRAINT devices_user_id_id_unique
        UNIQUE (user_id, id)
);

CREATE INDEX devices_user_id_idx ON devices(user_id);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id UUID NOT NULL,
    access_token_hash BYTEA NOT NULL UNIQUE,
    refresh_token_hash BYTEA NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    refresh_expires_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    CONSTRAINT sessions_access_hash_length
        CHECK (octet_length(access_token_hash) = 32),

    CONSTRAINT sessions_refresh_hash_length
        CHECK (octet_length(refresh_token_hash) = 32),

    CONSTRAINT sessions_expiry_valid
        CHECK (refresh_expires_at >= expires_at),

    CONSTRAINT sessions_device_owner_fk
        FOREIGN KEY (user_id, device_id)
        REFERENCES devices(user_id, id)
        ON DELETE CASCADE
);

CREATE INDEX sessions_user_id_idx ON sessions(user_id);
CREATE INDEX sessions_device_id_idx ON sessions(device_id);

CREATE INDEX sessions_active_idx
    ON sessions(user_id, expires_at)
    WHERE revoked_at IS NULL;

-- +goose Down

DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS user_credentials;
DROP TABLE IF EXISTS users;
