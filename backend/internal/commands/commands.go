// Package commands implements one-shot SSH command execution for the Agent
// API: dial a saved host through the unified connection layer, run one command
// with the SSH "exec" request, wait for it to finish and return stdout, stderr,
// the exit code and timing.
//
// Design notes:
//
//   - The command string is passed to the remote SSH server verbatim. Dunlin
//     never runs it through a local shell and never parses or rewrites quotes:
//     the caller is responsible for any quoting required by the remote shell.
//   - No PTY is requested, so stdout and stderr are separate byte streams. A
//     command that needs a terminal (for example one that prompts for input)
//     is not suitable for this endpoint; interactive use belongs to terminal
//     sessions.
//   - The command text is NOT written to the audit log (it can contain
//     secrets passed as arguments). Audit details contain only host identity,
//     exit code, timing, truncation and timeout flags.
//   - A non-zero exit code is a normal result, not an error. A timeout is also
//     returned as a normal result with TimedOut=true, ExitCode=nil and the
//     output captured up to that point. Only validation failures and failures
//     to reach or start the command are errors.
package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hosts"
)

// Limits. These are code constants (not environment variables); the API
// documents them and rejects out-of-range request parameters.
const (
	DefaultTimeout        = 30 * time.Second
	MaxTimeout            = 300 * time.Second
	DefaultMaxOutputBytes = 1 << 20 // 1 MiB per stream
	MaxMaxOutputBytes     = 4 << 20 // 4 MiB per stream
	MaxCommandBytes       = 32 << 10
)

// Domain error codes handled by the HTTP layer.
const (
	CodeValidation  = "validation_error"
	CodeCommandFail = "command_failed"
	CodeCanceled    = "command_canceled"
)

// Error is a safe, user-facing domain error. Messages never contain secrets or
// the command text.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newError(code, message string) *Error { return &Error{Code: code, Message: message} }

func validationError(message string) *Error {
	return newError(CodeValidation, message)
}

// Actor identifies who ran the command. For the Agent API it is always an API
// key; the admin cookie session is not accepted by Agent endpoints.
type Actor struct {
	UserID     int64
	Username   string
	IP         string
	UserAgent  string
	RequestID  string
	APIKeyID   int64
	APIKeyName string
}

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

// Input is one command execution request. TimeoutMS and MaxOutputBytes are
// optional; zero means use the default, and both are bounded.
type Input struct {
	HostID         int64  `json:"host_id"`
	Command        string `json:"command"`
	TimeoutMS      int64  `json:"timeout_ms,omitempty"`
	MaxOutputBytes int64  `json:"max_output_bytes,omitempty"`
}

