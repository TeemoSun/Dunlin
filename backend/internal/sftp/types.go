// Package sftp implements the SFTP file-management service on top of the
// unified SSH connection layer (hosts.DialHost). Every request opens its own
// SSH connection, asks for the "sftp" subsystem, performs one operation and
// closes the connection again.
//
// Transfers are deliberately client-driven: an upload is one streaming HTTP
// request per file, a download is one streaming response (with Range support
// for single files), and multi-select downloads are streamed zip archives.
// There is no server-side transfer task queue, no persistent transfer state
// and no background retry. Cancelling the HTTP request cancels the transfer;
// retrying means issuing the request again. This keeps the service stateless
// across restarts and lets the browser own progress, ordering and retry policy.
//
// Remote paths are interpreted by the target's SFTP server, relative to the
// SSH account's working directory; they are not sandboxed by Dunlin. SFTP
// access is exactly the access the SSH account has.
package sftp

import (
	"time"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
)

// Domain error codes handled by the HTTP layer. Codes that mirror host and
// terminal result codes (host_key_unverified, host_key_mismatch, auth_failed,
// ...) keep the same spelling so the frontend can reuse its connection
// handling.
const (
	CodeValidation         = "validation_error"
	CodeNotFound           = "not_found"
	CodeHostKeyUnverified  = "host_key_unverified"
	CodeHostKeyMismatch    = "host_key_mismatch"
	CodeCredentialMissing  = "credential_missing"
	CodeCredentialUnread   = "credential_unreadable"
	CodePrivateKeyInvalid  = "private_key_invalid"
	CodePassphraseRequired = "private_key_passphrase_required"
	CodeAuthFailed         = "auth_failed"
	CodeConnectionFailed   = "connection_failed"
	CodeInternal           = "internal_error"

	// Remote SFTP result codes.
	CodeNoSuchFile        = "no_such_file"
	CodePermissionDenied  = "permission_denied"
	CodeNotDirectory      = "not_directory"
	CodeIsDirectory       = "is_directory"
	CodeFileExists        = "file_exists"
	CodeDirectoryNotEmpty = "directory_not_empty"
	CodeNotSupported      = "not_supported"
	CodeRemoteFailure     = "remote_failure"
	CodeRemoteIO          = "remote_io_error"

	// Local policy results.
	CodeRecursiveRequired = "recursive_required"
	CodeRefusedPath       = "path_not_allowed"
	CodeFileTooLarge      = "file_too_large"
	CodeTooManyFiles      = "too_many_files"
	CodeBusy              = "too_many_sftp_requests"
	CodeNotPreviewable    = "not_previewable"
	CodeUnsupportedMedia  = "unsupported_media_type"
	CodeInvalidRange      = "invalid_range"
	CodeTransferTimeout   = "sftp_timeout"
)

// Error is a safe, user-facing domain error. The HTTP layer maps Code to a
// status code; messages never contain credentials or file content.
type Error struct {
	Code    string
	Message string
	// HostKey/Expected/PendingToken are set for host_key_unverified and
	// host_key_mismatch so the frontend can show the fingerprint and, for an
	// unverified key, complete the usual known-hosts trust flow.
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

// auditIdentity returns the audit actor fields for this actor. See
// Actor.APIKeyID.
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

// EntryType classifies a remote directory entry.
const (
	TypeFile      = "file"
	TypeDirectory = "directory"
	TypeSymlink   = "symlink"
	TypeOther     = "other"
)

// Entry is one remote directory entry or file metadata object.
type Entry struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Type       string    `json:"type"`
	Size       int64     `json:"size"`
	Mode       string    `json:"mode"`
	ModifiedAt time.Time `json:"modified_at"`
	LinkTarget string    `json:"link_target,omitempty"`
}

// ListResult is the GET /list response.
type ListResult struct {
	Path      string  `json:"path"`
	Parent    string  `json:"parent"`
	Home      string  `json:"home"`
	Entries   []Entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

// MkdirInput is the POST /mkdir request body.
type MkdirInput struct {
	Path string `json:"path"`
}

// RenameInput is the POST /rename request body. NewName is a single path
// component (it must not contain a path separator).
type RenameInput struct {
	Path    string `json:"path"`
	NewName string `json:"new_name"`
}

// CopyInput is the POST /copy request body.
type CopyInput struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Recursive bool   `json:"recursive"`
}

// MoveInput is the POST /move request body.
type MoveInput struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// DeleteInput is the POST /delete request body.
type DeleteInput struct {
	Paths     []string `json:"paths"`
	Recursive bool     `json:"recursive"`
}

// ChmodInput is the POST /chmod request body. Mode is an octal string such as
// "755" or "0755" (0000-0777 only; setuid/setgid/sticky are not supported).
type ChmodInput struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

// UploadResult is returned by a successful upload.
type UploadResult struct {
	Path        string `json:"path"`
	Entry       Entry  `json:"entry"`
	Overwritten bool   `json:"overwritten"`
}

// Preview kind values.
const (
	PreviewText   = "text"
	PreviewImage  = "image"
	PreviewPDF    = "pdf"
	PreviewBinary = "binary"
)

// Preview is the JSON manifest returned by GET /preview.
type Preview struct {
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Kind        string    `json:"kind"`
	Previewable bool      `json:"previewable"`
	MIME        string    `json:"mime"`
	Size        int64     `json:"size"`
	ModifiedAt  time.Time `json:"modified_at"`
	ContentURL  string    `json:"content_url,omitempty"`
	Text        *string   `json:"text,omitempty"`
	Truncated   bool      `json:"truncated,omitempty"`
	Reason      string    `json:"reason,omitempty"`
}

// Limits are the SFTP resource bounds configured through DUNLIN_SFTP_*.
type Limits struct {
	MaxUploadBytes   int64
	MaxDownloadBytes int64
	ZipMaxBytes      int64
	ZipMaxFiles      int
	ListMaxEntries   int
	PreviewMaxBytes  int64
	MaxConcurrent    int
	OpTimeout        time.Duration
	TransferTimeout  time.Duration
}
