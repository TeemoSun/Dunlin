package apikeys

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/database"
)

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newServiceForTest(t *testing.T, opts Options) (*Service, *audit.Service, *testClock, string) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "apikeys-test.db")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	clock := &testClock{now: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
	if err := database.Migrate(ctx, db, clock.Now()); err != nil {
		t.Fatalf("database.Migrate: %v", err)
	}
	auditSvc := audit.New(db, clock.Now)
	opts.Store = NewStore(db)
	opts.Audit = auditSvc
	opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	opts.Now = clock.Now
	svc, err := New(opts)
	if err != nil {
		t.Fatalf("apikeys.New: %v", err)
	}
	return svc, auditSvc, clock, path
}

func adminActor() Actor {
	return Actor{UserID: 1, Username: "admin", IP: "127.0.0.1", UserAgent: "test", RequestID: "req-1"}
}

func TestParsePermissions(t *testing.T) {
	all := map[string]bool{
		PermHosts: true, PermSessions: true, PermTerminalIO: true, PermCommands: true,
		PermSFTP: true, PermMetrics: true, PermAudit: true,
	}
	set, err := ParsePermissions(all)
	if err != nil {
		t.Fatalf("ParsePermissions(all): %v", err)
	}
	if got := strings.Join(set.List(), ","); got != "hosts,sessions,terminal_io,commands,sftp,metrics,audit" {
		t.Fatalf("List() = %q", got)
	}
	if !set.Has(PermHosts) || !set.Has(PermSFTP) || !set.Has(PermMetrics) || set.Has("unknown") {
		t.Fatalf("unexpected Has results")
	}

	// A subset keeps only granted permissions.
	sub, err := ParsePermissions(map[string]bool{PermAudit: true, PermHosts: false})
	if err != nil {
		t.Fatalf("ParsePermissions(subset): %v", err)
	}
	if got := sub.List(); len(got) != 1 || got[0] != PermAudit {
		t.Fatalf("subset list = %v", got)
	}

	for name, in := range map[string]map[string]bool{
		"nil":         nil,
		"empty":       {},
		"all false":   {PermHosts: false, PermAudit: false},
		"unknown":     {PermHosts: true, "admin": true},
		"unknown new": {"Hosts": true},
	} {
		if _, err := ParsePermissions(in); err == nil {
			t.Errorf("%s: ParsePermissions succeeded, want error", name)
		}
	}
}

func TestGenerateAndParseKey(t *testing.T) {
	full, prefix, last4, hash, err := generateKey()
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	if !strings.HasPrefix(full, keyPrefix) || len(full) != len(keyPrefix)+43 {
		t.Fatalf("key format = %q len=%d", full, len(full))
	}
	if prefix != full[:publicPrefixLen] {
		t.Fatalf("prefix = %q", prefix)
	}
	if last4 != full[len(full)-4:] {
		t.Fatalf("last4 = %q", last4)
	}
	if len(hash) != 64 || hash != hashKey(full) {
		t.Fatalf("hash = %q", hash)
	}
	if strings.Contains(hash, full) {
		t.Fatal("hash contains the plaintext key")
	}
	gotPrefix, gotHash, ok := parseKey(full)
	if !ok || gotPrefix != prefix || gotHash != hash {
		t.Fatalf("parseKey = %q %q %v", gotPrefix, gotHash, ok)
	}
	for _, bad := range []string{
		"",
		"dunlin_",
		full + "x",
		"other_" + strings.Repeat("a", 43),
		"dunlin_" + strings.Repeat("!", 43),
		"dunlin_" + strings.Repeat("a", 42),
		"dunlin_" + strings.Repeat("a", 44),
	} {
		if _, _, ok := parseKey(bad); ok {
			t.Errorf("parseKey(%q) accepted an invalid key", bad)
		}
	}
	// Two generated keys differ.
	full2, _, _, _, err := generateKey()
	if err != nil {
		t.Fatalf("generateKey 2: %v", err)
	}
	if full == full2 {
		t.Fatal("generated two identical keys")
	}
}

