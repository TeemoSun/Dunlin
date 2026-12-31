package apikeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound is returned when a key row does not exist.
var ErrNotFound = errors.New("apikeys: not found")

// ErrConflict is returned when a key name is already in use by an active key.
var ErrConflict = errors.New("apikeys: conflict")

// Record is one api_keys row. KeyHash is the SHA-256 hex digest of the full
// key; the plaintext key is never persisted.
type Record struct {
	ID          int64
	Name        string
	Prefix      string
	Last4       string
	KeyHash     string
	Permissions []string
	CreatedAt   time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
}

// Store provides data access over the api_keys table.
type Store struct {
	db *sql.DB
}

// NewStore creates a Store.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func toUnix(t time.Time) int64 { return t.UTC().Unix() }

func fromUnix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func nullTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromUnix(v.Int64)
	return &t
}

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

const selectColumns = `id, name, prefix, last4, key_hash, permissions, created_at, last_used_at, revoked_at`

func scanRecord(row interface{ Scan(dest ...any) error }) (*Record, error) {
	var (
		r          Record
		permJSON   string
		createdSec int64
		lastUsed   sql.NullInt64
		revoked    sql.NullInt64
	)
	if err := row.Scan(&r.ID, &r.Name, &r.Prefix, &r.Last4, &r.KeyHash, &permJSON,
		&createdSec, &lastUsed, &revoked); err != nil {
		return nil, err
	}
	r.Permissions = []string{}
	if permJSON != "" {
		var list []string
		if err := json.Unmarshal([]byte(permJSON), &list); err != nil {
			return nil, fmt.Errorf("apikeys: decode permissions: %w", err)
		}
		if len(list) > 0 {
			r.Permissions = list
		}
	}
	r.CreatedAt = fromUnix(createdSec)
	r.LastUsedAt = nullTime(lastUsed)
	r.RevokedAt = nullTime(revoked)
	return &r, nil
}

func encodePermissions(set PermissionSet) (string, error) {
	list := set.List()
	if list == nil {
		list = []string{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *Store) insert(ctx context.Context, r *Record) error {
	perm, err := encodePermissions(permissionsFromList(r.Permissions))
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO api_keys (name, prefix, last4, key_hash, permissions, created_at, last_used_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Name, r.Prefix, r.Last4, r.KeyHash, perm, toUnix(r.CreatedAt), timeArg(r.LastUsedAt), timeArg(r.RevokedAt),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return fmt.Errorf("apikeys: insert: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("apikeys: insert id: %w", err)
	}
	r.ID = id
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}

// Create inserts a new key record. A duplicate active name returns ErrConflict.
func (s *Store) Create(ctx context.Context, r *Record) error {
	return s.insert(ctx, r)
}

// List returns all keys, active and revoked, newest first.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+selectColumns+` FROM api_keys ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("apikeys: list: %w", err)
	}
	defer rows.Close()
	out := make([]Record, 0, 16)
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("apikeys: scan: %w", err)
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("apikeys: iterate: %w", err)
	}
	return out, nil
}

// Get returns one key by id.
func (s *Store) Get(ctx context.Context, id int64) (*Record, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+selectColumns+` FROM api_keys WHERE id = ?`, id)
	r, err := scanRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("apikeys: get: %w", err)
	}
	return r, nil
}

// FindByPrefix returns every key (active or revoked) whose public prefix
// matches. The service compares hashes in constant time to pick the right one.
func (s *Store) FindByPrefix(ctx context.Context, prefix string) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+selectColumns+` FROM api_keys WHERE prefix = ?`, prefix)
	if err != nil {
		return nil, fmt.Errorf("apikeys: find by prefix: %w", err)
	}
	defer rows.Close()
	out := make([]Record, 0, 2)
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("apikeys: scan: %w", err)
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("apikeys: iterate: %w", err)
	}
	return out, nil
}

// UpdateNameAndPermissions changes a key's name and permission set.
func (s *Store) UpdateNameAndPermissions(ctx context.Context, id int64, name string, set PermissionSet) error {
	perm, err := encodePermissions(set)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET name = ?, permissions = ? WHERE id = ?`, name, perm, id)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return fmt.Errorf("apikeys: update: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// Revoke marks a key as revoked. Revoking an already revoked key is a no-op
// that returns nil.
func (s *Store) Revoke(ctx context.Context, id int64, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, toUnix(now), id)
	if err != nil {
		return fmt.Errorf("apikeys: revoke: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		// Either the key does not exist, or it was already revoked.
		if _, gerr := s.Get(ctx, id); gerr != nil {
			return gerr
		}
	}
	return nil
}

// TouchLastUsed updates last_used_at for an active key. The caller throttles
// how often this is called.
func (s *Store) TouchLastUsed(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL`, toUnix(now), id)
	if err != nil {
		return fmt.Errorf("apikeys: touch: %w", err)
	}
	return nil
}

// CountActive returns the number of non-revoked keys.
func (s *Store) CountActive(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_keys WHERE revoked_at IS NULL`).Scan(&n); err != nil {
		return 0, fmt.Errorf("apikeys: count: %w", err)
	}
	return n, nil
}
