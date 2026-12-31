package monitoring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/metricstore"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

// stubHosts is a HostSource that never opens SSH. Tests that need a real
// connection use internal/app's in-process SSH server instead.
type stubHosts struct {
	mu    sync.Mutex
	hosts []hosts.HostView
	// dial, when set, replaces the default immediate error.
	dial   func(ctx context.Context, id int64) error
	listed atomic.Int64
}

func (s *stubHosts) ListHosts(ctx context.Context) (hosts.HostList, error) {
	s.listed.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	return hosts.HostList{Hosts: append([]hosts.HostView(nil), s.hosts...)}, nil
}

func (s *stubHosts) GetHost(ctx context.Context, id int64) (hosts.HostView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hosts {
		if h.ID == id {
			return h, nil
		}
	}
	return hosts.HostView{}, &hosts.Error{Code: hosts.CodeNotFound, Message: "not found"}
}

func (s *stubHosts) DialHost(ctx context.Context, id int64) (*sshconn.Conn, error) {
	if s.dial != nil {
		if err := s.dial(ctx, id); err != nil {
			return nil, err
		}
	}
	return nil, &hosts.ConnectionError{Code: hosts.ResultConnectionFailed, Message: "stub: no connection"}
}

func stubHost(id int64, name string) hosts.HostView {
	return hosts.HostView{
		ID: id, Name: name, Address: "192.0.2.10", Port: 22, Username: "root", AuthType: "password",
		UpdatedAt: time.Unix(1700000000, 0).UTC(),
	}
}

