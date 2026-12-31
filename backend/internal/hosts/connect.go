package hosts

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

func credentialMissing(host *hoststore.Host, kind string) *ConnectionError {
	return &ConnectionError{
		Code:    ResultCredentialMissing,
		Message: fmt.Sprintf("host %q has no %s stored", host.Name, kind),
	}
}

func credentialUnreadable(host *hoststore.Host, err error) *ConnectionError {
	return &ConnectionError{
		Code:    ResultCredentialUnreadable,
		Message: fmt.Sprintf("stored credentials for host %q could not be decrypted (was DUNLIN_ENCRYPTION_KEY changed?): %v", host.Name, err),
	}
}

// buildTargetForHost turns a saved host into a connection target, decrypting
// its credentials and recursively building the jump-host chain. It is used by
// status probes and by DialHost, which terminal/SFTP/monitoring code should
// call so that every subsystem uses the same path and host-key verification.
func (s *Service) buildTargetForHost(
	ctx context.Context, h *hoststore.Host, visited map[int64]bool, depth int,
) (sshconn.Target, *ConnectionError) {
	var target sshconn.Target
	if depth > maxJumpHops {
		return target, &ConnectionError{Code: ResultConnectionFailed, Message: "jump host chain is too deep"}
	}
	if visited[h.ID] {
		return target, &ConnectionError{Code: ResultConnectionFailed, Message: "jump host chain contains a cycle"}
	}
	next := make(map[int64]bool, len(visited)+1)
	for k, v := range visited {
		next[k] = v
	}
	next[h.ID] = true

	target = sshconn.Target{
		Name:     h.Name,
		Address:  h.Address,
		Port:     h.Port,
		Username: h.Username,
	}

	switch h.AuthType {
	case "password":
		if h.PasswordEnc == "" {
			return target, credentialMissing(h, "password")
		}
		password, err := s.openSecret(h.ID, fieldPassword, h.PasswordEnc)
		if err != nil {
			s.logger.Error("decrypt host password failed", "host_id", h.ID, "error", err)
			return target, credentialUnreadable(h, err)
		}
		target.Auth = sshconn.Auth{Type: "password", Password: password}
	case "private_key":
		if h.PrivateKeyEnc == "" {
			return target, credentialMissing(h, "private key")
		}
		key, err := s.openSecret(h.ID, fieldPrivateKey, h.PrivateKeyEnc)
		if err != nil {
			s.logger.Error("decrypt host private key failed", "host_id", h.ID, "error", err)
			return target, credentialUnreadable(h, err)
		}
		passphrase := ""
		if h.PassphraseEnc != "" {
			passphrase, err = s.openSecret(h.ID, fieldPassphrase, h.PassphraseEnc)
			if err != nil {
				s.logger.Error("decrypt host passphrase failed", "host_id", h.ID, "error", err)
				return target, credentialUnreadable(h, err)
			}
		}
		target.Auth = sshconn.Auth{Type: "private_key", PrivateKey: []byte(key), Passphrase: passphrase}
	default:
		return target, &ConnectionError{
			Code:    ResultConnectionFailed,
			Message: fmt.Sprintf("host %q has an unsupported authentication type", h.Name),
		}
	}

	if h.ProxyType != "" && h.ProxyType != "none" {
		proxy := sshconn.Proxy{
			Type:     h.ProxyType,
			Host:     h.ProxyHost,
			Port:     h.ProxyPort,
			Username: h.ProxyUsername,
		}
		if h.ProxyPasswordEnc != "" {
			password, err := s.openSecret(h.ID, fieldProxyPassword, h.ProxyPasswordEnc)
			if err != nil {
				s.logger.Error("decrypt proxy password failed", "host_id", h.ID, "error", err)
				return target, credentialUnreadable(h, err)
			}
			proxy.Password = password
		}
		target.Proxy = proxy
	}

	if h.JumpHostID != nil {
		jump, err := s.store.GetHost(ctx, *h.JumpHostID)
		if errors.Is(err, hoststore.ErrNotFound) {
			return target, &ConnectionError{
				Code:    ResultConnectionFailed,
				Message: fmt.Sprintf("jump host %d no longer exists", *h.JumpHostID),
			}
		}
		if err != nil {
			s.logger.Error("load jump host failed", "error", err)
			return target, &ConnectionError{Code: ResultInternalError, Message: "Could not load the jump host configuration."}
		}
		jumpTarget, cerr := s.buildTargetForHost(ctx, jump, next, depth+1)
		if cerr != nil {
			return target, &ConnectionError{
				Code:         cerr.Code,
				Message:      fmt.Sprintf("jump host %q: %s", jump.Name, cerr.Message),
				HostKey:      cerr.HostKey,
				Expected:     cerr.Expected,
				PendingToken: cerr.PendingToken,
			}
		}
		target.Jump = &jumpTarget
	}
	return target, nil
}

