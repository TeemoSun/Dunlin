// Package terminal implements Dunlin's server-held terminal sessions: SSH
// shells that survive browser disconnects, a per-session VT emulator and
// replay ring for reattach, and the WebSocket wire protocol used by the
// browser terminal.
//
// Sessions are held in process memory only. Their metadata (id, title, host
// snapshot, size, state) is persisted through termstore so the session list
// survives a restart, but SSH connections, VT screens and replay buffers do
// not: on startup every session left active by a previous process is closed
// out as ended with reason "server_restart" (B12 is out of scope).
package terminal

import (
	"time"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/termstore"
)

// Session states (same values as termstore).
const (
	StateRunning   = termstore.StateRunning
	StateSuspended = termstore.StateSuspended
	StateEnded     = termstore.StateEnded
)

// End reasons recorded on ended sessions.
const (
	EndUserRequested  = "user_requested"
	EndShellExited    = "shell_exited"
	EndConnectionLost = "connection_lost"
	EndServerShutdown = "server_shutdown"
	EndServerRestart  = "server_restart"
)

// Reasons attached to suspend/resume audit events.
const (
	ReasonManual             = "manual"
	ReasonClientClosed       = "client_closed"
	ReasonClientDisconnected = "client_disconnected"
	ReasonHeartbeatTimeout   = "heartbeat_timeout"
	ReasonSlowConsumer       = "slow_consumer"
)

// Protocol version carried in the hello event.
const ProtocolVersion = 1

// WebSocket binary frame tags (server -> client). The first byte of every
// binary frame is one of these tags; the rest is payload.
const (
	// TagReplay carries raw terminal output replayed from the session's
	// bounded replay ring (0 or more frames, oldest first).
	TagReplay byte = 1
	// TagSnapshot carries one ANSI redraw payload that reproduces the
	// server-side VT screen (clear, styled lines, cursor position/visibility).
	TagSnapshot byte = 2
	// TagOutput carries live raw terminal output.
	TagOutput byte = 3
)

// WebSocket close codes (application range 4000-4999).
const (
	// CloseSuspended means the session was left on purpose (manual suspend
	// or the browser asked to close the tab with "suspend"). Do not reconnect.
	CloseSuspended = 4000
	// CloseReplaced means another connection attached to the same session
	// (B10: a session has at most one viewer). Do not reconnect automatically.
	CloseReplaced = 4001
	// CloseHeartbeatTimeout means the client stopped answering pings or the
	// server dropped a slow consumer. The browser may reconnect with backoff.
	CloseHeartbeatTimeout = 4002
	// CloseSessionEnded means the SSH shell is gone. Do not reconnect.
	CloseSessionEnded = 4003
	// CloseServerShutdown means the server is shutting down; sessions are not
	// restored after a restart. The browser should stop auto-reconnect.
	CloseServerShutdown = 4004
)

// Domain error codes handled by the HTTP layer. Codes that mirror the SSH
// result codes (host_key_unverified, auth_failed, ...) keep the same spelling
// as in backend/API.md so the frontend can reuse its host-connection handling.
const (
	CodeValidation           = "validation_error"
	CodeNotFound             = "not_found"
	CodeSessionEnded         = "session_ended"
	CodeSessionActive        = "session_active"
	CodeTooManySessions      = "too_many_sessions"
	CodeShuttingDown         = "server_shutting_down"
	CodeHostKeyUnverified    = "host_key_unverified"
	CodeHostKeyMismatch      = "host_key_mismatch"
	CodeCredentialMissing    = "credential_missing"
	CodeCredentialUnreadable = "credential_unreadable"
	CodePrivateKeyInvalid    = "private_key_invalid"
	CodePassphraseRequired   = "private_key_passphrase_required"
	CodeAuthFailed           = "auth_failed"
	CodeConnectionFailed     = "connection_failed"
	CodeInternal             = "internal_error"
)

