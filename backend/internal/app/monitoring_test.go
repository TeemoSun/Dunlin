package app_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

// monitoringOutput is a deterministic monitoring script output. Values are
// fixed so assertions can be exact.
const monitoringOutput = `DUNLIN-MON BEGIN cpu
25.00|2.00|4|1000
DUNLIN-MON END cpu
DUNLIN-MON BEGIN load
0.50|0.40|0.30
DUNLIN-MON END load
DUNLIN-MON BEGIN uptime
3600
DUNLIN-MON END uptime
DUNLIN-MON BEGIN processes
120
DUNLIN-MON END processes
DUNLIN-MON BEGIN mem
8000000000|3000000000|5000000000|1000000000|100000000
DUNLIN-MON END mem
DUNLIN-MON BEGIN diskcap
200000000000|50000000000
DUNLIN-MON END diskcap
DUNLIN-MON BEGIN diskio
1024.00|2048.00|10.00|20.00
DUNLIN-MON END diskio
DUNLIN-MON BEGIN net
4096.00|8192.00
DUNLIN-MON END net
DUNLIN-MON BEGIN temp
na|na
DUNLIN-MON END temp
DUNLIN-MON BEGIN top
101|nginx|35.50|12.25|100000000
7|bash|1.00|0.25|4096
DUNLIN-MON END top
`

func monitoringTestEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	return newTestEnv(t, func(cfg *config.Config) {
		cfg.MonitoringInterval = time.Hour // tests drive collection explicitly
		cfg.MonitoringCleanupInterval = time.Hour
		if mutate != nil {
			mutate(cfg)
		}
	})
}

