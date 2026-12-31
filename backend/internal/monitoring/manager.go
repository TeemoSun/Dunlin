package monitoring

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/metricstore"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

// Defaults. They mirror the DUNLIN_MONITORING_* defaults in internal/config.
const (
	DefaultInterval        = 60 * time.Second
	DefaultRetention       = 8760 * time.Hour // one year
	DefaultTopN            = 5
	DefaultConcurrency     = 4
	DefaultTimeout         = 20 * time.Second
	DefaultSampleWindow    = 1 * time.Second
	DefaultMaxBackoff      = 15 * time.Minute
	DefaultCleanupInterval = 30 * time.Minute
	DefaultPruneBatch      = 500
)

// HostSource is the subset of *hosts.Service the collector and the read API
// need. All SSH connections go through DialHost (unified path: encrypted
// credentials, proxy, jump hosts, known_hosts verification).
type HostSource interface {
	ListHosts(ctx context.Context) (hosts.HostList, error)
	GetHost(ctx context.Context, id int64) (hosts.HostView, error)
	DialHost(ctx context.Context, id int64) (*sshconn.Conn, error)
}

// Options configures a Manager. Zero values are replaced by defaults.
type Options struct {
	Store *metricstore.Store
	Hosts HostSource
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil. It is used for sample
	// timestamps, state timestamps and backoff scheduling.
	Now func() time.Time

	// Enabled controls whether Start launches the background collector. The
	// read API works either way.
	Enabled bool
	// Interval is the nominal collection period per host.
	Interval time.Duration
	// Retention is how long samples and process snapshots are kept.
	Retention time.Duration
	// TopN is how many processes are stored per sample (0 stores none).
	TopN int
	// Concurrency bounds simultaneous collections (and SSH connections).
	Concurrency int
	// Timeout bounds one whole collection (dial + exec + parse).
	Timeout time.Duration
	// SampleWindow is the in-command sampling window for CPU/disk/network
	// deltas. Whole seconds, at least 1.
	SampleWindow time.Duration
	// MaxBackoff caps the per-host exponential retry delay.
	MaxBackoff time.Duration
	// CleanupInterval is how often expired rows are pruned.
	CleanupInterval time.Duration
	// PruneBatch is the number of expired samples removed per transaction
	// and host.
	PruneBatch int
}

// hostRuntime is the in-memory scheduling state of one host. It is reset when
// the process restarts; persisted history/status is in SQLite.
type hostRuntime struct {
	nextAttempt  time.Time
	backoffUntil time.Time
	failures     int
	inFlight     bool
	signature    string
	lastError    string
}

// Manager owns the background collector and serves monitoring reads.
type Manager struct {
	store  *metricstore.Store
	hosts  HostSource
	logger *slog.Logger
	now    func() time.Time

	enabled         bool
	interval        time.Duration
	retention       time.Duration
	topN            int
	concurrency     int
	timeout         time.Duration
	sampleWindow    time.Duration
	maxBackoff      time.Duration
	cleanupInterval time.Duration
	pruneBatch      int

	mu       sync.Mutex
	runtime  map[int64]*hostRuntime
	running  bool
	cancel   context.CancelFunc
	loopDone chan struct{}
	wg       sync.WaitGroup
}

