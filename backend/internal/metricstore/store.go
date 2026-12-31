// Package metricstore contains SQL persistence for host monitoring: periodic
// base-metric samples, Top-N process snapshots (one compact JSON row per
// sample, same retention as the samples) and the last collection outcome of
// each saved host.
//
// Timestamps are Unix milliseconds UTC. Every metric column is nullable: a
// value the target could not provide is stored as SQL NULL and is never
// fabricated as 0.
package metricstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("metricstore: not found")

// Sample is one base-metric sample. All metric fields are optional; nil means
// the metric was unavailable on the target and is stored/returned as NULL.
type Sample struct {
	HostID int64
	Ts     time.Time

	CPUPct       *float64
	CPUIowaitPct *float64
	CPUCores     *int64
	Load1        *float64
	Load5        *float64
	Load15       *float64

	UptimeSeconds *int64
	ProcessCount  *int64

	MemoryTotalBytes     *int64
	MemoryUsedBytes      *int64
	MemoryAvailableBytes *int64
	SwapTotalBytes       *int64
	SwapUsedBytes        *int64

	DiskTotalBytes          *int64
	DiskUsedBytes           *int64
	DiskReadBytesPerSecond  *float64
	DiskWriteBytesPerSecond *float64
	DiskReadIOPS            *float64
	DiskWriteIOPS           *float64

	NetRxBytesPerSecond *float64
	NetTxBytesPerSecond *float64

	TempCPUCelsius  *float64
	TempDiskCelsius *float64

	SampleWindowMS *int64
}

// Process is one entry of a Top-N process snapshot.
type Process struct {
	PID       int64    `json:"pid"`
	Name      string   `json:"name"`
	CPUPct    *float64 `json:"cpu_pct"`
	MemoryPct *float64 `json:"memory_pct"`
	RSSBytes  *int64   `json:"rss_bytes"`
}

// HostState is the persisted last collection outcome of a host.
type HostState struct {
	HostID              int64
	LastSuccessAt       *time.Time
	LastFailureAt       *time.Time
	LastError           string
	ConsecutiveFailures int
	UpdatedAt           time.Time
}

// Store provides data access over a *sql.DB.
type Store struct {
	db *sql.DB
}

// New creates a Store.
func New(db *sql.DB) *Store { return &Store{db: db} }

func toUnixMilli(t time.Time) int64 { return t.UnixMilli() }

