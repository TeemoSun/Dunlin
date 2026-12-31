package metricstore

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/database"
)

// benchSampleFixture returns a fully-populated sample and five Top processes,
// matching what the collector stores for a Linux host.
func benchSampleFixture(hostID int64, ts time.Time) (Sample, []Process) {
	f := func(v float64) *float64 { return &v }
	i := func(v int64) *int64 { return &v }
	sample := Sample{
		HostID: hostID, Ts: ts,
		CPUPct: f(25), CPUIowaitPct: f(2), CPUCores: i(4),
		Load1: f(0.5), Load5: f(0.4), Load15: f(0.3),
		UptimeSeconds: i(3600), ProcessCount: i(120),
		MemoryTotalBytes: i(8000000000), MemoryUsedBytes: i(3000000000), MemoryAvailableBytes: i(5000000000),
		SwapTotalBytes: i(1000000000), SwapUsedBytes: i(100000000),
		DiskTotalBytes: i(200000000000), DiskUsedBytes: i(50000000000),
		DiskReadBytesPerSecond: f(1024), DiskWriteBytesPerSecond: f(2048),
		DiskReadIOPS: f(10), DiskWriteIOPS: f(20),
		NetRxBytesPerSecond: f(4096), NetTxBytesPerSecond: f(8192),
		TempCPUCelsius: f(45.5), TempDiskCelsius: f(38),
		SampleWindowMS: i(1000),
	}
	procs := []Process{
		{PID: 101, Name: "nginx", CPUPct: f(35.5), MemoryPct: f(12.25), RSSBytes: i(100000000)},
		{PID: 7, Name: "kworker/0:1", CPUPct: f(0), MemoryPct: f(0), RSSBytes: i(0)},
		{PID: 2222, Name: "postgres", CPUPct: f(12.34), MemoryPct: f(5.67), RSSBytes: i(23456789)},
		{PID: 3456, Name: "dockerd", CPUPct: f(2.5), MemoryPct: f(1.5), RSSBytes: i(12345678)},
		{PID: 4444, Name: "sshd", CPUPct: f(0.5), MemoryPct: f(0.25), RSSBytes: i(4096)},
	}
	return sample, procs
}

func benchStore(b *testing.B) *Store {
	b.Helper()
	ctx := context.Background()
	path := filepath.Join(b.TempDir(), "bench.db")
	db, err := database.Open(ctx, path)
	if err != nil {
		b.Fatalf("open db: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		b.Fatalf("migrate: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO hosts (id, name, address, port, username, created_at, updated_at)
		VALUES (1, 'alpha', '192.0.2.1', 22, 'root', 0, 0),
		       (2, 'beta', '192.0.2.2', 22, 'root', 0, 0),
		       (3, 'gamma', '192.0.2.3', 22, 'root', 0, 0)`); err != nil {
		b.Fatalf("insert hosts: %v", err)
	}
	return New(db)
}

func BenchmarkRecordSuccess(b *testing.B) {
	st := benchStore(b)
	ctx := context.Background()
	ts := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sample, procs := benchSampleFixture(1, ts.Add(time.Duration(i)*time.Minute))
		if err := st.RecordSuccess(ctx, sample, procs); err != nil {
			b.Fatalf("RecordSuccess: %v", err)
		}
	}
}

func BenchmarkRecordSuccessBulk1k(b *testing.B) {
	// 1,000 samples = ~17 hours of one 60s host, small enough to run quickly
	// but large enough to include WAL/fsync overhead.
	const n = 1000
	st := benchStore(b)
	ctx := context.Background()
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		host := int64(i + 1)
		for j := 0; j < n; j++ {
			sample, procs := benchSampleFixture(host, base.Add(time.Duration(j)*time.Minute))
			if err := st.RecordSuccess(ctx, sample, procs); err != nil {
				b.Fatalf("RecordSuccess: %v", err)
			}
		}
	}
	b.StopTimer()
}

func benchQueryStore(b *testing.B, samples int) (*Store, time.Time) {
	b.Helper()
	st := benchStore(b)
	ctx := context.Background()
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for j := 0; j < samples; j++ {
		sample, procs := benchSampleFixture(1, base.Add(time.Duration(j)*time.Minute))
		if err := st.RecordSuccess(ctx, sample, procs); err != nil {
			b.Fatalf("RecordSuccess: %v", err)
		}
	}
	return st, base
}

func BenchmarkQueryBuckets(b *testing.B) {
	for _, tc := range []struct {
		name     string
		samples  int
		rangeDur time.Duration
		bucketMS int64
	}{
		{"24h_60s", 1440, 24 * time.Hour, 60_000},
		{"24h_5m", 1440, 24 * time.Hour, 5 * 60_000},
		{"6h_60s", 360, 6 * time.Hour, 60_000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			st, base := benchQueryStore(b, tc.samples)
			q := HistoryQuery{HostID: 1, From: base, To: base.Add(tc.rangeDur), BucketMS: tc.bucketMS}
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				buckets, err := st.QueryBuckets(ctx, q)
				if err != nil {
					b.Fatalf("QueryBuckets: %v", err)
				}
				if len(buckets) == 0 {
					b.Fatal("no buckets")
				}
			}
		})
	}
}

func BenchmarkLatestSample(b *testing.B) {
	st, base := benchQueryStore(b, 1440)
	ctx := context.Background()
	_ = base
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.LatestSample(ctx, 1); err != nil {
			b.Fatalf("LatestSample: %v", err)
		}
	}
}

func BenchmarkPrune(b *testing.B) {
	// 1 day of 60s samples per host for 3 hosts; prune everything at once in
	// 500-row batches (the production default).
	st := benchStore(b)
	ctx := context.Background()
	base := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	for host := int64(1); host <= 3; host++ {
		for j := 0; j < 1440; j++ {
			sample, procs := benchSampleFixture(host, base.Add(time.Duration(j)*time.Minute))
			if err := st.RecordSuccess(ctx, sample, procs); err != nil {
				b.Fatalf("RecordSuccess: %v", err)
			}
		}
	}
	cutoff := base.Add(48 * time.Hour)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := st.Prune(ctx, cutoff, 500)
		if err != nil {
			b.Fatalf("Prune: %v", err)
		}
		if i == 0 && res.SamplesDeleted == 0 {
			b.Fatal("nothing pruned")
		}
	}
}
