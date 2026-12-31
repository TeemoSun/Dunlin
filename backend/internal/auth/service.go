// Package auth implements Dunlin's authentication and account-security rules:
// first-run setup, password login, TOTP second factor with recovery codes,
// server-side sessions, password changes, login throttling and the audit
// events that accompany them.
//
// The HTTP layer is deliberately thin: all authorization decisions and
// credential checks happen here.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/secretbox"
	"github.com/teemosun/dunlin/backend/internal/store"
	"github.com/teemosun/dunlin/backend/internal/totp"
)

const (
	// TOTPIssuer is the issuer label shown in authenticator apps.
	TOTPIssuer = "Dunlin"
	totpAAD    = "dunlin:totp:v1"

	// MFAChallengeTTL and MaxMFAChallengeAttempts bound the second-step login
	// challenge.
	MFAChallengeTTL         = 5 * time.Minute
	MaxMFAChallengeAttempts = 5
	RecoveryCodeCount       = 10
	sessionTouchInterval    = 60 * time.Second
	maxUserAgentRunes       = 512
	minPasswordRunes        = 12
	maxPasswordRunes        = 256
	maxPasswordBytes        = 1024
	maxAuditUsernameRunes   = 128
)

// Meta is per-request information recorded in sessions and audit entries.
type Meta struct {
	IP        string
	UserAgent string
	RequestID string
}

// User is the public view of the administrator account.
type User struct {
	ID                int64
	Username          string
	TOTPEnabled       bool
	CreatedAt         time.Time
	PasswordChangedAt time.Time
}

// Session is a login session. Token is only populated when the session has
// just been created (setup or login); it is never persisted in plaintext.
type Session struct {
	ID         string
	UserID     int64
	Token      string
	CSRF       string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
}

// Principal is the authenticated user plus the session used for this request.
type Principal struct {
	User    User
	Session Session
}

// LoginResult is returned by Login and LoginTOTP. When MFARequired is true,
// no session exists yet; the caller must complete the flow with
// ChallengeToken. Otherwise Principal carries the new session.
type LoginResult struct {
	MFARequired        bool
	ChallengeToken     string
	ChallengeExpiresAt time.Time
	Principal          *Principal
}

// TOTPSetupResult is returned once by TOTPSetup and contains the shared
// secret. It must not be logged or persisted in plaintext.
type TOTPSetupResult struct {
	Secret          string
	ProvisioningURL string
	Issuer          string
	Account         string
}

// SessionInfo is a row of the active-sessions list.
type SessionInfo struct {
	ID         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
	Current    bool
}

// Options configures the auth service.
type Options struct {
	Store  *store.Store
	Audit  *audit.Service
	Box    *secretbox.Box
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil.
	Now func() time.Time

	Argon2             config.Argon2Params
	SessionTTL         time.Duration
	SetupToken         string
	LoginMaxAttempts   int
	LoginLockDuration  time.Duration
	LoginIPMaxFailures int
	LoginIPWindow      time.Duration
	LoginIPBlock       time.Duration
}

// Service implements authentication and account security.
type Service struct {
	store  *store.Store
	audit  *audit.Service
	box    *secretbox.Box
	logger *slog.Logger
	now    func() time.Time

	params       config.Argon2Params
	sessionTTL   time.Duration
	setupToken   string
	maxLogin     int
	lockDuration time.Duration
	limiter      *failureLimiter
	dummyHash    string
}

