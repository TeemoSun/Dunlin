package metricstore

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/database"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return newTestStoreAt(t, filepath.Join(t.TempDir(), "dunlin.db"))
}

func newTestStoreAt(t *testing.T, path string) *Store {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatalf("database.Migrate: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO hosts (id, name, address, port, username, created_at, updated_at)
		VALUES (1, 'alpha', '192.0.2.1', 22, 'root', 0, 0),
		       (2, 'beta', '192.0.2.2', 22, 'root', 0, 0)`); err != nil {
		t.Fatalf("insert hosts: %v", err)
	}
	return New(db)
}

func f(v float64) *float64 { return &v }
func i(v int64) *int64     { return &v }

func TestRecordSuccessStoresNullsAndProcesses(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	ts := time.Date(2026, 3, 1, 12, 0, 0, 123_000_000, time.UTC)
	sample := Sample{
		HostID: 1, Ts: ts,
		CPUPct:           f(12.5),
		MemoryUsedBytes:  i(1000),
		MemoryTotalBytes: i(4000),
		// Swap, disk, network, temperature, load are deliberately nil (NULL).
	}
	procs := []Process{
		{PID: 42, Name: "nginx", CPUPct: f(3.5), MemoryPct: f(1.2), RSSBytes: i(2048)},
		{PID: 7, Name: "kworker", CPUPct: f(0), MemoryPct: nil, RSSBytes: nil},
	}
	if err := st.RecordSuccess(ctx, sample, procs); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}

	got, err := st.LatestSample(ctx, 1)
	if err != nil {
		t.Fatalf("LatestSample: %v", err)
	}
	if !got.Ts.Equal(ts) {
		t.Errorf("Ts = %v, want %v", got.Ts, ts)
	}
	if got.CPUPct == nil || *got.CPUPct != 12.5 {
		t.Errorf("CPUPct = %v", got.CPUPct)
	}
	if got.MemoryUsedBytes == nil || *got.MemoryUsedBytes != 1000 || got.MemoryTotalBytes == nil || *got.MemoryTotalBytes != 4000 {
		t.Errorf("memory = %v / %v", got.MemoryUsedBytes, got.MemoryTotalBytes)
	}
	for name, ptr := range map[string]any{
		"CPUIowaitPct": got.CPUIowaitPct, "CPUCores": got.CPUCores,
		"Load1": got.Load1, "Load5": got.Load5, "Load15": got.Load15,
		"UptimeSeconds": got.UptimeSeconds, "ProcessCount": got.ProcessCount,
		"MemoryAvailableBytes": got.MemoryAvailableBytes,
		"SwapTotalBytes":       got.SwapTotalBytes, "SwapUsedBytes": got.SwapUsedBytes,
		"DiskTotalBytes": got.DiskTotalBytes, "DiskUsedBytes": got.DiskUsedBytes,
		"DiskReadBytesPerSecond": got.DiskReadBytesPerSecond, "DiskWriteBytesPerSecond": got.DiskWriteBytesPerSecond,
		"DiskReadIOPS": got.DiskReadIOPS, "DiskWriteIOPS": got.DiskWriteIOPS,
		"NetRxBytesPerSecond": got.NetRxBytesPerSecond, "NetTxBytesPerSecond": got.NetTxBytesPerSecond,
		"TempCPUCelsius": got.TempCPUCelsius, "TempDiskCelsius": got.TempDiskCelsius,
		"SampleWindowMS": got.SampleWindowMS,
	} {
		if ptr != nil {
			switch v := ptr.(type) {
			case *float64:
				if v != nil {
					t.Errorf("%s = %v, want nil (no fabrication)", name, *v)
				}
			case *int64:
				if v != nil {
					t.Errorf("%s = %v, want nil (no fabrication)", name, *v)
				}
			}
		}
	}

	// The raw stored row really is NULL, not 0.
	var rawNull, rawCount int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitor_samples WHERE host_id = 1 AND swap_total_bytes IS NULL AND temp_cpu_celsius IS NULL`).Scan(&rawNull); err != nil {
		t.Fatalf("query nulls: %v", err)
	}
	if rawNull != 1 {
		t.Errorf("expected NULL swap/temperature in the stored row, got %d matching rows", rawNull)
	}
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitor_samples WHERE host_id = 1 AND swap_total_bytes = 0`).Scan(&rawCount); err != nil {
		t.Fatalf("query zeros: %v", err)
	}
	if rawCount != 0 {
		t.Errorf("missing metric was stored as 0")
	}

	pts, procsGot, err := st.LatestProcesses(ctx, 1)
	if err != nil {
		t.Fatalf("LatestProcesses: %v", err)
	}
	if !pts.Equal(ts) {
		t.Errorf("process ts = %v, want %v", pts, ts)
	}
	if len(procsGot) != 2 {
		t.Fatalf("processes = %d, want 2", len(procsGot))
	}
	if procsGot[0].PID != 42 || procsGot[0].Name != "nginx" || procsGot[0].CPUPct == nil || *procsGot[0].CPUPct != 3.5 ||
		procsGot[0].RSSBytes == nil || *procsGot[0].RSSBytes != 2048 {
		t.Errorf("process[0] = %+v", procsGot[0])
	}
	if procsGot[1].PID != 7 || procsGot[1].MemoryPct != nil || procsGot[1].RSSBytes != nil || procsGot[1].CPUPct == nil || *procsGot[1].CPUPct != 0 {
		t.Errorf("process[1] = %+v (zero CPU must be preserved, missing memory must stay null)", procsGot[1])
	}

	// Process row stores one compact JSON tuple per process (not one row per process).
	var rows int
	var raw string
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(processes) FROM monitor_processes`).Scan(&rows, &raw); err != nil {
		t.Fatalf("query process rows: %v", err)
	}
	if rows != 1 {
		t.Errorf("monitor_processes rows = %d, want 1 per sample", rows)
	}
	var tuples [][]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &tuples); err != nil {
		t.Fatalf("process JSON = %q: %v", raw, err)
	}
	if len(tuples) != 2 {
		t.Errorf("tuples = %d, want 2", len(tuples))
	}
}

