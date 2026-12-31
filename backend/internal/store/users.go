package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// User is the single administrator account and its security state.
type User struct {
	ID                  int64
	Username            string
	PasswordHash        string
	TOTPSecret          string // AES-GCM sealed, base64; empty when not set
	TOTPEnabled         bool
	TOTPLastStep        *int64
	FailedLoginAttempts int
	FailedLoginLastAt   *time.Time
	LockedUntil         *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	PasswordChangedAt   time.Time
}

const userColumns = `id, username, password_hash, totp_secret, totp_enabled,
	totp_last_step, failed_login_attempts, failed_login_last_at, locked_until,
	created_at, updated_at, password_changed_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*User, error) {
	var (
		u            User
		totpSecret   sql.NullString
		lastStep     sql.NullInt64
		lastFailAt   sql.NullInt64
		lockedUntil  sql.NullInt64
		enabled      int
		createdSec   int64
		updatedSec   int64
		pwdChangedAt int64
	)
	if err := row.Scan(
		&u.ID, &u.Username, &u.PasswordHash, &totpSecret, &enabled,
		&lastStep, &u.FailedLoginAttempts, &lastFailAt, &lockedUntil,
		&createdSec, &updatedSec, &pwdChangedAt,
	); err != nil {
		return nil, err
	}
	u.TOTPSecret = totpSecret.String
	u.TOTPEnabled = enabled == 1
	if lastStep.Valid {
		step := lastStep.Int64
		u.TOTPLastStep = &step
	}
	u.FailedLoginLastAt = nullTime(lastFailAt)
	u.LockedUntil = nullTime(lockedUntil)
	u.CreatedAt = fromUnix(createdSec)
	u.UpdatedAt = fromUnix(updatedSec)
	u.PasswordChangedAt = fromUnix(pwdChangedAt)
	return &u, nil
}

// UserExists reports whether the administrator account has been created.
func (s *Store) UserExists(ctx context.Context) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = 1)`).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check user: %w", err)
	}
	return exists == 1, nil
}

// CreateUser inserts the administrator account. It returns false (and nil
// error) when an account already exists, which makes concurrent first-run
// setup requests safe: exactly one of them wins.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO users (
			id, username, password_hash, created_at, updated_at, password_changed_at
		) VALUES (1, ?, ?, ?, ?, ?)`,
		username, passwordHash, toUnix(now), toUnix(now), toUnix(now),
	)
	if err != nil {
		return false, fmt.Errorf("store: create user: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: create user rows: %w", err)
	}
	return n == 1, nil
}

// GetUserByUsername returns the user with the given username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: get user by username: %w", err)
	}
	return u, nil
}

// GetUserByID returns the user with the given ID.
func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: get user by id: %w", err)
	}
	return u, nil
}

// RecordLoginFailure increments the consecutive failure counter and, once
// maxAttempts is reached, sets locked_until to now+lockDuration. It returns a
// non-nil locked-until time only when this call triggered a new lock. An
// existing unexpired lock is returned unchanged.
//
// Attempts older than window are discarded before counting.
func (s *Store) RecordLoginFailure(
	ctx context.Context, userID int64, now time.Time,
	window time.Duration, maxAttempts int, lockDuration time.Duration,
) (*time.Time, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("store: record login failure begin: %w", err)
	}
	defer tx.Rollback()

	var (
		attempts int
		lastAt   sql.NullInt64
		locked   sql.NullInt64
	)
	if err := tx.QueryRowContext(ctx,
		`SELECT failed_login_attempts, failed_login_last_at, locked_until FROM users WHERE id = ?`, userID,
	).Scan(&attempts, &lastAt, &locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("store: read login failures: %w", err)
	}

	if locked.Valid && fromUnix(locked.Int64).After(now) {
		until := fromUnix(locked.Int64)
		return &until, nil
	}

	if lastAt.Valid && now.Sub(fromUnix(lastAt.Int64)) > window {
		attempts = 0
	}
	attempts++

	var (
		newLockedUntil *time.Time
		lockedArg      any
	)
	if attempts >= maxAttempts {
		until := now.Add(lockDuration).UTC()
		newLockedUntil = &until
		attempts = 0
		lockedArg = toUnix(until)
	} else {
		lockedArg = nil // clear any expired lock
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE users
		SET failed_login_attempts = ?, failed_login_last_at = ?, locked_until = ?, updated_at = ?
		WHERE id = ?`,
		attempts, toUnix(now), lockedArg, toUnix(now), userID,
	); err != nil {
		return nil, fmt.Errorf("store: record login failure: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: record login failure commit: %w", err)
	}
	return newLockedUntil, nil
}