// New creates a monitoring manager. It does not start collecting until Start
// is called.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil {
		return nil, errors.New("monitoring: store is required")
	}
	if opts.Hosts == nil {
		return nil, errors.New("monitoring: host source is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	m := &Manager{
		store:           opts.Store,
		hosts:           opts.Hosts,
		logger:          logger,
		now:             now,
		enabled:         opts.Enabled,
		interval:        opts.Interval,
		retention:       opts.Retention,
		topN:            opts.TopN,
		concurrency:     opts.Concurrency,
		timeout:         opts.Timeout,
		sampleWindow:    opts.SampleWindow,
		maxBackoff:      opts.MaxBackoff,
		cleanupInterval: opts.CleanupInterval,
		pruneBatch:      opts.PruneBatch,
		runtime:         make(map[int64]*hostRuntime),
	}
	if m.interval <= 0 {
		m.interval = DefaultInterval
	}
	if m.retention <= 0 {
		m.retention = DefaultRetention
	}
	if m.topN < 0 {
		m.topN = DefaultTopN
	}
	if m.concurrency <= 0 {
		m.concurrency = DefaultConcurrency
	}
	if m.timeout <= 0 {
		m.timeout = DefaultTimeout
	}
	if m.sampleWindow <= 0 {
		m.sampleWindow = DefaultSampleWindow
	}
	if m.sampleWindow < time.Second {
		m.sampleWindow = time.Second
	}
	if m.maxBackoff <= 0 {
		m.maxBackoff = DefaultMaxBackoff
	}
	if m.cleanupInterval <= 0 {
		m.cleanupInterval = DefaultCleanupInterval
	}
	if m.pruneBatch <= 0 {
		m.pruneBatch = DefaultPruneBatch
	}
	return m, nil
}

func (m *Manager) currentTime() time.Time { return m.now().UTC() }

// Enabled reports whether background collection is enabled.
func (m *Manager) Enabled() bool { return m.enabled }

// Start launches the background collector when monitoring is enabled. It is
// safe to call when disabled (it is a no-op) and returns an error if the
// collector is already running.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled {
		return nil
	}
	if m.running {
		return errors.New("monitoring: collector is already running")
	}
	runCtx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.loopDone = make(chan struct{})
	done := m.loopDone
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.run(runCtx)
		close(done)
	}()
	return nil
}

// Stop cancels the collector, interrupts in-flight collections and waits for
// all goroutines to finish, or for ctx to expire. It is safe to call when not
// running and more than once.
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return nil
	}
	m.running = false
	cancel := m.cancel
	m.cancel = nil
	m.mu.Unlock()

	cancel()
	finished := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close stops the collector with a bounded wait. It is intended for tests and
// process cleanup.
func (m *Manager) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Stop(ctx)
}

// run is the scheduler loop. It ticks every Interval (the first tick happens
// one interval after Start), sweeps due hosts and prunes expired rows every
// CleanupInterval.
func (m *Manager) run(ctx context.Context) {
	interval := m.interval
	if interval < time.Millisecond {
		interval = time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	cleanupEvery := m.cleanupInterval
	if cleanupEvery < time.Millisecond {
		cleanupEvery = time.Millisecond
	}
	cleanupTicker := time.NewTicker(cleanupEvery)
	defer cleanupTicker.Stop()
	// Prune once at startup so a restart continues the retention policy even
	// before the first sample (retention is not reset by restarts).
	m.pruneOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.sweep(ctx)
		case <-cleanupTicker.C:
			m.pruneOnce(ctx)
		}
	}
}

// sweep lists saved hosts, reconciles runtime state (removing deleted hosts,
// resetting backoff after host config/credential/known_host changes) and
// dispatches due collections up to the concurrency limit.
func (m *Manager) sweep(ctx context.Context) {
	due, err := m.dueHosts(ctx, false)
	if err != nil {
		if ctx.Err() == nil {
			m.logger.Warn("monitoring: list hosts failed", "error", err)
		}
		return
	}
	m.dispatch(ctx, due)
}

