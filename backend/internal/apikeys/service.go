package apikeys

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
	"sync"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
)

// Key format: "dunlin_" + 43-character base64url encoding of 32 random bytes.
//
//	prefix  = "dunlin_" + first 8 characters of the encoded secret (15 chars)
//	last4   = last 4 characters of the full key
//	keyHash = hex(SHA-256(full key))
//
// The prefix is public and stored for identification and lookup; the secret
// part has 256 bits of entropy.
const (
	keyPrefix       = "dunlin_"
	keySecretBytes  = 32
	keyPrefixChars  = 8
	publicPrefixLen = len(keyPrefix) + keyPrefixChars
	last4Len        = 4
	// DefaultLastUsedThrottle is how often a key's last_used_at may be
	// written. Matches the login session touch interval.
	DefaultLastUsedThrottle = 60 * time.Second
)

// Options configures the API key service.
type Options struct {
	Store  *Store
	Audit  *audit.Service
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil.
	Now func() time.Time
	// MaxKeys bounds the number of active (non-revoked) keys. Zero means 50.
	MaxKeys int
	// LastUsedThrottle bounds how often last_used_at is persisted per key.
	// Zero means DefaultLastUsedThrottle.
	LastUsedThrottle time.Duration
}

// Service implements API key management and Bearer authentication.
type Service struct {
	store            *Store
	audit            *audit.Service
	logger           *slog.Logger
	now              func() time.Time
	maxKeys          int
	lastUsedThrottle time.Duration

	touchMu   sync.Mutex
	lastTouch map[int64]time.Time
}