// New builds an auth service. It performs one Argon2id hash at startup so
// logins for a nonexistent username can run the same work as real logins
// (timing equalization).
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("auth: store is required")
	}
	if opts.Audit == nil {
		return nil, errors.New("auth: audit service is required")
	}
	if opts.Box == nil {
		return nil, errors.New("auth: secret box is required")
	}
	def := config.Default()
	params := opts.Argon2
	if params.MemoryKiB == 0 {
		params.MemoryKiB = def.Argon2.MemoryKiB
	}
	if params.Iterations == 0 {
		params.Iterations = def.Argon2.Iterations
	}
	if params.Parallelism == 0 {
		params.Parallelism = def.Argon2.Parallelism
	}
	if params.SaltLength == 0 {
		params.SaltLength = def.Argon2.SaltLength
	}
	if params.KeyLength == 0 {
		params.KeyLength = def.Argon2.KeyLength
	}
	if params.MemoryKiB > 1024*1024 || params.Iterations > 100 || params.Parallelism > 64 {
		return nil, errors.New("auth: argon2 parameters are out of range")
	}
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = def.SessionTTL
	}
	if opts.LoginMaxAttempts <= 0 {
		opts.LoginMaxAttempts = def.LoginMaxAttempts
	}
	if opts.LoginLockDuration <= 0 {
		opts.LoginLockDuration = def.LoginLockDuration
	}
	if opts.LoginIPMaxFailures <= 0 {
		opts.LoginIPMaxFailures = def.LoginIPMaxFailures
	}
	if opts.LoginIPWindow <= 0 {
		opts.LoginIPWindow = def.LoginIPWindow
	}
	if opts.LoginIPBlock <= 0 {
		opts.LoginIPBlock = def.LoginIPBlockDuration
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	dummy, err := HashPassword("dunlin-timing-equalization-dummy", params)
	if err != nil {
		return nil, fmt.Errorf("auth: prepare dummy hash: %w", err)
	}
	return &Service{
		store:        opts.Store,
		audit:        opts.Audit,
		box:          opts.Box,
		logger:       logger,
		now:          now,
		params:       params,
		sessionTTL:   opts.SessionTTL,
		setupToken:   opts.SetupToken,
		maxLogin:     opts.LoginMaxAttempts,
		lockDuration: opts.LoginLockDuration,
		limiter:      newFailureLimiter(opts.LoginIPMaxFailures, opts.LoginIPWindow, opts.LoginIPBlock),
		dummyHash:    dummy,
	}, nil
}

// currentTime returns the service clock truncated to whole seconds (UTC) so
// times returned in API responses match the second-precision values persisted
// in SQLite.
func (s *Service) currentTime() time.Time {
	return s.now().UTC().Truncate(time.Second)
}

// Initialized reports whether the administrator account exists.
func (s *Service) Initialized(ctx context.Context) (bool, error) {
	return s.store.UserExists(ctx)
}

// SetupTokenRequired reports whether first-run setup requires
// DUNLIN_SETUP_TOKEN.
func (s *Service) SetupTokenRequired() bool {
	return s.setupToken != ""
}

// Setup creates the single administrator account and signs it in. It succeeds
// only while no account exists.
func (s *Service) Setup(ctx context.Context, username, password, setupToken string, meta Meta) (*Principal, error) {
	now := s.currentTime()
	username = strings.TrimSpace(username)

	exists, err := s.store.UserExists(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newError(CodeAlreadyInitialized, "Setup has already been completed.")
	}
	if s.setupToken != "" {
		if setupToken == "" {
			s.auditEvent(ctx, nil, username, audit.ActionSetup, audit.OutcomeFailure, meta, "user", "", map[string]any{
				"reason": "setup_token_required",
			})
			return nil, newError(CodeSetupTokenRequired, "A setup token is required to initialize this instance.")
		}
		if subtle.ConstantTimeCompare([]byte(setupToken), []byte(s.setupToken)) != 1 {
			s.auditEvent(ctx, nil, username, audit.ActionSetup, audit.OutcomeFailure, meta, "user", "", map[string]any{
				"reason": "invalid_setup_token",
			})
			return nil, newError(CodeInvalidSetupToken, "The setup token is invalid.")
		}
	}
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := validateNewPassword(password); err != nil {
		return nil, err
	}
	hash, err := HashPassword(password, s.params)
	if err != nil {
		s.logger.Error("hash password failed", "error", err)
		return nil, internalError()
	}
	created, err := s.store.CreateUser(ctx, username, hash, now)
	if err != nil {
		return nil, err
	}
	if !created {
		return nil, newError(CodeAlreadyInitialized, "Setup has already been completed.")
	}
	user, err := s.store.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	p, err := s.startSession(ctx, user, now, meta)
	if err != nil {
		return nil, err
	}
	s.auditEvent(ctx, user, "", audit.ActionSetup, audit.OutcomeSuccess, meta, "user", fmt.Sprintf("%d", user.ID), nil)
	return p, nil
}