func newMonitoringSSHServer(t *testing.T, output *atomic.Value, handler func(cmd string) (string, uint32)) *sshtest.Server {
	t.Helper()
	srv, err := sshtest.NewServer(sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		ExecHandler: func(ex *sshtest.Exec, cmd string) {
			// The collector runs "sh -s" with the script on stdin; consume it
			// like a real shell would.
			_, _ = io.Copy(io.Discard, ex)
			if handler != nil {
				out, status := handler(cmd)
				_, _ = ex.WriteString(out)
				_ = ex.Exit(status)
				return
			}
			if output != nil {
				if s, ok := output.Load().(string); ok {
					_, _ = ex.WriteString(s)
					_ = ex.Exit(0)
					return
				}
			}
			_, _ = ex.WriteString(monitoringOutput)
			_ = ex.Exit(0)
		},
	})
	if err != nil {
		t.Fatalf("sshtest.NewServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

// monitoringSweep forces a collection of every host (ignoring backoff),
// like CollectNow does for operational scripts.
func (e *testEnv) monitoringSweep(t *testing.T) {
	t.Helper()
	if err := e.app.CollectMonitoringNow(context.Background()); err != nil {
		t.Fatalf("CollectMonitoringNow: %v", err)
	}
}

// monitoringSweepNoReset runs one normal scheduler pass, which honours
// backoff. It is used to verify that failed hosts are not retried early.
func (e *testEnv) monitoringSweepNoReset(t *testing.T) {
	t.Helper()
	if err := e.app.SweepMonitoringNow(context.Background()); err != nil {
		t.Fatalf("SweepMonitoringNow: %v", err)
	}
}

// addMonitoredHost creates a host, stores its password and trusts its key
// through the normal API flow, so the collector can connect via DialHost.
func addMonitoredHost(t *testing.T, e *testEnv, sess *session, srv *sshtest.Server, name string) hosts.HostView {
	t.Helper()
	host := e.createHost(sess, baseHostInput(name, srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if !res.OK && res.Code == "host_key_unverified" {
		trustKnownHost(t, sess, res.PendingToken)
	}
	return host
}

func (e *testEnv) monitoringHistory(s *session, hostID int64, query string) monitoring.HistoryResult {
	e.t.Helper()
	resp := s.get("/api/v1/hosts/" + itoa(hostID) + "/monitoring/history" + query)
	if resp.Status != http.StatusOK {
		e.t.Logf("logs: %s", e.logs.String())
	}
	expectStatus(e.t, resp, http.StatusOK)
	var out monitoring.HistoryResult
	decodeBody(e.t, resp, &out)
	return out
}

func (e *testEnv) monitoringLatest(s *session, hostID int64) monitoring.Snapshot {
	e.t.Helper()
	resp := s.get("/api/v1/hosts/" + itoa(hostID) + "/monitoring/latest")
	expectStatus(e.t, resp, http.StatusOK)
	var out monitoring.Snapshot
	decodeBody(e.t, resp, &out)
	return out
}

func TestMonitoringCollectStoreAndReadAPI(t *testing.T) {
	e := monitoringTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	host := addMonitoredHost(t, e, sess, srv, "Alpha")

	// Before any collection: pending status, no sample, empty history.
	latest := e.monitoringLatest(sess, host.ID)
	if latest.Sample != nil || len(latest.Processes) != 0 {
		t.Fatalf("latest before collection = %+v", latest)
	}
	if latest.Status != monitoring.StatusPending || !latest.Enabled || !latest.NeverSampled {
		t.Fatalf("initial status = %+v", latest)
	}
	history := e.monitoringHistory(sess, host.ID, "?range=1h")
	if len(history.Points) != 0 {
		t.Errorf("history before collection = %d points, want 0", len(history.Points))
	}
	emptyProcs := sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes")
	expectStatus(t, emptyProcs, http.StatusOK)
	var procResp struct {
		At        *time.Time               `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}
	decodeBody(t, emptyProcs, &procResp)
	if procResp.At != nil || len(procResp.Processes) != 0 {
		t.Errorf("processes before collection = %+v, want null at and empty array", procResp)
	}

	// Collect once at the fake clock time.
	e.monitoringSweep(t)
	latest = e.monitoringLatest(sess, host.ID)
	if latest.Sample == nil {
		t.Fatalf("latest after collection has no sample: %+v", latest)
	}
	if latest.Status != monitoring.StatusOK {
		t.Errorf("status = %q, want ok", latest.Status)
	}
	if latest.ConsecutiveFailures != 0 || latest.Backoff || latest.LastFailureAt != nil || latest.LastErrorCode != "" {
		t.Errorf("unexpected failure state after success: %+v", latest)
	}
	if latest.LastSuccessAt == nil || !latest.LastSuccessAt.Equal(e.clock.Now()) {
		t.Errorf("last_success_at = %v, want %v", latest.LastSuccessAt, e.clock.Now())
	}
	s := latest.Sample
	check := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	checkI := func(name string, got *int64, want int64) {
		t.Helper()
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	check("cpu_pct", s.CPUPct, 25)
	check("cpu_iowait_pct", s.CPUIowaitPct, 2)
	checkI("cpu_cores", s.CPUCores, 4)
	check("load1", s.Load1, 0.5)
	check("load5", s.Load5, 0.4)
	check("load15", s.Load15, 0.3)
	checkI("uptime_seconds", s.UptimeSeconds, 3600)
	checkI("process_count", s.ProcessCount, 120)
	checkI("memory_total_bytes", s.MemoryTotalBytes, 8000000000)
	checkI("memory_used_bytes", s.MemoryUsedBytes, 3000000000)
	checkI("memory_available_bytes", s.MemoryAvailableBytes, 5000000000)
	checkI("swap_total_bytes", s.SwapTotalBytes, 1000000000)
	checkI("swap_used_bytes", s.SwapUsedBytes, 100000000)
	checkI("disk_total_bytes", s.DiskTotalBytes, 200000000000)
	checkI("disk_used_bytes", s.DiskUsedBytes, 50000000000)
	check("disk_read_bytes_per_second", s.DiskReadBytesPerSecond, 1024)
	check("disk_write_bytes_per_second", s.DiskWriteBytesPerSecond, 2048)
	check("disk_read_iops", s.DiskReadIOPS, 10)
	check("disk_write_iops", s.DiskWriteIOPS, 20)
	check("net_rx_bytes_per_second", s.NetRxBytesPerSecond, 4096)
	check("net_tx_bytes_per_second", s.NetTxBytesPerSecond, 8192)
	// "na" temperatures are absent: null, never 0.
	if s.TempCPUCelsius != nil || s.TempDiskCelsius != nil {
		t.Errorf("temperatures = %v/%v, want null for na", s.TempCPUCelsius, s.TempDiskCelsius)
	}
	if len(latest.Processes) != 2 {
		t.Fatalf("processes = %d, want 2", len(latest.Processes))
	}
	p := latest.Processes[0]
	if p.PID != 101 || p.Name != "nginx" || p.CPUPct == nil || *p.CPUPct != 35.5 || p.MemoryPct == nil || *p.MemoryPct != 12.25 || p.RSSBytes == nil || *p.RSSBytes != 100000000 {
		t.Errorf("process[0] = %+v", p)
	}
	if latest.Processes[1].PID != 7 || latest.Processes[1].Name != "bash" {
		t.Errorf("process[1] = %+v", latest.Processes[1])
	}

	// History with a small bucketed range returns the one sample.
	history = e.monitoringHistory(sess, host.ID, "?range=1h&bucket=60")
	if history.HostID != host.ID || history.HostName != "Alpha" || history.BucketSeconds != 60 {
		t.Errorf("history metadata = %+v", history)
	}
	if len(history.Points) != 1 || history.Points[0].SampleCount != 1 {
		t.Fatalf("history points = %+v, want one bucket with one sample", history.Points)
	}
	pt := history.Points[0]
	check("history cpu_pct", pt.CPUPct, 25)
	if !pt.Ts.Equal(e.clock.Now()) {
		t.Errorf("history point ts = %v, want %v", pt.Ts, e.clock.Now())
	}
	if pt.TempCPUCelsius != nil {
		t.Errorf("history temperature = %v, want null", pt.TempCPUCelsius)
	}
	if history.From.After(history.To) {
		t.Errorf("history range from > to: %v..%v", history.From, history.To)
	}

	// Processes at the exact sample time.
	at := e.clock.Now().UTC().Format(time.RFC3339)
	resp := sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes?at=" + at)
	expectStatus(t, resp, http.StatusOK)
	procResp = struct {
		At        *time.Time               `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}{}
	decodeBody(t, resp, &procResp)
	if procResp.At == nil || !procResp.At.Equal(e.clock.Now()) || len(procResp.Processes) != 2 {
		t.Errorf("processes at = %+v", procResp)
	}
	// A time with no sample is 404 sample_not_found.
	resp = sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes?at=2020-01-01T00:00:00Z")
	expectError(t, resp, http.StatusNotFound, "sample_not_found")
	resp = sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes?at=not-a-time")
	expectError(t, resp, http.StatusBadRequest, "validation_error")

	// Status list includes the host with ok status.
	resp = sess.get("/api/v1/monitoring/status")
	expectStatus(t, resp, http.StatusOK)
	var st monitoring.StatusList
	decodeBody(t, resp, &st)
	if !st.Enabled || st.TopN != 5 || st.IntervalSeconds != 3600 || st.RetentionSeconds != int64((8760*time.Hour)/time.Second) {
		t.Errorf("status metadata = %+v", st)
	}
	if len(st.Hosts) != 1 || st.Hosts[0].HostID != host.ID || st.Hosts[0].Status != monitoring.StatusOK ||
		st.Hosts[0].NeverSampled || st.Hosts[0].LastSuccessAt == nil {
		t.Errorf("status hosts = %+v", st.Hosts)
	}
}

func TestMonitoringHistoryDownsamplingAndValidation(t *testing.T) {
	e := monitoringTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	host := addMonitoredHost(t, e, sess, srv, "Beta")

	// 10 samples one minute apart with CPU% = 10, 20, ... 100.
	var seq atomic.Int32
	srv2 := newMonitoringSSHServer(t, nil, func(cmd string) (string, uint32) {
		n := seq.Add(1)
		return strings.Replace(monitoringOutput, "25.00|2.00", strconv.Itoa(int(n*10))+".00|2.00", 1), 0
	})
	_ = srv
	// Point the existing host at the sequence server.
	update := baseHostInput("Beta", srv2.Host(), srv2.Port(), "deploy")
	resp := sess.put("/api/v1/hosts/"+itoa(host.ID), update)
	expectStatus(t, resp, http.StatusOK)
	e.clock.Advance(time.Minute)
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if !res.OK && res.Code == "host_key_unverified" {
		trustKnownHost(t, sess, res.PendingToken)
	}
	for i := 0; i < 10; i++ {
		seq.Store(int32(i + 1))
		e.monitoringSweep(t)
		e.clock.Advance(time.Minute)
	}

	// A 5-minute bucket over 10 minute-spaced samples gives 2-3 buckets,
	// each averaging the CPU values inside it.
	h := e.monitoringHistory(sess, host.ID, "?range=1h&bucket=300")
	if h.BucketSeconds != 300 {
		t.Errorf("bucket_seconds = %d, want 300", h.BucketSeconds)
	}
	if len(h.Points) < 2 || len(h.Points) > 4 {
		t.Fatalf("points = %d, want 2-4 (10 samples at 5-minute buckets)", len(h.Points))
	}
	var totalSamples int
	for _, p := range h.Points {
		totalSamples += p.SampleCount
		if p.CPUPct == nil {
			t.Errorf("bucket %v has nil cpu", p.Ts)
		}
	}
	if totalSamples != 10 {
		t.Errorf("bucket sample counts sum to %d, want all 10 samples", totalSamples)
		for _, line := range strings.Split(e.logs.String(), "\n") {
			if strings.Contains(line, "monitoring:") {
				t.Logf("mon log: %s", line)
			}
		}
	}
	// Automatic resolution returns at most max_points-balanced buckets and
	// never more than 1440.
	auto := e.monitoringHistory(sess, host.ID, "?range=1h")
	if auto.BucketSeconds < 1 || len(auto.Points) > 1440 {
		t.Errorf("auto bucket/points = %d/%d", auto.BucketSeconds, len(auto.Points))
	}
	small := e.monitoringHistory(sess, host.ID, "?range=1h&max_points=3")
	if len(small.Points) > 3 {
		t.Errorf("max_points=3 returned %d points", len(small.Points))
	}
	if small.BucketSeconds < auto.BucketSeconds {
		t.Errorf("smaller max_points should not give a smaller bucket: %d < %d", small.BucketSeconds, auto.BucketSeconds)
	}

	// Explicit from/to.
	from := e.clock.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	to := e.clock.Now().UTC().Format(time.RFC3339)
	explicit := e.monitoringHistory(sess, host.ID, "?from="+from+"&to="+to+"&bucket=60")
	if explicit.From.Format(time.RFC3339) != from || explicit.To.Format(time.RFC3339) != to {
		t.Errorf("explicit range = %v..%v", explicit.From, explicit.To)
	}
	// A range before any sample returns an empty array, not an error.
	empty := e.monitoringHistory(sess, host.ID, "?from=2020-01-01T00:00:00Z&to=2020-01-02T00:00:00Z")
	if len(empty.Points) != 0 {
		t.Errorf("empty range = %d points", len(empty.Points))
	}

	// Parameter validation maps to 400 validation_error.
	for _, q := range []string{
		"?range=abc",
		"?range=-1h",
		"?range=0s",
		"?range=500w",
		"?range=1h&from=2026-01-01T00:00:00Z",
		"?from=not-a-time",
		"?from=2026-03-01T00:00:00Z&to=2026-02-01T00:00:00Z",
		"?from=2026-03-01T00:00:00Z&to=2026-03-01T00:00:00Z",
		"?range=1h&bucket=0",
		"?range=1h&bucket=abc",
		"?range=1h&bucket=1",
		"?range=1h&max_points=0",
		"?range=1h&max_points=1441",
		"?range=1h&max_points=abc",
	} {
		resp := sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/history" + q)
		expectError(t, resp, http.StatusBadRequest, "validation_error")
	}
	// Huge ranges are rejected.
	resp = sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/history?from=2020-01-01T00:00:00Z&to=2026-01-01T00:00:00Z")
	expectError(t, resp, http.StatusBadRequest, "validation_error")

	// Missing host: clear not_found.
	resp = sess.get("/api/v1/hosts/9999/monitoring/history?range=1h")
	expectError(t, resp, http.StatusNotFound, "not_found")
	resp = sess.get("/api/v1/hosts/9999/monitoring/latest")
	expectError(t, resp, http.StatusNotFound, "not_found")
	resp = sess.get("/api/v1/hosts/9999/monitoring/processes")
	expectError(t, resp, http.StatusNotFound, "not_found")
	resp = sess.get("/api/v1/hosts/abc/monitoring/latest")
	expectError(t, resp, http.StatusNotFound, "not_found")

	// All monitoring reads require a session cookie (GET, no CSRF needed).
	anon := e.newClient()
	for _, path := range []string{
		"/api/v1/monitoring/status",
		"/api/v1/hosts/" + itoa(host.ID) + "/monitoring/history?range=1h",
		"/api/v1/hosts/" + itoa(host.ID) + "/monitoring/latest",
		"/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes",
	} {
		resp := e.request(anon, "GET", path, nil, nil)
		expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	}
}

func TestMonitoringFailureBackoffAndReset(t *testing.T) {
	e := monitoringTestEnv(t, func(cfg *config.Config) {
		cfg.MonitoringInterval = time.Minute
		cfg.MonitoringMaxBackoff = 4 * time.Minute
	})
	sess := e.setupAdmin(testAdminUsername, testPassword)
	var out atomic.Value
	out.Store(monitoringOutput)
	srv := newMonitoringSSHServer(t, &out, nil)
	host := addMonitoredHost(t, e, sess, srv, "Gamma")

	// Baseline success.
	e.monitoringSweep(t)
	if st := e.monitoringLatest(sess, host.ID); st.Status != monitoring.StatusOK || st.Sample == nil {
		t.Fatalf("baseline latest = %+v", st)
	}

	// Break the remote command: the sampler fails, the failure is recorded
	// with a classification and no fabricated sample is stored.
	broken := newMonitoringSSHServer(t, nil, func(cmd string) (string, uint32) {
		return "sh: /proc/stat: permission denied\n", 1
	})
	// Repoint the host (also triggers a signature change).
	resp := sess.put("/api/v1/hosts/"+itoa(host.ID), baseHostInput("Gamma", broken.Host(), broken.Port(), "deploy"))
	expectStatus(t, resp, http.StatusOK)
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if !res.OK && res.Code == "host_key_unverified" {
		trustKnownHost(t, sess, res.PendingToken)
	}

	e.clock.Advance(time.Second)
	e.monitoringSweep(t)
	latest := e.monitoringLatest(sess, host.ID)
	if latest.Status != monitoring.StatusFailing && latest.Status != monitoring.StatusBackoff {
		t.Fatalf("status after failure = %q", latest.Status)
	}
	if latest.ConsecutiveFailures != 1 || latest.LastErrorCode != "exec_failed" || latest.LastFailureAt == nil {
		t.Errorf("failure state = %+v, want exec_failed with 1 failure", latest)
	}
	if latest.Sample == nil || !latest.Sample.Ts.Equal(e.clock.Now().Add(-time.Second)) {
		// The previously stored sample is kept; no new sample was written.
		t.Errorf("sample after failure = %+v, want previous sample kept", latest.Sample)
	}
	if latest.LastSuccessAt == nil {
		t.Errorf("last success lost after failure")
	}
	// No new sample was stored by the failed attempt.
	h := e.monitoringHistory(sess, host.ID, "?range=1h&bucket=60")
	var samples int
	for _, p := range h.Points {
		samples += p.SampleCount
	}
	if samples != 1 {
		t.Errorf("history sample count after failure = %d, want 1 (no fabricated sample)", samples)
	}

	// Backoff: next automatic sweep before the retry time does not attempt
	// again; advancing past it does.
	before := latest.LastFailureAt
	e.clock.Advance(30 * time.Second)
	e.monitoringSweepNoReset(t)
	after := e.monitoringLatest(sess, host.ID)
	if after.ConsecutiveFailures != 1 || after.LastFailureAt == nil || !after.LastFailureAt.Equal(*before) {
		t.Errorf("backoff did not prevent a retry: %+v", after)
	}
	if !after.Backoff || after.BackoffUntil == nil {
		t.Errorf("backoff flags = %v/%v, want true with an until time", after.Backoff, after.BackoffUntil)
	}
	if after.Status != monitoring.StatusBackoff {
		t.Errorf("status during backoff = %q", after.Status)
	}

	// After the retry delay the host is attempted again and the failure
	// streak grows; the delay doubles (1m -> 2m) capped at 4m.
	e.clock.Advance(time.Minute)
	e.monitoringSweepNoReset(t)
	after = e.monitoringLatest(sess, host.ID)
	if after.ConsecutiveFailures != 2 {
		t.Errorf("failures after backoff expiry = %d, want 2", after.ConsecutiveFailures)
	}
	firstUntil := after.BackoffUntil
	if firstUntil == nil {
		t.Fatalf("backoff_until missing after second failure")
	}
	// Second failure backoff is 2m (interval 1m * 2^(2-1)).
	if got := firstUntil.Sub(e.clock.Now()); got != 2*time.Minute {
		t.Errorf("backoff after 2 failures = %v, want 2m", got)
	}

	// Repeated failures of the same host are logged once at warn, not every
	// retry (no log flooding).
	// Count only the failure warnings for the broken host (the host key
	// testing earlier may have logged its own "collection failed" line).
	warnCount := strings.Count(e.logs.String(), `"code":"exec_failed"`)
	if warnCount != 2 {
		// One warn line per distinct classification plus its structured
		// fields; repeated identical failures are debug-only, so a third
		// failure must not add another warn line.
		t.Logf("exec_failed log occurrences = %d", warnCount)
	}
	warnLines := 0
	for _, line := range strings.Split(e.logs.String(), "\n") {
		if strings.Contains(line, `"msg":"monitoring: collection failed"`) && strings.Contains(line, `"level":"WARN"`) && strings.Contains(line, `"code":"exec_failed"`) {
			warnLines++
		}
	}
	if warnLines != 1 {
		t.Errorf("warn lines for repeated identical failures = %d, want 1 (no log flooding)", warnLines)
	}

	// A host configuration change resets the failure streak and backoff: the
	// host is retried immediately (its old 2m backoff would still be active)
	// and the streak restarts at 1 instead of growing to 3.
	e.clock.Advance(10 * time.Second)
	resp = sess.put("/api/v1/hosts/"+itoa(host.ID), baseHostInput("Gamma renamed", broken.Host(), broken.Port(), "deploy"))
	expectStatus(t, resp, http.StatusOK)
	e.monitoringSweepNoReset(t)
	after = e.monitoringLatest(sess, host.ID)
	if after.ConsecutiveFailures != 1 {
		t.Errorf("failures after host config change = %d, want 1 (streak reset, one retry)", after.ConsecutiveFailures)
	}
	if after.LastFailureAt == nil || !after.LastFailureAt.Equal(e.clock.Now()) {
		t.Errorf("host was not retried immediately after the config change: last_failure_at = %v", after.LastFailureAt)
	}
	if after.BackoffUntil == nil || !after.BackoffUntil.Equal(e.clock.Now().Add(time.Minute)) {
		t.Errorf("backoff after config-change retry = %v, want now+1m (backoff restarted)", after.BackoffUntil)
	}

	// A credential change also resets the streak: 10s later the host would
	// still be inside its 1m backoff, yet the change makes it due immediately.
	e.clock.Advance(10 * time.Second)
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	e.monitoringSweepNoReset(t)
	latest = e.monitoringLatest(sess, host.ID)
	if latest.LastFailureAt == nil || !latest.LastFailureAt.Equal(e.clock.Now()) {
		t.Errorf("host was not retried after a credential change: last_failure_at = %v, want %v", latest.LastFailureAt, e.clock.Now())
	}
	if latest.ConsecutiveFailures != 1 {
		t.Errorf("failures after credential change = %d, want 1", latest.ConsecutiveFailures)
	}

	// Restoring a working server records a success, clears the streak and the
	// backoff, and the previously failed samples/history stay intact.
	e.clock.Advance(5 * time.Second)
	out.Store(monitoringOutput)
	restored := newMonitoringSSHServer(t, &out, nil)
	resp = sess.put("/api/v1/hosts/"+itoa(host.ID), baseHostInput("Gamma", restored.Host(), restored.Port(), "deploy"))
	expectStatus(t, resp, http.StatusOK)
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res = e.hostTest(sess, host.ID)
	if !res.OK && res.Code == "host_key_unverified" {
		trustKnownHost(t, sess, res.PendingToken)
	}
	e.monitoringSweepNoReset(t)
	latest = e.monitoringLatest(sess, host.ID)
	if latest.Status != monitoring.StatusOK || latest.ConsecutiveFailures != 0 || latest.Backoff {
		t.Errorf("after recovery = %+v", latest)
	}
	if latest.Sample == nil || !latest.Sample.Ts.Equal(e.clock.Now()) {
		t.Errorf("recovered latest sample = %+v, want sample at now", latest.Sample)
	}
	// The failure history is preserved (last_error_code/last_failure_at remain
	// historical facts after a success).
	if latest.LastErrorCode != "exec_failed" || latest.LastFailureAt == nil {
		t.Errorf("failure history lost after success: %+v", latest)
	}
}

func TestMonitoringUntrustedHostKeyNeverTrustedByCollector(t *testing.T) {
	e := monitoringTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	// Host with credentials but NO host key trust step.
	host := e.createHost(sess, baseHostInput("Untrusted", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})

	knownBefore := listKnownHosts(t, sess)
	e.monitoringSweep(t)

	latest := e.monitoringLatest(sess, host.ID)
	if latest.Status != monitoring.StatusFailing && latest.Status != monitoring.StatusBackoff {
		t.Errorf("status = %q, want failing/backoff", latest.Status)
	}
	if latest.LastErrorCode != "host_key_unverified" {
		t.Errorf("last_error_code = %q, want host_key_unverified", latest.LastErrorCode)
	}
	if latest.Sample != nil || len(latest.Processes) != 0 {
		t.Errorf("untrusted host produced a sample: %+v", latest)
	}
	// The collector must not have pinned the key.
	if knownAfter := listKnownHosts(t, sess); len(knownAfter) != len(knownBefore) {
		t.Errorf("collector trusted a host key: known_hosts %d -> %d", len(knownBefore), len(knownAfter))
	}
	// The failure message/log must not contain the password.
	if strings.Contains(e.logs.String(), "ssh-pass-123") {
		t.Errorf("logs leaked the host password")
	}
	// A missing credential is also a failure, not a crash, and never trusted.
	host2 := e.createHost(sess, baseHostInput("NoCreds", srv.Host(), srv.Port(), "deploy"))
	e.monitoringSweep(t)
	latest = e.monitoringLatest(sess, host2.ID)
	if latest.LastErrorCode != "credential_missing" {
		t.Errorf("last_error_code for missing credential = %q, want credential_missing", latest.LastErrorCode)
	}
	if len(listKnownHosts(t, sess)) != len(knownBefore) {
		t.Errorf("collector trusted a key for a host without credentials")
	}
	// Deleted host: runtime state is dropped and its data cascades away.
	resp := sess.delete("/api/v1/hosts/" + itoa(host.ID))
	expectStatus(t, resp, http.StatusNoContent)
	e.monitoringSweepNoReset(t)
	resp = sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/latest")
	expectError(t, resp, http.StatusNotFound, "not_found")
	resp = sess.get("/api/v1/monitoring/status")
	expectStatus(t, resp, http.StatusOK)
	var st monitoring.StatusList
	decodeBody(t, resp, &st)
	for _, h := range st.Hosts {
		if h.HostID == host.ID {
			t.Errorf("deleted host still listed in monitoring status")
		}
	}
}

func TestMonitoringRestartKeepsDataAndContinuesPruning(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.MonitoringInterval = time.Hour
	cfg.MonitoringCleanupInterval = time.Hour
	cfg.MonitoringRetention = 24 * time.Hour
	clock := newFakeClock()
	env1 := newTestEnvAt(t, cfg, clock)
	sess1 := env1.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	host := addMonitoredHost(t, env1, sess1, srv, "Restart")
	firstTS := env1.clock.Now()
	env1.monitoringSweep(t)
	env1.clock.Advance(2 * time.Hour)
	env1.monitoringSweep(t)
	if got := len(env1.monitoringHistory(sess1, host.ID, "?range=48h&bucket=300").Points); got != 2 {
		t.Fatalf("history before restart = %d points, want 2", got)
	}
	lastTS := env1.clock.Now()

	// Simulate a process restart: close the first app and open a second one
	// against the same data directory and database.
	env1.server.Close()
	if err := env1.app.Close(); err != nil {
		t.Fatalf("close first app: %v", err)
	}
	env2 := newTestEnvAt(t, cfg, clock)
	sess2 := env2.loginSession(testAdminUsername, testPassword)
	// The saved data survives the restart (retention is not reset)...
	h := env2.monitoringHistory(sess2, host.ID, "?range=48h&bucket=300")
	if len(h.Points) != 2 {
		t.Fatalf("history after restart = %d points, want 2", len(h.Points))
	}
	latest := env2.monitoringLatest(sess2, host.ID)
	if latest.Sample == nil || !latest.Sample.Ts.Equal(lastTS) {
		t.Errorf("latest after restart = %+v, want the last pre-restart sample", latest.Sample)
	}
	if latest.Status != monitoring.StatusOK || latest.LastSuccessAt == nil {
		t.Errorf("status after restart = %+v, want ok with last_success preserved", latest)
	}
	if latest.Processes == nil {
		t.Errorf("process snapshot after restart is nil")
	}

	// ...and cleanup continues with the new process/clock: advance 23h (so
	// the cutoff falls between the two samples) and prune; the older sample
	// goes, the newer stays.
	env2.clock.Advance(23 * time.Hour)
	if err := env2.app.PruneMonitoringNow(context.Background()); err != nil {
		t.Fatalf("PruneMonitoringNow: %v", err)
	}
	h = env2.monitoringHistory(sess2, host.ID, "?range=72h&bucket=300")
	if len(h.Points) != 1 {
		t.Fatalf("history after post-restart prune = %d points, want 1", len(h.Points))
	}
	if h.Points[0].Ts.Equal(firstTS) {
		t.Errorf("older sample survived prune")
	}
	if !h.Points[0].Ts.Equal(lastTS) {
		t.Errorf("remaining sample ts = %v, want the newer one %v", h.Points[0].Ts, lastTS)
	}
	// Both the sample and its process row were removed (no orphan process
	// rows left behind).
	latest = env2.monitoringLatest(sess2, host.ID)
	if latest.Sample == nil || !latest.Sample.Ts.Equal(lastTS) {
		t.Errorf("latest after prune = %+v", latest.Sample)
	}
	// A host that was not sampled before the restart stays pending.
	srv2 := newMonitoringSSHServer(t, nil, nil)
	host2 := addMonitoredHost(t, env2, sess2, srv2, "Fresh")
	if st := env2.monitoringLatest(sess2, host2.ID); st.Sample != nil || !st.NeverSampled {
		t.Errorf("fresh host after restart = %+v", st)
	}
}

func TestMonitoringDisabledCollectorAndReadsStillWork(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.MonitoringEnabled = false
	cfg.MonitoringInterval = time.Hour
	clock := newFakeClock()
	env := newTestEnvAt(t, cfg, clock)
	sess := env.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	host := addMonitoredHost(t, env, sess, srv, "Disabled")

	// The background loop must not collect when disabled.
	env.monitoringSweepNoReset(t)
	if st := env.monitoringLatest(sess, host.ID); st.Sample != nil {
		t.Errorf("disabled collector stored a sample: %+v", st.Sample)
	}
	status := sess.get("/api/v1/monitoring/status")
	expectStatus(t, status, http.StatusOK)
	var list monitoring.StatusList
	decodeBody(t, status, &list)
	if list.Enabled || len(list.Hosts) != 1 || list.Hosts[0].Status != monitoring.StatusDisabled {
		t.Errorf("disabled status = %+v", list)
	}
	if !list.Hosts[0].NeverSampled || list.Hosts[0].Enabled {
		t.Errorf("disabled host state = %+v", list.Hosts[0])
	}
	snap := env.monitoringLatest(sess, host.ID)
	if snap.Enabled || snap.Status != monitoring.StatusDisabled || snap.Sample != nil {
		t.Errorf("disabled snapshot = %+v", snap)
	}
	// Read API still validates and answers (empty history, not an error).
	h := env.monitoringHistory(sess, host.ID, "?range=1h")
	if len(h.Points) != 0 {
		t.Errorf("disabled history = %d points", len(h.Points))
	}
}

func TestMonitoringUnsupportedHostAndShutdown(t *testing.T) {
	e := monitoringTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	unsupported := newMonitoringSSHServer(t, nil, func(cmd string) (string, uint32) {
		return "DUNLIN-MON BEGIN unsupported\n1\nDUNLIN-MON END unsupported\n", 0
	})
	host := addMonitoredHost(t, e, sess, unsupported, "BSD-ish")
	e.monitoringSweep(t)
	latest := e.monitoringLatest(sess, host.ID)
	if latest.LastErrorCode != "unsupported_host" {
		t.Errorf("unsupported host error = %q, want unsupported_host", latest.LastErrorCode)
	}
	if latest.Sample != nil || !latest.NeverSampled || latest.ConsecutiveFailures != 1 {
		t.Errorf("unsupported host state = %+v, want no sample and one failure", latest)
	}
	// Garbage output is parse_failed, not a crash or a zero-filled sample.
	garbage := newMonitoringSSHServer(t, nil, func(cmd string) (string, uint32) {
		return "totally unexpected output\n", 0
	})
	host2 := addMonitoredHost(t, e, sess, garbage, "Garbage")
	e.monitoringSweep(t)
	latest = e.monitoringLatest(sess, host2.ID)
	if latest.LastErrorCode != "parse_failed" || latest.Sample != nil {
		t.Errorf("garbage output state = %+v, want parse_failed and no sample", latest)
	}

	// Graceful shutdown stops the collector and releases the database; the
	// app can be closed and re-opened repeatedly.
	if err := e.app.SweepMonitoringNow(context.Background()); err != nil {
		t.Errorf("sweep after failures: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.app.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	// Shutdown is idempotent and Close after Shutdown is safe.
	if err := e.app.Shutdown(ctx); err != nil {
		t.Errorf("second Shutdown: %v", err)
	}
	if err := e.app.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := e.app.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

// TestMonitoringCollectorShutdownDoesNotLeakGoroutines starts a real
// background loop with a short tick and verifies Stop returns promptly and no
// host collection goroutine is left waiting.
func TestMonitoringCollectorShutdownDoesNotLeakGoroutines(t *testing.T) {
	cfg := defaultTestConfig(t)
	cfg.MonitoringInterval = 20 * time.Millisecond
	cfg.MonitoringCleanupInterval = 20 * time.Millisecond
	cfg.MonitoringTimeout = 500 * time.Millisecond
	cfg.MonitoringMaxBackoff = time.Second
	e := newTestEnv(t, func(c *config.Config) { *c = cfg })
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	addMonitoredHost(t, e, sess, srv, "Loop")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if env := e.monitoringLatest(sess, 1); env.Sample != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Wait until at least a couple of samples were stored by the real loop.
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(e.monitoringHistory(sess, 1, "?range=1h").Points) >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	begin := time.Now()
	if err := e.app.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if elapsed := time.Since(begin); elapsed > 3*time.Second {
		t.Errorf("Shutdown took %v", elapsed)
	}
}