// DialHost opens an authenticated SSH connection to a saved host using the
// unified path: credentials are decrypted, proxy/jump-host settings are
// applied, and every hop's host key is verified against known_hosts.
//
// Terminal, SFTP and monitoring code must use this method (or DialQuick for
// unsaved targets) instead of dialing SSH directly. The caller owns the
// returned Conn and must Close it. Failures caused by the connection itself
// are returned as *ConnectionError; a missing host is returned as *Error.
func (s *Service) DialHost(ctx context.Context, id int64) (*sshconn.Conn, error) {
	h, err := s.getHost(ctx, id)
	if err != nil {
		return nil, err
	}
	target, cerr := s.buildTargetForHost(ctx, h, map[int64]bool{}, 0)
	if cerr != nil {
		return nil, cerr
	}
	conn, err := s.dialer.Dial(ctx, target)
	if err != nil {
		return nil, s.classifyDialError(err)
	}
	return conn, nil
}

// prepareQuick validates an unsaved connection target and builds it, including
// its (saved) jump-host chain. Connection credentials are used as supplied and
// are never stored.
func (s *Service) prepareQuick(ctx context.Context, in QuickInput) (sshconn.Target, error) {
	var target sshconn.Target

	address, err := normalizeAddress(in.Address)
	if err != nil {
		return target, validationError(err.Error())
	}
	port, err := normalizePort(in.Port)
	if err != nil {
		return target, validationError(err.Error())
	}
	username, err := normalizeUsername(in.Username)
	if err != nil {
		return target, validationError(err.Error())
	}
	authType, err := normalizeAuthType(in.AuthType)
	if err != nil {
		return target, validationError(err.Error())
	}
	proxyType, proxyHost, proxyPort, proxyUsername, err := normalizeProxy(in.ProxyType, in.ProxyHost, in.ProxyPort, in.ProxyUsername)
	if err != nil {
		return target, validationError(err.Error())
	}
	if in.JumpHostID != nil && proxyType != "none" {
		return target, validationError("jump_host_id and an outbound proxy cannot both be configured on the same target")
	}

	target = sshconn.Target{Name: "quick connect", Address: address, Port: port, Username: username}
	switch authType {
	case "password":
		if in.PrivateKey != "" || in.Passphrase != "" {
			return target, validationError("a password credential must not include private_key or passphrase")
		}
		if in.Password == "" {
			return target, &QuickCredentialMissing{Validation: validationError("password is required")}
		}
		if err := validateSecret(in.Password, "password", true); err != nil {
			return target, validationError(err.Error())
		}
		target.Auth = sshconn.Auth{Type: "password", Password: in.Password}
	case "private_key":
		if in.Password != "" {
			return target, validationError("a private_key credential must not include password")
		}
		if strings.TrimSpace(in.PrivateKey) == "" {
			return target, &QuickCredentialMissing{Validation: validationError("private_key is required")}
		}
		key, err := normalizePrivateKey(in.PrivateKey)
		if err != nil {
			return target, validationError(err.Error())
		}
		if err := validateSecret(in.Passphrase, "passphrase", false); err != nil {
			return target, validationError(err.Error())
		}
		if err := validatePrivateKey(key, in.Passphrase); err != nil {
			return target, validationError(err.Error())
		}
		target.Auth = sshconn.Auth{Type: "private_key", PrivateKey: []byte(key), Passphrase: in.Passphrase}
	default:
		return target, validationError("auth_type must be password or private_key")
	}

	if proxyType != "none" {
		if err := validateSecret(in.ProxyPassword, "proxy_password", false); err != nil {
			return target, validationError(err.Error())
		}
		target.Proxy = sshconn.Proxy{Type: proxyType, Host: proxyHost, Port: proxyPort, Username: proxyUsername, Password: in.ProxyPassword}
	}

	if in.JumpHostID != nil {
		if *in.JumpHostID <= 0 {
			return target, validationError("jump_host_id must be a positive host id or null")
		}
		if err := s.validateJumpChain(ctx, in.JumpHostID, 0); err != nil {
			return target, err
		}
		jump, err := s.store.GetHost(ctx, *in.JumpHostID)
		if errors.Is(err, hoststore.ErrNotFound) {
			return target, &JumpHostMissing{Validation: validationError("jump host does not exist")}
		}
		if err != nil {
			return target, err
		}
		jumpTarget, cerr := s.buildTargetForHost(ctx, jump, map[int64]bool{}, 0)
		if cerr != nil {
			return target, &ConnectionError{
				Code:         cerr.Code,
				Message:      fmt.Sprintf("jump host %q: %s", jump.Name, cerr.Message),
				HostKey:      cerr.HostKey,
				Expected:     cerr.Expected,
				PendingToken: cerr.PendingToken,
			}
		}
		target.Jump = &jumpTarget
	}
	return target, nil
}

