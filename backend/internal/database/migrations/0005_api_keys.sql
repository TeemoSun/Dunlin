-- API keys for the Agent API (E17).
--
-- Each key has its own permission set stored as a JSON array of permission
-- names. Only the SHA-256 hash of the full key is stored: the plaintext key is
-- shown once at creation and can never be retrieved again. The public prefix
-- and the last four characters are kept purely for identification in the Web
-- UI. Revoked keys stay in the table so that their history (and the audit
-- entries that reference them) remain resolvable; a revoked key can never be
-- used or re-enabled.
CREATE TABLE api_keys (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,
    prefix       TEXT    NOT NULL,
    last4        TEXT    NOT NULL,
    key_hash     TEXT    NOT NULL UNIQUE,
    permissions  TEXT    NOT NULL DEFAULT '[]',
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    revoked_at   INTEGER
);
CREATE INDEX idx_api_keys_prefix ON api_keys (prefix);
CREATE INDEX idx_api_keys_revoked_at ON api_keys (revoked_at);
-- Active key names are unique; revoked keys release their name so it can be
-- reused for a new key.
CREATE UNIQUE INDEX idx_api_keys_active_name ON api_keys (name) WHERE revoked_at IS NULL;
