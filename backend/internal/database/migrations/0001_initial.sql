-- Initial Dunlin schema.
-- Times are stored as Unix seconds (INTEGER, UTC). Booleans are 0/1.

-- Single administrator account. The CHECK enforces the single-user model at
-- the database level so a concurrent first-run setup cannot create a second
-- administrator.
CREATE TABLE users (
    id                    INTEGER PRIMARY KEY CHECK (id = 1),
    username              TEXT    NOT NULL UNIQUE,
    password_hash         TEXT    NOT NULL,
    totp_secret           TEXT,
    totp_enabled          INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0, 1)),
    totp_last_step        INTEGER,
    failed_login_attempts INTEGER NOT NULL DEFAULT 0,
    failed_login_last_at  INTEGER,
    locked_until          INTEGER,
    created_at            INTEGER NOT NULL,
    updated_at            INTEGER NOT NULL,
    password_changed_at   INTEGER NOT NULL
);

-- Server-side login sessions. Only the SHA-256 hash of the cookie token is
-- stored; the plaintext token exists only in the browser cookie.
CREATE TABLE sessions (
    id           TEXT    PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT    NOT NULL UNIQUE,
    csrf_token   TEXT    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    revoked_at   INTEGER,
    ip           TEXT    NOT NULL DEFAULT '',
    user_agent   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

-- Short-lived MFA challenges issued after a correct password when TOTP is
-- enabled. The challenge token is stored hashed and is single-use.
CREATE TABLE mfa_challenges (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT    NOT NULL UNIQUE,
    created_at  INTEGER NOT NULL,
    expires_at  INTEGER NOT NULL,
    attempts    INTEGER NOT NULL DEFAULT 0,
    consumed_at INTEGER
);
CREATE INDEX idx_mfa_challenges_user_id ON mfa_challenges (user_id);

-- Recovery codes are stored as SHA-256 hashes of the normalized code. Codes
-- have 80 bits of entropy, so a fast hash is sufficient and allows the code
-- to be consumed atomically.
CREATE TABLE recovery_codes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash  TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    used_at    INTEGER,
    UNIQUE (user_id, code_hash)
);
CREATE INDEX idx_recovery_codes_user_id ON recovery_codes (user_id);

-- Append-only security audit trail. Details is a JSON object and must never
-- contain passwords, secrets, tokens or recovery codes.
CREATE TABLE audit_logs (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at     INTEGER NOT NULL,
    actor_user_id  INTEGER,
    actor_username TEXT    NOT NULL DEFAULT '',
    action         TEXT    NOT NULL,
    outcome        TEXT    NOT NULL,
    ip             TEXT    NOT NULL DEFAULT '',
    user_agent     TEXT    NOT NULL DEFAULT '',
    target_type    TEXT    NOT NULL DEFAULT '',
    target_id      TEXT    NOT NULL DEFAULT '',
    details        TEXT    NOT NULL DEFAULT '{}',
    request_id     TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at);
CREATE INDEX idx_audit_logs_action ON audit_logs (action);
CREATE INDEX idx_audit_logs_outcome ON audit_logs (outcome);