// dueHosts lists saved hosts, reconciles runtime state and returns the hosts
// that should be collected now. When ignoreSchedule is true only in-flight
// collections are skipped (used by CollectNow); otherwise hosts whose
// nextAttempt is still in the future are skipped too. Removed hosts lose
// their runtime state; host config/credential/known_host changes reset the
// failure streak and backoff.
func (m *Manager) dueHosts(ctx context.Context, ignoreSchedule bool) ([]hosts.HostView, error) {
	if !m.enabled {
		// DUNLIN_MONITORING_ENABLED=false means no collection at all, including
		// explicit CollectNow/SweepNow calls; reads of stored data still work.
		return nil, nil
	}
	list, err := m.hosts.ListHosts(ctx)
	if err != nil {
		return nil, err
	}
	now := m.currentTime()

	live := make(map[int64]hosts.HostView, len(list.Hosts))
	for _, h := range list.Hosts {
		live[h.ID] = h
	}

	var due []hosts.HostView
	var sigChanges []int64
	m.mu.Lock()
	for id := range m.runtime {
		if _, ok := live[id]; !ok {
			delete(m.runtime, id)
		}
	}
	for id, h := range live {
		rt := m.runtime[id]
		if rt == nil {
			rt = &hostRuntime{}
			m.runtime[id] = rt
		}
		sig := hostSignature(h)
		if rt.signature == "" {
			rt.signature = sig
		} else if rt.signature != sig {
			// Host config, credentials or pinned host key changed. A new
			// failure streak starts now; clear backoff and retry promptly.
			rt.signature = sig
			rt.failures = 0
			rt.backoffUntil = time.Time{}
			rt.nextAttempt = time.Time{}
			sigChanges = append(sigChanges, id)
		}
		if rt.inFlight {
			continue
		}
		if !ignoreSchedule && !rt.nextAttempt.IsZero() && now.Before(rt.nextAttempt) {
			continue
		}
		due = append(due, h)
	}
	m.mu.Unlock()

	for _, id := range sigChanges {
		// Failure streak resets on config/credential/known_host changes; the
		// persisted counter follows so the read API reflects it.
		if err := m.store.ResetConsecutiveFailures(ctx, id, now); err != nil {
			if !errors.Is(err, context.Canceled) {
				m.logger.Warn("monitoring: reset failure streak failed", "host_id", id, "error", err)
			}
		}
	}
	return due, nil
}

// dispatch starts one goroutine per due host, bounded by the concurrency
// limit. Hosts that do not fit stay due and are picked up by the next tick.
func (m *Manager) dispatch(ctx context.Context, due []hosts.HostView) {
	started := 0
	for _, h := range due {
		if !m.tryAcquire(h.ID) {
			continue
		}
		started++
		m.wg.Add(1)
		go func(h hosts.HostView) {
			defer m.wg.Done()
			defer m.release(h.ID)
			m.collect(ctx, h)
		}(h)
	}
	if started < len(due) {
		m.logger.Debug("monitoring: concurrency limit reached; remaining hosts wait for the next tick",
			"started", started, "due", len(due), "limit", m.concurrency)
	}
}

// tryAcquire marks the host in flight if the concurrency limit allows it.
func (m *Manager) tryAcquire(hostID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	inFlight := 0
	for _, rt := range m.runtime {
		if rt.inFlight {
			inFlight++
		}
	}
	if inFlight >= m.concurrency {
		return false
	}
	rt := m.runtime[hostID]
	if rt == nil {
		return false
	}
	if rt.inFlight {
		return false
	}
	rt.inFlight = true
	return true
}

func (m *Manager) release(hostID int64) {
	m.mu.Lock()
	if rt := m.runtime[hostID]; rt != nil {
		rt.inFlight = false
	}
	m.mu.Unlock()
}

// hostSignature captures the configuration that, when changed, should reset
// the failure streak and backoff. It is built only from non-secret fields:
// HostView never contains credentials.
func hostSignature(h hosts.HostView) string {
	cred := h.Credential
	hostKey := ""
	if h.HostKey != nil {
		hostKey = h.HostKey.FingerprintSHA256
	}
	jump := int64(0)
	if h.JumpHostID != nil {
		jump = *h.JumpHostID
	}
	return fmt.Sprintf("%s|%s|%d|%s|%s|%t|%t|%t|%d|%s|%s|%d|%s|%t|%s|%d",
		h.Name, h.Address, h.Port, h.Username, h.AuthType,
		cred.Password, cred.PrivateKey, cred.Passphrase,
		jump, h.Proxy.Type, h.Proxy.Host, h.Proxy.Port, h.Proxy.Username, h.Proxy.HasPassword,
		hostKey, h.UpdatedAt.UnixMilli())
}