func TestRecordSuccessReplacesSameTimestamp(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	ts := time.UnixMilli(1_700_000_000_000)
	for i := 1; i <= 2; i++ {
		if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: ts, CPUPct: f(float64(i))}, []Process{{PID: int64(i), Name: "p"}}); err != nil {
			t.Fatalf("RecordSuccess %d: %v", i, err)
		}
	}
	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.Samples != 1 || stats.Processes != 1 {
		t.Errorf("stats = %+v, want one sample and one process row", stats)
	}
	got, err := st.LatestSample(ctx, 1)
	if err != nil {
		t.Fatalf("LatestSample: %v", err)
	}
	if got.CPUPct == nil || *got.CPUPct != 2 {
		t.Errorf("CPUPct = %v, want latest value 2", got.CPUPct)
	}
}

func TestFailureStateAndReset(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	t0 := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	if _, err := st.HostState(ctx, 1); err != ErrNotFound {
		t.Fatalf("HostState before any collection = %v, want ErrNotFound", err)
	}
	if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: t0}, nil); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	n, err := st.RecordFailure(ctx, 1, t1, "connection_failed")
	if err != nil || n != 1 {
		t.Fatalf("RecordFailure = %d, %v; want 1", n, err)
	}
	n, err = st.RecordFailure(ctx, 1, t1.Add(time.Minute), "auth_failed")
	if err != nil || n != 2 {
		t.Fatalf("RecordFailure = %d, %v; want 2", n, err)
	}
	state, err := st.HostState(ctx, 1)
	if err != nil {
		t.Fatalf("HostState: %v", err)
	}
	if state.LastSuccessAt == nil || !state.LastSuccessAt.Equal(t0) {
		t.Errorf("LastSuccessAt = %v, want %v", state.LastSuccessAt, t0)
	}
	if state.LastFailureAt == nil || !state.LastFailureAt.Equal(t1.Add(time.Minute)) {
		t.Errorf("LastFailureAt = %v, want %v", state.LastFailureAt, t1.Add(time.Minute))
	}
	if state.LastError != "auth_failed" || state.ConsecutiveFailures != 2 {
		t.Errorf("state = %+v", state)
	}

	// Success resets the streak but keeps the historical failure fields.
	if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: t1.Add(2 * time.Minute)}, nil); err != nil {
		t.Fatalf("RecordSuccess 2: %v", err)
	}
	state, err = st.HostState(ctx, 1)
	if err != nil {
		t.Fatalf("HostState 2: %v", err)
	}
	if state.ConsecutiveFailures != 0 {
		t.Errorf("ConsecutiveFailures after success = %d, want 0", state.ConsecutiveFailures)
	}
	if state.LastError != "auth_failed" {
		t.Errorf("LastError after success = %q, want historical value kept", state.LastError)
	}

	// Reset clears the streak and leaves timestamps alone.
	if _, err := st.RecordFailure(ctx, 1, t1.Add(3*time.Minute), "ssh_timeout"); err != nil {
		t.Fatalf("RecordFailure: %v", err)
	}
	if err := st.ResetConsecutiveFailures(ctx, 1, t1.Add(4*time.Minute)); err != nil {
		t.Fatalf("ResetConsecutiveFailures: %v", err)
	}
	state, err = st.HostState(ctx, 1)
	if err != nil {
		t.Fatalf("HostState 3: %v", err)
	}
	if state.ConsecutiveFailures != 0 {
		t.Errorf("ConsecutiveFailures after reset = %d, want 0", state.ConsecutiveFailures)
	}
	if state.LastSuccessAt == nil || !state.LastSuccessAt.Equal(t1.Add(2*time.Minute)) {
		t.Errorf("LastSuccessAt after reset = %v", state.LastSuccessAt)
	}
	_ = state
}

