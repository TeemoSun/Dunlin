package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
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
	// 0001 initial, 0002 hosts, 0003 terminal sessions, 0004 monitoring,
	// 0005 API keys, 0006 quick terminal sessions.
	if migrations != 6 {
		t.Errorf("schema_migrations count = %d, want 6", migrations)
	}
	var appliedAt int64
	if err := db.QueryRowContext(ctx, `SELECT applied_at FROM schema_migrations WHERE version = 1`).Scan(&appliedAt); err != nil {
		t.Fatalf("read applied_at: %v", err)
	}
	if appliedAt != now.Unix() {
		t.Errorf("applied_at = %d, want %d", appliedAt, now.Unix())
	}

	for _, table := range []string{"users", "sessions", "mfa_challenges", "recovery_codes", "audit_logs", "hosts", "host_groups", "known_hosts", "terminal_sessions", "monitor_samples", "monitor_processes", "monitor_host_state", "api_keys"} {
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

// TestTerminalQuickMigrationShape verifies the quick-connect flag added by
// migration 0006: it must be NOT NULL with a default so existing rows read as
// saved-host sessions, and the target snapshot columns stay nullable-friendly
// (host_id NULL for quick sessions).
func TestTerminalQuickMigrationShape(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "quick.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT name, "notnull", dflt_value FROM pragma_table_info(?) WHERE name IN ('quick', 'host_id')`, "terminal_sessions")
	if err != nil {
		t.Fatalf("pragma_table_info: %v", err)
	}
	defer rows.Close()
	got := map[string]struct {
		notNull bool
		dflt    string
	}{}
	for rows.Next() {
		var name string
		var dflt sql.NullString
		var notNull int
		if err := rows.Scan(&name, &notNull, &dflt); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		got[name] = struct {
			notNull bool
			dflt    string
		}{notNull: notNull == 1, dflt: dflt.String}
	}
	if q, ok := got["quick"]; !ok || !q.notNull || q.dflt != "0" {
		t.Fatalf("terminal_sessions.quick = %+v (present %v), want NOT NULL DEFAULT 0", q, ok)
	}
	if h, ok := got["host_id"]; !ok || h.notNull {
		t.Fatalf("terminal_sessions.host_id = %+v (present %v), want nullable", h, ok)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), "  "); err == nil {
		t.Fatal("expected error")
	}
}

// TestMonitoringMigrationShape verifies the monitoring schema contracts the
// collector and read API rely on: nullable metric columns, a (host_id, ts)
// primary key on both time-series tables, and ON DELETE CASCADE from hosts
// (while known_hosts is untouched by design).
func TestMonitoringMigrationShape(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "monitoring.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	nullable := map[string]string{
		"monitor_samples": `cpu_pct, cpu_iowait_pct, cpu_cores, load1, load5, load15,
			uptime_seconds, process_count, memory_total_bytes, memory_used_bytes,
			memory_available_bytes, swap_total_bytes, swap_used_bytes,
			disk_total_bytes, disk_used_bytes, disk_read_bytes_per_second,
			disk_write_bytes_per_second, disk_read_iops, disk_write_iops,
			net_rx_bytes_per_second, net_tx_bytes_per_second,
			temp_cpu_celsius, temp_disk_celsius, sample_window_ms`,
	}
	for table, cols := range nullable {
		rows, err := db.QueryContext(ctx, `SELECT name, "notnull" FROM pragma_table_info(?)`, table)
		if err != nil {
			t.Fatalf("pragma_table_info(%s): %v", table, err)
		}
		got := map[string]bool{}
		for rows.Next() {
			var name string
			var notNull int
			if err := rows.Scan(&name, &notNull); err != nil {
				t.Fatalf("scan table_info: %v", err)
			}
			got[name] = notNull == 1
		}
		rows.Close()
		for _, col := range strings.Split(strings.ReplaceAll(cols, "\n", " "), ",") {
			col = strings.TrimSpace(col)
			if col == "" {
				continue
			}
			notNull, ok := got[col]
			if !ok {
				t.Errorf("column %s.%s is missing", table, col)
				continue
			}
			if notNull {
				t.Errorf("column %s.%s is NOT NULL; missing metrics must be storable as NULL", table, col)
			}
		}
	}

	// Primary keys are (host_id, ts) on both tables.
	for _, table := range []string{"monitor_samples", "monitor_processes"} {
		rows, err := db.QueryContext(ctx, `SELECT name, pk FROM pragma_table_info(?) ORDER BY pk`, table)
		if err != nil {
			t.Fatalf("pragma_table_info(%s): %v", table, err)
		}
		var pkCols []string
		for rows.Next() {
			var name string
			var pk int
			if err := rows.Scan(&name, &pk); err != nil {
				t.Fatalf("scan table_info: %v", err)
			}
			if pk > 0 {
				pkCols = append(pkCols, name)
			}
		}
		rows.Close()
		if len(pkCols) != 2 || pkCols[0] != "host_id" || pkCols[1] != "ts" {
			t.Errorf("%s primary key = %v, want [host_id ts]", table, pkCols)
		}
	}

	// Only the primary-key indexes exist (no redundant secondary indexes).
	for _, table := range []string{"monitor_samples", "monitor_processes"} {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_index_list(?) WHERE origin != 'pk'`, table).Scan(&n); err != nil {
			t.Fatalf("pragma_index_list(%s): %v", table, err)
		}
		if n != 0 {
			t.Errorf("%s has %d secondary indexes; the (host_id, ts) primary key should be enough", table, n)
		}
	}

	// Deleting a host cascades monitoring rows and leaves known_hosts alone.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO hosts (id, name, address, port, username, created_at, updated_at)
		VALUES (1, 'h', '192.0.2.9', 22, 'root', 0, 0);
		INSERT INTO known_hosts (host_key, algorithm, public_key, fingerprint_sha256, created_at, updated_at)
		VALUES ('192.0.2.9:22', 'ssh-ed25519', 'k', 'SHA256:fp', 0, 0);
		INSERT INTO monitor_samples (host_id, ts, cpu_pct) VALUES (1, 1000, 5);
		INSERT INTO monitor_processes (host_id, ts, processes) VALUES (1, 1000, '[]');
		INSERT INTO monitor_host_state (host_id, updated_at) VALUES (1, 1000);
		DELETE FROM hosts WHERE id = 1;`); err != nil {
		t.Fatalf("cascade setup: %v", err)
	}
	for _, table := range []string{"monitor_samples", "monitor_processes", "monitor_host_state"} {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Errorf("%s has %d rows after host delete, want 0 (ON DELETE CASCADE)", table, n)
		}
	}
	var known int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM known_hosts`).Scan(&known); err != nil {
		t.Fatalf("count known_hosts: %v", err)
	}
	if known != 1 {
		t.Errorf("known_hosts rows = %d, want 1 (deleting a host must not delete pinned keys)", known)
	}
}