func TestLifecycleAuditAndStorage(t *testing.T) {
	svc, auditSvc, clock, _ := newServiceForTest(t, Options{})
	ctx := context.Background()

	res, err := svc.Create(ctx, Input{
		Name:        "  agent-runner  ",
		Permissions: map[string]bool{PermHosts: true, PermCommands: true},
	}, adminActor())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	key := res.Key
	if !strings.HasPrefix(key, keyPrefix) || len(key) != len(keyPrefix)+43 {
		t.Fatalf("key = %q", key)
	}
	if res.APIKey.Name != "agent-runner" || res.APIKey.Revoked || res.APIKey.LastUsedAt != nil || res.APIKey.RevokedAt != nil {
		t.Fatalf("created view = %+v", res.APIKey)
	}
	if res.APIKey.Prefix != key[:publicPrefixLen] || res.APIKey.Last4 != key[len(key)-4:] {
		t.Fatalf("view prefix/last4 = %q/%q", res.APIKey.Prefix, res.APIKey.Last4)
	}
	if got := res.APIKey.Permissions.List(); strings.Join(got, ",") != "hosts,commands" {
		t.Fatalf("permissions = %v", got)
	}
	if got := res.APIKey.CreatedAt; !got.Equal(clock.Now()) {
		t.Fatalf("created_at = %v", got)
	}

	// The plaintext key is not persisted anywhere.
	recs, err := svc.store.FindByPrefix(ctx, res.APIKey.Prefix)
	if err != nil || len(recs) != 1 {
		t.Fatalf("FindByPrefix = %v, %v", recs, err)
	}
	if recs[0].KeyHash != hashKey(key) || strings.Contains(recs[0].KeyHash, key) {
		t.Fatalf("stored hash = %q", recs[0].KeyHash)
	}
	if recs[0].Last4 != res.APIKey.Last4 {
		t.Fatalf("stored last4 = %q", recs[0].Last4)
	}

	// Authenticate with the full key.
	p, err := svc.Authenticate(ctx, key)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if p.KeyID != res.APIKey.ID || p.Name != "agent-runner" || !p.Permissions.Hosts || p.Permissions.Audit {
		t.Fatalf("principal = %+v", p)
	}
	if err := Require(p, PermHosts, PermCommands); err != nil {
		t.Fatalf("Require allowed perms: %v", err)
	}
	var authErr *AuthorizationError
	if err := Require(p, PermHosts, PermAudit); !errors.As(err, &authErr) {
		t.Fatalf("Require(hosts,audit) error = %v", err)
	} else if authErr.Required != PermAudit || len(authErr.Missing) != 1 || authErr.Missing[0] != PermAudit {
		t.Fatalf("AuthorizationError = %+v", authErr)
	}
	if err := Require(nil, PermHosts); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Require(nil) = %v", err)
	}

	// last_used_at is updated on successful auth, then throttled.
	view, err := svc.Get(ctx, res.APIKey.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.LastUsedAt == nil || !view.LastUsedAt.Equal(clock.Now()) {
		t.Fatalf("last_used_at after first auth = %v", view.LastUsedAt)
	}
	firstUse := clock.Now()
	clock.Advance(10 * time.Second)
	if _, err := svc.Authenticate(ctx, key); err != nil {
		t.Fatalf("Authenticate 2: %v", err)
	}
	view, _ = svc.Get(ctx, res.APIKey.ID)
	if view.LastUsedAt == nil || !view.LastUsedAt.Equal(firstUse) {
		t.Fatalf("last_used_at was updated within throttle: %v", view.LastUsedAt)
	}
	if svc.touchIntervalForTest() != DefaultLastUsedThrottle {
		t.Fatalf("throttle = %v", svc.touchIntervalForTest())
	}
	clock.Advance(DefaultLastUsedThrottle)
	if _, err := svc.Authenticate(ctx, key); err != nil {
		t.Fatalf("Authenticate 3: %v", err)
	}
	view, _ = svc.Get(ctx, res.APIKey.ID)
	if view.LastUsedAt == nil || !view.LastUsedAt.Equal(clock.Now()) {
		t.Fatalf("last_used_at after throttle = %v", view.LastUsedAt)
	}

	// Listing returns metadata only, sorted newest first, and never the key.
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list.APIKeys) != 1 || list.APIKeys[0].ID != res.APIKey.ID {
		t.Fatalf("List = %+v", list)
	}

	// Duplicate active name is rejected.
	if _, err := svc.Create(ctx, Input{Name: "agent-runner", Permissions: map[string]bool{PermAudit: true}}, adminActor()); err == nil {
		t.Fatal("duplicate active name accepted")
	} else {
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeNameTaken {
			t.Fatalf("duplicate error = %v", err)
		}
	}

	// Update name and permissions.
	updated, err := svc.Update(ctx, res.APIKey.ID, Input{
		Name:        "renamed",
		Permissions: map[string]bool{PermAudit: true, PermMetrics: true},
	}, adminActor())
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != "renamed" || strings.Join(updated.Permissions.List(), ",") != "metrics,audit" {
		t.Fatalf("updated view = %+v", updated)
	}

	// The old name is reusable after the rename.
	second, err := svc.Create(ctx, Input{Name: "agent-runner", Permissions: map[string]bool{PermSessions: true, PermTerminalIO: true}}, adminActor())
	if err != nil {
		t.Fatalf("Create after rename: %v", err)
	}

	// Revoke the first key: immediately invalid; update is refused; revoking
	// again is idempotent.
	revoked, err := svc.Revoke(ctx, res.APIKey.ID, adminActor())
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if !revoked.Revoked || revoked.RevokedAt == nil || !revoked.RevokedAt.Equal(clock.Now()) {
		t.Fatalf("revoked view = %+v", revoked)
	}
	if _, err := svc.Authenticate(ctx, key); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Authenticate revoked = %v", err)
	}
	if _, err := svc.Update(ctx, res.APIKey.ID, Input{Name: "x", Permissions: map[string]bool{PermAudit: true}}, adminActor()); err == nil {
		t.Fatal("updating a revoked key succeeded")
	} else {
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeRevoked {
			t.Fatalf("update revoked error = %v", err)
		}
	}
	if _, err := svc.Revoke(ctx, res.APIKey.ID, adminActor()); err != nil {
		t.Fatalf("second Revoke: %v", err)
	}

	// A revoked key releases its name for reuse.
	third, err := svc.Create(ctx, Input{Name: "renamed", Permissions: map[string]bool{PermAudit: true}}, adminActor())
	if err != nil {
		t.Fatalf("Create reusing revoked name: %v", err)
	}
	if third.APIKey.ID == res.APIKey.ID || third.Key == key {
		t.Fatalf("reused key identity: %+v", third)
	}

	// Other invalid tokens are rejected.
	for _, bad := range []string{"", "nope", key + "x", "dunlin_" + strings.Repeat("a", 43)} {
		if _, err := svc.Authenticate(ctx, bad); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Authenticate(%q) = %v, want ErrInvalidKey", bad, err)
		}
	}

	// Audit trail: created/updated/revoked, all without any key material or
	// hash. Details are non-sensitive.
	entries, err := auditSvc.Query(ctx, audit.Filter{Limit: 100})
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	actions := map[string]int{}
	for _, e := range entries {
		actions[e.Action]++
		if e.TargetType != "api_key" {
			t.Errorf("audit target_type = %q", e.TargetType)
		}
		if e.ActorUsername != "admin" || e.ActorUserID == nil || *e.ActorUserID != 1 {
			t.Errorf("unexpected audit actor: %+v", e)
		}
		combined := string(e.Details) + e.TargetID + e.ActorUsername
		for _, secret := range []string{key, second.Key, third.Key, hashKey(key)} {
			if secret != "" && strings.Contains(combined, secret) {
				t.Errorf("audit entry contains API key material: %q", combined)
			}
		}
	}
	if actions[audit.ActionAPIKeyCreated] != 3 || actions[audit.ActionAPIKeyUpdated] != 1 || actions[audit.ActionAPIKeyRevoked] != 1 {
		t.Fatalf("audit actions = %v", actions)
	}
}