func TestQueryBucketsAggregatesAndNulls(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	// Two samples in bucket 0 (12:00:00, 12:00:30), one in bucket 1 (12:01:00).
	samples := []Sample{
		{HostID: 1, Ts: base, CPUPct: f(10), Load1: f(1), MemoryUsedBytes: i(100), MemoryTotalBytes: i(1000), TempCPUCelsius: f(40), ProcessCount: i(100), SampleWindowMS: i(1000)},
		{HostID: 1, Ts: base.Add(30 * time.Second), CPUPct: f(20), Load1: f(3), MemoryUsedBytes: i(300), MemoryTotalBytes: i(1000), TempCPUCelsius: f(50), ProcessCount: i(105)},
		{HostID: 1, Ts: base.Add(60 * time.Second), CPUPct: f(30), Load1: f(5), MemoryUsedBytes: i(500), MemoryTotalBytes: i(1000), ProcessCount: i(110)},
		// Host 2 must not leak into host 1's history.
		{HostID: 2, Ts: base, CPUPct: f(99), Load1: f(99)},
	}
	for _, s := range samples {
		if err := st.RecordSuccess(ctx, s, nil); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
	}

	buckets, err := st.QueryBuckets(ctx, HistoryQuery{
		HostID: 1, From: base.Add(-time.Hour), To: base.Add(time.Hour), BucketMS: 60_000,
	})
	if err != nil {
		t.Fatalf("QueryBuckets: %v", err)
	}
	if len(buckets) != 2 {
		t.Fatalf("buckets = %d, want 2: %+v", len(buckets), buckets)
	}
	b0 := buckets[0]
	if !b0.Ts.Equal(base) || b0.SampleCount != 2 {
		t.Errorf("bucket0 ts/count = %v/%d", b0.Ts, b0.SampleCount)
	}
	if b0.CPUPct == nil || *b0.CPUPct != 15 {
		t.Errorf("bucket0 CPUPct = %v, want average 15", b0.CPUPct)
	}
	if b0.Load1 == nil || *b0.Load1 != 2 {
		t.Errorf("bucket0 Load1 = %v, want average 2", b0.Load1)
	}
	if b0.MemoryUsedBytes == nil || *b0.MemoryUsedBytes != 200 {
		t.Errorf("bucket0 MemoryUsedBytes = %v, want average 200", b0.MemoryUsedBytes)
	}
	if b0.MemoryTotalBytes == nil || *b0.MemoryTotalBytes != 1000 {
		t.Errorf("bucket0 MemoryTotalBytes = %v, want max 1000", b0.MemoryTotalBytes)
	}
	if b0.TempCPUCelsius == nil || *b0.TempCPUCelsius != 45 {
		t.Errorf("bucket0 TempCPUCelsius = %v, want average 45", b0.TempCPUCelsius)
	}
	if b0.ProcessCount == nil || *b0.ProcessCount != 105 {
		t.Errorf("bucket0 ProcessCount = %v, want max 105", b0.ProcessCount)
	}
	if b0.SwapTotalBytes != nil || b0.DiskTotalBytes != nil || b0.NetRxBytesPerSecond != nil {
		t.Errorf("bucket0 fabricated a missing metric: %+v", b0)
	}
	// Bucket 1 has no temperature at all: nil, not 0, and averaging ignores NULLs.
	b1 := buckets[1]
	if b1.TempCPUCelsius != nil {
		t.Errorf("bucket1 TempCPUCelsius = %v, want nil", *b1.TempCPUCelsius)
	}
	if b1.CPUPct == nil || *b1.CPUPct != 30 {
		t.Errorf("bucket1 CPUPct = %v, want 30", b1.CPUPct)
	}

	// Range boundaries are inclusive on both ends.
	buckets, err = st.QueryBuckets(ctx, HistoryQuery{HostID: 1, From: base.Add(30 * time.Second), To: base.Add(60 * time.Second), BucketMS: 60_000})
	if err != nil {
		t.Fatalf("QueryBuckets inclusive: %v", err)
	}
	if len(buckets) != 2 || buckets[0].SampleCount != 1 || buckets[1].SampleCount != 1 {
		t.Errorf("inclusive range buckets = %+v", buckets)
	}

	// Empty range (no samples) returns an empty slice, not an error.
	buckets, err = st.QueryBuckets(ctx, HistoryQuery{HostID: 1, From: base.Add(24 * time.Hour), To: base.Add(25 * time.Hour), BucketMS: 60_000})
	if err != nil {
		t.Fatalf("QueryBuckets empty: %v", err)
	}
	if len(buckets) != 0 {
		t.Errorf("empty range returned %d buckets", len(buckets))
	}

	// Adjacent hosts have no data.
	if _, err := st.LatestSample(ctx, 2); err != nil {
		t.Fatalf("LatestSample host 2: %v", err)
	}
	// A host with no samples at all is ErrNotFound.
	if _, err := st.LatestSample(ctx, 5); err != ErrNotFound {
		t.Errorf("LatestSample missing host = %v, want ErrNotFound", err)
	}
	if _, _, err := st.LatestProcesses(ctx, 5); err != ErrNotFound {
		t.Errorf("LatestProcesses missing host = %v, want ErrNotFound", err)
	}
}

