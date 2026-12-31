// Package audit records security-relevant events in SQLite and exposes a
// bounded query API for them.
//
// Writing is deliberately best-effort with respect to caller transactions (the
// caller logs a failed audit write), but all events are written through the
// Record method so that truncation and JSON encoding happen in one place.
// Event details must never contain passwords, TOTP secrets, recovery codes,
// session tokens or other credentials.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Audit action names. Keep this list in sync with backend/API.md.
const (
	ActionSetup          = "auth.setup"
	ActionLogin          = "auth.login"
	ActionLogout         = "auth.logout"
	ActionPasswordChange = "auth.password.change"
	ActionTOTPSetup      = "auth.totp.setup"
	ActionTOTPEnable     = "auth.totp.enable"
	ActionTOTPDisable    = "auth.totp.disable"
	ActionSessionRevoked = "session.revoked"

	ActionHostCreated          = "host.created"
	ActionHostUpdated          = "host.updated"
	ActionHostDeleted          = "host.deleted"
	ActionHostCredentialSet    = "host.credential.updated"
	ActionHostCredentialRemove = "host.credential.removed"
	ActionHostProxyCredSet     = "host.proxy_credential.updated"
	ActionHostProxyCredRemove  = "host.proxy_credential.removed"
	ActionHostGroupCreated     = "host_group.created"
	ActionHostGroupUpdated     = "host_group.updated"
	ActionHostGroupDeleted     = "host_group.deleted"
	ActionKnownHostTrusted     = "known_host.trusted"
	ActionKnownHostRemoved     = "known_host.removed"

	ActionTerminalCreated   = "terminal.session.created"
	ActionTerminalRenamed   = "terminal.session.renamed"
	ActionTerminalSuspended = "terminal.session.suspended"
	ActionTerminalResumed   = "terminal.session.resumed"
	ActionTerminalEnded     = "terminal.session.ended"
	ActionTerminalDeleted   = "terminal.session.deleted"

	ActionSFTPMkdir     = "sftp.mkdir"
	ActionSFTPRename    = "sftp.rename"
	ActionSFTPCopy      = "sftp.copy"
	ActionSFTPMove      = "sftp.move"
	ActionSFTPDelete    = "sftp.delete"
	ActionSFTPChmod     = "sftp.chmod"
	ActionSFTPUpload    = "sftp.upload"
	ActionAPIKeyCreated = "api_key.created"
	ActionAPIKeyUpdated = "api_key.updated"
	ActionAPIKeyRevoked = "api_key.revoked"

	// Agent API actions. Actions that reuse host.* / terminal.session.* keep
	// their existing names and identify the API key in the actor and in
	// details.api_key_id; the actions below are specific to Agent-only
	// capabilities.
	ActionAgentTerminalAttached = "agent.terminal.attached"
	ActionAgentTerminalDetached = "agent.terminal.detached"
	ActionAgentCommandExecuted  = "agent.command.executed"
	ActionAgentCommandFailed    = "agent.command.failed"
)

// Outcomes.
const (
	OutcomeSuccess = "success"
	OutcomeFailure = "failure"
)

// Query bounds.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Event is an audit entry to be recorded.
type Event struct {
	ActorUserID   *int64
	ActorUsername string
	Action        string
	Outcome       string
	IP            string
	UserAgent     string
	TargetType    string
	TargetID      string
	Details       map[string]any
	RequestID     string
}

// Entry is an audit entry returned by Query.
type Entry struct {
	ID            int64           `json:"id"`
	CreatedAt     time.Time       `json:"created_at"`
	ActorUserID   *int64          `json:"actor_user_id"`
	ActorUsername string          `json:"actor_username"`
	Action        string          `json:"action"`
	Outcome       string          `json:"outcome"`
	IP            string          `json:"ip"`
	UserAgent     string          `json:"user_agent"`
	TargetType    string          `json:"target_type"`
	TargetID      string          `json:"target_id"`
	Details       json.RawMessage `json:"details"`
	RequestID     string          `json:"request_id"`
}

// Filter selects audit entries. Zero values mean "no filter".
type Filter struct {
	Limit    int
	BeforeID int64
	Action   string
	Outcome  string
	// Since and Until bound created_at: Since is inclusive, Until is
	// exclusive. Zero values mean "no bound".
	Since time.Time
	Until time.Time
}

// Service reads and writes the audit log.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// New creates an audit service. now may be nil, in which case time.Now is
// used.
func New(db *sql.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, now: now}
}

// Record inserts one event. The caller decides whether a failed audit write
// should fail the underlying operation; in this codebase it is logged and the
// operation continues (except where a transaction already wrote the change).
func (s *Service) Record(ctx context.Context, ev Event) error {
	if ev.Action == "" {
		return errors.New("audit: action is required")
	}
	if ev.Outcome != OutcomeSuccess && ev.Outcome != OutcomeFailure {
		return fmt.Errorf("audit: invalid outcome %q", ev.Outcome)
	}
	details := "{}"
	if len(ev.Details) > 0 {
		encoded, err := json.Marshal(ev.Details)
		if err != nil {
			return fmt.Errorf("audit: encode details: %w", err)
		}
		details = string(encoded)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_logs (
			created_at, actor_user_id, actor_username, action, outcome,
			ip, user_agent, target_type, target_id, details, request_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.now().Unix(),
		nullableID(ev.ActorUserID),
		truncate(ev.ActorUsername, 128),
		truncate(ev.Action, 128),
		ev.Outcome,
		truncate(ev.IP, 64),
		truncate(ev.UserAgent, 512),
		truncate(ev.TargetType, 64),
		truncate(ev.TargetID, 200),
		details,
		truncate(ev.RequestID, 64),
	)
	if err != nil {
		return fmt.Errorf("audit: insert: %w", err)
	}
	return nil
}

// Query returns entries newest first. It clamps the limit to
// [1, MaxLimit].
func (s *Service) Query(ctx context.Context, f Filter) ([]Entry, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	var where []string
	var args []any
	if f.BeforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, f.BeforeID)
	}
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}
	if f.Outcome != "" {
		where = append(where, "outcome = ?")
		args = append(args, f.Outcome)
	}
	if !f.Since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, f.Since.Unix())
	}
	if !f.Until.IsZero() {
		where = append(where, "created_at < ?")
		args = append(args, f.Until.Unix())
	}

	query := `SELECT id, created_at, actor_user_id, actor_username, action, outcome,
		ip, user_agent, target_type, target_id, details, request_id FROM audit_logs`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("audit: query: %w", err)
	}
	defer rows.Close()

	entries := make([]Entry, 0, limit)
	for rows.Next() {
		var (
			e          Entry
			createdSec int64
			actorID    sql.NullInt64
			details    string
		)
		if err := rows.Scan(
			&e.ID, &createdSec, &actorID, &e.ActorUsername, &e.Action, &e.Outcome,
			&e.IP, &e.UserAgent, &e.TargetType, &e.TargetID, &details, &e.RequestID,
		); err != nil {
			return nil, fmt.Errorf("audit: scan: %w", err)
		}
		e.CreatedAt = time.Unix(createdSec, 0).UTC()
		if actorID.Valid {
			id := actorID.Int64
			e.ActorUserID = &id
		}
		if json.Valid([]byte(details)) {
			e.Details = json.RawMessage(details)
		} else {
			e.Details = json.RawMessage(`{}`)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit: iterate: %w", err)
	}
	return entries, nil
}

func nullableID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func truncate(s string, maxRunes int) string {
	if len(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