func TestCreateLimitsAndValidation(t *testing.T) {
	svc, _, _, _ := newServiceForTest(t, Options{MaxKeys: 2})
	ctx := context.Background()

	// Validation failures do not create keys.
	for name, in := range map[string]Input{
		"empty name":    {Name: "  ", Permissions: map[string]bool{PermHosts: true}},
		"too long name": {Name: strings.Repeat("a", MaxNameRunes+1), Permissions: map[string]bool{PermHosts: true}},
		"control char":  {Name: "bad\nname", Permissions: map[string]bool{PermHosts: true}},
		"nil perms":     {Name: "x", Permissions: nil},
		"empty perms":   {Name: "x", Permissions: map[string]bool{}},
		"unknown perm":  {Name: "x", Permissions: map[string]bool{"root": true}},
		"all false":     {Name: "x", Permissions: map[string]bool{PermHosts: false}},
	} {
		if _, err := svc.Create(ctx, in, adminActor()); err == nil {
			t.Errorf("%s: Create succeeded", name)
		} else {
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.Code != CodeValidation {
				t.Errorf("%s: error = %v, want validation_error", name, err)
			}
		}
	}

	// Exactly MaxKeys active keys are allowed; revoked keys free a slot.
	first, err := svc.Create(ctx, Input{Name: "k1", Permissions: map[string]bool{PermHosts: true}}, adminActor())
	if err != nil {
		t.Fatalf("Create 1: %v", err)
	}
	second, err := svc.Create(ctx, Input{Name: "k2", Permissions: map[string]bool{PermAudit: true}}, adminActor())
	if err != nil {
		t.Fatalf("Create 2: %v", err)
	}
	if _, err := svc.Create(ctx, Input{Name: "k3", Permissions: map[string]bool{PermAudit: true}}, adminActor()); err == nil {
		t.Fatal("third active key accepted beyond max")
	} else {
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeLimitReached {
			t.Fatalf("limit error = %v", err)
		}
	}
	if _, err := svc.Revoke(ctx, first.APIKey.ID, adminActor()); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if third, err := svc.Create(ctx, Input{Name: "k3", Permissions: map[string]bool{PermAudit: true}}, adminActor()); err != nil {
		t.Fatalf("Create after revoke: %v", err)
	} else if third.APIKey.Name != "k3" {
		t.Fatalf("third key = %+v", third.APIKey)
	}
	// Get/Update/Revoke on unknown or invalid ids.
	if _, err := svc.Get(ctx, 0); err == nil {
		t.Error("Get(0) succeeded")
	} else {
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeNotFound {
			t.Errorf("Get(0) error = %v", err)
		}
	}
	if _, err := svc.Get(ctx, 99999); err == nil {
		t.Error("Get(99999) succeeded")
	} else {
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeNotFound {
			t.Errorf("Get(99999) error = %v", err)
		}
	}
	if _, err := svc.Update(ctx, 99999, Input{Name: "x", Permissions: map[string]bool{PermAudit: true}}, adminActor()); err == nil {
		t.Error("Update(99999) succeeded")
	}
	if _, err := svc.Revoke(ctx, 99999, adminActor()); err == nil {
		t.Error("Revoke(99999) succeeded")
	}
	_ = second
}

func TestAuthenticateConcurrent(t *testing.T) {
	svc, _, _, _ := newServiceForTest(t, Options{})
	ctx := context.Background()
	res, err := svc.Create(ctx, Input{Name: "parallel", Permissions: map[string]bool{PermAudit: true}}, adminActor())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Authenticate(ctx, res.Key); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Authenticate: %v", err)
	}
}
