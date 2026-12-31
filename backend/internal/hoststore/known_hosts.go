package hoststore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// KnownHost is a pinned SSH host key for a canonical "host:port" identifier.
type KnownHost struct {
	ID                int64
	HostKey           string
	Algorithm         string
	PublicKey         string
	FingerprintSHA256 string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

const knownHostColumns = `id, host_key, algorithm, public_key, fingerprint_sha256, created_at, updated_at`

func scanKnownHost(row interface{ Scan(dest ...any) error }) (*KnownHost, error) {
	var (
		kh         KnownHost
		createdSec int64
		updatedSec int64
	)
	if err := row.Scan(&kh.ID, &kh.HostKey, &kh.Algorithm, &kh.PublicKey, &kh.FingerprintSHA256, &createdSec, &updatedSec); err != nil {
		return nil, err
	}
	kh.CreatedAt = fromUnix(createdSec)
	kh.UpdatedAt = fromUnix(updatedSec)
	return &kh, nil
}

// ListKnownHosts returns all pinned host keys ordered by host_key.
func (s *Store) ListKnownHosts(ctx context.Context) ([]KnownHost, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+knownHostColumns+` FROM known_hosts ORDER BY host_key ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("hoststore: list known hosts: %w", err)
	}
	defer rows.Close()
	out := make([]KnownHost, 0, 8)
	for rows.Next() {
		kh, err := scanKnownHost(rows)
		if err != nil {
			return nil, fmt.Errorf("hoststore: scan known host: %w", err)
		}
		out = append(out, *kh)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hoststore: iterate known hosts: %w", err)
	}
	return out, nil
}

// GetKnownHostByHostKey returns the pinned key for hostKey.
func (s *Store) GetKnownHostByHostKey(ctx context.Context, hostKey string) (*KnownHost, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+knownHostColumns+` FROM known_hosts WHERE host_key = ?`, hostKey)
	kh, err := scanKnownHost(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("hoststore: get known host: %w", err)
	}
	return kh, nil
}

// GetKnownHostByID returns the pinned key with the given id.
func (s *Store) GetKnownHostByID(ctx context.Context, id int64) (*KnownHost, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+knownHostColumns+` FROM known_hosts WHERE id = ?`, id)
	kh, err := scanKnownHost(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("hoststore: get known host by id: %w", err)
	}
	return kh, nil
}

// TrustKnownHost pins the key for hostKey.
//
//   - If no key is pinned, it inserts one and returns (host, true, nil, nil).
//   - If the same key (same fingerprint) is already pinned, it returns
//     (host, false, nil, nil).
//   - If a different key is pinned, it refuses to overwrite it and returns
//     (nil, false, existing, nil). The caller reports a host-key mismatch.
func (s *Store) TrustKnownHost(
	ctx context.Context, hostKey, algorithm, publicKey, fingerprint string, now time.Time,
) (pinned *KnownHost, created bool, conflict *KnownHost, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, nil, fmt.Errorf("hoststore: trust known host begin: %w", err)
	}
	defer tx.Rollback()

	existing, err := scanKnownHost(tx.QueryRowContext(ctx, `SELECT `+knownHostColumns+` FROM known_hosts WHERE host_key = ?`, hostKey))
	switch {
	case err == nil:
		if existing.FingerprintSHA256 == fingerprint {
			return existing, false, nil, nil
		}
		return nil, false, existing, nil
	case !errors.Is(err, sql.ErrNoRows):
		return nil, false, nil, fmt.Errorf("hoststore: read known host: %w", err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO known_hosts (host_key, algorithm, public_key, fingerprint_sha256, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		hostKey, algorithm, publicKey, fingerprint, toUnix(now), toUnix(now),
	)
	if err != nil {
		return nil, false, nil, fmt.Errorf("hoststore: insert known host: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, false, nil, fmt.Errorf("hoststore: insert known host id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, false, nil, fmt.Errorf("hoststore: trust known host commit: %w", err)
	}
	return &KnownHost{
		ID:                id,
		HostKey:           hostKey,
		Algorithm:         algorithm,
		PublicKey:         publicKey,
		FingerprintSHA256: fingerprint,
		CreatedAt:         fromUnix(toUnix(now)),
		UpdatedAt:         fromUnix(toUnix(now)),
	}, true, nil, nil
}

// DeleteKnownHost removes a pinned host key.
func (s *Store) DeleteKnownHost(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM known_hosts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("hoststore: delete known host: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: delete known host rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