func fromUnixMilli(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func nullFloat(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}

func nullInt(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func nullTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromUnixMilli(v.Int64)
	return &t
}

func floatArg(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func intArg(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

const sampleColumns = `host_id, ts, cpu_pct, cpu_iowait_pct, cpu_cores,
	load1, load5, load15, uptime_seconds, process_count,
	memory_total_bytes, memory_used_bytes, memory_available_bytes,
	swap_total_bytes, swap_used_bytes, disk_total_bytes, disk_used_bytes,
	disk_read_bytes_per_second, disk_write_bytes_per_second,
	disk_read_iops, disk_write_iops,
	net_rx_bytes_per_second, net_tx_bytes_per_second,
	temp_cpu_celsius, temp_disk_celsius, sample_window_ms`

func scanSample(scan func(dest ...any) error) (*Sample, error) {
	var (
		s                                       Sample
		ts                                      int64
		cpuPct, cpuIowait, load1, load5, load15 sql.NullFloat64
		cores, uptime, procs                    sql.NullInt64
		memTotal, memUsed, memAvail             sql.NullInt64
		swapTotal, swapUsed                     sql.NullInt64
		diskTotal, diskUsed                     sql.NullInt64
		diskReadBps, diskWriteBps               sql.NullFloat64
		diskReadIOPS, diskWriteIOPS             sql.NullFloat64
		netRx, netTx                            sql.NullFloat64
		tempCPU, tempDisk                       sql.NullFloat64
		window                                  sql.NullInt64
	)
	if err := scan(&s.HostID, &ts, &cpuPct, &cpuIowait, &cores,
		&load1, &load5, &load15, &uptime, &procs,
		&memTotal, &memUsed, &memAvail,
		&swapTotal, &swapUsed, &diskTotal, &diskUsed,
		&diskReadBps, &diskWriteBps,
		&diskReadIOPS, &diskWriteIOPS,
		&netRx, &netTx,
		&tempCPU, &tempDisk, &window,
	); err != nil {
		return nil, err
	}
	s.Ts = fromUnixMilli(ts)
	s.CPUPct = nullFloat(cpuPct)
	s.CPUIowaitPct = nullFloat(cpuIowait)
	s.CPUCores = nullInt(cores)
	s.Load1 = nullFloat(load1)
	s.Load5 = nullFloat(load5)
	s.Load15 = nullFloat(load15)
	s.UptimeSeconds = nullInt(uptime)
	s.ProcessCount = nullInt(procs)
	s.MemoryTotalBytes = nullInt(memTotal)
	s.MemoryUsedBytes = nullInt(memUsed)
	s.MemoryAvailableBytes = nullInt(memAvail)
	s.SwapTotalBytes = nullInt(swapTotal)
	s.SwapUsedBytes = nullInt(swapUsed)
	s.DiskTotalBytes = nullInt(diskTotal)
	s.DiskUsedBytes = nullInt(diskUsed)
	s.DiskReadBytesPerSecond = nullFloat(diskReadBps)
	s.DiskWriteBytesPerSecond = nullFloat(diskWriteBps)
	s.DiskReadIOPS = nullFloat(diskReadIOPS)
	s.DiskWriteIOPS = nullFloat(diskWriteIOPS)
	s.NetRxBytesPerSecond = nullFloat(netRx)
	s.NetTxBytesPerSecond = nullFloat(netTx)
	s.TempCPUCelsius = nullFloat(tempCPU)
	s.TempDiskCelsius = nullFloat(tempDisk)
	s.SampleWindowMS = nullInt(window)
	return &s, nil
}

// encodeProcesses serializes a process list as a compact JSON array of tuples
// [pid, name, cpu_pct, memory_pct, rss_bytes]. Nullable members become null.
func encodeProcesses(procs []Process) (string, error) {
	rows := make([][]any, len(procs))
	for i, p := range procs {
		rows[i] = []any{p.PID, p.Name, p.CPUPct, p.MemoryPct, p.RSSBytes}
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeProcesses(raw string) ([]Process, error) {
	if raw == "" {
		return []Process{}, nil
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, fmt.Errorf("decode processes: %w", err)
	}
	out := make([]Process, 0, len(rows))
	for _, row := range rows {
		if len(row) != 5 {
			return nil, fmt.Errorf("decode processes: tuple has %d members, want 5", len(row))
		}
		var (
			pid  int64
			name string
			cpu  *float64
			mem  *float64
			rss  *int64
		)
		if err := json.Unmarshal(row[0], &pid); err != nil {
			return nil, fmt.Errorf("decode process pid: %w", err)
		}
		if err := json.Unmarshal(row[1], &name); err != nil {
			return nil, fmt.Errorf("decode process name: %w", err)
		}
		if err := json.Unmarshal(row[2], &cpu); err != nil {
			return nil, fmt.Errorf("decode process cpu: %w", err)
		}
		if err := json.Unmarshal(row[3], &mem); err != nil {
			return nil, fmt.Errorf("decode process memory: %w", err)
		}
		if err := json.Unmarshal(row[4], &rss); err != nil {
			return nil, fmt.Errorf("decode process rss: %w", err)
		}
		out = append(out, Process{PID: pid, Name: name, CPUPct: cpu, MemoryPct: mem, RSSBytes: rss})
	}
	return out, nil
}

// RecordSuccess stores one sample and its Top-N process snapshot atomically
// and marks the collection successful (resets consecutive_failures, keeps the
// historical last_failure_at/last_error untouched).
func (s *Store) RecordSuccess(ctx context.Context, sample Sample, procs []Process) error {
	if sample.HostID <= 0 {
		return errors.New("metricstore: sample host id is required")
	}
	if sample.Ts.IsZero() {
		return errors.New("metricstore: sample timestamp is required")
	}
	procJSON, err := encodeProcesses(procs)
	if err != nil {
		return fmt.Errorf("metricstore: encode processes: %w", err)
	}
	ts := toUnixMilli(sample.Ts)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("metricstore: begin success tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO monitor_samples (
			host_id, ts, cpu_pct, cpu_iowait_pct, cpu_cores,
			load1, load5, load15, uptime_seconds, process_count,
			memory_total_bytes, memory_used_bytes, memory_available_bytes,
			swap_total_bytes, swap_used_bytes, disk_total_bytes, disk_used_bytes,
			disk_read_bytes_per_second, disk_write_bytes_per_second,
			disk_read_iops, disk_write_iops,
			net_rx_bytes_per_second, net_tx_bytes_per_second,
			temp_cpu_celsius, temp_disk_celsius, sample_window_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sample.HostID, ts, floatArg(sample.CPUPct), floatArg(sample.CPUIowaitPct), intArg(sample.CPUCores),
		floatArg(sample.Load1), floatArg(sample.Load5), floatArg(sample.Load15), intArg(sample.UptimeSeconds), intArg(sample.ProcessCount),
		intArg(sample.MemoryTotalBytes), intArg(sample.MemoryUsedBytes), intArg(sample.MemoryAvailableBytes),
		intArg(sample.SwapTotalBytes), intArg(sample.SwapUsedBytes), intArg(sample.DiskTotalBytes), intArg(sample.DiskUsedBytes),
		floatArg(sample.DiskReadBytesPerSecond), floatArg(sample.DiskWriteBytesPerSecond),
		floatArg(sample.DiskReadIOPS), floatArg(sample.DiskWriteIOPS),
		floatArg(sample.NetRxBytesPerSecond), floatArg(sample.NetTxBytesPerSecond),
		floatArg(sample.TempCPUCelsius), floatArg(sample.TempDiskCelsius), intArg(sample.SampleWindowMS),
	); err != nil {
		return fmt.Errorf("metricstore: insert sample: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO monitor_processes (host_id, ts, processes) VALUES (?, ?, ?)`,
		sample.HostID, ts, procJSON,
	); err != nil {
		return fmt.Errorf("metricstore: insert processes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO monitor_host_state (host_id, last_success_at, consecutive_failures, updated_at)
		VALUES (?, ?, 0, ?)
		ON CONFLICT(host_id) DO UPDATE SET
			last_success_at = excluded.last_success_at,
			consecutive_failures = 0,
			updated_at = excluded.updated_at`,
		sample.HostID, ts, ts,
	); err != nil {
		return fmt.Errorf("metricstore: record success state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("metricstore: commit success tx: %w", err)
	}
	return nil
}

// RecordFailure records a failed collection attempt and returns the new
// consecutive-failure count. last_error holds a short classification string.
func (s *Store) RecordFailure(ctx context.Context, hostID int64, at time.Time, errText string) (int, error) {
	if hostID <= 0 {
		return 0, errors.New("metricstore: host id is required")
	}
	ts := toUnixMilli(at)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("metricstore: begin failure tx: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO monitor_host_state (host_id, last_failure_at, last_error, consecutive_failures, updated_at)
		VALUES (?, ?, ?, 1, ?)
		ON CONFLICT(host_id) DO UPDATE SET
			last_failure_at = excluded.last_failure_at,
			last_error = excluded.last_error,
			consecutive_failures = monitor_host_state.consecutive_failures + 1,
			updated_at = excluded.updated_at`,
		hostID, ts, errText, ts,
	); err != nil {
		return 0, fmt.Errorf("metricstore: record failure: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT consecutive_failures FROM monitor_host_state WHERE host_id = ?`, hostID).Scan(&count); err != nil {
		return 0, fmt.Errorf("metricstore: read failure count: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("metricstore: commit failure tx: %w", err)
	}
	return count, nil
}

// ResetConsecutiveFailures clears the failure streak (used when the host
// configuration, credentials or pinned host key change). Last success/failure
// timestamps and last_error are historical facts and are kept.
func (s *Store) ResetConsecutiveFailures(ctx context.Context, hostID int64, at time.Time) error {
	if hostID <= 0 {
		return errors.New("metricstore: host id is required")
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO monitor_host_state (host_id, consecutive_failures, updated_at)
		VALUES (?, 0, ?)
		ON CONFLICT(host_id) DO UPDATE SET
			consecutive_failures = 0,
			updated_at = excluded.updated_at`,
		hostID, toUnixMilli(at),
	); err != nil {
		return fmt.Errorf("metricstore: reset consecutive failures: %w", err)
	}
	return nil
}

// HostState returns the persisted state for one host, or ErrNotFound.
func (s *Store) HostState(ctx context.Context, hostID int64) (HostState, error) {
	var (
		st        HostState
		lastOK    sql.NullInt64
		lastFail  sql.NullInt64
		updatedAt int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT host_id, last_success_at, last_failure_at, last_error, consecutive_failures, updated_at
		FROM monitor_host_state WHERE host_id = ?`, hostID,
	).Scan(&st.HostID, &lastOK, &lastFail, &st.LastError, &st.ConsecutiveFailures, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return HostState{}, ErrNotFound
	}
	if err != nil {
		return HostState{}, fmt.Errorf("metricstore: get host state: %w", err)
	}
	st.LastSuccessAt = nullTime(lastOK)
	st.LastFailureAt = nullTime(lastFail)
	st.UpdatedAt = fromUnixMilli(updatedAt)
	return st, nil
}

// ListHostStates returns all persisted host states ordered by host id.
func (s *Store) ListHostStates(ctx context.Context) ([]HostState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT host_id, last_success_at, last_failure_at, last_error, consecutive_failures, updated_at
		FROM monitor_host_state ORDER BY host_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("metricstore: list host states: %w", err)
	}
	defer rows.Close()
	out := make([]HostState, 0, 8)
	for rows.Next() {
		var (
			st        HostState
			lastOK    sql.NullInt64
			lastFail  sql.NullInt64
			updatedAt int64
		)
		if err := rows.Scan(&st.HostID, &lastOK, &lastFail, &st.LastError, &st.ConsecutiveFailures, &updatedAt); err != nil {
			return nil, fmt.Errorf("metricstore: scan host state: %w", err)
		}
		st.LastSuccessAt = nullTime(lastOK)
		st.LastFailureAt = nullTime(lastFail)
		st.UpdatedAt = fromUnixMilli(updatedAt)
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metricstore: iterate host states: %w", err)
	}
	return out, nil
}

// LatestSample returns the most recent sample of a host, or ErrNotFound.
func (s *Store) LatestSample(ctx context.Context, hostID int64) (*Sample, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+sampleColumns+` FROM monitor_samples WHERE host_id = ? ORDER BY ts DESC LIMIT 1`, hostID)
	sample, err := scanSample(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("metricstore: latest sample: %w", err)
	}
	return sample, nil
}

// LatestProcesses returns the process snapshot of the most recent sample of a
// host, or ErrNotFound when the host has no sample.
func (s *Store) LatestProcesses(ctx context.Context, hostID int64) (time.Time, []Process, error) {
	var (
		ts  int64
		raw string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT ts, processes FROM monitor_processes WHERE host_id = ? ORDER BY ts DESC LIMIT 1`, hostID,
	).Scan(&ts, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil, ErrNotFound
	}
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("metricstore: latest processes: %w", err)
	}
	procs, err := decodeProcesses(raw)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("metricstore: %w", err)
	}
	return fromUnixMilli(ts), procs, nil
}

// ProcessesAt returns the process snapshot of the sample at exactly ts, or
// ErrNotFound when there is no such sample.
func (s *Store) ProcessesAt(ctx context.Context, hostID int64, ts time.Time) (time.Time, []Process, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT processes FROM monitor_processes WHERE host_id = ? AND ts = ?`, hostID, toUnixMilli(ts),
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil, ErrNotFound
	}
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("metricstore: processes at: %w", err)
	}
	procs, err := decodeProcesses(raw)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("metricstore: %w", err)
	}
	return ts.UTC(), procs, nil
}
