// Package monitoring implements Dunlin's SSH-based host monitoring: a
// background collector that periodically runs a small POSIX shell script on
// each saved host (through hosts.DialHost, so credentials, proxies, jump hosts
// and host-key verification are shared with the terminal/SFTP paths), parses
// its output, stores the samples in SQLite via internal/metricstore and keeps
// one year (configurable) of history by pruning old rows.
//
// It never interacts with the administrator: an unknown or changed host key
// is recorded as a failed collection and retried with backoff.
package monitoring

import "time"

// Sample is one parsed base-metric reading. Every field is optional; nil
// means the target did not provide the metric (non-Linux, missing /proc file,
// missing sensor, ...) and is stored as SQL NULL, never fabricated as 0.
type Sample struct {
	// WindowMS is the sampling window used for CPU%, disk and network rates.
	WindowMS int64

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

	// Disk capacity is the sum over physical filesystems mounted on device
	// paths (/dev/..., excluding pseudo filesystems and duplicates).
	DiskTotalBytes *int64
	DiskUsedBytes  *int64
	// Disk I/O rates are summed over block devices (excluding loop/ram/zram).
	DiskReadBytesPerSecond  *float64
	DiskWriteBytesPerSecond *float64
	DiskReadIOPS            *float64
	DiskWriteIOPS           *float64

	// Network rates are the sum over physical interfaces (excluding loopback,
	// veth, docker, bridge and other virtual devices).
	NetRxBytesPerSecond *float64
	NetTxBytesPerSecond *float64

	// Temperatures are the maximum over hwmon CPU sensors and disk (nvme /
	// drivetemp) sensors respectively; nil when no sensor is present.
	TempCPUCelsius  *float64
	TempDiskCelsius *float64

	Processes []Process
}

// Process is one Top-N process entry.
type Process struct {
	PID       int64
	Name      string
	CPUPct    *float64
	MemoryPct *float64
	RSSBytes  *int64
}

// Collector's per-host status values shown by the read API.
const (
	StatusDisabled = "disabled" // monitoring is disabled in configuration
	StatusPending  = "pending"  // enabled, no sample yet and no failure
	StatusOK       = "ok"       // the last attempt succeeded
	StatusFailing  = "failing"  // the last attempt failed and a retry is due now
	StatusBackoff  = "backoff"  // the last attempt failed and a retry is scheduled later
)

// HostStatus describes the collection state of one saved host.
type HostStatus struct {
	HostID   int64  `json:"host_id"`
	HostName string `json:"host_name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Status   string `json:"status"`
	Enabled  bool   `json:"enabled"`

	LastSuccessAt *time.Time `json:"last_success_at"`
	LastFailureAt *time.Time `json:"last_failure_at"`
	// LastErrorCode classifies the most recent failure (e.g.
	// host_key_unverified, host_key_mismatch, auth_failed, credential_missing,
	// connection_failed, timeout, exec_failed, parse_failed). It is kept after
	// a later success as history; empty if the host never failed.
	LastErrorCode       string     `json:"last_error_code"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	Backoff             bool       `json:"backoff"`
	BackoffUntil        *time.Time `json:"backoff_until"`
	NeverSampled        bool       `json:"never_sampled"`
}