// Login verifies the username and password. When TOTP is enabled it returns
// an MFA challenge instead of a session.
func (s *Service) Login(ctx context.Context, username, password string, meta Meta) (LoginResult, error) {
	now := s.currentTime()
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return LoginResult{}, newError(CodeValidation, "Username and password are required.")
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return LoginResult{}, retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}

	failPassword := func(actor *store.User, attempted string, accountLocked bool) {
		s.limiter.recordFailure(meta.IP, now)
		details := map[string]any{"stage": "password", "reason": "invalid_credentials"}
		if accountLocked {
			details["account_locked"] = true
		}
		s.auditEvent(ctx, actor, attempted, audit.ActionLogin, audit.OutcomeFailure, meta, "", "", details)
	}

	// Over-long passwords cannot belong to a valid account (setup caps the
	// length). Still run the dummy hash to keep timing uniform.
	if len(password) > maxPasswordBytes {
		_, _ = VerifyPassword(password, s.dummyHash)
		failPassword(nil, username, false)
		return LoginResult{}, invalidCredentialsError()
	}

	user, err := s.store.GetUserByUsername(ctx, username)
	if errors.Is(err, store.ErrNotFound) {
		_, _ = VerifyPassword(password, s.dummyHash)
		failPassword(nil, username, false)
		return LoginResult{}, invalidCredentialsError()
	}
	if err != nil {
		return LoginResult{}, err
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		// Rejected without checking the password. Not counted or audited again
		// to avoid turning a lock into an audit-log amplifier.
		return LoginResult{}, retryError(user.LockedUntil.Sub(now), CodeAccountLocked, "Too many failed sign-in attempts. Try again later.")
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		s.logger.Error("stored password hash is invalid", "user_id", user.ID, "error", err)
		return LoginResult{}, internalError()
	}
	if !ok {
		lockedUntil, lockErr := s.store.RecordLoginFailure(ctx, user.ID, now, s.lockDuration, s.maxLogin, s.lockDuration)
		if lockErr != nil {
			s.logger.Error("record login failure failed", "user_id", user.ID, "error", lockErr)
		}
		failPassword(user, username, lockedUntil != nil)
		if lockedUntil != nil {
			return LoginResult{}, retryError(lockedUntil.Sub(now), CodeAccountLocked, "Too many failed sign-in attempts. Try again later.")
		}
		return LoginResult{}, invalidCredentialsError()
	}

	if err := s.store.ResetLoginFailures(ctx, user.ID, now); err != nil {
		s.logger.Error("reset login failures failed", "user_id", user.ID, "error", err)
	}

	if user.TOTPEnabled {
		token, expiresAt, err := s.createChallenge(ctx, user.ID, now)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{MFARequired: true, ChallengeToken: token, ChallengeExpiresAt: expiresAt}, nil
	}

	p, err := s.startSession(ctx, user, now, meta)
	if err != nil {
		return LoginResult{}, err
	}
	s.auditEvent(ctx, user, "", audit.ActionLogin, audit.OutcomeSuccess, meta, "session", p.Session.ID, map[string]any{
		"method": "password",
	})
	s.limiter.clear(meta.IP)
	return LoginResult{Principal: p}, nil
}

