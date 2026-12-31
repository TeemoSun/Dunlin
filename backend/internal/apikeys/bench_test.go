package apikeys

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/database"
)

func benchKeyService(b *testing.B) (*Service, string) {
	b.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatalf("database.Open: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })
	now := func() time.Time { return time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC) }
	if err := database.Migrate(ctx, db, now()); err != nil {
		b.Fatalf("database.Migrate: %v", err)
	}
	auditSvc := audit.New(db, now)
	svc, err := New(Options{
		Store:  NewStore(db),
		Audit:  auditSvc,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    now,
	})
	if err != nil {
		b.Fatalf("apikeys.New: %v", err)
	}
	created, err := svc.Create(ctx, Input{
		Name:        "bench",
		Permissions: map[string]bool{PermHosts: true, PermSFTP: true, PermMetrics: true},
	}, Actor{UserID: 1, Username: "admin"})
	if err != nil {
		b.Fatalf("Create: %v", err)
	}
	return svc, created.Key
}

// BenchmarkAuthenticate measures a successful Bearer lookup, which happens on
// every Agent API request: prefix lookup + SHA-256 + constant-time compare.
// The last_used_at throttle means only the first call in the throttle window
// writes to SQLite; b.N iterations after that measure the read-only path.
func BenchmarkAuthenticate(b *testing.B) {
	svc, key := benchKeyService(b)
	ctx := context.Background()
	if _, err := svc.Authenticate(ctx, key); err != nil {
		b.Fatalf("warm-up Authenticate: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.Authenticate(ctx, key); err != nil {
			b.Fatalf("Authenticate: %v", err)
		}
	}
}

// BenchmarkAuthenticateThrottledTouch measures the once-per-60s path where
// last_used_at is actually written. Each iteration advances the fake clock
// past the throttle so the write happens.
func BenchmarkAuthenticateWithTouch(b *testing.B) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatalf("database.Open: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })
	clock := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	if err := database.Migrate(ctx, db, now()); err != nil {
		b.Fatalf("database.Migrate: %v", err)
	}
	svc, err := New(Options{
		Store:  NewStore(db),
		Audit:  audit.New(db, now),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    now,
	})
	if err != nil {
		b.Fatalf("apikeys.New: %v", err)
	}
	created, err := svc.Create(ctx, Input{Name: "bench", Permissions: map[string]bool{PermHosts: true}}, Actor{UserID: 1, Username: "admin"})
	if err != nil {
		b.Fatalf("Create: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clock = clock.Add(2 * time.Minute)
		if _, err := svc.Authenticate(ctx, created.Key); err != nil {
			b.Fatalf("Authenticate: %v", err)
		}
	}
}

// BenchmarkAuthenticateInvalid covers the rejection path: syntactically valid
// key that does not exist. It performs the prefix lookup and misses.
func BenchmarkAuthenticateInvalid(b *testing.B) {
	svc, _ := benchKeyService(b)
	ctx := context.Background()
	// Same prefix length as a real key but a different prefix.
	bad := "dunlin_" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.Authenticate(ctx, bad); err != ErrInvalidKey {
			b.Fatalf("Authenticate = %v, want ErrInvalidKey", err)
		}
	}
}

func BenchmarkParseKey(b *testing.B) {
	_, key := benchKeyService(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, ok := parseKey(key); !ok {
			b.Fatal("parseKey rejected a valid key")
		}
	}
}

func BenchmarkPermissionCheck(b *testing.B) {
	set := PermissionSet{Hosts: true, Sessions: true, TerminalIO: true, Commands: true, SFTP: true, Metrics: true, Audit: true}
	p := &Principal{Permissions: set}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Require(p, PermSFTP); err != nil {
			b.Fatalf("Require: %v", err)
		}
	}
}