func newStubManager(t *testing.T, src HostSource, mutate func(*Options)) (*Manager, *metricstore.Store) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "mon.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO hosts (id, name, address, port, username, created_at, updated_at)
		VALUES (1, 'stub1', '192.0.2.10', 22, 'root', 0, 0),
		       (2, 'stub2', '192.0.2.11', 22, 'root', 0, 0),
		       (3, 'stub3', '192.0.2.12', 22, 'root', 0, 0),
		       (4, 'stub4', '192.0.2.13', 22, 'root', 0, 0),
		       (5, 'stub5', '192.0.2.14', 22, 'root', 0, 0)`); err != nil {
		t.Fatalf("insert hosts: %v", err)
	}
	st := metricstore.New(db)
	opts := Options{
		Store:           st,
		Hosts:           src,
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Enabled:         true,
		Interval:        time.Minute,
		Retention:       time.Hour,
		TopN:            5,
		Concurrency:     2,
		Timeout:         time.Second,
		SampleWindow:    time.Second,
		MaxBackoff:      4 * time.Minute,
		CleanupInterval: time.Hour,
		PruneBatch:      50,
	}
	if mutate != nil {
		mutate(&opts)
	}
	m, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return m, st
}

func TestManagerNewRequiresDependencies(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("expected an error without Store/Hosts")
	}
	src := &stubHosts{}
	if _, err := New(Options{Hosts: src}); err == nil {
		t.Fatal("expected an error without Store")
	}
}

func TestBackoffForCapsAtMax(t *testing.T) {
	m, _ := newStubManager(t, &stubHosts{}, func(o *Options) {
		o.Interval = time.Minute
		o.MaxBackoff = 4 * time.Minute
	})
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{0, time.Minute},
		{1, time.Minute},
		{2, 2 * time.Minute},
		{3, 4 * time.Minute},
		{4, 4 * time.Minute},
		{50, 4 * time.Minute},
	}
	for _, c := range cases {
		if got := m.backoffFor(c.failures); got != c.want {
			t.Errorf("backoffFor(%d) = %v, want %v", c.failures, got, c.want)
		}
	}
}

func TestCollectNowBoundsConcurrency(t *testing.T) {
	src := &stubHosts{hosts: []hosts.HostView{stubHost(1, "a"), stubHost(2, "b"), stubHost(3, "c"), stubHost(4, "d"), stubHost(5, "e")}}
	var inFlight, peak atomic.Int32
	src.dial = func(ctx context.Context, id int64) error {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		return &hosts.ConnectionError{Code: hosts.ResultConnectionFailed, Message: "stub"}
	}
	m, st := newStubManager(t, src, func(o *Options) { o.Concurrency = 2 })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.CollectNow(ctx); err != nil {
		t.Fatalf("CollectNow: %v", err)
	}
	if got := peak.Load(); got > 2 {
		t.Errorf("peak concurrent collections = %d, want <= concurrency 2", got)
	}
	if got := peak.Load(); got < 2 {
		t.Errorf("peak concurrent collections = %d, expected the limit to be used", got)
	}
	// Every host failed once; persisted state reflects it.
	states, err := st.ListHostStates(ctx)
	if err != nil {
		t.Fatalf("ListHostStates: %v", err)
	}
	if len(states) != 5 {
		t.Errorf("host states = %d, want 5", len(states))
	}
	for _, s := range states {
		if s.ConsecutiveFailures != 1 || s.LastError != hosts.ResultConnectionFailed {
			t.Errorf("state %+v, want one connection_failed failure", s)
		}
	}
}

func TestStopInterruptsInFlightCollections(t *testing.T) {
	src := &stubHosts{hosts: []hosts.HostView{stubHost(1, "a")}}
	started := make(chan struct{})
	var once sync.Once
	src.dial = func(ctx context.Context, id int64) error {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return ctx.Err()
	}
	m, st := newStubManager(t, src, func(o *Options) {
		o.Concurrency = 1
		o.Interval = 20 * time.Millisecond
		o.Timeout = 10 * time.Second
	})
	ctx := context.Background()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("background collector never started a collection")
	}
	stopCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	begin := time.Now()
	if err := m.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if elapsed := time.Since(begin); elapsed > 3*time.Second {
		t.Errorf("Stop took %v; it should interrupt in-flight collections promptly", elapsed)
	}
	// Cancellation is not recorded as a collection failure.
	if state, err := st.HostState(ctx, 1); err == nil && state.ConsecutiveFailures != 0 {
		t.Errorf("cancelled collection recorded %d failures", state.ConsecutiveFailures)
	}
	// Stopping again and starting again are safe (restartable).
	if err := m.Stop(stopCtx); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatalf("restart Start: %v", err)
	}
	if err := m.Stop(stopCtx); err != nil {
		t.Fatalf("Stop after restart: %v", err)
	}
}

func TestStartDisabledIsNoop(t *testing.T) {
	src := &stubHosts{}
	m, _ := newStubManager(t, src, func(o *Options) { o.Enabled = false })
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start disabled: %v", err)
	}
	if m.Enabled() {
		t.Error("Enabled() = true for a disabled manager")
	}
	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("Stop disabled: %v", err)
	}
	status, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Enabled {
		t.Errorf("status.Enabled = true, want false")
	}
}

func TestLoopRunsAndStopsCleanly(t *testing.T) {
	src := &stubHosts{hosts: []hosts.HostView{stubHost(1, "a")}}
	m, _ := newStubManager(t, src, func(o *Options) {
		o.Interval = 15 * time.Millisecond
		o.CleanupInterval = 15 * time.Millisecond
		o.Timeout = 200 * time.Millisecond
	})
	m.now = time.Now // real clock so scheduling advances
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for src.listed.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if src.listed.Load() < 2 {
		t.Errorf("collector loop listed hosts %d times, want at least 2 ticks", src.listed.Load())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := m.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	// After Stop no further ticks occur.
	after := src.listed.Load()
	time.Sleep(50 * time.Millisecond)
	if got := src.listed.Load(); got != after {
		t.Errorf("collector kept ticking after Stop: %d -> %d", after, got)
	}
	// Stop with an already-cancelled context does not hang.
	cancelled, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("restart Start: %v", err)
	}
	_ = m.Stop(cancelled)
	_ = m.Stop(context.Background())
}

func TestLatestNotFoundAndPendingHost(t *testing.T) {
	src := &stubHosts{hosts: []hosts.HostView{stubHost(2, "b")}}
	m, _ := newStubManager(t, src, nil)
	ctx := context.Background()
	if _, err := m.Latest(ctx, 99); err == nil {
		t.Fatal("Latest for a missing host must error")
	} else {
		var me *Error
		if !errors.As(err, &me) || me.Code != CodeNotFound {
			t.Errorf("Latest missing host error = %v, want not_found", err)
		}
	}
	snap, err := m.Latest(ctx, 2)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if snap.Sample != nil || !snap.NeverSampled || snap.Status != StatusPending && snap.Status != StatusDisabled {
		t.Errorf("pending snapshot = %+v", snap)
	}
	ts, procs, err := m.Processes(ctx, 2, "")
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if !ts.IsZero() || len(procs) != 0 {
		t.Errorf("Processes for never-sampled host = %v/%d, want zero time and empty list", ts, len(procs))
	}
}

// TestRetentionPrunesBothTablesWithSameCutoff verifies samples and Top-N rows
// are deleted by one shared retention cutoff.
func TestRetentionPrunesBothTablesWithSameCutoff(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "ret.db")
	db, err := database.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := database.Migrate(ctx, db, time.Unix(1700000000, 0).UTC()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO hosts (id, name, address, port, username, created_at, updated_at) VALUES (1,'h','192.0.2.1',22,'root',0,0)`); err != nil {
		t.Fatalf("insert host: %v", err)
	}
	st := metricstore.New(db)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	f := func(v float64) *float64 { return &v }
	for _, age := range []time.Duration{25 * time.Hour, 23 * time.Hour, time.Hour, 0} {
		if err := st.RecordSuccess(ctx, metricstore.Sample{HostID: 1, Ts: now.Add(-age), CPUPct: f(1)}, []metricstore.Process{{PID: 1, Name: "p"}}); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
	}
	m, err := New(Options{
		Store: st, Hosts: &stubHosts{}, Enabled: true,
		Retention: 24 * time.Hour, Interval: time.Minute, CleanupInterval: time.Minute,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	m.now = func() time.Time { return now }
	m.pruneOnce(ctx)
	stats, err := st.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.Samples != 3 || stats.Processes != 3 {
		t.Errorf("after prune stats = %+v, want 3 samples and 3 process rows (25h old removed)", stats)
	}
	if stats.OldestSample == nil || !stats.OldestSample.Equal(now.Add(-23*time.Hour)) {
		t.Errorf("oldest remaining sample = %v, want 23h old", stats.OldestSample)
	}
	_ = db.Close()
}
