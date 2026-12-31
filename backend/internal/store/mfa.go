package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// MFAChallenge is a short-lived, single-use second-factor challenge issued
// after a correct password. Only the token hash is stored.
type MFAChallenge struct {
	ID         int64
	UserID     int64
	TokenHash  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Attempts   int
	ConsumedAt *time.Time
}

// CreateMFAChallenge inserts a new challenge.
func (s *Store) CreateMFAChallenge(ctx context.Context, userID int64, tokenHash string, createdAt, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO mfa_challenges (user_id, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?)`,
		userID, tokenHash, toUnix(createdAt), toUnix(expiresAt))
	if err != nil {
		return fmt.Errorf("store: create mfa challenge: %w", err)
	}
	return nil
}

// GetMFAChallengeByTokenHash returns the challenge for the token hash.
func (s *Store) GetMFAChallengeByTokenHash(ctx context.Context, tokenHash string) (*MFAChallenge, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, created_at, expires_at, attempts, consumed_at
		FROM mfa_challenges WHERE token_hash = ?`, tokenHash)
	var (
		c          MFAChallenge
		createdSec int64
		expiresSec int64
		consumed   sql.NullInt64
	)
	if err := row.Scan(&c.ID, &c.UserID, &c.TokenHash, &createdSec, &expiresSec, &c.Attempts, &consumed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("store: get mfa challenge: %w", err)
	}
	c.CreatedAt = fromUnix(createdSec)
	c.ExpiresAt = fromUnix(expiresSec)
	c.ConsumedAt = nullTime(consumed)
	return &c, nil
}

// IncrementMFAChallengeAttempts increments and returns the attempt counter.
func (s *Store) IncrementMFAChallengeAttempts(ctx context.Context, id int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: increment challenge attempts begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE mfa_challenges SET attempts = attempts + 1 WHERE id = ?`, id); err != nil {
		return 0, fmt.Errorf("store: increment challenge attempts: %w", err)
	}
	var attempts int
	if err := tx.QueryRowContext(ctx, `SELECT attempts FROM mfa_challenges WHERE id = ?`, id).Scan(&attempts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("store: read challenge attempts: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: increment challenge attempts commit: %w", err)
	}
	return attempts, nil
}

// ConsumeMFAChallenge marks a challenge consumed if it is still unconsumed
// and unexpired. It returns false when another request already consumed it or
// it expired.
func (s *Store) ConsumeMFAChallenge(ctx context.Context, id int64, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE mfa_challenges SET consumed_at = ?
		WHERE id = ? AND consumed_at IS NULL AND expires_at > ?`,
		toUnix(now), id, toUnix(now))
	if err != nil {
		return false, fmt.Errorf("store: consume challenge: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: consume challenge rows: %w", err)
	}
	return n > 0, nil
}

// DeleteMFAChallenge removes a challenge.
func (s *Store) DeleteMFAChallenge(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM mfa_challenges WHERE id = ?`, id); err != nil {
		return fmt.Errorf("store: delete challenge: %w", err)
	}
	return nil
}

// PurgeMFAChallenges removes expired and consumed challenges.
func (s *Store) PurgeMFAChallenges(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM mfa_challenges WHERE expires_at <= ? OR consumed_at IS NOT NULL`,
		toUnix(now))
	if err != nil {
		return 0, fmt.Errorf("store: purge challenges: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: purge challenges rows: %w", err)
	}
	return n, nil
}
