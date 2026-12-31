// Package hosts implements host configuration, encrypted credentials, known
// host key trust and connection testing on top of the unified SSH connection
// layer (internal/sshconn).
package hosts

import (
	"github.com/teemosun/dunlin/backend/internal/hostkey"
)

// Domain error codes handled by the HTTP layer.
const (
	CodeValidation          = "validation_error"
	CodeNotFound            = "not_found"
	CodeGroupNameTaken      = "group_name_taken"
	CodeHostInUse           = "host_in_use"
	CodeHostKeyTokenInvalid = "host_key_token_invalid"
	CodeHostKeyMismatch     = "host_key_mismatch"
	CodeInternal            = "internal_error"
)

// Result codes reported inside connection test results (and as
// ConnectionError.Code). They are informational, not HTTP error codes.
const (
	ResultHostKeyUnverified    = "host_key_unverified"
	ResultHostKeyMismatch      = "host_key_mismatch"
	ResultCredentialMissing    = "credential_missing"
	ResultCredentialUnreadable = "credential_unreadable"
	ResultPrivateKeyInvalid    = "private_key_invalid"
	ResultPassphraseRequired   = "private_key_passphrase_required"
	ResultAuthFailed           = "auth_failed"
	ResultConnectionFailed     = "connection_failed"
	ResultInternalError        = "internal_error"
)

// Error is a safe, user-facing domain error. The HTTP layer maps Code to a
// status code. Messages never contain secrets.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func validationError(message string) *Error {
	return newError(CodeValidation, message)
}

// ConnectionError describes a failed SSH connection attempt. DialHost and
// DialQuick return it (wrapped in a regular error interface) for connection
// failures, and the test endpoints turn it into a TestResult.
type ConnectionError struct {
	Code         string
	Message      string
	HostKey      *hostkey.Info
	Expected     *hostkey.Info
	PendingToken string
}

func (e *ConnectionError) Error() string { return e.Code + ": " + e.Message }

// QuickCredentialMissing is returned by ValidateQuick/DialQuick when an
// unsaved target does not supply the credential required by its auth_type. It
// unwraps to a validation *Error, so POST /ssh/test keeps returning 400
// validation_error; callers that want the more specific terminal/host
// credential_missing code can detect it with errors.As.
type QuickCredentialMissing struct {
	Validation *Error
}

func (e *QuickCredentialMissing) Error() string {
	return e.Validation.Code + ": " + e.Validation.Message
}
func (e *QuickCredentialMissing) Unwrap() error { return e.Validation }

// JumpHostMissing is returned when a jump_host_id does not reference a saved
// host. It unwraps to a validation *Error, so existing host and /ssh/test
// callers keep returning 400 validation_error; the quick terminal endpoint
// maps it to 404 not_found, matching the saved-host terminal endpoint.
type JumpHostMissing struct {
	Validation *Error
}

func (e *JumpHostMissing) Error() string { return e.Validation.Code + ": " + e.Validation.Message }
func (e *JumpHostMissing) Unwrap() error { return e.Validation }