// New creates the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("apikeys: store is required")
	}
	if opts.Audit == nil {
		return nil, errors.New("apikeys: audit service is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	maxKeys := opts.MaxKeys
	if maxKeys <= 0 {
		maxKeys = 50
	}
	throttle := opts.LastUsedThrottle
	if throttle <= 0 {
		throttle = DefaultLastUsedThrottle
	}
	return &Service{
		store:            opts.Store,
		audit:            opts.Audit,
		logger:           logger,
		now:              now,
		maxKeys:          maxKeys,
		lastUsedThrottle: throttle,
		lastTouch:        make(map[int64]time.Time),
	}, nil
}

func (s *Service) currentTime() time.Time { return s.now().UTC().Truncate(time.Second) }

func (s *Service) recordAudit(
	ctx context.Context, actor Actor, action, targetID string, details map[string]any,
) {
	actorID := actor.UserID
	ev := audit.Event{
		ActorUserID:   &actorID,
		ActorUsername: actor.Username,
		Action:        action,
		Outcome:       audit.OutcomeSuccess,
		IP:            actor.IP,
		UserAgent:     actor.UserAgent,
		TargetType:    "api_key",
		TargetID:      targetID,
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := s.audit.Record(ctx, ev); err != nil {
		s.logger.Error("audit write failed", "action", action, "error", err)
	}
}

// generateKey returns the full plaintext key, its public prefix, its last four
// characters and its SHA-256 hex hash.
func generateKey() (full, prefix, last4, hash string, err error) {
	secret := make([]byte, keySecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", "", "", "", fmt.Errorf("apikeys: generate key: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(secret)
	full = keyPrefix + encoded
	prefix = full[:publicPrefixLen]
	last4 = full[len(full)-last4Len:]
	hash = hashKey(full)
	return full, prefix, last4, hash, nil
}

func hashKey(full string) string {
	sum := sha256.Sum256([]byte(full))
	return hex.EncodeToString(sum[:])
}

// parseKey splits a presented Bearer token into prefix and hash. It returns
// ok=false for values that cannot be a key we issued (wrong prefix, wrong
// length, non-base64url characters).
func parseKey(token string) (prefix, hash string, ok bool) {
	if len(token) != len(keyPrefix)+43 {
		return "", "", false
	}
	if !strings.HasPrefix(token, keyPrefix) {
		return "", "", false
	}
	body := token[len(keyPrefix):]
	if _, err := base64.RawURLEncoding.DecodeString(body); err != nil {
		return "", "", false
	}
	return token[:publicPrefixLen], hashKey(token), true
}

func viewFromRecord(r Record) View {
	perms := permissionsFromList(r.Permissions)
	return View{
		ID:          r.ID,
		Name:        r.Name,
		Prefix:      r.Prefix,
		Last4:       r.Last4,
		Permissions: perms,
		CreatedAt:   r.CreatedAt,
		LastUsedAt:  r.LastUsedAt,
		RevokedAt:   r.RevokedAt,
		Revoked:     r.RevokedAt != nil,
	}
}

// Create generates a new API key. The full key is returned exactly once in
// the result and is never stored in plaintext.
func (s *Service) Create(ctx context.Context, in Input, actor Actor) (CreateResult, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return CreateResult{}, err
	}
	set, err := ParsePermissions(in.Permissions)
	if err != nil {
		return CreateResult{}, validationError(err.Error())
	}

	active, err := s.store.CountActive(ctx)
	if err != nil {
		return CreateResult{}, err
	}
	if active >= s.maxKeys {
		return CreateResult{}, newError(CodeLimitReached,
			fmt.Sprintf("At most %d active API keys are allowed; revoke one first.", s.maxKeys))
	}

	full, prefix, last4, hash, err := generateKey()
	if err != nil {
		return CreateResult{}, err
	}
	now := s.currentTime()
	rec := &Record{
		Name:        name,
		Prefix:      prefix,
		Last4:       last4,
		KeyHash:     hash,
		Permissions: set.List(),
		CreatedAt:   now,
	}
	if err := s.store.Create(ctx, rec); err != nil {
		if errors.Is(err, ErrConflict) {
			return CreateResult{}, newError(CodeNameTaken, "An active API key with that name already exists.")
		}
		return CreateResult{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionAPIKeyCreated, fmt.Sprintf("%d", rec.ID), map[string]any{
		"name":        rec.Name,
		"prefix":      rec.Prefix,
		"last4":       rec.Last4,
		"permissions": set.List(),
	})
	return CreateResult{APIKey: viewFromRecord(*rec), Key: full}, nil
}

// List returns all keys (active and revoked), newest first.
func (s *Service) List(ctx context.Context) (List, error) {
	recs, err := s.store.List(ctx)
	if err != nil {
		return List{}, err
	}
	views := make([]View, 0, len(recs))
	for _, r := range recs {
		views = append(views, viewFromRecord(r))
	}
	return List{APIKeys: views}, nil
}

// Get returns one key's metadata.
func (s *Service) Get(ctx context.Context, id int64) (View, error) {
	if id <= 0 {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	rec, err := s.store.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	if err != nil {
		return View{}, err
	}
	return viewFromRecord(*rec), nil
}

// Update replaces a key's name and permissions. A revoked key cannot be
// updated.
func (s *Service) Update(ctx context.Context, id int64, in Input, actor Actor) (View, error) {
	if id <= 0 {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	name, err := normalizeName(in.Name)
	if err != nil {
		return View{}, err
	}
	set, err := ParsePermissions(in.Permissions)
	if err != nil {
		return View{}, validationError(err.Error())
	}
	rec, err := s.store.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	if err != nil {
		return View{}, err
	}
	if rec.RevokedAt != nil {
		return View{}, newError(CodeRevoked, "A revoked API key cannot be updated.")
	}
	if err := s.store.UpdateNameAndPermissions(ctx, id, name, set); err != nil {
		switch {
		case errors.Is(err, ErrConflict):
			return View{}, newError(CodeNameTaken, "An active API key with that name already exists.")
		case errors.Is(err, ErrNotFound):
			return View{}, newError(CodeNotFound, "The requested API key was not found.")
		default:
			return View{}, err
		}
	}
	updated, err := s.store.Get(ctx, id)
	if err != nil {
		return View{}, err
	}
	details := map[string]any{
		"name":        updated.Name,
		"permissions": set.List(),
	}
	if updated.Name != rec.Name {
		details["previous_name"] = rec.Name
	}
	s.recordAudit(ctx, actor, audit.ActionAPIKeyUpdated, fmt.Sprintf("%d", id), details)
	return viewFromRecord(*updated), nil
}

// Revoke marks a key as revoked. Revoking an already revoked key is an
// idempotent success that does not write another audit entry.
func (s *Service) Revoke(ctx context.Context, id int64, actor Actor) (View, error) {
	if id <= 0 {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	rec, err := s.store.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return View{}, newError(CodeNotFound, "The requested API key was not found.")
	}
	if err != nil {
		return View{}, err
	}
	if rec.RevokedAt == nil {
		now := s.currentTime()
		if err := s.store.Revoke(ctx, id, now); err != nil {
			if errors.Is(err, ErrNotFound) {
				return View{}, newError(CodeNotFound, "The requested API key was not found.")
			}
			return View{}, err
		}
		s.recordAudit(ctx, actor, audit.ActionAPIKeyRevoked, fmt.Sprintf("%d", id), map[string]any{
			"name":   rec.Name,
			"prefix": rec.Prefix,
		})
		s.forgetTouch(id)
	}
	updated, err := s.store.Get(ctx, id)
	if err != nil {
		return View{}, err
	}
	return viewFromRecord(*updated), nil
}

// Authenticate looks up a presented API key. It returns ErrInvalidKey for a
// malformed, unknown or revoked key. On success it throttles the last_used_at
// update (at most once per LastUsedThrottle per key).
//
// The lookup narrows by public prefix and then compares SHA-256 hashes in
// constant time, so the database never needs to index the secret part.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	prefix, hash, ok := parseKey(token)
	if !ok {
		return nil, ErrInvalidKey
	}
	recs, err := s.store.FindByPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}
	var match *Record
	for i := range recs {
		if subtle.ConstantTimeCompare([]byte(recs[i].KeyHash), []byte(hash)) == 1 {
			match = &recs[i]
		}
	}
	if match == nil || match.RevokedAt != nil {
		return nil, ErrInvalidKey
	}
	s.touch(ctx, match.ID)
	return &Principal{
		KeyID:       match.ID,
		Name:        match.Name,
		Prefix:      match.Prefix,
		Last4:       match.Last4,
		Permissions: permissionsFromList(match.Permissions),
	}, nil
}

// touch updates last_used_at at most once per throttle window per key. The
// write happens with a background context so a client disconnect does not lose
// the update; failures are logged and never affect the request.
func (s *Service) touch(ctx context.Context, id int64) {
	now := s.currentTime()
	s.touchMu.Lock()
	if prev, ok := s.lastTouch[id]; ok && now.Sub(prev) < s.lastUsedThrottle {
		s.touchMu.Unlock()
		return
	}
	s.lastTouch[id] = now
	s.touchMu.Unlock()

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.store.TouchLastUsed(writeCtx, id, now); err != nil {
		s.logger.Warn("update api key last_used_at failed", "api_key_id", id, "error", err)
	}
}

func (s *Service) forgetTouch(id int64) {
	s.touchMu.Lock()
	delete(s.lastTouch, id)
	s.touchMu.Unlock()
}

// touchIntervalForTest exposes the configured throttle so tests can assert
// throttling behavior without sleeping.
func (s *Service) touchIntervalForTest() time.Duration { return s.lastUsedThrottle }

// AuthorizationError is returned by Require when the key lacks a permission.
// It carries the permission that was required so the HTTP layer can include it
// in the 403 response.
type AuthorizationError struct {
	Required string
	// Missing lists every permission the endpoint required that the key lacks.
	Missing []string
}

func (e *AuthorizationError) Error() string {
	return "api key is missing required permission: " + strings.Join(e.Missing, ", ")
}

// Require verifies that the principal has every permission in required. An
// empty required list always succeeds.
func Require(p *Principal, required ...string) error {
	if p == nil {
		return ErrInvalidKey
	}
	var missing []string
	for _, name := range required {
		if !p.Permissions.Has(name) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return &AuthorizationError{Required: missing[0], Missing: missing}
	}
	return nil
}
