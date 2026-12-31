package hoststore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Group is a host group (folder). Groups are purely organizational.
type Group struct {
	ID        int64
	Name      string
	SortOrder int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListGroups returns all groups ordered by sort_order then id.
func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, sort_order, created_at, updated_at FROM host_groups ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("hoststore: list groups: %w", err)
	}
	defer rows.Close()
	out := make([]Group, 0, 8)
	for rows.Next() {
		var (
			g          Group
			createdSec int64
			updatedSec int64
		)
		if err := rows.Scan(&g.ID, &g.Name, &g.SortOrder, &createdSec, &updatedSec); err != nil {
			return nil, fmt.Errorf("hoststore: scan group: %w", err)
		}
		g.CreatedAt = fromUnix(createdSec)
		g.UpdatedAt = fromUnix(updatedSec)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hoststore: iterate groups: %w", err)
	}
	return out, nil
}

// GetGroup returns the group with the given id.
func (s *Store) GetGroup(ctx context.Context, id int64) (*Group, error) {
	var (
		g          Group
		createdSec int64
		updatedSec int64
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, name, sort_order, created_at, updated_at FROM host_groups WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.SortOrder, &createdSec, &updatedSec)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("hoststore: get group: %w", err)
	}
	g.CreatedAt = fromUnix(createdSec)
	g.UpdatedAt = fromUnix(updatedSec)
	return &g, nil
}

// CreateGroup inserts a group. A duplicate name returns ErrConflict.
func (s *Store) CreateGroup(ctx context.Context, name string, sortOrder int, now time.Time) (*Group, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO host_groups (name, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(name) DO NOTHING`,
		name, sortOrder, toUnix(now), toUnix(now),
	)
	if err != nil {
		return nil, fmt.Errorf("hoststore: create group: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("hoststore: create group rows: %w", err)
	}
	if n == 0 {
		return nil, ErrConflict
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("hoststore: create group id: %w", err)
	}
	return &Group{ID: id, Name: name, SortOrder: sortOrder, CreatedAt: fromUnix(toUnix(now)), UpdatedAt: fromUnix(toUnix(now))}, nil
}

// UpdateGroup renames and/or reorders a group. It returns ErrNotFound when the
// group does not exist and ErrConflict when another group already uses name.
func (s *Store) UpdateGroup(ctx context.Context, id int64, name string, sortOrder int, now time.Time) (*Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("hoststore: update group begin: %w", err)
	}
	defer tx.Rollback()

	var otherID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM host_groups WHERE name = ? AND id <> ?`, name, id).Scan(&otherID)
	if err == nil {
		return nil, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("hoststore: check group name: %w", err)
	}
	res, err := tx.ExecContext(ctx, `UPDATE host_groups SET name = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
		name, sortOrder, toUnix(now), id)
	if err != nil {
		return nil, fmt.Errorf("hoststore: update group: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("hoststore: update group rows: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("hoststore: update group commit: %w", err)
	}
	return s.GetGroup(ctx, id)
}

// DeleteGroup removes a group and ungroups its hosts.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("hoststore: delete group begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE hosts SET group_id = NULL WHERE group_id = ?`, id); err != nil {
		return fmt.Errorf("hoststore: ungroup hosts: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM host_groups WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("hoststore: delete group: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hoststore: delete group rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("hoststore: delete group commit: %w", err)
	}
	return nil
}