// collect performs one collection attempt for a host and records the result.
func (m *Manager) collect(ctx context.Context, h hosts.HostView) {
	started := time.Now()

	sample, failureCode, err := m.collectOnce(ctx, h.ID)

	m.mu.Lock()
	rt := m.runtime[h.ID]
	if rt == nil {
		rt = &hostRuntime{signature: hostSignature(h)}
		m.runtime[h.ID] = rt
	}
	prevFailures := rt.failures
	prevError := rt.lastError
	m.mu.Unlock()

	if ctx.Err() != nil {
		// Shutting down: do not record a cancellation as a collection failure.
		return
	}

	now := m.currentTime()
	if err == nil {
		ms := sampleFromDomain(sample, h.ID, now)
		writeCtx, writeCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		recErr := m.store.RecordSuccess(writeCtx, ms, storeProcesses(sample.Processes))
		writeCancel()
		if recErr != nil {
			if ctx.Err() == nil {
				m.logger.Warn("monitoring: store sample failed", "host_id", h.ID, "error", recErr)
			}
			m.mu.Lock()
			if rt := m.runtime[h.ID]; rt != nil {
				rt.nextAttempt = now.Add(m.interval)
			}
			m.mu.Unlock()
			return
		}
		m.mu.Lock()
		if rt := m.runtime[h.ID]; rt != nil {
			rt.failures = 0
			rt.backoffUntil = time.Time{}
			rt.nextAttempt = now.Add(m.interval)
			rt.lastError = ""
		}
		m.mu.Unlock()
		m.logger.Debug("monitoring: sample stored",
			"host_id", h.ID, "host", h.Name, "duration_ms", time.Since(started).Milliseconds())
		return
	}

	// Failure: persist the classification and schedule an exponential backoff.
	writeCtx, writeCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	count, recErr := m.store.RecordFailure(writeCtx, h.ID, now, failureCode)
	writeCancel()
	if recErr != nil {
		if ctx.Err() == nil {
			m.logger.Warn("monitoring: record failure failed", "host_id", h.ID, "error", recErr)
		}
		count = prevFailures + 1
	}
	m.mu.Lock()
	if rt := m.runtime[h.ID]; rt != nil {
		rt.failures = count
		rt.lastError = failureCode
		rt.backoffUntil = now.Add(m.backoffFor(rt.failures))
		rt.nextAttempt = rt.backoffUntil
	}
	m.mu.Unlock()

	// Log the first failure and each new classification at warn; repeat
	// failures of the same host are logged at debug to avoid flooding logs.
	attrs := []any{
		"host_id", h.ID, "host", h.Name, "code", failureCode,
		"failures", count, "duration_ms", time.Since(started).Milliseconds(),
	}
	if prevFailures == 0 || prevError != failureCode {
		m.logger.Warn("monitoring: collection failed", attrs...)
	} else {
		m.logger.Debug("monitoring: collection failed", attrs...)
	}
}

// backoffFor returns the retry delay after the given consecutive failure
// count: interval * 2^(failures-1), capped at MaxBackoff.
func (m *Manager) backoffFor(failures int) time.Duration {
	if failures <= 1 {
		return m.interval
	}
	d := m.interval
	for i := 1; i < failures; i++ {
		if d >= m.maxBackoff {
			return m.maxBackoff
		}
		d *= 2
	}
	if d > m.maxBackoff {
		d = m.maxBackoff
	}
	return d
}