// QuickTarget is the normalized, validated description of an unsaved
// connection target. It carries no credentials and can be used for session
// metadata.
type QuickTarget struct {
	Address  string
	Port     int
	Username string
	AuthType string
}

// ValidateQuick validates an unsaved connection target with the same rules as
// POST /ssh/test and DialQuick and returns its normalized non-secret fields
// without dialing. Callers that go on to connect still use DialQuick so that
// the host-key and credential handling stays in one place.
func (s *Service) ValidateQuick(ctx context.Context, in QuickInput) (QuickTarget, error) {
	target, err := s.prepareQuick(ctx, in)
	if err != nil {
		return QuickTarget{}, err
	}
	return QuickTarget{
		Address:  target.Address,
		Port:     target.Port,
		Username: target.Username,
		AuthType: target.Auth.Type,
	}, nil
}

// DialQuick opens an authenticated SSH connection to an unsaved target. The
// supplied credentials are not persisted. A jump host, if referenced, is loaded
// from the saved host configuration.
func (s *Service) DialQuick(ctx context.Context, in QuickInput) (*sshconn.Conn, error) {
	target, err := s.prepareQuick(ctx, in)
	if err != nil {
		return nil, err
	}
	conn, err := s.dialer.Dial(ctx, target)
	if err != nil {
		return nil, s.classifyDialError(err)
	}
	return conn, nil
}

// classifyDialError maps connection-layer errors to stable result codes. A
// host-key mismatch never produces a pending token; an unverified key does.
func (s *Service) classifyDialError(err error) *ConnectionError {
	var hk *sshconn.HostKeyError
	if errors.As(err, &hk) {
		if hk.Unknown {
			ce := &ConnectionError{
				Code:    ResultHostKeyUnverified,
				Message: sanitizeMessage(err.Error()),
				HostKey: &hk.Observed,
			}
			token, tokenErr := s.signer.Issue(hk.Observed, s.currentTime())
			if tokenErr != nil {
				s.logger.Error("issue pending host key token failed", "error", tokenErr)
				return &ConnectionError{Code: ResultInternalError, Message: "Could not create a host key confirmation token."}
			}
			ce.PendingToken = token
			return ce
		}
		return &ConnectionError{
			Code:     ResultHostKeyMismatch,
			Message:  sanitizeMessage(err.Error()),
			HostKey:  &hk.Observed,
			Expected: hk.Expected,
		}
	}
	switch {
	case errors.Is(err, sshconn.ErrPassphraseRequired):
		return &ConnectionError{Code: ResultPassphraseRequired, Message: sanitizeMessage(err.Error())}
	case errors.Is(err, sshconn.ErrPrivateKeyInvalid):
		return &ConnectionError{Code: ResultPrivateKeyInvalid, Message: sanitizeMessage(err.Error())}
	case errors.Is(err, sshconn.ErrAuthFailed):
		return &ConnectionError{Code: ResultAuthFailed, Message: sanitizeMessage(err.Error())}
	case errors.Is(err, sshconn.ErrHostKeyLookup):
		s.logger.Error("known host lookup failed", "error", err)
		return &ConnectionError{Code: ResultInternalError, Message: "Could not check the pinned host key."}
	case errors.Is(err, context.DeadlineExceeded):
		return &ConnectionError{Code: ResultConnectionFailed, Message: "Connection timed out."}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ConnectionError{Code: ResultConnectionFailed, Message: "Connection timed out."}
	}
	if errors.Is(err, context.Canceled) {
		return &ConnectionError{Code: ResultConnectionFailed, Message: "Connection attempt was cancelled."}
	}
	return &ConnectionError{Code: ResultConnectionFailed, Message: sanitizeMessage(err.Error())}
}

