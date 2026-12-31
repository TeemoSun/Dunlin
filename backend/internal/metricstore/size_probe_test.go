package metricstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSizeProbe(t *testing.T) {
	if os.Getenv("DUNLIN_SIZE_PROBE") == "" {
		t.Skip("size probe")
	}
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "probe.db")
	st := newTestStoreAt(t, path)
	ts := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	f := func(v float64) *float64 { return &v }
	i := func(v int64) *int64 { return &v }
	procs := []Process{
		{PID: 101, Name: "nginx", CPUPct: f(35.5), MemoryPct: f(12.25), RSSBytes: i(100000000)},
		{PID: 7, Name: "kworker/0:1", CPUPct: f(0), MemoryPct: f(0), RSSBytes: i(0)},
		{PID: 2222, Name: "postgres", CPUPct: f(12.34), MemoryPct: f(5.67), RSSBytes: i(23456789)},
		{PID: 3456, Name: "dockerd", CPUPct: f(2.5), MemoryPct: f(1.5), RSSBytes: i(12345678)},
		{PID: 4444, Name: "sshd", CPUPct: f(0.5), MemoryPct: f(0.25), RSSBytes: i(4096)},
	}
	// One year at 60s.
	for n := 0; n < 525600; n++ {
		if err := st.RecordSuccess(ctx, Sample{
			HostID: 1, Ts: ts.Add(time.Duration(n) * time.Minute),
			CPUPct: f(25), CPUIowaitPct: f(2), CPUCores: i(4),
			Load1: f(0.5), Load5: f(0.4), Load15: f(0.3),
			UptimeSeconds: i(3600 + int64(n)), ProcessCount: i(120),
			MemoryTotalBytes: i(8000000000), MemoryUsedBytes: i(3000000000), MemoryAvailableBytes: i(5000000000),
			SwapTotalBytes: i(1000000000), SwapUsedBytes: i(100000000),
			DiskTotalBytes: i(200000000000), DiskUsedBytes: i(50000000000),
			DiskReadBytesPerSecond: f(1024), DiskWriteBytesPerSecond: f(2048),
			DiskReadIOPS: f(10), DiskWriteIOPS: f(20),
			NetRxBytesPerSecond: f(4096), NetTxBytesPerSecond: f(8192),
			TempCPUCelsius: f(45.5), TempDiskCelsius: f(38),
			SampleWindowMS: i(1000),
		}, procs); err != nil {
			t.Fatalf("record %d: %v", n, err)
		}
	}
	if _, err := st.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	var pageCount, pageSize int64
	_ = st.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pageCount)
	_ = st.db.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&pageSize)
	fi, _ := os.Stat(path)
	t.Logf("size probe: db file=%d bytes, pages=%d x %d = %d bytes, per host-year", fi.Size(), pageCount, pageSize, pageCount*pageSize)
	stats, _ := st.Stats(ctx)
	t.Logf("size probe: %d samples, %d process rows", stats.Samples, stats.Processes)
}
