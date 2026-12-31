package hoststore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Host is one saved SSH host. Encrypted credential columns hold secretbox
// ciphertext; they must never be serialized to API responses or logs.
type Host struct {
	ID        int64
	Name      string
	GroupID   *int64
	SortOrder int
	Color     string
	Icon      string
	Notes     string

	Address  string
	Port     int
	Username string
	Term     string
	Env      map[string]string

	AuthType         string
	PasswordEnc      string
	PrivateKeyEnc    string
	PassphraseEnc    string
	JumpHostID       *int64
	ProxyType        string
	ProxyHost        string
	ProxyPort        int
	ProxyUsername    string
	ProxyPasswordEnc string

	LastProbeAt        *time.Time
	LastProbeOK        *bool
	LastProbeLatencyMS *int64
	LastProbeError     string

	CreatedAt time.Time
	UpdatedAt time.Time
}

// HostRef identifies a host that references another host as its jump host.
type HostRef struct {
	ID      int64
	Name    string
	Address string
	Port    int
}

const hostColumns = `id, name, group_id, sort_order, color, icon, notes,
	address, port, username, term, env_json, auth_type,
	password_enc, private_key_enc, passphrase_enc, jump_host_id,
	proxy_type, proxy_host, proxy_port, proxy_username, proxy_password_enc,
	last_probe_at, last_probe_ok, last_probe_latency_ms, last_probe_error,
	created_at, updated_at`