// ResetLoginFailures clears the failure counter and any expired or active
// lock. It is called after a correct password.
func (s *Store) ResetLoginFailures(ctx context.Context, userID int64, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET failed_login_attempts = 0, failed_login_last_at = NULL, locked_until = NULL, updated_at = ?
		WHERE id = ?`, toUnix(now), userID,
	); err != nil {
		return fmt.Errorf("store: reset login failures: %w", err)
	}
	return nil
}

// ClearLoginLocks clears failure counters and locks for every user
// (effectively the single administrator). It powers DUNLIN_UNLOCK_ON_START.
func (s *Store) ClearLoginLocks(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET failed_login_attempts = 0, failed_login_last_at = NULL, locked_until = NULL
		WHERE failed_login_attempts <> 0 OR failed_login_last_at IS NOT NULL OR locked_until IS NOT NULL`)
	if err != nil {
		return 0, fmt.Errorf("store: clear login locks: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: clear login locks rows: %w", err)
	}
	return n, nil
}

// UpdatePasswordAndRevokeOthers updates the password hash and revokes every
// session except currentSessionID in one transaction. It returns the number of
// sessions revoked.
func (s *Store) UpdatePasswordAndRevokeOthers(
	ctx context.Context, userID int64, passwordHash, currentSessionID string, now time.Time,
) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: update password begin: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE users
		SET password_hash = ?, password_changed_at = ?, updated_at = ?,
		    failed_login_attempts = 0, failed_login_last_at = NULL, locked_until = NULL
		WHERE id = ?`,
		passwordHash, toUnix(now), toUnix(now), userID)
	if err != nil {
		return 0, fmt.Errorf("store: update password: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: update password rows: %w", err)
	}
	if n == 0 {
		return 0, ErrNotFound
	}

	res, err = tx.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = ?
		WHERE user_id = ? AND id <> ? AND revoked_at IS NULL`,
		toUnix(now), userID, currentSessionID)
	if err != nil {
		return 0, fmt.Errorf("store: revoke other sessions: %w", err)
	}
	revoked, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: revoke other sessions rows: %w", err)
	}
	// A password change also invalidates second-factor challenges started with
	// the old password so they cannot be completed afterwards.
	if _, err := tx.ExecContext(ctx, `DELETE FROM mfa_challenges WHERE user_id = ?`, userID); err != nil {
		return 0, fmt.Errorf("store: delete mfa challenges: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: update password commit: %w", err)
	}
	return revoked, nil
}

// SetTOTPSecret stores a new (not yet enabled) encrypted TOTP secret. It
// returns ErrConflict when TOTP is already enabled.
func (s *Store) SetTOTPSecret(ctx context.Context, userID int64, sealed string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET totp_secret = ?, totp_enabled = 0, totp_last_step = NULL, updated_at = ?
		WHERE id = ? AND totp_enabled = 0`, sealed, toUnix(now), userID)
	if err != nil {
		return fmt.Errorf("store: set totp secret: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: set totp secret rows: %w", err)
	}
	if n == 0 {
		return ErrConflict
	}
	return nil
}

// EnableTOTP atomically enables TOTP and replaces the recovery codes. It only
// succeeds when TOTP was disabled and the supplied step is newer than the last
// recorded step, which also provides replay protection for the enabling code.
func (s *Store) EnableTOTP(
	ctx context.Context, userID int64, step int64, codeHashes []string, now time.Time,
) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: enable totp begin: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE users
		SET totp_enabled = 1, totp_last_step = ?, updated_at = ?
		WHERE id = ? AND totp_enabled = 0 AND totp_secret IS NOT NULL
		  AND (totp_last_step IS NULL OR totp_last_step < ?)`,
		step, toUnix(now), userID, step)
	if err != nil {
		return false, fmt.Errorf("store: enable totp: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: enable totp rows: %w", err)
	}
	if n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return false, fmt.Errorf("store: clear recovery codes: %w", err)
	}
	for _, hash := range codeHashes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recovery_codes (user_id, code_hash, created_at) VALUES (?, ?, ?)`,
			userID, hash, toUnix(now),
		); err != nil {
			return false, fmt.Errorf("store: insert recovery code: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("store: enable totp commit: %w", err)
	}
	return true, nil
}

// DisableTOTP removes the TOTP secret, its last step and all recovery codes.
func (s *Store) DisableTOTP(ctx context.Context, userID int64, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: disable totp begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		UPDATE users
		SET totp_enabled = 0, totp_secret = NULL, totp_last_step = NULL, updated_at = ?
		WHERE id = ?`, toUnix(now), userID,
	); err != nil {
		return fmt.Errorf("store: disable totp: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("store: delete recovery codes: %w", err)
	}
	// Pending second-factor challenges must not outlive TOTP.
	if _, err := tx.ExecContext(ctx, `DELETE FROM mfa_challenges WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("store: delete mfa challenges: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: disable totp commit: %w", err)
	}
	return nil
}

// AdvanceTOTPStep records step as the last used TOTP step if it is newer than
// the stored one. It returns false when the step was already used (replay) or
// a newer step is already recorded.
func (s *Store) AdvanceTOTPStep(ctx context.Context, userID int64, step int64, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET totp_last_step = ?, updated_at = ?
		WHERE id = ? AND (totp_last_step IS NULL OR totp_last_step < ?)`,
		step, toUnix(now), userID, step)
	if err != nil {
		return false, fmt.Errorf("store: advance totp step: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: advance totp step rows: %w", err)
	}
	return n == 1, nil
}
