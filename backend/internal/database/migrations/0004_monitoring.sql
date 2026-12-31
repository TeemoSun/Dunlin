-- Host monitoring: periodic base metrics, Top-N process snapshots and the
-- last collection outcome of each saved host.
--
-- Timestamps are Unix milliseconds UTC (the reading API exposes RFC 3339).
-- Every value column is nullable: a metric that the target could not provide
-- (non-Linux host, missing /proc entry, missing sensor, ...) is stored as
-- SQL NULL and is never fabricated as 0.
--
-- Retention: monitor_samples and monitor_processes are pruned together by
-- ts (the collector shares one retention period for both, default 8760h).
-- The primary keys (host_id, ts) are the only indexes needed for time-range
-- queries and for retention deletes scoped to one host. Both tables cascade
-- when the saved host is deleted (known_hosts is deliberately NOT touched).
--
-- monitor_processes stores one row per sample holding a compact JSON array
-- of process tuples [pid, name, cpu_pct, memory_percent, rss_bytes] (Top N,
-- default 5) rather than one row per process; this keeps the row/index
-- overhead of 2.6M process entries per host-year to 525,600 rows. Readers
-- expand the tuples back into process objects.

CREATE TABLE monitor_samples (
    host_id                    INTEGER NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    ts                         INTEGER NOT NULL,
    cpu_pct                    REAL,
    cpu_iowait_pct             REAL,
    cpu_cores                  INTEGER,
    load1                      REAL,
    load5                      REAL,
    load15                     REAL,
    uptime_seconds             INTEGER,
    process_count              INTEGER,
    memory_total_bytes         INTEGER,
    memory_used_bytes          INTEGER,
    memory_available_bytes     INTEGER,
    swap_total_bytes           INTEGER,
    swap_used_bytes            INTEGER,
    disk_total_bytes           INTEGER,
    disk_used_bytes            INTEGER,
    disk_read_bytes_per_second  REAL,
    disk_write_bytes_per_second REAL,
    disk_read_iops             REAL,
    disk_write_iops            REAL,
    net_rx_bytes_per_second    REAL,
    net_tx_bytes_per_second    REAL,
    temp_cpu_celsius           REAL,
    temp_disk_celsius          REAL,
    sample_window_ms           INTEGER,
    PRIMARY KEY (host_id, ts)
) WITHOUT ROWID;

CREATE TABLE monitor_processes (
    host_id   INTEGER NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    ts        INTEGER NOT NULL,
    processes TEXT    NOT NULL,
    PRIMARY KEY (host_id, ts)
) WITHOUT ROWID;

-- Last collection outcome per host. last_error keeps the most recent failure
-- classification even after a later success; consecutive_failures resets to 0
-- on success and when the collector detects a host config / credential /
-- known_hosts change. Backoff timers themselves live in memory and reset when
-- the process restarts.
CREATE TABLE monitor_host_state (
    host_id              INTEGER PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
    last_success_at      INTEGER,
    last_failure_at      INTEGER,
    last_error           TEXT    NOT NULL DEFAULT '',
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    updated_at           INTEGER NOT NULL
);
