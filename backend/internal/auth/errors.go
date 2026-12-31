package auth

import (
	"fmt"
	"time"
)

// Machine-readable error codes returned to the HTTP layer. The HTTP layer maps
// each code to a status code (see internal/httpapi). Messages are safe to show
// to the user and never contain secrets.
const (
	CodeValidation             = "validation_error"
	CodeInvalidCredentials     = "invalid_credentials"
	CodeAccountLocked          = "account_locked"
	CodeRateLimited            = "rate_limited"
	CodeInvalidCode            = "invalid_code"
	CodeTooManyAttempts        = "too_many_attempts"
	CodeMFAChallengeInvalid    = "mfa_challenge_invalid"
	CodeAlreadyInitialized     = "already_initialized"
	CodeSetupTokenRequired     = "setup_token_required"
	CodeInvalidSetupToken      = "invalid_setup_token"
	CodeInvalidCurrentPassword = "invalid_current_password"
	CodeTOTPAlreadyEnabled     = "totp_already_enabled"
	CodeTOTPNotEnabled         = "totp_not_enabled"
	CodeTOTPNotSetup           = "totp_not_setup"
	CodeNotFound               = "not_found"
	CodeUnauthenticated        = "unauthenticated"
	CodeInternal               = "internal_error"
)

// Error is a safe, user-facing domain error. RetryAfter is set for temporary
// lockouts and rate limits so the HTTP layer can emit Retry-After.
type Error struct {
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func retryError(retryAfter time.Duration, code, message string) *Error {
	if retryAfter < 0 {
		retryAfter = 0
	}
	return &Error{Code: code, Message: message, RetryAfter: retryAfter}
}

func internalError() *Error {
	return newError(CodeInternal, "An internal error occurred.")
}

func invalidCredentialsError() *Error {
	return newError(CodeInvalidCredentials, "Invalid username or password.")
}