// Error is a safe, user-facing domain error. The HTTP layer maps Code to a
// status code. Messages never contain secrets.
type Error struct {
	Code    string
	Message string
	// HostKey, Expected and PendingToken are set for host_key_unverified and
	// host_key_mismatch of a quick-connect session so the client can show the
	// fingerprint and, for an unverified key, complete the usual known-hosts
	// trust flow. Saved-host session creation keeps the older behaviour of
	// returning only Code/Message (no pending token).
	HostKey      *hostkey.Info
	Expected     *hostkey.Info
	PendingToken string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newError(code, message string) *Error { return &Error{Code: code, Message: message} }

// Actor identifies the administrator performing an audited action.
type Actor struct {
	UserID    int64
	Username  string
	IP        string
	UserAgent string
	RequestID string
	// APIKeyID and APIKeyName identify an Agent API request. When APIKeyID is
	// non-zero the actor is an API key (not the administrator): the audit
	// actor_username becomes "api_key:<name>" and actor_user_id is null. The
	// plaintext key is never part of the actor.
	APIKeyID   int64
	APIKeyName string
}

// auditIdentity returns the audit actor fields for this actor. Cookie-session
// actors keep their administrator id and username; API key actors have a null
// actor_user_id and the username "api_key:<name>". The plaintext key is never
// part of the actor.
func (a Actor) auditIdentity() (*int64, string) {
	if a.APIKeyID != 0 {
		return nil, "api_key:" + a.APIKeyName
	}
	if a.UserID != 0 {
		id := a.UserID
		return &id, a.Username
	}
	return nil, a.Username
}

// CreateInput is the POST /api/v1/terminal/sessions request body.
type CreateInput struct {
	HostID int64  `json:"host_id"`
	Title  string `json:"title"`
	Cols   int    `json:"cols"`
	Rows   int    `json:"rows"`
}

// QuickCreateInput is the POST /api/v1/terminal/sessions/quick request body.
// It embeds the same QuickInput used by POST /api/v1/ssh/test (address, port,
// username, auth_type, password/private_key/passphrase, jump_host_id and the
// outbound proxy fields). Credentials are used for this connection only and
// are never written to the session row, audit log or logs.
type QuickCreateInput struct {
	hosts.QuickInput
	Title string `json:"title"`
	Term  string `json:"term"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

// RenameInput is the PUT /api/v1/terminal/sessions/{id} request body.
type RenameInput struct {
	Title string `json:"title"`
}

// SnapshotInfo describes the server-side VT state included in the hello event.
type SnapshotInfo struct {
	Cols            int    `json:"cols"`
	Rows            int    `json:"rows"`
	AlternateScreen bool   `json:"alternate_screen"`
	CursorHidden    bool   `json:"cursor_hidden"`
	CursorX         int    `json:"cursor_x"`
	CursorY         int    `json:"cursor_y"`
	Title           string `json:"title"`
}

// SessionView is the API representation of a terminal session. It never
// contains terminal output, credentials or SSH connection details beyond the
// frozen host snapshot.
type SessionView struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	HostID   *int64 `json:"host_id"`
	HostName string `json:"host_name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Term     string `json:"term"`
	// Quick is true only for quick-connect sessions (no saved host). It is
	// omitted for saved-host sessions so existing responses are unchanged.
	Quick      bool       `json:"quick,omitempty"`
	Cols       int        `json:"cols"`
	Rows       int        `json:"rows"`
	State      string     `json:"state"`
	EndReason  string     `json:"end_reason,omitempty"`
	Attached   bool       `json:"attached"`
	WSURL      string     `json:"ws_url"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	AttachedAt *time.Time `json:"attached_at"`
	EndedAt    *time.Time `json:"ended_at"`
}

// SessionList is the GET /api/v1/terminal/sessions response.
type SessionList struct {
	Sessions []SessionView `json:"sessions"`
}

// MutableSession is the subset of a session that can be changed through the
// API.
const (
	maxTitleRunes  = 100
	maxSessionCols = 1000
	maxSessionRows = 1000
)

// Wire protocol messages. Text frames carry JSON; binary frames are terminal
// data (client -> server: raw input; server -> client: [tag][payload]).
const (
	msgHello  = "hello"
	msgPing   = "ping"
	msgPong   = "pong"
	msgResize = "resize"
	msgClose  = "close"
	msgState  = "state"
	msgEnded  = "ended"
	msgTitle  = "title"
	msgError  = "error"
)

// serverHello is the first text frame sent after a WebSocket attach.
type serverHello struct {
	Type                string       `json:"type"`
	Protocol            int          `json:"protocol"`
	Session             SessionView  `json:"session"`
	HeartbeatIntervalMS int64        `json:"heartbeat_interval_ms"`
	HeartbeatTimeoutMS  int64        `json:"heartbeat_timeout_ms"`
	ReplayBytes         int          `json:"replay_bytes"`
	ReplayTruncated     bool         `json:"replay_truncated"`
	Snapshot            SnapshotInfo `json:"snapshot"`
}

type serverEvent struct {
	Type    string `json:"type"`
	State   string `json:"state,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Title   string `json:"title,omitempty"`
	TS      int64  `json:"ts,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// clientMessage is a text-frame message from the browser.
type clientMessage struct {
	Type   string `json:"type"`
	TS     int64  `json:"ts,omitempty"`
	Cols   int    `json:"cols,omitempty"`
	Rows   int    `json:"rows,omitempty"`
	Action string `json:"action,omitempty"`
}
