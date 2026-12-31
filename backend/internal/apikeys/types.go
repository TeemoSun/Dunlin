// Package apikeys implements API keys for the Agent API: key generation and
// hashing, the per-key permission model, SQLite persistence, key management
// (create/list/get/update/revoke with audit events) and Bearer authentication.
//
// Security model:
//
//   - A key is generated from 32 cryptographically random bytes and encoded as
//     "dunlin_" + base64url (no padding), 50 characters total.
//   - Only the SHA-256 hash of the full key is stored. The plaintext key is
//     returned exactly once from Create and can never be retrieved again.
//   - Lookup uses the public prefix to narrow candidates and then a
//     constant-time comparison of the hash. Logs, audit entries and errors
//     never contain a full key.
//   - Each key has its own permission set (seven boolean permissions).
//   - Revoked keys stay in the table (revoked_at set) but can never be used
//     again; their names are released for reuse.
package apikeys

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Permission names. They are part of the public API and stored in the
// database; keep them in sync with backend/API.md.
const (
	PermHosts      = "hosts"
	PermSessions   = "sessions"
	PermTerminalIO = "terminal_io"
	PermCommands   = "commands"
	PermSFTP       = "sftp"
	PermMetrics    = "metrics"
	PermAudit      = "audit"
)

// PermissionOrder is the canonical order used in audit details and in the
// permission list of API responses.
var PermissionOrder = []string{
	PermHosts, PermSessions, PermTerminalIO, PermCommands, PermSFTP, PermMetrics, PermAudit,
}

// PermissionSet is the per-key permission configuration. It is serialized as a
// JSON object with all seven boolean fields (snake_case).
type PermissionSet struct {
	Hosts      bool `json:"hosts"`
	Sessions   bool `json:"sessions"`
	TerminalIO bool `json:"terminal_io"`
	Commands   bool `json:"commands"`
	SFTP       bool `json:"sftp"`
	Metrics    bool `json:"metrics"`
	Audit      bool `json:"audit"`
}

// Has reports whether the named permission is granted.
func (p PermissionSet) Has(name string) bool {
	switch name {
	case PermHosts:
		return p.Hosts
	case PermSessions:
		return p.Sessions
	case PermTerminalIO:
		return p.TerminalIO
	case PermCommands:
		return p.Commands
	case PermSFTP:
		return p.SFTP
	case PermMetrics:
		return p.Metrics
	case PermAudit:
		return p.Audit
	default:
		return false
	}
}

// Any reports whether at least one permission is granted.
func (p PermissionSet) Any() bool {
	return p.Hosts || p.Sessions || p.TerminalIO || p.Commands || p.SFTP || p.Metrics || p.Audit
}

// List returns the granted permission names in canonical order.
func (p PermissionSet) List() []string {
	out := make([]string, 0, len(PermissionOrder))
	for _, name := range PermissionOrder {
		if p.Has(name) {
			out = append(out, name)
		}
	}
	return out
}

// ParsePermissions validates a client-supplied permission object. The object
// must be present, every name must be one of the seven known permissions and
// at least one permission must be granted.
func ParsePermissions(in map[string]bool) (PermissionSet, error) {
	var set PermissionSet
	if in == nil {
		return set, errors.New("permissions is required")
	}
	known := make(map[string]bool, len(PermissionOrder))
	for _, name := range PermissionOrder {
		known[name] = true
	}
	for name, granted := range in {
		if !known[name] {
			return PermissionSet{}, errors.New("permissions contains an unknown permission: " + quoteForError(name))
		}
		if !granted {
			continue
		}
		switch name {
		case PermHosts:
			set.Hosts = true
		case PermSessions:
			set.Sessions = true
		case PermTerminalIO:
			set.TerminalIO = true
		case PermCommands:
			set.Commands = true
		case PermSFTP:
			set.SFTP = true
		case PermMetrics:
			set.Metrics = true
		case PermAudit:
			set.Audit = true
		}
	}
	if !set.Any() {
		return PermissionSet{}, errors.New("permissions must grant at least one permission")
	}
	return set, nil
}

// permissionsFromList reconstructs a PermissionSet from the canonical list
// stored in the database. Unknown names are ignored (forward compatibility),
// so a permission introduced in a later version is simply treated as not
// granted until the key is updated.
func permissionsFromList(list []string) PermissionSet {
	var set PermissionSet
	for _, name := range list {
		switch name {
		case PermHosts:
			set.Hosts = true
		case PermSessions:
			set.Sessions = true
		case PermTerminalIO:
			set.TerminalIO = true
		case PermCommands:
			set.Commands = true
		case PermSFTP:
			set.SFTP = true
		case PermMetrics:
			set.Metrics = true
		case PermAudit:
			set.Audit = true
		}
	}
	return set
}

func quoteForError(s string) string {
	// Keep error messages safe and bounded; runes that are not printable are
	// replaced so a malicious permission name cannot inject control characters
	// into a response or log line.
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == utf8.RuneError || (!unicode.IsPrint(r) && r != ' ') {
			r = '?'
		}
		b.WriteRune(r)
		if b.Len() > 64 {
			break
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Domain error codes handled by the HTTP layer.
const (
	CodeValidation   = "validation_error"
	CodeNotFound     = "not_found"
	CodeNameTaken    = "api_key_name_taken"
	CodeRevoked      = "api_key_revoked"
	CodeLimitReached = "api_key_limit_reached"
)

// Error is a safe, user-facing domain error. Messages never contain secrets.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newError(code, message string) *Error { return &Error{Code: code, Message: message} }

// ValidationError is a convenience wrapper.
func validationError(message string) *Error { return newError(CodeValidation, message) }

// ErrInvalidKey is returned by Authenticate for a malformed, unknown or
// revoked key. The HTTP layer maps it to 401 invalid_api_key.
var ErrInvalidKey = errors.New("apikeys: invalid key")

// Name limits.
const (
	MaxNameRunes = 64
)

// normalizeName validates and trims a key name.
func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > MaxNameRunes {
		return "", validationError("name must be 1 to 64 characters long")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", validationError("name must not contain control characters")
		}
	}
	return name, nil
}

// Input is the payload for creating or updating a key. Permissions is a map so
// that unknown permission names can be rejected explicitly; the service
// validates it with ParsePermissions.
type Input struct {
	Name        string
	Permissions map[string]bool
}

// View is the API representation of an API key. It never contains the full
// key or its hash; only the identifying prefix and last four characters are
// returned.
type View struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Prefix      string        `json:"prefix"`
	Last4       string        `json:"last4"`
	Permissions PermissionSet `json:"permissions"`
	CreatedAt   time.Time     `json:"created_at"`
	LastUsedAt  *time.Time    `json:"last_used_at"`
	RevokedAt   *time.Time    `json:"revoked_at"`
	Revoked     bool          `json:"revoked"`
}

// List is the GET /api/v1/api-keys response.
type List struct {
	APIKeys []View `json:"api_keys"`
}

// CreateResult is the POST /api/v1/api-keys response. Key is the full
// plaintext key and is present only in this response.
type CreateResult struct {
	APIKey View   `json:"api_key"`
	Key    string `json:"key"`
}

// Principal is the authenticated API key attached to an Agent API request.
type Principal struct {
	KeyID       int64
	Name        string
	Prefix      string
	Last4       string
	Permissions PermissionSet
}

// Actor identifies the administrator performing an audited key-management
// action.
type Actor struct {
	UserID    int64
	Username  string
	IP        string
	UserAgent string
	RequestID string
}