func hostKeyView(info hostkey.Info, trusted bool) HostKeyView {
	return HostKeyView{
		HostKey:           info.HostKey,
		Algorithm:         info.Algorithm,
		FingerprintSHA256: info.Fingerprint,
		PublicKey:         info.PublicKey,
		Trusted:           trusted,
	}
}

func resultFromConnectionError(ce *ConnectionError) TestResult {
	r := TestResult{OK: false, Code: ce.Code, Message: sanitizeMessage(ce.Message)}
	if ce.HostKey != nil {
		v := hostKeyView(*ce.HostKey, false)
		r.HostKey = &v
	}
	if ce.Expected != nil {
		v := hostKeyView(*ce.Expected, true)
		r.Expected = &v
	}
	r.PendingToken = ce.PendingToken
	return r
}

func successResult(conn *sshconn.Conn) TestResult {
	latency := conn.Latency.Milliseconds()
	hk := hostKeyView(conn.HostKey, true)
	return TestResult{
		OK:            true,
		LatencyMS:     &latency,
		ServerVersion: conn.ServerVersion,
		HostKey:       &hk,
	}
}

// TestHost probes a saved host with a full SSH connection (the same path used
// by terminal/SFTP/monitoring), records the result as the host's last probe and
// returns it. Connection failures are reported in the result (HTTP 200,
// ok=false); only request-level problems (missing host, internal errors) are
// returned as errors.
func (s *Service) TestHost(ctx context.Context, id int64) (TestResult, error) {
	conn, err := s.DialHost(ctx, id)
	now := s.currentTime()
	if err != nil {
		var ce *ConnectionError
		if errors.As(err, &ce) {
			s.updateProbe(ctx, id, false, nil, ce.Code, now)
			return resultFromConnectionError(ce), nil
		}
		return TestResult{}, err
	}
	result := successResult(conn)
	_ = conn.Close()
	s.updateProbe(ctx, id, true, result.LatencyMS, "", now)
	return result, nil
}

// TestQuick probes an unsaved target. Nothing is written to the database
// except (indirectly) nothing at all; host keys still must be confirmed via
// the returned pending token and POST /known-hosts/trust.
func (s *Service) TestQuick(ctx context.Context, in QuickInput) (TestResult, error) {
	conn, err := s.DialQuick(ctx, in)
	if err != nil {
		var ce *ConnectionError
		if errors.As(err, &ce) {
			return resultFromConnectionError(ce), nil
		}
		return TestResult{}, err
	}
	result := successResult(conn)
	_ = conn.Close()
	return result, nil
}

func (s *Service) updateProbe(ctx context.Context, id int64, ok bool, latencyMS *int64, errorCode string, now time.Time) {
	// Persist the probe result even if the client disconnected mid-request.
	writeCtx := context.WithoutCancel(ctx)
	if err := s.store.SetHostProbe(writeCtx, id, ok, latencyMS, errorCode, now); err != nil && !errors.Is(err, hoststore.ErrNotFound) {
		s.logger.Warn("update host probe failed", "host_id", id, "error", err)
	}
}