func TestQueryBucketsRejectsTooManyBuckets(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < MaxPoints+5; i++ {
		if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: base.Add(time.Duration(i) * time.Minute), CPUPct: f(1)}, nil); err != nil {
			t.Fatalf("RecordSuccess %d: %v", i, err)
		}
	}
	_, err := st.QueryBuckets(ctx, HistoryQuery{HostID: 1, From: base, To: base.Add(24 * time.Hour), BucketMS: 60_000})
	if err == nil {
		t.Fatal("expected an error when the query produces more than MaxPoints buckets")
	}
	// A coarser bucket collapses them into the allowed number.
	buckets, err := st.QueryBuckets(ctx, HistoryQuery{HostID: 1, From: base, To: base.Add(24 * time.Hour), BucketMS: 5 * 60_000})
	if err != nil {
		t.Fatalf("QueryBuckets coarse: %v", err)
	}
	if len(buckets) > MaxPoints {
		t.Errorf("coarse buckets = %d, want <= %d", len(buckets), MaxPoints)
	}
}

func TestPruneBoundedBatchesAndBothTables(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	// Host 1: 7 expired samples (1..7 min) and 2 fresh samples.
	// Host 2: 3 expired samples.
	for n := 1; n <= 9; n++ {
		if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: base.Add(time.Duration(n) * time.Minute), CPUPct: f(1)}, []Process{{PID: int64(n), Name: "p"}}); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
	}
	for n := 1; n <= 3; n++ {
		if err := st.RecordSuccess(ctx, Sample{HostID: 2, Ts: base.Add(time.Duration(n) * time.Minute), CPUPct: f(1)}, nil); err != nil {
			t.Fatalf("RecordSuccess host 2: %v", err)
		}
	}
	cutoff := base.Add(8 * time.Minute) // strictly before cutoff: 1..7 for host1, 1..3 for host2
	// batch size 2 forces several batches per host.
	res, err := st.Prune(ctx, cutoff, 2)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if res.SamplesDeleted != 10 || res.ProcessesDeleted != 10 || res.HostsTouched != 2 {
		t.Errorf("prune result = %+v, want samples=10 processes=10 hosts=2", res)
	}
	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.Samples != 2 || stats.Processes != 2 {
		t.Errorf("after prune stats = %+v, want 2 samples / 2 process rows (both fresh)", stats)
	}
	if stats.OldestSample == nil || !stats.OldestSample.Equal(base.Add(8*time.Minute)) {
		t.Errorf("oldest sample after prune = %v, want 8m", stats.OldestSample)
	}
	// A second pass with the same cutoff is a no-op.
	res, err = st.Prune(ctx, cutoff, 2)
	if err != nil {
		t.Fatalf("Prune second: %v", err)
	}
	if res.SamplesDeleted != 0 || res.ProcessesDeleted != 0 {
		t.Errorf("second prune = %+v, want no-op", res)
	}
}

