package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/commands"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// maxBodyBytes caps every JSON request body.
const maxBodyBytes = 1 << 20

// apiError is an HTTP-layer error with a stable machine-readable code.
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

type errorDetail struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

func newAPIError(status int, code, message string) *apiError {
	return &apiError{Status: status, Code: code, Message: message}
}

// writeJSON writes a JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

func writeErrorWithRetry(w http.ResponseWriter, status int, code, message string, retryAfterSeconds int) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, RetryAfter: retryAfterSeconds}})
}

// decodeJSON decodes a single JSON object from the request body. It enforces
// Content-Type: application/json, a 1 MiB body limit, known fields and no
// trailing data. Error messages never echo the request body.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return newAPIError(http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json.")
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "application/json" {
		return newAPIError(http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json.")
	}
	if r.Body == nil {
		return newAPIError(http.StatusBadRequest, "invalid_request", "A JSON request body is required.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return newAPIError(http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		}
		if errors.Is(err, io.EOF) {
			return newAPIError(http.StatusBadRequest, "invalid_request", "A JSON request body is required.")
		}
		return newAPIError(http.StatusBadRequest, "invalid_request", "The request body is not valid JSON.")
	}
	// Reject a second JSON value or trailing garbage.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return newAPIError(http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		}
		return newAPIError(http.StatusBadRequest, "invalid_request", "The request body must contain exactly one JSON object.")
	}
	return nil
}

