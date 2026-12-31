package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Session is a server-side login session. TokenHash is SHA-256 of the cookie
// token; the plaintext token is never stored.
type Session struct {
	ID         string
	UserID     int64
	TokenHash  string
	CSRFToken  string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	IP         string
	UserAgent  string
}

// CreateSession inserts a new session.
func (s *Store) CreateSession(ctx context.Context, sess Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (
			id, user_id, token_hash, csrf_token, created_at, last_seen_at, expires_at, ip, user_agent
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.TokenHash, sess.CSRFToken,
		toUnix(sess.CreatedAt), toUnix(sess.LastSeenAt), toUnix(sess.ExpiresAt),
		sess.IP, sess.UserAgent,
	)
	if err != nil {
		return fmt.Errorf("store: create session: %w", err)
	}
	return nil
}

// GetActiveSessionByTokenHash returns a session that is not revoked and has
// not expired.
func (s *Store) GetActiveSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (*Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, csrf_token, created_at, last_seen_at, expires_at, revoked_at, ip, user_agent
		FROM sessions
		WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		tokenHash, toUnix(now))
	sess, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: get session: %w", err)
	}
	return sess, nil
}

// TouchSession updates last_seen_at.
func (s *Store) TouchSession(ctx context.Context, id string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ? WHERE id = ? AND revoked_at IS NULL`,
		toUnix(now), id,
	); err != nil {
		return fmt.Errorf("store: touch session: %w", err)
	}
	return nil
}

// RevokeSession marks the user's session as revoked. It reports whether a row
// was actually revoked (false when the session did not exist, belonged to
// another user, or was already revoked).
func (s *Store) RevokeSession(ctx context.Context, userID int64, id string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = ?
		WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		toUnix(now), id, userID)
	if err != nil {
		return false, fmt.Errorf("store: revoke session: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: revoke session rows: %w", err)
	}
	return n > 0, nil
}

// ListActiveSessions returns the user's non-revoked, unexpired sessions,
// most recently used first.
func (s *Store) ListActiveSessions(ctx context.Context, userID int64, now time.Time) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, token_hash, csrf_token, created_at, last_seen_at, expires_at, revoked_at, ip, user_agent
		FROM sessions
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
		ORDER BY last_seen_at DESC, created_at DESC, id DESC`,
		userID, toUnix(now))
	if err != nil {
		return nil, fmt.Errorf("store: list sessions: %w", err)
	}
	defer rows.Close()
	out := make([]Session, 0, 8)
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan session: %w", err)
		}
		out = append(out, *sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate sessions: %w", err)
	}
	return out, nil
}

// PurgeExpiredSessions deletes expired sessions and revoked sessions. Called
// at startup and opportunistically before creating a new session.
func (s *Store) PurgeExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at <= ? OR revoked_at IS NOT NULL`,
		toUnix(now))
	if err != nil {
		return 0, fmt.Errorf("store: purge sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: purge sessions rows: %w", err)
	}
	return n, nil
}

func scanSession(row rowScanner) (*Session, error) {
	var (
		sess      Session
		created   int64
		lastSeen  int64
		expires   int64
		revokedAt sql.NullInt64
	)
	if err := row.Scan(
		&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRFToken,
		&created, &lastSeen, &expires, &revokedAt, &sess.IP, &sess.UserAgent,
	); err != nil {
		return nil, err
	}
	sess.CreatedAt = fromUnix(created)
	sess.LastSeenAt = fromUnix(lastSeen)
	sess.ExpiresAt = fromUnix(expires)
	sess.RevokedAt = nullTime(revokedAt)
	return &sess, nil
}
