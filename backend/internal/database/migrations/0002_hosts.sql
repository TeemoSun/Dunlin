-- Hosts, host groups, encrypted per-host credentials and pinned SSH host keys.

CREATE TABLE host_groups (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE hosts (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    name                TEXT    NOT NULL,
    group_id            INTEGER REFERENCES host_groups(id) ON DELETE SET NULL,
    sort_order          INTEGER NOT NULL DEFAULT 0,
    color               TEXT    NOT NULL DEFAULT '',
    icon                TEXT    NOT NULL DEFAULT '',
    notes               TEXT    NOT NULL DEFAULT '',
    address             TEXT    NOT NULL,
    port                INTEGER NOT NULL DEFAULT 22 CHECK (port BETWEEN 1 AND 65535),
    username            TEXT    NOT NULL,
    term                TEXT    NOT NULL DEFAULT 'xterm-256color',
    env_json            TEXT    NOT NULL DEFAULT '{}',
    auth_type           TEXT    NOT NULL DEFAULT 'password' CHECK (auth_type IN ('password', 'private_key')),
    -- Write-only credentials: AES-256-GCM ciphertext produced by secretbox with
    -- AAD bound to the host id and field name. Never returned by the API.
    password_enc        TEXT,
    private_key_enc     TEXT,
    passphrase_enc      TEXT,
    jump_host_id        INTEGER REFERENCES hosts(id) ON DELETE SET NULL,
    proxy_type          TEXT    NOT NULL DEFAULT 'none' CHECK (proxy_type IN ('none', 'socks5', 'http')),
    proxy_host          TEXT    NOT NULL DEFAULT '',
    proxy_port          INTEGER NOT NULL DEFAULT 0 CHECK (proxy_port BETWEEN 0 AND 65535),
    proxy_username      TEXT    NOT NULL DEFAULT '',
    proxy_password_enc  TEXT,
    -- Result of the last connection test (online status / latency probe).
    last_probe_at       INTEGER,
    last_probe_ok       INTEGER,
    last_probe_latency_ms INTEGER,
    last_probe_error    TEXT    NOT NULL DEFAULT '',
    created_at          INTEGER NOT NULL,
    updated_at          INTEGER NOT NULL
);
CREATE INDEX idx_hosts_group_id ON hosts (group_id);
CREATE INDEX idx_hosts_jump_host_id ON hosts (jump_host_id);

-- Pinned SSH host keys, keyed by the canonical "host:port" (IPv6 bracketed)
-- destination. Shared by saved hosts and quick-connect targets.
CREATE TABLE known_hosts (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    host_key           TEXT    NOT NULL UNIQUE,
    algorithm          TEXT    NOT NULL,
    public_key         TEXT    NOT NULL,
    fingerprint_sha256 TEXT    NOT NULL,
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);