// statusForAuthCode maps auth domain error codes to HTTP status codes.
func statusForAuthCode(code string) int {
	switch code {
	case auth.CodeValidation, auth.CodeInvalidCurrentPassword:
		return http.StatusBadRequest
	case auth.CodeInvalidCredentials, auth.CodeInvalidCode, auth.CodeMFAChallengeInvalid, auth.CodeUnauthenticated:
		return http.StatusUnauthorized
	case auth.CodeSetupTokenRequired, auth.CodeInvalidSetupToken:
		return http.StatusForbidden
	case auth.CodeNotFound:
		return http.StatusNotFound
	case auth.CodeAlreadyInitialized, auth.CodeTOTPAlreadyEnabled, auth.CodeTOTPNotEnabled, auth.CodeTOTPNotSetup:
		return http.StatusConflict
	case auth.CodeAccountLocked, auth.CodeRateLimited, auth.CodeTooManyAttempts:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// statusForHostCode maps host domain error codes to HTTP status codes.
func statusForHostCode(code string) int {
	switch code {
	case hosts.CodeValidation, hosts.CodeHostKeyTokenInvalid:
		return http.StatusBadRequest
	case hosts.CodeNotFound:
		return http.StatusNotFound
	case hosts.CodeGroupNameTaken, hosts.CodeHostInUse, hosts.CodeHostKeyMismatch:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// statusForTerminalCode maps terminal domain error codes to HTTP statuses.
func statusForTerminalCode(code string) int {
	switch code {
	case terminal.CodeValidation:
		return http.StatusBadRequest
	case terminal.CodeNotFound:
		return http.StatusNotFound
	case terminal.CodeSessionEnded, terminal.CodeSessionActive, terminal.CodeTooManySessions,
		terminal.CodeHostKeyUnverified, terminal.CodeHostKeyMismatch, terminal.CodeCredentialMissing:
		return http.StatusConflict
	case terminal.CodeShuttingDown:
		return http.StatusServiceUnavailable
	case terminal.CodeAuthFailed, terminal.CodeConnectionFailed, terminal.CodeCredentialUnreadable,
		terminal.CodePrivateKeyInvalid, terminal.CodePassphraseRequired:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

// statusForSFTPCode maps SFTP domain error codes to HTTP statuses.
func statusForSFTPCode(code string) int {
	switch code {
	case sftp.CodeValidation, sftp.CodeRecursiveRequired, sftp.CodeRefusedPath:
		return http.StatusBadRequest
	case sftp.CodeInvalidRange:
		return http.StatusRequestedRangeNotSatisfiable
	case sftp.CodeNotFound, sftp.CodeNoSuchFile:
		return http.StatusNotFound
	case sftp.CodeFileExists, sftp.CodeIsDirectory, sftp.CodeNotDirectory,
		sftp.CodeDirectoryNotEmpty, sftp.CodeHostKeyUnverified, sftp.CodeHostKeyMismatch,
		sftp.CodeCredentialMissing:
		return http.StatusConflict
	case sftp.CodeFileTooLarge:
		return http.StatusRequestEntityTooLarge
	case sftp.CodeTooManyFiles, sftp.CodeNotPreviewable, sftp.CodeNotSupported:
		return http.StatusUnprocessableEntity
	case sftp.CodePermissionDenied:
		return http.StatusForbidden
	case sftp.CodeBusy:
		return http.StatusTooManyRequests
	case sftp.CodeTransferTimeout:
		return http.StatusGatewayTimeout
	case sftp.CodeAuthFailed, sftp.CodeConnectionFailed, sftp.CodeCredentialUnread,
		sftp.CodePrivateKeyInvalid, sftp.CodePassphraseRequired, sftp.CodeRemoteFailure, sftp.CodeRemoteIO:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

// statusForAPIKeyCode maps API key management error codes to HTTP statuses.
func statusForAPIKeyCode(code string) int {
	switch code {
	case apikeys.CodeValidation:
		return http.StatusBadRequest
	case apikeys.CodeNotFound:
		return http.StatusNotFound
	case apikeys.CodeNameTaken, apikeys.CodeRevoked, apikeys.CodeLimitReached:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// statusForMonitoringCode maps monitoring domain error codes to HTTP statuses.
func statusForMonitoringCode(code string) int {
	switch code {
	case monitoring.CodeValidation:
		return http.StatusBadRequest
	case monitoring.CodeNotFound, monitoring.CodeSampleNotFound:
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

// sftpHostKeyView is the host-key shape used in SFTP errors (same fields as
// the host test result's host_key/expected).
type sftpHostKeyView struct {
	HostKey           string `json:"host_key"`
	Algorithm         string `json:"algorithm"`
	FingerprintSHA256 string `json:"fingerprint_sha256"`
	PublicKey         string `json:"public_key"`
	Trusted           bool   `json:"trusted"`
}

type sftpErrorDetail struct {
	Code         string           `json:"code"`
	Message      string           `json:"message"`
	HostKey      *sftpHostKeyView `json:"host_key,omitempty"`
	Expected     *sftpHostKeyView `json:"expected,omitempty"`
	PendingToken string           `json:"pending_token,omitempty"`
}

// writeSFTPError renders an SFTP domain error. Host-key errors additionally
// carry the observed/pinned key and, for an unverified key, the pending token
// (the same information the host test endpoint returns) so the client can
// finish the standard trust flow.
func writeSFTPError(w http.ResponseWriter, status int, err *sftp.Error) {
	detail := sftpErrorDetail{Code: err.Code, Message: err.Message}
	detail.HostKey = hostKeyViewForSFTP(err.HostKey, false)
	detail.Expected = hostKeyViewForSFTP(err.Expected, true)
	detail.PendingToken = err.PendingToken
	writeJSON(w, status, struct {
		Error sftpErrorDetail `json:"error"`
	}{Error: detail})
}

// terminalHostKeyView is the host-key shape in terminal host-key errors. It
// has the same fields as the SFTP and test-result views.
type terminalHostKeyView = sftpHostKeyView

type terminalErrorDetail struct {
	Code         string               `json:"code"`
	Message      string               `json:"message"`
	HostKey      *terminalHostKeyView `json:"host_key,omitempty"`
	Expected     *terminalHostKeyView `json:"expected,omitempty"`
	PendingToken string               `json:"pending_token,omitempty"`
}

// writeTerminalHostKeyError renders a terminal domain error that carries a
// host key. Only quick-connect session creation produces one today; saved-host
// session creation keeps returning the plain error body.
func (s *Server) writeTerminalHostKeyError(w http.ResponseWriter, status int, err *terminal.Error) {
	detail := terminalErrorDetail{Code: err.Code, Message: err.Message}
	detail.HostKey = hostKeyViewForSFTP(err.HostKey, false)
	detail.Expected = hostKeyViewForSFTP(err.Expected, true)
	detail.PendingToken = err.PendingToken
	writeJSON(w, status, struct {
		Error terminalErrorDetail `json:"error"`
	}{Error: detail})
}

func hostKeyViewForSFTP(info *hostkey.Info, trusted bool) *sftpHostKeyView {
	if info == nil {
		return nil
	}
	return &sftpHostKeyView{
		HostKey:           info.HostKey,
		Algorithm:         info.Algorithm,
		FingerprintSHA256: info.Fingerprint,
		PublicKey:         info.PublicKey,
		Trusted:           trusted,
	}
}

// statusForCommandCode maps one-shot command error codes to HTTP statuses.
// Connection failures reuse the terminal mapping (host_key_unverified,
// auth_failed, ...).
func statusForCommandCode(code string) int {
	switch code {
	case commands.CodeValidation:
		return http.StatusBadRequest
	case commands.CodeCommandFail:
		return http.StatusBadGateway
	case commands.CodeCanceled:
		return http.StatusRequestTimeout
	default:
		return statusForTerminalCode(code)
	}
}

// writeRequestError renders an error produced by a handler. Domain errors are
// mapped to their HTTP status; unexpected errors are logged and replaced with
// a generic message.
func (s *Server) writeRequestError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		writeError(w, apiErr.Status, apiErr.Code, apiErr.Message)
		return
	}
	var hostErr *hosts.Error
	if errors.As(err, &hostErr) {
		status := statusForHostCode(hostErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", hostErr.Code,
			)
		}
		writeError(w, status, hostErr.Code, hostErr.Message)
		return
	}
	var sftpErr *sftp.Error
	if errors.As(err, &sftpErr) {
		status := statusForSFTPCode(sftpErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", sftpErr.Code,
			)
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "1")
		}
		writeSFTPError(w, status, sftpErr)
		return
	}
	var monErr *monitoring.Error
	if errors.As(err, &monErr) {
		status := statusForMonitoringCode(monErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", monErr.Code,
			)
		}
		writeError(w, status, monErr.Code, monErr.Message)
		return
	}

	var apiKeyErr *apikeys.Error
	if errors.As(err, &apiKeyErr) {
		status := statusForAPIKeyCode(apiKeyErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", apiKeyErr.Code,
			)
		}
		writeError(w, status, apiKeyErr.Code, apiKeyErr.Message)
		return
	}
	var cmdErr *commands.Error
	if errors.As(err, &cmdErr) {
		status := statusForCommandCode(cmdErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", cmdErr.Code,
			)
		}
		writeError(w, status, cmdErr.Code, cmdErr.Message)
		return
	}
	var termErr *terminal.Error
	if errors.As(err, &termErr) {
		status := statusForTerminalCode(termErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", termErr.Code,
			)
		}
		if termErr.HostKey != nil || termErr.Expected != nil || termErr.PendingToken != "" {
			// Quick-connect terminal creation returns the same host-key detail
			// shape as SFTP (and the same values as POST /ssh/test), so the
			// client can show the fingerprint and complete the trust flow
			// without a saved host to test.
			s.writeTerminalHostKeyError(w, status, termErr)
			return
		}
		writeError(w, status, termErr.Code, termErr.Message)
		return
	}
	var authErr *auth.Error
	if errors.As(err, &authErr) {
		status := statusForAuthCode(authErr.Code)
		if status >= http.StatusInternalServerError {
			s.log.Error("request failed",
				"request_id", requestIDFrom(r.Context()),
				"code", authErr.Code,
			)
		}
		retrySeconds := 0
		if authErr.RetryAfter > 0 {
			retrySeconds = int(math.Ceil(authErr.RetryAfter.Seconds()))
			if retrySeconds < 1 {
				retrySeconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
		}
		writeErrorWithRetry(w, status, authErr.Code, authErr.Message, retrySeconds)
		return
	}
	s.log.Error("request failed",
		"request_id", requestIDFrom(r.Context()),
		"error", err,
	)
	writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred.")
}