// LoginTOTP completes an MFA challenge with a TOTP code or a recovery code.
func (s *Service) LoginTOTP(ctx context.Context, challengeToken, code string, meta Meta) (LoginResult, error) {
	now := s.currentTime()
	challengeToken = strings.TrimSpace(challengeToken)
	code = strings.TrimSpace(code)
	if challengeToken == "" || code == "" {
		return LoginResult{}, newError(CodeValidation, "Challenge token and code are required.")
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return LoginResult{}, retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}

	challenge, err := s.store.GetMFAChallengeByTokenHash(ctx, hashToken(challengeToken))
	if errors.Is(err, store.ErrNotFound) {
		return LoginResult{}, challengeInvalidError()
	}
	if err != nil {
		return LoginResult{}, err
	}
	if challenge.ConsumedAt != nil || !challenge.ExpiresAt.After(now) {
		_ = s.store.DeleteMFAChallenge(ctx, challenge.ID)
		return LoginResult{}, challengeInvalidError()
	}

	user, err := s.store.GetUserByID(ctx, challenge.UserID)
	if errors.Is(err, store.ErrNotFound) {
		_ = s.store.DeleteMFAChallenge(ctx, challenge.ID)
		return LoginResult{}, challengeInvalidError()
	}
	if err != nil {
		return LoginResult{}, err
	}
	if !user.TOTPEnabled {
		_ = s.store.DeleteMFAChallenge(ctx, challenge.ID)
		return LoginResult{}, challengeInvalidError()
	}

	method, remaining, ok, err := s.verifySecondFactor(ctx, user, code, now, true)
	if err != nil {
		s.logger.Error("verify second factor failed", "user_id", user.ID, "error", err)
		return LoginResult{}, internalError()
	}
	if !ok {
		s.limiter.recordFailure(meta.IP, now)
		details := map[string]any{"stage": "mfa", "reason": "invalid_code"}
		attempts, incErr := s.store.IncrementMFAChallengeAttempts(ctx, challenge.ID)
		if incErr != nil {
			s.logger.Error("increment challenge attempts failed", "error", incErr)
		}
		exhausted := incErr == nil && attempts >= MaxMFAChallengeAttempts
		if exhausted {
			if err := s.store.DeleteMFAChallenge(ctx, challenge.ID); err != nil {
				s.logger.Error("delete challenge failed", "error", err)
			}
			details["attempts_exhausted"] = true
		}
		s.auditEvent(ctx, user, "", audit.ActionLogin, audit.OutcomeFailure, meta, "", "", details)
		if exhausted {
			return LoginResult{}, newError(CodeTooManyAttempts, "Too many incorrect codes. Sign in again.")
		}
		return LoginResult{}, newError(CodeInvalidCode, "Invalid verification code.")
	}

	consumed, err := s.store.ConsumeMFAChallenge(ctx, challenge.ID, now)
	if err != nil {
		return LoginResult{}, err
	}
	if !consumed {
		return LoginResult{}, challengeInvalidError()
	}

	p, err := s.startSession(ctx, user, now, meta)
	if err != nil {
		return LoginResult{}, err
	}
	details := map[string]any{"method": method}
	if method == "recovery_code" {
		details["recovery_codes_remaining"] = remaining
	}
	s.auditEvent(ctx, user, "", audit.ActionLogin, audit.OutcomeSuccess, meta, "session", p.Session.ID, details)
	s.limiter.clear(meta.IP)
	return LoginResult{Principal: p}, nil
}

// Authenticate resolves a session cookie token. A nil Principal with a nil
// error means the token is unknown, expired or revoked.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if token == "" || len(token) > 512 {
		return nil, nil
	}
	now := s.currentTime()
	rec, err := s.store.GetActiveSessionByTokenHash(ctx, hashToken(token), now)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user, err := s.store.GetUserByID(ctx, rec.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if now.Sub(rec.LastSeenAt) >= sessionTouchInterval {
		if err := s.store.TouchSession(ctx, rec.ID, now); err != nil {
			s.logger.Warn("touch session failed", "error", err)
		} else {
			rec.LastSeenAt = now
		}
	}
	return &Principal{
		User:    publicUser(user),
		Session: sessionFromRecord(rec),
	}, nil
}

// Logout revokes the current session and writes an audit entry.
func (s *Service) Logout(ctx context.Context, p *Principal, meta Meta) error {
	if p == nil {
		return nil
	}
	now := s.currentTime()
	if _, err := s.store.RevokeSession(ctx, p.User.ID, p.Session.ID, now); err != nil {
		return err
	}
	actorID := p.User.ID
	s.auditEventByID(ctx, &actorID, p.User.Username, audit.ActionLogout, audit.OutcomeSuccess, meta, "session", p.Session.ID, nil)
	return nil
}

// ChangePassword verifies the current password, stores the new hash and
// revokes every other session. It returns how many sessions were revoked.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, currentPassword, newPassword string, meta Meta) (int64, error) {
	now := s.currentTime()
	if currentPassword == "" {
		return 0, newError(CodeValidation, "Current password is required.")
	}
	if err := validateNewPassword(newPassword); err != nil {
		return 0, err
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return 0, retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}
	user, err := s.store.GetUserByID(ctx, p.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, newError(CodeUnauthenticated, "Authentication required.")
	}
	if err != nil {
		return 0, err
	}
	ok, err := VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil {
		s.logger.Error("stored password hash is invalid", "user_id", user.ID, "error", err)
		return 0, internalError()
	}
	if !ok {
		s.limiter.recordFailure(meta.IP, now)
		s.auditEvent(ctx, user, "", audit.ActionPasswordChange, audit.OutcomeFailure, meta, "user", fmt.Sprintf("%d", user.ID), map[string]any{
			"reason": "invalid_current_password",
		})
		return 0, newError(CodeInvalidCurrentPassword, "The current password is incorrect.")
	}
	hash, err := HashPassword(newPassword, s.params)
	if err != nil {
		s.logger.Error("hash password failed", "error", err)
		return 0, internalError()
	}
	revoked, err := s.store.UpdatePasswordAndRevokeOthers(ctx, user.ID, hash, p.Session.ID, now)
	if err != nil {
		return 0, err
	}
	s.auditEvent(ctx, user, "", audit.ActionPasswordChange, audit.OutcomeSuccess, meta, "user", fmt.Sprintf("%d", user.ID), map[string]any{
		"sessions_revoked": revoked,
	})
	s.limiter.clear(meta.IP)
	return revoked, nil
}