// ListHosts returns all hosts ordered by sort_order then id.
func (s *Store) ListHosts(ctx context.Context) ([]Host, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+hostColumns+` FROM hosts ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("hoststore: list hosts: %w", err)
	}
	defer rows.Close()
	out := make([]Host, 0, 16)
	for rows.Next() {
		h, err := scanRow(rows)
		if err != nil {
			return nil, fmt.Errorf("hoststore: scan host: %w", err)
		}
		out = append(out, *h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hoststore: iterate hosts: %w", err)
	}
	return out, nil
}

// GetHost returns the host with the given id.
func (s *Store) GetHost(ctx context.Context, id int64) (*Host, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+hostColumns+` FROM hosts WHERE id = ?`, id)
	h, err := scanRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("hoststore: get host: %w", err)
	}
	return h, nil
}

// CreateHost inserts a host and fills its ID and timestamps. Credentials and
// probe results start empty.
func (s *Store) CreateHost(ctx context.Context, h *Host, now time.Time) error {
	envJSON, err := encodeEnv(h.Env)
	if err != nil {
		return fmt.Errorf("hoststore: encode env: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO hosts (
			name, group_id, sort_order, color, icon, notes,
			address, port, username, term, env_json, auth_type, jump_host_id,
			proxy_type, proxy_host, proxy_port, proxy_username,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Name, h.GroupID, h.SortOrder, h.Color, h.Icon, h.Notes,
		h.Address, h.Port, h.Username, h.Term, envJSON, h.AuthType, h.JumpHostID,
		h.ProxyType, h.ProxyHost, h.ProxyPort, h.ProxyUsername,
		toUnix(now), toUnix(now),
	)
	if err != nil {
		return fmt.Errorf("hoststore: create host: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("hoststore: create host id: %w", err)
	}
	h.ID = id
	h.CreatedAt = fromUnix(toUnix(now))
	h.UpdatedAt = h.CreatedAt
	return nil
}

// UpdateHost replaces a host's configuration fields (not credentials). It
// resets the last-probe status and clears the proxy password when the proxy is
// disabled.
func (s *Store) UpdateHost(ctx context.Context, h *Host, now time.Time) error {
	envJSON, err := encodeEnv(h.Env)
	if err != nil {
		return fmt.Errorf("hoststore: encode env: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE hosts SET
			name = ?, group_id = ?, sort_order = ?, color = ?, icon = ?, notes = ?,
			address = ?, port = ?, username = ?, term = ?, env_json = ?, auth_type = ?,
			jump_host_id = ?,
			proxy_type = ?, proxy_host = ?, proxy_port = ?, proxy_username = ?,
			proxy_password_enc = CASE WHEN ? = 'none' THEN NULL ELSE proxy_password_enc END,
			last_probe_at = NULL, last_probe_ok = NULL, last_probe_latency_ms = NULL, last_probe_error = '',
			updated_at = ?
		WHERE id = ?`,
		h.Name, h.GroupID, h.SortOrder, h.Color, h.Icon, h.Notes,
		h.Address, h.Port, h.Username, h.Term, envJSON, h.AuthType,
		h.JumpHostID,
		h.ProxyType, h.ProxyHost, h.ProxyPort, h.ProxyUsername,
		h.ProxyType,
		toUnix(now), h.ID,
	)
	if err != nil {
		return fmt.Errorf("hoststore: update host: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: update host rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	h.UpdatedAt = fromUnix(toUnix(now))
	return nil
}

// DeleteHost deletes a host row (including its credential columns).
func (s *Store) DeleteHost(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM hosts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("hoststore: delete host: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: delete host rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// HostsUsingJump returns hosts that use id as their jump host.
func (s *Store) HostsUsingJump(ctx context.Context, id int64) ([]HostRef, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, address, port FROM hosts WHERE jump_host_id = ? ORDER BY id ASC`, id)
	if err != nil {
		return nil, fmt.Errorf("hoststore: hosts using jump: %w", err)
	}
	defer rows.Close()
	var out []HostRef
	for rows.Next() {
		var ref HostRef
		if err := rows.Scan(&ref.ID, &ref.Name, &ref.Address, &ref.Port); err != nil {
			return nil, fmt.Errorf("hoststore: scan jump reference: %w", err)
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hoststore: iterate jump references: %w", err)
	}
	return out, nil
}

// SetCredential replaces the SSH credential columns (and optionally the auth
// type) atomically, resets the last-probe status, and updates updated_at.
// nil pointers store SQL NULL (clearing that field).
func (s *Store) SetCredential(
	ctx context.Context, id int64, authType string,
	passwordEnc, privateKeyEnc, passphraseEnc *string, now time.Time,
) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE hosts SET
			auth_type = ?, password_enc = ?, private_key_enc = ?, passphrase_enc = ?,
			last_probe_at = NULL, last_probe_ok = NULL, last_probe_latency_ms = NULL, last_probe_error = '',
			updated_at = ?
		WHERE id = ?`,
		authType, passwordEnc, privateKeyEnc, passphraseEnc, toUnix(now), id,
	)
	if err != nil {
		return fmt.Errorf("hoststore: set credential: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: set credential rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetProxyPassword replaces (or clears, when enc is nil) the encrypted proxy
// password and resets the last-probe status.
func (s *Store) SetProxyPassword(ctx context.Context, id int64, enc *string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE hosts SET
			proxy_password_enc = ?,
			last_probe_at = NULL, last_probe_ok = NULL, last_probe_latency_ms = NULL, last_probe_error = '',
			updated_at = ?
		WHERE id = ?`,
		enc, toUnix(now), id,
	)
	if err != nil {
		return fmt.Errorf("hoststore: set proxy password: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: set proxy password rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetHostProbe stores the result of the latest connection test. It does not
// change updated_at (runtime status is not a configuration change).
func (s *Store) SetHostProbe(ctx context.Context, id int64, ok bool, latencyMS *int64, errorCode string, now time.Time) error {
	var okArg any
	if ok {
		okArg = 1
	} else {
		okArg = 0
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE hosts SET last_probe_at = ?, last_probe_ok = ?, last_probe_latency_ms = ?, last_probe_error = ?
		WHERE id = ?`,
		toUnix(now), okArg, latencyMS, errorCode, id,
	)
	if err != nil {
		return fmt.Errorf("hoststore: set host probe: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: set host probe rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