func TestPruneBatchesRespectLockTime(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for n := 0; n < 10; n++ {
		if err := st.RecordSuccess(ctx, Sample{HostID: 1, Ts: base.Add(time.Duration(n) * time.Second), CPUPct: f(1)}, nil); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
	}
	// A batch of 3 deletes exactly 3 expired samples per call.
	n, err := st.pruneHostBatch(ctx, 1, base.Add(10*time.Second).UnixMilli(), 3)
	if err != nil {
		t.Fatalf("pruneHostBatch: %v", err)
	}
	if n.samples != 3 || n.processes != 3 {
		t.Errorf("first batch = %+v, want 3/3", n)
	}
	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.Samples != 7 {
		t.Errorf("samples after one bounded batch = %d, want 7", stats.Samples)
	}
}

func TestDeleteHostCascadesMonitoringDataOnly(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if _, err := st.db.ExecContext(ctx, `
		INSERT INTO known_hosts (host_key, algorithm, public_key, fingerprint_sha256, created_at, updated_at)
		VALUES ('192.0.2.1:22', 'ssh-ed25519', 'key', 'SHA256:fp', 0, 0)`); err != nil {
		t.Fatalf("insert known host: %v", err)
	}
	for _, host := range []int64{1, 2} {
		if err := st.RecordSuccess(ctx, Sample{HostID: host, Ts: base, CPUPct: f(1)}, []Process{{PID: 1, Name: "p"}}); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
	}
	if _, err := st.RecordFailure(ctx, 1, base.Add(time.Minute), "connection_failed"); err != nil {
		t.Fatalf("RecordFailure: %v", err)
	}
	if _, err := st.db.ExecContext(ctx, `DELETE FROM hosts WHERE id = 1`); err != nil {
		t.Fatalf("delete host: %v", err)
	}
	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.Samples != 1 || stats.Processes != 1 {
		t.Errorf("after host delete stats = %+v, want only host 2's data", stats)
	}
	if _, err := st.HostState(ctx, 1); err != ErrNotFound {
		t.Errorf("host 1 state after delete = %v, want ErrNotFound", err)
	}
	var known int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM known_hosts`).Scan(&known); err != nil {
		t.Fatalf("count known_hosts: %v", err)
	}
	if known != 1 {
		t.Errorf("known_hosts rows = %d, want 1 (deleting a host must not touch pinned keys)", known)
	}
}
