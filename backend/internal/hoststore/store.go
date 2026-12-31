// Package hoststore contains SQL persistence for hosts, host groups, pinned
// SSH host keys and the encrypted credential columns of hosts.
package hoststore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("hoststore: not found")

// ErrConflict is returned when a uniqueness or state constraint is violated.
var ErrConflict = errors.New("hoststore: conflict")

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

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func nullInt(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func encodeEnv(env map[string]string) (string, error) {
	if len(env) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeEnv(raw string) (map[string]string, error) {
	if raw == "" || raw == "null" {
		return map[string]string{}, nil
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, err
	}
	if env == nil {
		env = map[string]string{}
	}
	return env, nil
}

func scanRow(row interface{ Scan(dest ...any) error }) (*Host, error) {
	var (
		h            Host
		envJSON      string
		createdSec   int64
		updatedSec   int64
		groupID      sql.NullInt64
		jumpID       sql.NullInt64
		probeAt      sql.NullInt64
		probeOK      sql.NullInt64
		probeMS      sql.NullInt64
		passwordEnc  sql.NullString
		keyEnc       sql.NullString
		passEnc      sql.NullString
		proxyPassEnc sql.NullString
	)
	if err := row.Scan(
		&h.ID, &h.Name, &groupID, &h.SortOrder, &h.Color, &h.Icon, &h.Notes,
		&h.Address, &h.Port, &h.Username, &h.Term, &envJSON, &h.AuthType,
		&passwordEnc, &keyEnc, &passEnc, &jumpID,
		&h.ProxyType, &h.ProxyHost, &h.ProxyPort, &h.ProxyUsername, &proxyPassEnc,
		&probeAt, &probeOK, &probeMS, &h.LastProbeError,
		&createdSec, &updatedSec,
	); err != nil {
		return nil, err
	}
	h.PasswordEnc = passwordEnc.String
	h.PrivateKeyEnc = keyEnc.String
	h.PassphraseEnc = passEnc.String
	h.ProxyPasswordEnc = proxyPassEnc.String
	h.GroupID = nullInt(groupID)
	h.JumpHostID = nullInt(jumpID)
	h.LastProbeAt = nullTime(probeAt)
	h.LastProbeOK = nullBool(probeOK)
	h.LastProbeLatencyMS = nullInt(probeMS)
	env, err := decodeEnv(envJSON)
	if err != nil {
		return nil, err
	}
	h.Env = env
	h.CreatedAt = fromUnix(createdSec)
	h.UpdatedAt = fromUnix(updatedSec)
	return &h, nil
}

func nullBool(v sql.NullInt64) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Int64 == 1
	return &b
}

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// DB exposes the underlying database handle (used for read-only diagnostics in
// tests and by package wiring).
func (s *Store) DB() *sql.DB { return s.db }