// ListSessions returns the active sessions for the current user.
func (s *Service) ListSessions(ctx context.Context, p *Principal) ([]SessionInfo, error) {
	now := s.currentTime()
	if _, err := s.store.PurgeExpiredSessions(ctx, now); err != nil {
		s.logger.Warn("purge sessions failed", "error", err)
	}
	recs, err := s.store.ListActiveSessions(ctx, p.User.ID, now)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(recs))
	for _, rec := range recs {
		out = append(out, SessionInfo{
			ID:         rec.ID,
			CreatedAt:  rec.CreatedAt,
			LastSeenAt: rec.LastSeenAt,
			ExpiresAt:  rec.ExpiresAt,
			IP:         rec.IP,
			UserAgent:  rec.UserAgent,
			Current:    rec.ID == p.Session.ID,
		})
	}
	return out, nil
}

// RevokeSession revokes one of the user's sessions. It reports whether the
// revoked session was the current one.
func (s *Service) RevokeSession(ctx context.Context, p *Principal, targetID string, meta Meta) (bool, error) {
	now := s.currentTime()
	if targetID == "" {
		return false, newError(CodeNotFound, "The requested resource was not found.")
	}
	revoked, err := s.store.RevokeSession(ctx, p.User.ID, targetID, now)
	if err != nil {
		return false, err
	}
	if !revoked {
		return false, newError(CodeNotFound, "The requested resource was not found.")
	}
	current := targetID == p.Session.ID
	actorID := p.User.ID
	s.auditEventByID(ctx, &actorID, p.User.Username, audit.ActionSessionRevoked, audit.OutcomeSuccess, meta, "session", targetID, map[string]any{
		"current": current,
	})
	return current, nil
}

// TOTPSetup generates and stores a new (pending) TOTP secret. The secret is
// returned in the result exactly once and is stored encrypted. TOTP is not
// enabled until TOTPEnable succeeds.
func (s *Service) TOTPSetup(ctx context.Context, p *Principal, password string, meta Meta) (TOTPSetupResult, error) {
	now := s.currentTime()
	if password == "" {
		return TOTPSetupResult{}, newError(CodeValidation, "Password is required.")
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return TOTPSetupResult{}, retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}
	user, err := s.store.GetUserByID(ctx, p.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return TOTPSetupResult{}, newError(CodeUnauthenticated, "Authentication required.")
	}
	if err != nil {
		return TOTPSetupResult{}, err
	}
	target := fmt.Sprintf("%d", user.ID)
	if user.TOTPEnabled {
		return TOTPSetupResult{}, newError(CodeTOTPAlreadyEnabled, "Two-factor authentication is already enabled.")
	}
	if err := s.verifyPasswordForAction(ctx, user, password, meta, audit.ActionTOTPSetup, target); err != nil {
		return TOTPSetupResult{}, err
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		s.logger.Error("generate totp secret failed", "error", err)
		return TOTPSetupResult{}, internalError()
	}
	// Seal the raw HMAC key (not the base32 text) so checkTOTP can pass the
	// decrypted bytes straight to totp.Validate.
	rawSecret, err := totp.DecodeSecret(secret)
	if err != nil {
		s.logger.Error("decode generated totp secret failed", "error", err)
		return TOTPSetupResult{}, internalError()
	}
	sealed, err := s.box.Seal(rawSecret, []byte(totpAAD))
	if err != nil {
		s.logger.Error("seal totp secret failed", "error", err)
		return TOTPSetupResult{}, internalError()
	}
	if err := s.store.SetTOTPSecret(ctx, user.ID, sealed, now); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return TOTPSetupResult{}, newError(CodeTOTPAlreadyEnabled, "Two-factor authentication is already enabled.")
		}
		return TOTPSetupResult{}, err
	}
	s.auditEvent(ctx, user, "", audit.ActionTOTPSetup, audit.OutcomeSuccess, meta, "user", target, nil)
	return TOTPSetupResult{
		Secret:          secret,
		ProvisioningURL: totp.ProvisioningURL(TOTPIssuer, user.Username, secret),
		Issuer:          TOTPIssuer,
		Account:         user.Username,
	}, nil
}

