-- Terminal sessions: server-held SSH shells that survive browser disconnects.
--
-- Only metadata is persisted. SSH connections, VT screen state, scrollback and
-- replay buffers live in process memory and are never restored after a restart
-- (B12 is explicitly out of scope): on startup any row still marked running or
-- suspended is rewritten to ended with end_reason = 'server_restart'.
CREATE TABLE terminal_sessions (
    id          TEXT    PRIMARY KEY,
    title       TEXT    NOT NULL,
    host_id     INTEGER REFERENCES hosts(id) ON DELETE SET NULL,
    host_name   TEXT    NOT NULL DEFAULT '',
    address     TEXT    NOT NULL DEFAULT '',
    port        INTEGER NOT NULL DEFAULT 22 CHECK (port BETWEEN 1 AND 65535),
    username    TEXT    NOT NULL DEFAULT '',
    term        TEXT    NOT NULL DEFAULT 'xterm-256color',
    cols        INTEGER NOT NULL DEFAULT 80 CHECK (cols BETWEEN 1 AND 1000),
    rows        INTEGER NOT NULL DEFAULT 24 CHECK (rows BETWEEN 1 AND 1000),
    state       TEXT    NOT NULL CHECK (state IN ('running', 'suspended', 'ended')),
    end_reason  TEXT    NOT NULL DEFAULT '',
    attached_at INTEGER,
    ended_at    INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);
CREATE INDEX idx_terminal_sessions_state ON terminal_sessions (state);
CREATE INDEX idx_terminal_sessions_host_id ON terminal_sessions (host_id);