// collectOnce dials the host through hosts.DialHost, runs the monitoring
// script over an SSH exec channel and parses its output. It returns either a
// sample or a stable failure classification.
func (m *Manager) collectOnce(ctx context.Context, hostID int64) (Sample, string, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	conn, err := m.hosts.DialHost(attemptCtx, hostID)
	if err != nil {
		var cerr *hosts.ConnectionError
		if errors.As(err, &cerr) {
			return Sample{}, cerr.Code, err
		}
		var herr *hosts.Error
		if errors.As(err, &herr) {
			return Sample{}, herr.Code, err
		}
		return Sample{}, classifyGeneric(err), err
	}
	defer func() { _ = conn.Close() }()

	script := buildScript(int(m.sampleWindow/time.Second), m.topN)
	output, err := runExec(attemptCtx, conn.Client, script)
	if err != nil {
		return Sample{}, classifyExec(err), err
	}
	sample, err := parseOutput(output, m.topN)
	if err != nil {
		if errors.Is(err, errUnsupported) {
			return Sample{}, "unsupported_host", err
		}
		return Sample{}, "parse_failed", err
	}
	return sample, "", nil
}

// errUnsupported is returned when the target is not a Linux-like host (the
// script found no readable /proc/stat). It is recorded as a failure with
// code unsupported_host; no metrics are stored.
var errUnsupported = errors.New("monitoring: host does not provide Linux /proc metrics")

// runExec runs command with script on stdin over an SSH exec channel. The
// script is provided on USERATTRIBUTES stdin, so no shell quoting of the
// script is needed and the command line stays free of host data.
func runExec(ctx context.Context, client *ssh.Client, script string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("open ssh session: %w", err)
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdin = strings.NewReader(script)
	session.Stdout = &stdout
	session.Stderr = &limitedWriter{w: &stderr, remaining: 16 << 10}

	if err := session.Start("sh -s"); err != nil {
		return "", fmt.Errorf("start ssh exec: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()

	select {
	case err := <-done:
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if len(detail) > 200 {
				detail = detail[:200]
			}
			if detail != "" {
				return stdout.String(), fmt.Errorf("monitoring script failed: %w: %s", err, detail)
			}
			return stdout.String(), fmt.Errorf("monitoring script failed: %w", err)
		}
		return stdout.String(), nil
	case <-ctx.Done():
		// Closing the session/channel unblocks Wait; the deferred Close and
		// the caller closing the SSH connection clean up the rest.
		_ = session.Close()
		<-done
		return "", ctx.Err()
	}
}

// limitedWriter keeps at most remaining bytes of remote stderr for error
// classification; remote output is never logged in full.
type limitedWriter struct {
	w         *bytes.Buffer
	remaining int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.remaining > 0 {
		n := len(p)
		if n > l.remaining {
			n = l.remaining
		}
		_, _ = l.w.Write(p[:n])
		l.remaining -= n
	}
	return len(p), nil
}

func classifyGeneric(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "connection_failed"
	}
}

func classifyExec(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "exec_failed"
	}
}

// storeProcesses converts parsed Top-N processes into the metricstore shape.
func storeProcesses(procs []Process) []metricstore.Process {
	if len(procs) == 0 {
		return nil
	}
	out := make([]metricstore.Process, len(procs))
	for i, p := range procs {
		out[i] = metricstore.Process{
			PID: p.PID, Name: p.Name,
			CPUPct: p.CPUPct, MemoryPct: p.MemoryPct, RSSBytes: p.RSSBytes,
		}
	}
	return out
}