// TOTPEnable verifies a code against the pending secret, enables TOTP and
// returns the one-time recovery codes. Only TOTP codes are accepted here.
func (s *Service) TOTPEnable(ctx context.Context, p *Principal, password, code string, meta Meta) ([]string, error) {
	now := s.currentTime()
	code = strings.TrimSpace(code)
	if password == "" || code == "" {
		return nil, newError(CodeValidation, "Password and verification code are required.")
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return nil, retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}
	user, err := s.store.GetUserByID(ctx, p.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, newError(CodeUnauthenticated, "Authentication required.")
	}
	if err != nil {
		return nil, err
	}
	target := fmt.Sprintf("%d", user.ID)
	if user.TOTPEnabled {
		return nil, newError(CodeTOTPAlreadyEnabled, "Two-factor authentication is already enabled.")
	}
	if user.TOTPSecret == "" {
		return nil, newError(CodeTOTPNotSetup, "Two-factor authentication setup has not been started.")
	}
	if err := s.verifyPasswordForAction(ctx, user, password, meta, audit.ActionTOTPEnable, target); err != nil {
		return nil, err
	}
	if !isTOTPCode(code) {
		return nil, s.failSecondFactor(ctx, user, meta, audit.ActionTOTPEnable, target, now)
	}
	step, ok, err := s.checkTOTP(user, code, now)
	if err != nil {
		s.logger.Error("verify totp code failed", "user_id", user.ID, "error", err)
		return nil, internalError()
	}
	if !ok {
		return nil, s.failSecondFactor(ctx, user, meta, audit.ActionTOTPEnable, target, now)
	}
	codes, hashes, err := generateRecoveryCodes()
	if err != nil {
		s.logger.Error("generate recovery codes failed", "error", err)
		return nil, internalError()
	}
	enabled, err := s.store.EnableTOTP(ctx, user.ID, step, hashes, now)
	if err != nil {
		return nil, err
	}
	if !enabled {
		// A concurrent request enabled TOTP first or the code was replayed.
		return nil, s.failSecondFactor(ctx, user, meta, audit.ActionTOTPEnable, target, now)
	}
	s.auditEvent(ctx, user, "", audit.ActionTOTPEnable, audit.OutcomeSuccess, meta, "user", target, map[string]any{
		"recovery_codes_generated": len(codes),
	})
	s.limiter.clear(meta.IP)
	return codes, nil
}

// TOTPDisable verifies the password and a TOTP or recovery code, then removes
// TOTP and all recovery codes.
func (s *Service) TOTPDisable(ctx context.Context, p *Principal, password, code string, meta Meta) error {
	now := s.currentTime()
	code = strings.TrimSpace(code)
	if password == "" || code == "" {
		return newError(CodeValidation, "Password and verification code are required.")
	}
	if until, blocked := s.limiter.blocked(meta.IP, now); blocked {
		return retryError(until.Sub(now), CodeRateLimited, "Too many failed sign-in attempts. Try again later.")
	}
	user, err := s.store.GetUserByID(ctx, p.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return newError(CodeUnauthenticated, "Authentication required.")
	}
	if err != nil {
		return err
	}
	target := fmt.Sprintf("%d", user.ID)
	if !user.TOTPEnabled {
		return newError(CodeTOTPNotEnabled, "Two-factor authentication is not enabled.")
	}
	if err := s.verifyPasswordForAction(ctx, user, password, meta, audit.ActionTOTPDisable, target); err != nil {
		return err
	}
	method, _, ok, err := s.verifySecondFactor(ctx, user, code, now, false)
	if err != nil {
		s.logger.Error("verify second factor failed", "user_id", user.ID, "error", err)
		return internalError()
	}
	if !ok {
		return s.failSecondFactor(ctx, user, meta, audit.ActionTOTPDisable, target, now)
	}
	if err := s.store.DisableTOTP(ctx, user.ID, now); err != nil {
		return err
	}
	s.auditEvent(ctx, user, "", audit.ActionTOTPDisable, audit.OutcomeSuccess, meta, "user", target, map[string]any{
		"method": method,
	})
	s.limiter.clear(meta.IP)
	return nil
}

