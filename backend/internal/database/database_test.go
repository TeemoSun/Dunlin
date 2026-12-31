package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrateAppliesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "nested", "dunlin.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	now := time.Unix(1700000000, 0).UTC()
	if err := Migrate(ctx, db, now); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := Migrate(ctx, db, now.Add(time.Hour)); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	var migrations int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	// 0001 initial, 0002 hosts, 0003 terminal sessions, 0005 API keys
	// (0004 is reserved for monitoring).
	if migrations != 4 {
		t.Errorf("schema_migrations count = %d, want 4", migrations)
	}
	var appliedAt int64
	if err := db.QueryRowContext(ctx, `SELECT applied_at FROM schema_migrations WHERE version = 1`).Scan(&appliedAt); err != nil {
		t.Fatalf("read applied_at: %v", err)
	}
	if appliedAt != now.Unix() {
		t.Errorf("applied_at = %d, want %d", appliedAt, now.Unix())
	}

	for _, table := range []string{"users", "sessions", "mfa_challenges", "recovery_codes", "audit_logs", "hosts", "host_groups", "known_hosts", "terminal_sessions", "api_keys"} {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Errorf("table %s not queryable: %v", table, err)
		}
	}

	// The single-administrator invariant is enforced by the schema.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash, created_at, updated_at, password_changed_at)
		VALUES (2, 'other', 'x', 0, 0, 0)`); err == nil {
		t.Error("inserting a second user with id=2 should violate the CHECK constraint")
	}

	var journal string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journal != "wal" {
		t.Errorf("journal_mode = %q, want wal", journal)
	}
	var foreignKeys int
	if err := db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), "  "); err == nil {
		t.Fatal("expected error")
	}
}
