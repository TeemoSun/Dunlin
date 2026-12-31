// Package termstore contains SQL persistence for terminal session metadata.
//
// The SSH connections, VT screens and replay buffers are process memory only;
// this package stores just the durable session list (id, title, host snapshot,
// size, state, end reason and timestamps). Secrets and terminal output are
// never written here.
package termstore

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Session states. Keep in sync with backend/API.md.
const (
	StateRunning   = "running"
	StateSuspended = "suspended"
	StateEnded     = "ended"
)

// ErrNotFound is returned when a session row does not exist.
var ErrNotFound = errors.New("termstore: not found")

// Record is one terminal session row. Times are UTC with second precision.
type Record struct {
	ID       string
	Title    string
	HostID   *int64
	HostName string
	Address  string
	Port     int
	Username string
	Term     string
	// Quick marks a quick-connect session that belongs to no saved host. It is
	// persisted so it can be told apart from a saved-host session whose host
	// was deleted (host_id is NULL in both cases).
	Quick      bool
	Cols       int
	Rows       int
	State      string
	EndReason  string
	AttachedAt *time.Time
	EndedAt    *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Store provides data access over a *sql.DB.
type Store struct {
	db *sql.DB
}

// New creates a Store.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func toUnix(t time.Time) int64 { return t.UTC().Unix() }

func fromUnix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return toUnix(*t)
}

const columns = `id, title, host_id, host_name, address, port, username, term,
	quick, cols, rows, state, end_reason, attached_at, ended_at, created_at, updated_at`

func scanRecord(row interface{ Scan(dest ...any) error }) (*Record, error) {
	var (
		r          Record
		hostID     sql.NullInt64
		attachedAt sql.NullInt64
		endedAt    sql.NullInt64
		quick      int
		createdAt  int64
		updatedAt  int64
	)
	if err := row.Scan(
		&r.ID, &r.Title, &hostID, &r.HostName, &r.Address, &r.Port, &r.Username,
		&r.Term, &quick, &r.Cols, &r.Rows, &r.State, &r.EndReason, &attachedAt, &endedAt,
		&createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	r.Quick = quick != 0
	if hostID.Valid {
		id := hostID.Int64
		r.HostID = &id
	}
	if attachedAt.Valid {
		t := fromUnix(attachedAt.Int64)
		r.AttachedAt = &t
	}
	if endedAt.Valid {
		t := fromUnix(endedAt.Int64)
		r.EndedAt = &t
	}
	r.CreatedAt = fromUnix(createdAt)
	r.UpdatedAt = fromUnix(updatedAt)
	return &r, nil
}

// Create inserts a new session row.
func (s *Store) Create(ctx context.Context, r *Record) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO terminal_sessions (
			id, title, host_id, host_name, address, port, username, term,
			quick, cols, rows, state, end_reason, attached_at, ended_at,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.Title, nullableID(r.HostID), r.HostName, r.Address, r.Port,
		r.Username, r.Term, boolInt(r.Quick), r.Cols, r.Rows, r.State, r.EndReason,
		timeArg(r.AttachedAt), timeArg(r.EndedAt),
		toUnix(r.CreatedAt), toUnix(r.UpdatedAt),
	)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Get returns one session row.
func (s *Store) Get(ctx context.Context, id string) (*Record, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+columns+` FROM terminal_sessions WHERE id = ?`, id)
	r, err := scanRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// List returns session rows ordered with running first, then suspended, then
// ended; within a state, newest first. An empty state returns all rows.
func (s *Store) List(ctx context.Context, state string) ([]Record, error) {
	query := `SELECT ` + columns + ` FROM terminal_sessions`
	var args []any
	if state != "" {
		query += ` WHERE state = ?`
		args = append(args, state)
	}
	query += ` ORDER BY CASE state WHEN 'running' THEN 0 WHEN 'suspended' THEN 1 ELSE 2 END,
		created_at DESC, id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Record, 0)
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// SetState updates the state, end reason, attachment timestamp and end time.
// It also bumps updated_at.
func (s *Store) SetState(ctx context.Context, id, state, endReason string, attachedAt, endedAt *time.Time, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE terminal_sessions
		SET state = ?, end_reason = ?, attached_at = ?, ended_at = ?, updated_at = ?
		WHERE id = ?`,
		state, endReason, timeArg(attachedAt), timeArg(endedAt), toUnix(now), id)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

// SetAttached updates only attached_at (and updated_at).
func (s *Store) SetAttached(ctx context.Context, id string, attachedAt *time.Time, now time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE terminal_sessions SET attached_at = ?, updated_at = ? WHERE id = ?`,
		timeArg(attachedAt), toUnix(now), id)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

// Rename changes a session title.
func (s *Store) Rename(ctx context.Context, id, title string, now time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE terminal_sessions SET title = ?, updated_at = ? WHERE id = ?`,
		title, toUnix(now), id)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

// SetSize updates a session's terminal size.
func (s *Store) SetSize(ctx context.Context, id string, cols, rows int, now time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE terminal_sessions SET cols = ?, rows = ?, updated_at = ? WHERE id = ?`,
		cols, rows, toUnix(now), id)
	if err != nil {
		return err
	}
	return requireAffected(res)
}

// Delete removes an ended session row. Callers must enforce that only ended
// sessions can be deleted; this method does so defensively.
func (s *Store) Delete(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM terminal_sessions WHERE id = ? AND state = 'ended'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MarkActiveEnded rewrites every still-active row (running or suspended) to
// ended with the given reason. It is used at startup to close out sessions
// left behind by a previous process; no session is restored after a restart.
func (s *Store) MarkActiveEnded(ctx context.Context, reason string, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE terminal_sessions
		SET state = 'ended', end_reason = ?, ended_at = ?, attached_at = NULL, updated_at = ?
		WHERE state IN ('running', 'suspended')`,
		reason, toUnix(now), toUnix(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func nullableID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func requireAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