// verifyPasswordForAction checks the current password for a sensitive
// authenticated action and records failures in the audit log.
func (s *Service) verifyPasswordForAction(
	ctx context.Context, user *store.User, password string, meta Meta, action, target string,
) error {
	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		s.logger.Error("stored password hash is invalid", "user_id", user.ID, "error", err)
		return internalError()
	}
	if !ok {
		s.limiter.recordFailure(meta.IP, s.now())
		s.auditEvent(ctx, user, "", action, audit.OutcomeFailure, meta, "user", target, map[string]any{
			"reason": "invalid_password",
		})
		return newError(CodeInvalidCurrentPassword, "The current password is incorrect.")
	}
	return nil
}

func (s *Service) failSecondFactor(
	ctx context.Context, user *store.User, meta Meta, action, target string, now time.Time,
) error {
	s.limiter.recordFailure(meta.IP, now)
	s.auditEvent(ctx, user, "", action, audit.OutcomeFailure, meta, "user", target, map[string]any{
		"reason": "invalid_code",
	})
	return newError(CodeInvalidCode, "Invalid verification code.")
}

// checkTOTP decrypts the stored secret and validates a TOTP code without
// recording the matched step. The caller decides how to persist the step.
func (s *Service) checkTOTP(user *store.User, code string, now time.Time) (int64, bool, error) {
	if user.TOTPSecret == "" {
		return 0, false, nil
	}
	secret, err := s.box.Open(user.TOTPSecret, []byte(totpAAD))
	if err != nil {
		return 0, false, fmt.Errorf("decrypt totp secret: %w", err)
	}
	minStep := int64(-1)
	if user.TOTPLastStep != nil {
		minStep = *user.TOTPLastStep
	}
	step, ok := totp.Validate(secret, code, now, minStep)
	return step, ok, nil
}

// verifySecondFactor accepts either a 6-digit TOTP code or a recovery code.
// For TOTP, when advanceStep is true the matched step is recorded atomically
// (replay protection); when false the code is only checked. Recovery codes
// are always consumed on success. remaining is the number of unused recovery
// codes after a recovery-code login.
func (s *Service) verifySecondFactor(
	ctx context.Context, user *store.User, code string, now time.Time, advanceStep bool,
) (method string, remaining int, ok bool, err error) {
	trimmed := strings.TrimSpace(code)
	if isTOTPCode(trimmed) {
		step, valid, err := s.checkTOTP(user, trimmed, now)
		if err != nil || !valid {
			return "", 0, false, err
		}
		if advanceStep {
			advanced, err := s.store.AdvanceTOTPStep(ctx, user.ID, step, now)
			if err != nil {
				return "", 0, false, err
			}
			if !advanced {
				return "", 0, false, nil
			}
		}
		return "totp", 0, true, nil
	}
	normalized := normalizeRecoveryCode(trimmed)
	if normalized == "" {
		return "", 0, false, nil
	}
	used, err := s.store.UseRecoveryCode(ctx, user.ID, hashRecoveryCode(normalized), now)
	if err != nil {
		return "", 0, false, err
	}
	if !used {
		return "", 0, false, nil
	}
	remaining, err = s.store.CountUnusedRecoveryCodes(ctx, user.ID)
	if err != nil {
		s.logger.Warn("count recovery codes failed", "error", err)
		remaining = 0
	}
	return "recovery_code", remaining, true, nil
}

func (s *Service) createChallenge(ctx context.Context, userID int64, now time.Time) (string, time.Time, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := now.Add(MFAChallengeTTL).UTC()
	if err := s.store.CreateMFAChallenge(ctx, userID, hashToken(token), now, expiresAt); err != nil {
		return "", time.Time{}, err
	}
	if _, err := s.store.PurgeMFAChallenges(ctx, now); err != nil {
		s.logger.Warn("purge mfa challenges failed", "error", err)
	}
	return token, expiresAt, nil
}

