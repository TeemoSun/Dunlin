// Package store contains the SQL persistence for Dunlin's authentication
// tables: users, sessions, MFA challenges and recovery codes. The audit table
// is owned by internal/audit. All times are stored as Unix seconds (UTC).
package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("store: not found")

// ErrConflict is returned when a conditional update did not match (for
// example, because the row was changed concurrently).
var ErrConflict = errors.New("store: conflict")

// Store provides data access over a *sql.DB.
type Store struct {
	db *sql.DB
}

// New creates a Store.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func toUnix(t time.Time) int64 { return t.Unix() }

func fromUnix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func nullTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromUnix(v.Int64)
	return &t
}

func unixArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
