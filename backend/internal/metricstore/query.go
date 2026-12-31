package metricstore

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// MaxPoints is the hard upper bound on downsampled buckets returned by a
// history query. The HTTP layer also defaults to a lower point count.
const MaxPoints = 1440

// Bucket is one downsampled time bucket. Gauge-like values are averaged over
// the samples in the bucket; totals/counters (cpu_cores, uptime_seconds,
// process_count, memory/swap/disk totals) take the maximum. NULLs are ignored
// by the aggregates; a bucket where every sample is NULL yields nil.
type Bucket struct {
	Ts          time.Time
	SampleCount int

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
}

// HistoryQuery selects a time range and a bucket size. bucketMs is the width
// of one bucket in milliseconds (aligned to the Unix epoch); from/to are
// inclusive. The caller is responsible for keeping the number of buckets
// within MaxPoints.
type HistoryQuery struct {
	HostID   int64
	From     time.Time
	To       time.Time
	BucketMS int64
}

// QueryBuckets returns the non-empty buckets of hostID's samples in
// [From, To], ordered by time. Buckets are tumbling windows aligned to the
// Unix epoch: ts / BucketMS * BucketMS. Empty buckets are omitted, never
// synthesized. At most MaxPoints buckets are returned; more is an error.
func (s *Store) QueryBuckets(ctx context.Context, q HistoryQuery) ([]Bucket, error) {
	if q.HostID <= 0 {
		return nil, fmt.Errorf("metricstore: history: invalid host id")
	}
	if q.BucketMS <= 0 {
		return nil, fmt.Errorf("metricstore: history: bucket size must be positive")
	}
	fromMS, toMS := toUnixMilli(q.From), toUnixMilli(q.To)
	if toMS < fromMS {
		return []Bucket{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			(ts / ?) * ? AS bucket,
			COUNT(*),
			AVG(cpu_pct), AVG(cpu_iowait_pct), MAX(cpu_cores),
			AVG(load1), AVG(load5), AVG(load15),
			MAX(uptime_seconds), MAX(process_count),
			MAX(memory_total_bytes), CAST(AVG(memory_used_bytes) AS INTEGER), CAST(AVG(memory_available_bytes) AS INTEGER),
			MAX(swap_total_bytes), CAST(AVG(swap_used_bytes) AS INTEGER),
			MAX(disk_total_bytes), CAST(AVG(disk_used_bytes) AS INTEGER),
			AVG(disk_read_bytes_per_second), AVG(disk_write_bytes_per_second),
			AVG(disk_read_iops), AVG(disk_write_iops),
			AVG(net_rx_bytes_per_second), AVG(net_tx_bytes_per_second),
			AVG(temp_cpu_celsius), AVG(temp_disk_celsius)
		FROM monitor_samples
		WHERE host_id = ? AND ts >= ? AND ts <= ?
		GROUP BY bucket
		ORDER BY bucket ASC
		LIMIT ?`,
		q.BucketMS, q.BucketMS,
		q.HostID, fromMS, toMS,
		MaxPoints+1,
	)
	if err != nil {
		return nil, fmt.Errorf("metricstore: query history: %w", err)
	}
	defer rows.Close()

	out := make([]Bucket, 0, 64)
	for rows.Next() {
		var (
			b                                       Bucket
			ts                                      int64
			count                                   int
			cpuPct, cpuIowait, load1, load5, load15 sql.NullFloat64
			cores, uptime, procs                    sql.NullInt64
			memTotal, memUsed, memAvail             sql.NullInt64
			swapTotal, swapUsed                     sql.NullInt64
			diskTotal, diskUsed                     sql.NullInt64
			diskReadBps, diskWriteBps               sql.NullFloat64
			diskReadIOPS, diskWriteIOPS             sql.NullFloat64
			netRx, netTx                            sql.NullFloat64
			tempCPU, tempDisk                       sql.NullFloat64
		)
		if err := rows.Scan(&ts, &count,
			&cpuPct, &cpuIowait, &cores,
			&load1, &load5, &load15,
			&uptime, &procs,
			&memTotal, &memUsed, &memAvail,
			&swapTotal, &swapUsed,
			&diskTotal, &diskUsed,
			&diskReadBps, &diskWriteBps,
			&diskReadIOPS, &diskWriteIOPS,
			&netRx, &netTx,
			&tempCPU, &tempDisk,
		); err != nil {
			return nil, fmt.Errorf("metricstore: scan history: %w", err)
		}
		b.Ts = fromUnixMilli(ts)
		b.SampleCount = count
		b.CPUPct = nullFloat(cpuPct)
		b.CPUIowaitPct = nullFloat(cpuIowait)
		b.CPUCores = nullInt(cores)
		b.Load1 = nullFloat(load1)
		b.Load5 = nullFloat(load5)
		b.Load15 = nullFloat(load15)
		b.UptimeSeconds = nullInt(uptime)
		b.ProcessCount = nullInt(procs)
		b.MemoryTotalBytes = nullInt(memTotal)
		b.MemoryUsedBytes = nullInt(memUsed)
		b.MemoryAvailableBytes = nullInt(memAvail)
		b.SwapTotalBytes = nullInt(swapTotal)
		b.SwapUsedBytes = nullInt(swapUsed)
		b.DiskTotalBytes = nullInt(diskTotal)
		b.DiskUsedBytes = nullInt(diskUsed)
		b.DiskReadBytesPerSecond = nullFloat(diskReadBps)
		b.DiskWriteBytesPerSecond = nullFloat(diskWriteBps)
		b.DiskReadIOPS = nullFloat(diskReadIOPS)
		b.DiskWriteIOPS = nullFloat(diskWriteIOPS)
		b.NetRxBytesPerSecond = nullFloat(netRx)
		b.NetTxBytesPerSecond = nullFloat(netTx)
		b.TempCPUCelsius = nullFloat(tempCPU)
		b.TempDiskCelsius = nullFloat(tempDisk)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("metricstore: iterate history: %w", err)
	}
	if len(out) > MaxPoints {
		return nil, fmt.Errorf("metricstore: history query produced more than %d buckets", MaxPoints)
	}
	return out, nil
}

// SampleCount returns how many samples hostID has with ts in [from, to].
func (s *Store) SampleCount(ctx context.Context, hostID int64, from, to time.Time) (int64, error) {
	var n int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM monitor_samples WHERE host_id = ? AND ts >= ? AND ts <= ?`,
		hostID, toUnixMilli(from), toUnixMilli(to),
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("metricstore: count samples: %w", err)
	}
	return n, nil
}