// Result is the outcome of a command that was started. A non-zero exit code or
// a timeout is reported here (HTTP 200), not as an error.
type Result struct {
	HostID          int64  `json:"host_id"`
	HostName        string `json:"host_name"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	ExitCode        *int   `json:"exit_code"`
	TimedOut        bool   `json:"timed_out"`
	Truncated       bool   `json:"truncated"`
	StdoutTruncated bool   `json:"stdout_truncated"`
	StderrTruncated bool   `json:"stderr_truncated"`
	StdoutBytes     int64  `json:"stdout_bytes"`
	StderrBytes     int64  `json:"stderr_bytes"`
	DurationMS      int64  `json:"duration_ms"`
}

// Service executes commands on saved hosts.
type Service struct {
	hosts  *hosts.Service
	audit  *audit.Service
	logger *slog.Logger
}

// New creates a command service.
func New(hostsSvc *hosts.Service, auditSvc *audit.Service, logger *slog.Logger) (*Service, error) {
	if hostsSvc == nil {
		return nil, errors.New("commands: host service is required")
	}
	if auditSvc == nil {
		return nil, errors.New("commands: audit service is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{hosts: hostsSvc, audit: auditSvc, logger: logger}, nil
}

func (s *Service) recordAudit(actor Actor, action string, hostID int64, outcome string, details map[string]any) {
	actorID, actorUsername := actor.auditIdentity()
	if actor.APIKeyID != 0 {
		if details == nil {
			details = map[string]any{}
		}
		details["api_key_id"] = actor.APIKeyID
	}
	ev := audit.Event{
		ActorUserID:   actorID,
		ActorUsername: actorUsername,
		Action:        action,
		Outcome:       outcome,
		IP:            actor.IP,
		UserAgent:     actor.UserAgent,
		TargetType:    "host",
		TargetID:      fmt.Sprintf("%d", hostID),
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := s.audit.Record(context.Background(), ev); err != nil {
		s.logger.Error("audit write failed", "action", action, "error", err)
	}
}

// validateInput normalizes and bounds the request.
func validateInput(in Input) (command string, timeout time.Duration, maxOut int64, err error) {
	if in.HostID <= 0 {
		return "", 0, 0, validationError("host_id is required and must be a positive host id.")
	}
	if strings.TrimSpace(in.Command) == "" {
		return "", 0, 0, validationError("command must not be empty.")
	}
	if len(in.Command) > MaxCommandBytes {
		return "", 0, 0, validationError(fmt.Sprintf("command must be at most %d bytes.", MaxCommandBytes))
	}
	timeout = DefaultTimeout
	if in.TimeoutMS != 0 {
		if in.TimeoutMS < 1 || in.TimeoutMS > MaxTimeout.Milliseconds() {
			return "", 0, 0, validationError(fmt.Sprintf("timeout_ms must be between 1 and %d.", MaxTimeout.Milliseconds()))
		}
		timeout = time.Duration(in.TimeoutMS) * time.Millisecond
	}
	maxOut = DefaultMaxOutputBytes
	if in.MaxOutputBytes != 0 {
		if in.MaxOutputBytes < 1 || in.MaxOutputBytes > MaxMaxOutputBytes {
			return "", 0, 0, validationError(fmt.Sprintf("max_output_bytes must be between 1 and %d.", MaxMaxOutputBytes))
		}
		maxOut = in.MaxOutputBytes
	}
	return in.Command, timeout, maxOut, nil
}

// limitedBuffer stores at most limit bytes and records the total written and
// whether anything was dropped.
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int64
	total     int64
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.total += int64(len(p))
	if remaining := b.limit - int64(b.buf.Len()); remaining > 0 {
		if int64(len(p)) > remaining {
			_, _ = b.buf.Write(p[:remaining])
			b.truncated = true
		} else {
			_, _ = b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

// drain reads r until EOF, discarding bytes beyond the buffer limit so the
// remote command never blocks on a full channel.
func drain(r interface{ Read([]byte) (int, error) }, buf *limitedBuffer) {
	chunk := make([]byte, 32*1024)
	for {
		n, err := r.Read(chunk)
		if n > 0 {
			_, _ = buf.Write(chunk[:n])
		}
		if err != nil {
			return
		}
	}
}

// Exec runs one command on a saved host through hosts.DialHost and waits for it
// to finish. Connection failures use the same code and message as the unified
// connection layer (host_key_unverified, host_key_mismatch, auth_failed, ...)
// and are returned as *Error so the HTTP layer maps them identically to the
// terminal API.
func (s *Service) Exec(ctx context.Context, in Input, actor Actor) (Result, error) {
	command, timeout, maxOut, err := validateInput(in)
	if err != nil {
		return Result{}, err
	}

	host, err := s.hosts.GetHost(ctx, in.HostID)
	if err != nil {
		return Result{}, err
	}

	conn, err := s.hosts.DialHost(ctx, in.HostID)
	if err != nil {
		var ce *hosts.ConnectionError
		if errors.As(err, &ce) {
			s.recordAudit(actor, audit.ActionAgentCommandFailed, host.ID, audit.OutcomeFailure,
				map[string]any{"host_name": host.Name, "reason": ce.Code})
			return Result{}, &Error{Code: ce.Code, Message: ce.Message}
		}
		var he *hosts.Error
		if errors.As(err, &he) {
			return Result{}, err
		}
		return Result{}, newError(CodeCommandFail, "Could not connect to the host.")
	}

	sess, err := conn.Client.NewSession()
	if err != nil {
		_ = conn.Close()
		s.recordAudit(actor, audit.ActionAgentCommandFailed, host.ID, audit.OutcomeFailure,
			map[string]any{"host_name": host.Name, "reason": "session_open_failed"})
		return Result{}, newError(CodeCommandFail, "Could not open a command session on the host.")
	}
	stdoutPipe, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		_ = conn.Close()
		return Result{}, newError(CodeCommandFail, "Could not open the command output stream.")
	}
	stderrPipe, err := sess.StderrPipe()
	if err != nil {
		_ = sess.Close()
		_ = conn.Close()
		return Result{}, newError(CodeCommandFail, "Could not open the command error stream.")
	}
	for name, value := range host.Env {
		if setErr := sess.Setenv(name, value); setErr != nil {
			s.logger.Debug("command setenv failed", "host_id", host.ID, "name", name, "error", setErr)
		}
	}

	stdoutBuf := &limitedBuffer{limit: maxOut}
	stderrBuf := &limitedBuffer{limit: maxOut}
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		drain(stdoutPipe, stdoutBuf)
	}()
	go func() {
		defer readers.Done()
		drain(stderrPipe, stderrBuf)
	}()

	cleanup := func() {
		_ = sess.Close()
		_ = conn.Close()
	}

	startedAt := time.Now()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	// Start may block on a server that never answers the exec request, so it
	// runs in a goroutine and participates in the timeout/cancel select.
	startCh := make(chan error, 1)
	go func() { startCh <- sess.Start(command) }()

	finish := func(timedOut bool) (Result, error) {
		cleanup()
		readers.Wait()
		result := Result{
			HostID:          host.ID,
			HostName:        host.Name,
			Stdout:          stdoutBuf.buf.String(),
			Stderr:          stderrBuf.buf.String(),
			TimedOut:        timedOut,
			Truncated:       stdoutBuf.truncated || stderrBuf.truncated,
			StdoutTruncated: stdoutBuf.truncated,
			StderrTruncated: stderrBuf.truncated,
			StdoutBytes:     stdoutBuf.total,
			StderrBytes:     stderrBuf.total,
			DurationMS:      time.Since(startedAt).Milliseconds(),
		}
		details := map[string]any{
			"host_name":    result.HostName,
			"duration_ms":  result.DurationMS,
			"timed_out":    result.TimedOut,
			"truncated":    result.Truncated,
			"stdout_bytes": result.StdoutBytes,
			"stderr_bytes": result.StderrBytes,
		}
		if result.ExitCode != nil {
			details["exit_code"] = *result.ExitCode
		} else {
			details["exit_code"] = nil
		}
		s.recordAudit(actor, audit.ActionAgentCommandExecuted, host.ID, audit.OutcomeSuccess, details)
		return result, nil
	}

	var startErr error
	select {
	case startErr = <-startCh:
	case <-timer.C:
		return finish(true)
	case <-ctx.Done():
		cleanup()
		readers.Wait()
		s.recordAudit(actor, audit.ActionAgentCommandFailed, host.ID, audit.OutcomeFailure,
			map[string]any{"host_name": host.Name, "reason": "canceled"})
		return Result{}, newError(CodeCanceled, "The command was canceled.")
	}
	if startErr != nil {
		cleanup()
		readers.Wait()
		s.recordAudit(actor, audit.ActionAgentCommandFailed, host.ID, audit.OutcomeFailure,
			map[string]any{"host_name": host.Name, "reason": "exec_request_failed"})
		return Result{}, newError(CodeCommandFail, "Could not start the command on the host.")
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- sess.Wait() }()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-timer.C:
		// Give the remote command a chance to report its exit status as the
		// connection closes, then build the timed-out result.
		cleanup()
		<-waitCh
		return finish(true)
	case <-ctx.Done():
		cleanup()
		<-waitCh
		readers.Wait()
		s.recordAudit(actor, audit.ActionAgentCommandFailed, host.ID, audit.OutcomeFailure,
			map[string]any{"host_name": host.Name, "reason": "canceled"})
		return Result{}, newError(CodeCanceled, "The command was canceled.")
	}

	// The server sends exit-status before closing the channel; drain the pipes
	// with the connection still open so buffered stderr/stdout is not lost,
	// then close the session and connection.
	readers.Wait()
	cleanup()
	result := fillExitCode(Result{
		HostID:          host.ID,
		HostName:        host.Name,
		Stdout:          stdoutBuf.buf.String(),
		Stderr:          stderrBuf.buf.String(),
		Truncated:       stdoutBuf.truncated || stderrBuf.truncated,
		StdoutTruncated: stdoutBuf.truncated,
		StderrTruncated: stderrBuf.truncated,
		StdoutBytes:     stdoutBuf.total,
		StderrBytes:     stderrBuf.total,
		DurationMS:      time.Since(startedAt).Milliseconds(),
	}, waitErr)

	details := map[string]any{
		"host_name":    result.HostName,
		"duration_ms":  result.DurationMS,
		"timed_out":    result.TimedOut,
		"truncated":    result.Truncated,
		"stdout_bytes": result.StdoutBytes,
		"stderr_bytes": result.StderrBytes,
	}
	if result.ExitCode != nil {
		details["exit_code"] = *result.ExitCode
	} else {
		details["exit_code"] = nil
	}
	s.recordAudit(actor, audit.ActionAgentCommandExecuted, host.ID, audit.OutcomeSuccess, details)
	return result, nil
}

// fillExitCode fills in the exit code from the remote wait status. A non-zero
// exit is a normal result. An *ssh.ExitMissingError (server closed the session
// without an exit status) or a broken connection yields ExitCode=nil; the
// captured output is still returned.
func fillExitCode(result Result, waitErr error) Result {
	switch {
	case waitErr == nil:
		code := 0
		result.ExitCode = &code
	case isExitError(waitErr):
		var exitErr *ssh.ExitError
		_ = errors.As(waitErr, &exitErr)
		code := exitErr.ExitStatus()
		result.ExitCode = &code
	default:
		result.ExitCode = nil
	}
	return result
}

func isExitError(err error) bool {
	var exitErr *ssh.ExitError
	return errors.As(err, &exitErr)
}