func (s *Service) startSession(ctx context.Context, user *store.User, now time.Time, meta Meta) (*Principal, error) {
	token, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	id, err := randomID(16)
	if err != nil {
		return nil, err
	}
	csrf, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	expiresAt := now.Add(s.sessionTTL).UTC()
	rec := store.Session{
		ID:         id,
		UserID:     user.ID,
		TokenHash:  hashToken(token),
		CSRFToken:  csrf,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  expiresAt,
		IP:         truncateRunes(meta.IP, 64),
		UserAgent:  truncateRunes(meta.UserAgent, maxUserAgentRunes),
	}
	if err := s.store.CreateSession(ctx, rec); err != nil {
		return nil, err
	}
	if _, err := s.store.PurgeExpiredSessions(ctx, now); err != nil {
		s.logger.Warn("purge sessions failed", "error", err)
	}
	return &Principal{
		User: publicUser(user),
		Session: Session{
			ID:         id,
			UserID:     user.ID,
			Token:      token,
			CSRF:       csrf,
			CreatedAt:  now,
			LastSeenAt: now,
			ExpiresAt:  expiresAt,
			IP:         rec.IP,
			UserAgent:  rec.UserAgent,
		},
	}, nil
}

// auditEvent writes one audit entry. Audit write failures are logged and the
// request continues.
func (s *Service) auditEvent(
	ctx context.Context, actor *store.User, attemptedUsername, action, outcome string, meta Meta,
	targetType, targetID string, details map[string]any,
) {
	if actor != nil {
		id := actor.ID
		s.auditEventByID(ctx, &id, actor.Username, action, outcome, meta, targetType, targetID, details)
		return
	}
	s.auditEventByID(ctx, nil, attemptedUsername, action, outcome, meta, targetType, targetID, details)
}

// auditEventByID writes one audit entry for an actor identified only by id and
// username (used by logout and session revocation, which operate on the
// principal rather than a freshly loaded user record).
func (s *Service) auditEventByID(
	ctx context.Context, actorUserID *int64, actorUsername, action, outcome string, meta Meta,
	targetType, targetID string, details map[string]any,
) {
	ev := audit.Event{
		ActorUserID:   actorUserID,
		ActorUsername: truncateRunes(actorUsername, maxAuditUsernameRunes),
		Action:        action,
		Outcome:       outcome,
		IP:            meta.IP,
		UserAgent:     meta.UserAgent,
		TargetType:    targetType,
		TargetID:      targetID,
		Details:       details,
		RequestID:     meta.RequestID,
	}
	if err := s.audit.Record(ctx, ev); err != nil {
		s.logger.Error("audit write failed", "error", err, "action", action)
	}
}

func publicUser(u *store.User) User {
	return User{
		ID:                u.ID,
		Username:          u.Username,
		TOTPEnabled:       u.TOTPEnabled,
		CreatedAt:         u.CreatedAt,
		PasswordChangedAt: u.PasswordChangedAt,
	}
}

func sessionFromRecord(rec *store.Session) Session {
	return Session{
		ID:         rec.ID,
		UserID:     rec.UserID,
		CSRF:       rec.CSRFToken,
		CreatedAt:  rec.CreatedAt,
		LastSeenAt: rec.LastSeenAt,
		ExpiresAt:  rec.ExpiresAt,
		IP:         rec.IP,
		UserAgent:  rec.UserAgent,
	}
}

func challengeInvalidError() *Error {
	return newError(CodeMFAChallengeInvalid, "The sign-in attempt has expired or is invalid. Sign in again.")
}

func validateUsername(username string) error {
	n := utf8.RuneCountInString(username)
	if n < 3 || n > 32 {
		return newError(CodeValidation, "Username must be 3 to 32 characters long.")
	}
	for _, r := range username {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
		default:
			return newError(CodeValidation, "Username may contain only letters, digits, '.', '_' and '-'.")
		}
	}
	return nil
}

func validateNewPassword(password string) error {
	if len(password) > maxPasswordBytes || utf8.RuneCountInString(password) > maxPasswordRunes {
		return newError(CodeValidation, fmt.Sprintf("Password must be %d to %d characters long.", minPasswordRunes, maxPasswordRunes))
	}
	if utf8.RuneCountInString(password) < minPasswordRunes {
		return newError(CodeValidation, fmt.Sprintf("Password must be %d to %d characters long.", minPasswordRunes, maxPasswordRunes))
	}
	return nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomID(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: generate random id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func truncateRunes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}