// sampleFromDomain converts a parsed sample into a metricstore sample.
func sampleFromDomain(s Sample, hostID int64, ts time.Time) metricstore.Sample {
	out := metricstore.Sample{
		HostID: hostID,
		Ts:     ts,
	}
	out.CPUPct = s.CPUPct
	out.CPUIowaitPct = s.CPUIowaitPct
	out.CPUCores = s.CPUCores
	out.Load1 = s.Load1
	out.Load5 = s.Load5
	out.Load15 = s.Load15
	out.UptimeSeconds = s.UptimeSeconds
	out.ProcessCount = s.ProcessCount
	out.MemoryTotalBytes = s.MemoryTotalBytes
	out.MemoryUsedBytes = s.MemoryUsedBytes
	out.MemoryAvailableBytes = s.MemoryAvailableBytes
	out.SwapTotalBytes = s.SwapTotalBytes
	out.SwapUsedBytes = s.SwapUsedBytes
	out.DiskTotalBytes = s.DiskTotalBytes
	out.DiskUsedBytes = s.DiskUsedBytes
	out.DiskReadBytesPerSecond = s.DiskReadBytesPerSecond
	out.DiskWriteBytesPerSecond = s.DiskWriteBytesPerSecond
	out.DiskReadIOPS = s.DiskReadIOPS
	out.DiskWriteIOPS = s.DiskWriteIOPS
	out.NetRxBytesPerSecond = s.NetRxBytesPerSecond
	out.NetTxBytesPerSecond = s.NetTxBytesPerSecond
	out.TempCPUCelsius = s.TempCPUCelsius
	out.TempDiskCelsius = s.TempDiskCelsius
	if s.WindowMS > 0 {
		w := s.WindowMS
		out.SampleWindowMS = &w
	}
	return out
}

// PruneNow runs one retention cleanup pass and returns how many rows were
// removed. The regular loop calls the same path every CleanupInterval and once
// at startup; it is exported for tests and operational scripts.
func (m *Manager) PruneNow(ctx context.Context) (metricstore.PruneResult, error) {
	cutoff := m.currentTime().Add(-m.retention)
	return m.store.Prune(ctx, cutoff, m.pruneBatch)
}

// pruneOnce deletes samples and process snapshots older than the retention
// period. Samples and Top-N rows share the same cutoff.
func (m *Manager) pruneOnce(ctx context.Context) {
	now := m.currentTime()
	cutoff := now.Add(-m.retention)
	res, err := m.store.Prune(ctx, cutoff, m.pruneBatch)
	if err != nil {
		if ctx.Err() == nil {
			m.logger.Warn("monitoring: prune failed", "error", err)
		}
		return
	}
	if res.SamplesDeleted > 0 || res.ProcessesDeleted > 0 {
		m.logger.Info("monitoring: pruned expired samples",
			"samples", res.SamplesDeleted, "process_snapshots", res.ProcessesDeleted,
			"hosts", res.HostsTouched, "retention", m.retention.String())
	}
}

// SweepNow runs one scheduler pass (respecting nextAttempt and backoff) and
// waits for the collections it started. The regular loop calls the same path
// on every tick; it is exported for tests and operational scripts.
func (m *Manager) SweepNow(ctx context.Context) error {
	due, err := m.dueHosts(ctx, false)
	if err != nil {
		return err
	}
	m.dispatch(ctx, due)
	// Wait for the goroutines this pass started (hosts that were already in
	// flight are waited for by the loop's own WaitGroup, not this call).
	m.waitIdle(ctx)
	return nil
}

// waitIdle waits until no collection is in flight, or ctx expires.
func (m *Manager) waitIdle(ctx context.Context) {
	for {
		m.mu.Lock()
		busy := false
		for _, rt := range m.runtime {
			if rt.inFlight {
				busy = true
				break
			}
		}
		m.mu.Unlock()
		if !busy {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Millisecond):
		}
	}
}

// CollectNow forces an immediate collection of every saved host, ignoring
// the regular schedule and any active backoff, and waits for completion. It
// is used by tests and operational scripts; the regular loop keeps its own
// schedule. In-flight collections are not started twice.
func (m *Manager) CollectNow(ctx context.Context) error {
	due, err := m.dueHosts(ctx, true)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, m.concurrency)
	for _, h := range due {
		wg.Add(1)
		go func(h hosts.HostView) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if !m.tryAcquire(h.ID) {
				return
			}
			defer m.release(h.ID)
			m.collect(ctx, h)
		}(h)
	}
	wg.Wait()
	return nil
}
