package metricstore

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// PruneResult summarizes a retention cleanup pass.
type PruneResult struct {
	// SamplesDeleted and ProcessesDeleted count rows removed from
	// monitor_samples and monitor_processes respectively.
	SamplesDeleted   int64
	ProcessesDeleted int64
	// HostsTouched is the number of hosts that had at least one row removed.
	HostsTouched int
}

// Prune deletes samples and process snapshots older than cutoff in bounded
// batches, one host at a time so that each DELETE uses the (host_id, ts)
// primary key and holds the SQLite write lock only briefly. Both tables are
// pruned in the same pass (they share the retention period). It is safe to
// call on every cleanup tick and after a restart.
func (s *Store) Prune(ctx context.Context, cutoff time.Time, batchSize int) (PruneResult, error) {
	if batchSize <= 0 {
		batchSize = 500
	}
	cutoffMS := toUnixMilli(cutoff)
	var res PruneResult

	ids, err := s.hostsWithData(ctx)
	if err != nil {
		return res, err
	}
	for _, hostID := range ids {
		hostTouched := false
		for {
			n, err := s.pruneHostBatch(ctx, hostID, cutoffMS, batchSize)
			if err != nil {
				return res, err
			}
			if n.samples == 0 && n.processes == 0 {
				break
			}
			res.SamplesDeleted += n.samples
			res.ProcessesDeleted += n.processes
			hostTouched = true
		}
		if hostTouched {
			res.HostsTouched++
		}
	}
	return res, nil
}

type pruneCounts struct {
	samples   int64
	processes int64
}

func (s *Store) hostsWithData(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT host_id FROM monitor_samples
		UNION
		SELECT host_id FROM monitor_processes
		ORDER BY host_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("metricstore: list hosts with monitoring data: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("metricstore: scan monitoring host id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metricstore: iterate monitoring host ids: %w", err)
	}
	return ids, nil
}

// pruneHostBatch removes at most batchSize expired samples and the matching
// process rows in one transaction.
func (s *Store) pruneHostBatch(ctx context.Context, hostID, cutoffMS int64, batchSize int) (pruneCounts, error) {
	var out pruneCounts
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("metricstore: begin prune tx: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT ts FROM monitor_samples
		WHERE host_id = ? AND ts < ?
		ORDER BY ts ASC
		LIMIT ?`, hostID, cutoffMS, batchSize)
	if err != nil {
		return out, fmt.Errorf("metricstore: select expired samples: %w", err)
	}
	var expired []int64
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			rows.Close()
			return out, fmt.Errorf("metricstore: scan expired sample: %w", err)
		}
		expired = append(expired, ts)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, fmt.Errorf("metricstore: iterate expired samples: %w", err)
	}
	rows.Close()
	if len(expired) == 0 {
		return out, nil
	}

	// Delete per row in small chunks rather than via IN (...) so a single
	// statement stays small even when batchSize is large. Each DELETE uses the
	// (host_id, ts) primary key.
	for _, ts := range expired {
		r, err := tx.ExecContext(ctx, `DELETE FROM monitor_samples WHERE host_id = ? AND ts = ?`, hostID, ts)
		if err != nil {
			return out, fmt.Errorf("metricstore: delete sample: %w", err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return out, fmt.Errorf("metricstore: delete sample rows: %w", err)
		}
		out.samples += n
		r, err = tx.ExecContext(ctx, `DELETE FROM monitor_processes WHERE host_id = ? AND ts = ?`, hostID, ts)
		if err != nil {
			return out, fmt.Errorf("metricstore: delete processes: %w", err)
		}
		n, err = r.RowsAffected()
		if err != nil {
			return out, fmt.Errorf("metricstore: delete processes rows: %w", err)
		}
		out.processes += n
	}
	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("metricstore: commit prune tx: %w", err)
	}
	return out, nil
}

// Stats reports stored row counts and the oldest/newest sample timestamps.
// It is used by tests and by the status endpoint's diagnostics.
type Stats struct {
	Samples      int64
	Processes    int64
	OldestSample *time.Time
	NewestSample *time.Time
}

// Stats returns aggregate storage statistics.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	var oldest, newest sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM monitor_samples),
			(SELECT COUNT(*) FROM monitor_processes),
			(SELECT MIN(ts) FROM monitor_samples),
			(SELECT MAX(ts) FROM monitor_samples)`).Scan(&st.Samples, &st.Processes, &oldest, &newest); err != nil {
		return st, fmt.Errorf("metricstore: stats: %w", err)
	}
	st.OldestSample = nullTime(oldest)
	st.NewestSample = nullTime(newest)
	return st, nil
}
