package monitoring

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/metricstore"
)

// Domain error codes returned by the read API service.
const (
	CodeValidation     = "validation_error"
	CodeNotFound       = "not_found"
	CodeSampleNotFound = "sample_not_found"
	CodeInternal       = "internal_error"
)

// Error is a safe, user-facing monitoring error.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func validationError(format string, args ...any) *Error {
	return &Error{Code: CodeValidation, Message: fmt.Sprintf(format, args...)}
}

func notFoundError(what string) *Error {
	return &Error{Code: CodeNotFound, Message: fmt.Sprintf("The requested %s was not found.", what)}
}

// Read defaults and limits.
const (
	DefaultHistoryRange = 24 * time.Hour
	MaxHistoryRange     = 366 * 24 * time.Hour
	DefaultMaxPoints    = metricstore.MaxPoints
	MaxPointsLimit      = metricstore.MaxPoints
	// MaxBucketSeconds bounds an explicit bucket (one year in one bucket).
	MaxBucketSeconds = 366 * 24 * 3600
)

// Point is one downsampled bucket as returned by the read API. Nullable
// members are JSON null when no sample in the bucket had the metric.
type Point struct {
	Ts          time.Time `json:"ts"`
	SampleCount int       `json:"sample_count"`

	CPUPct       *float64 `json:"cpu_pct"`
	CPUIowaitPct *float64 `json:"cpu_iowait_pct"`
	CPUCores     *int64   `json:"cpu_cores"`
	Load1        *float64 `json:"load1"`
	Load5        *float64 `json:"load5"`
	Load15       *float64 `json:"load15"`

	UptimeSeconds *int64 `json:"uptime_seconds"`
	ProcessCount  *int64 `json:"process_count"`

	MemoryTotalBytes     *int64 `json:"memory_total_bytes"`
	MemoryUsedBytes      *int64 `json:"memory_used_bytes"`
	MemoryAvailableBytes *int64 `json:"memory_available_bytes"`
	SwapTotalBytes       *int64 `json:"swap_total_bytes"`
	SwapUsedBytes        *int64 `json:"swap_used_bytes"`

	DiskTotalBytes          *int64   `json:"disk_total_bytes"`
	DiskUsedBytes           *int64   `json:"disk_used_bytes"`
	DiskReadBytesPerSecond  *float64 `json:"disk_read_bytes_per_second"`
	DiskWriteBytesPerSecond *float64 `json:"disk_write_bytes_per_second"`
	DiskReadIOPS            *float64 `json:"disk_read_iops"`
	DiskWriteIOPS           *float64 `json:"disk_write_iops"`

	NetRxBytesPerSecond *float64 `json:"net_rx_bytes_per_second"`
	NetTxBytesPerSecond *float64 `json:"net_tx_bytes_per_second"`

	TempCPUCelsius  *float64 `json:"temp_cpu_celsius"`
	TempDiskCelsius *float64 `json:"temp_disk_celsius"`
}

// ProcessView is a Top-N process as returned by the read API.
type ProcessView struct {
	PID       int64    `json:"pid"`
	Name      string   `json:"name"`
	CPUPct    *float64 `json:"cpu_pct"`
	MemoryPct *float64 `json:"memory_pct"`
	RSSBytes  *int64   `json:"rss_bytes"`
}

// HistoryResult is the history read response.
type HistoryResult struct {
	HostID        int64     `json:"host_id"`
	HostName      string    `json:"host_name"`
	From          time.Time `json:"from"`
	To            time.Time `json:"to"`
	BucketSeconds int64     `json:"bucket_seconds"`
	Points        []Point   `json:"points"`
}

// Snapshot is the latest-reading response.
type Snapshot struct {
	HostID   int64  `json:"host_id"`
	HostName string `json:"host_name"`
	Enabled  bool   `json:"enabled"`
	// Status is one of ok, failing, backoff, pending, disabled.
	Status        string `json:"status"`
	LastErrorCode string `json:"last_error_code"`
	// LastError is a short classification of the most recent failure; empty
	// if the host never failed.
	LastError           string     `json:"last_error"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	Backoff             bool       `json:"backoff"`
	BackoffUntil        *time.Time `json:"backoff_until"`
	// NeverSampled is true until the host has at least one stored sample
	// (successful collection).
	NeverSampled bool `json:"never_sampled"`
	// Sample is the latest stored sample; null when the host has never been
	// sampled successfully.
	Sample *Point `json:"sample"`
	// Processes is the Top-N snapshot of the latest sample; null when there
	// is no sample.
	Processes []ProcessView `json:"processes"`
}

// StatusList is the all-hosts collection status response.
type StatusList struct {
	Enabled          bool         `json:"enabled"`
	IntervalSeconds  int64        `json:"interval_seconds"`
	RetentionSeconds int64        `json:"retention_seconds"`
	TopN             int          `json:"top_n"`
	Hosts            []HostStatus `json:"hosts"`
}

// HistoryParams are the raw query parameters of a history read.
type HistoryParams struct {
	From, To  string
	Range     string
	Bucket    string
	MaxPoints int
}

// HistoryQuery is the parsed and validated history request.
type HistoryQuery struct {
	HostID    int64
	From      time.Time
	To        time.Time
	BucketMS  int64
	MaxPoints int
}

// ParseHistoryParams validates raw query parameters. now supplies the end of
// a relative range. It performs no I/O.
func ParseHistoryParams(p HistoryParams, now time.Time) (HistoryQuery, error) {
	q := HistoryQuery{MaxPoints: DefaultMaxPoints, BucketMS: 0}
	if p.MaxPoints > 0 {
		if p.MaxPoints > MaxPointsLimit {
			return q, validationError("max_points must be between 1 and %d", MaxPointsLimit)
		}
		q.MaxPoints = p.MaxPoints
	}
	now = now.UTC().Truncate(time.Second)

	fromSet, toSet := p.From != "", p.To != ""
	if (fromSet || toSet) && p.Range != "" {
		return q, validationError("range cannot be combined with from or to")
	}
	switch {
	case fromSet || toSet:
		if fromSet {
			t, err := parseTimeParam("from", p.From)
			if err != nil {
				return q, err
			}
			q.From = t
		}
		if toSet {
			t, err := parseTimeParam("to", p.To)
			if err != nil {
				return q, err
			}
			q.To = t
		}
		if !fromSet {
			q.From = q.To.Add(-DefaultHistoryRange)
		}
		if !toSet {
			q.To = now
		}
	case p.Range != "":
		d, err := ParseRange(p.Range)
		if err != nil {
			return q, err
		}
		q.To = now
		q.From = now.Add(-d)
	default:
		q.To = now
		q.From = now.Add(-DefaultHistoryRange)
	}
	if q.To.Before(q.From) || q.To.Equal(q.From) {
		return q, validationError("to must be later than from")
	}
	if q.To.Sub(q.From) > MaxHistoryRange {
		return q, validationError("the requested range is too large (maximum %d days)", int(MaxHistoryRange/(24*time.Hour)))
	}

	if p.Bucket != "" && p.Bucket != "auto" {
		// Explicit bucket in whole seconds. A bucket that would yield more
		// than max_points buckets is rejected rather than silently widened, so
		// the client always gets exactly the resolution it asked for.
		secs, err := strconv.ParseInt(p.Bucket, 10, 64)
		if err != nil || secs < 1 || secs > MaxBucketSeconds {
			return q, validationError("bucket must be an integer number of seconds between 1 and %d, or \"auto\"", MaxBucketSeconds)
		}
		bucketMS := secs * 1000
		if bucketCount(q.From, q.To, bucketMS) > int64(q.MaxPoints) {
			return q, validationError("bucket is too small: the requested range would produce more than %d points; use bucket=auto or a larger bucket", q.MaxPoints)
		}
		q.BucketMS = bucketMS
	}
	if q.BucketMS == 0 {
		q.BucketMS = autoBucketMS(q.From, q.To, q.MaxPoints)
	}
	return q, nil
}

// ParseRange parses a relative history range: a Go duration ("90m", "24h") or
// a duration with a d/w suffix ("7d", "4w"). It must be between 1 second and
// MaxHistoryRange.
func ParseRange(raw string) (time.Duration, error) {
	var d time.Duration
	switch {
	case hasSuffix(raw, 'd'):
		n, err := strconv.Atoi(raw[:len(raw)-1])
		if err != nil || n <= 0 {
			return 0, validationError("range must be a positive duration such as 1h, 24h or 7d")
		}
		d = time.Duration(n) * 24 * time.Hour
	case hasSuffix(raw, 'w'):
		n, err := strconv.Atoi(raw[:len(raw)-1])
		if err != nil || n <= 0 {
			return 0, validationError("range must be a positive duration such as 1h, 24h or 7d")
		}
		d = time.Duration(n) * 7 * 24 * time.Hour
	default:
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			return 0, validationError("range must be a positive duration such as 1h, 24h or 7d")
		}
		d = parsed
	}
	if d > MaxHistoryRange {
		return 0, validationError("range must be at most %d days", int(MaxHistoryRange/(24*time.Hour)))
	}
	return d, nil
}

func hasSuffix(s string, c byte) bool {
	if len(s) < 2 {
		return false
	}
	last := s[len(s)-1]
	if last >= 'A' && last <= 'Z' {
		last += 'a' - 'A'
	}
	return last == c
}

func parseTimeParam(name, raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, validationError("%s must be an RFC 3339 timestamp such as 2026-03-01T12:00:00Z", name)
	}
	return t.UTC().Truncate(time.Second), nil
}

// bucketCount returns how many aligned buckets of width bucketMS intersect
// the inclusive range [from, to].
func bucketCount(from, to time.Time, bucketMS int64) int64 {
	if bucketMS <= 0 {
		return 0
	}
	fromMS, toMS := from.UnixMilli(), to.UnixMilli()
	if toMS < fromMS {
		return 0
	}
	return toMS/bucketMS - fromMS/bucketMS + 1
}

// autoBucketMS returns the smallest bucket width in whole seconds that keeps
// the number of buckets in [from, to] at or below maxPoints.
func autoBucketMS(from, to time.Time, maxPoints int) int64 {
	if maxPoints <= 1 {
		maxPoints = 2
	}
	spanMS := to.UnixMilli() - from.UnixMilli()
	if spanMS <= 0 {
		return 1000
	}
	secs := (spanMS + int64(maxPoints-1)*1000 - 1) / (int64(maxPoints-1) * 1000)
	if secs < 1 {
		secs = 1
	}
	// The aligned count can be one larger than span/bucket; bump the width
	// until the bound holds.
	for bucketCount(from, to, secs*1000) > int64(maxPoints) {
		secs++
	}
	return secs * 1000
}

func pointFromBucket(b metricstore.Bucket) Point {
	return Point{
		Ts: b.Ts, SampleCount: b.SampleCount,
		CPUPct: b.CPUPct, CPUIowaitPct: b.CPUIowaitPct, CPUCores: b.CPUCores,
		Load1: b.Load1, Load5: b.Load5, Load15: b.Load15,
		UptimeSeconds: b.UptimeSeconds, ProcessCount: b.ProcessCount,
		MemoryTotalBytes: b.MemoryTotalBytes, MemoryUsedBytes: b.MemoryUsedBytes, MemoryAvailableBytes: b.MemoryAvailableBytes,
		SwapTotalBytes: b.SwapTotalBytes, SwapUsedBytes: b.SwapUsedBytes,
		DiskTotalBytes: b.DiskTotalBytes, DiskUsedBytes: b.DiskUsedBytes,
		DiskReadBytesPerSecond: b.DiskReadBytesPerSecond, DiskWriteBytesPerSecond: b.DiskWriteBytesPerSecond,
		DiskReadIOPS: b.DiskReadIOPS, DiskWriteIOPS: b.DiskWriteIOPS,
		NetRxBytesPerSecond: b.NetRxBytesPerSecond, NetTxBytesPerSecond: b.NetTxBytesPerSecond,
		TempCPUCelsius: b.TempCPUCelsius, TempDiskCelsius: b.TempDiskCelsius,
	}
}

func pointFromSample(s *metricstore.Sample) *Point {
	if s == nil {
		return nil
	}
	return &Point{
		Ts: s.Ts, SampleCount: 1,
		CPUPct: s.CPUPct, CPUIowaitPct: s.CPUIowaitPct, CPUCores: s.CPUCores,
		Load1: s.Load1, Load5: s.Load5, Load15: s.Load15,
		UptimeSeconds: s.UptimeSeconds, ProcessCount: s.ProcessCount,
		MemoryTotalBytes: s.MemoryTotalBytes, MemoryUsedBytes: s.MemoryUsedBytes, MemoryAvailableBytes: s.MemoryAvailableBytes,
		SwapTotalBytes: s.SwapTotalBytes, SwapUsedBytes: s.SwapUsedBytes,
		DiskTotalBytes: s.DiskTotalBytes, DiskUsedBytes: s.DiskUsedBytes,
		DiskReadBytesPerSecond: s.DiskReadBytesPerSecond, DiskWriteBytesPerSecond: s.DiskWriteBytesPerSecond,
		DiskReadIOPS: s.DiskReadIOPS, DiskWriteIOPS: s.DiskWriteIOPS,
		NetRxBytesPerSecond: s.NetRxBytesPerSecond, NetTxBytesPerSecond: s.NetTxBytesPerSecond,
		TempCPUCelsius: s.TempCPUCelsius, TempDiskCelsius: s.TempDiskCelsius,
	}
}

func processViews(procs []metricstore.Process) []ProcessView {
	out := make([]ProcessView, 0, len(procs))
	for _, p := range procs {
		out = append(out, ProcessView{PID: p.PID, Name: p.Name, CPUPct: p.CPUPct, MemoryPct: p.MemoryPct, RSSBytes: p.RSSBytes})
	}
	return out
}

// resolveHost returns the saved host view or a not_found error.
func (m *Manager) resolveHost(ctx context.Context, hostID int64) (hosts.HostView, error) {
	if hostID <= 0 {
		return hosts.HostView{}, notFoundError("host")
	}
	h, err := m.hosts.GetHost(ctx, hostID)
	if err != nil {
		var herr *hosts.Error
		if errors.As(err, &herr) && herr.Code == hosts.CodeNotFound {
			return hosts.HostView{}, notFoundError("host")
		}
		return hosts.HostView{}, err
	}
	return h, nil
}

// History returns downsampled time-series points for a host. An empty range
// yields an empty points array, not an error.
func (m *Manager) History(ctx context.Context, hostID int64, p HistoryParams) (HistoryResult, error) {
	h, err := m.resolveHost(ctx, hostID)
	if err != nil {
		return HistoryResult{}, err
	}
	q, err := ParseHistoryParams(p, m.now())
	if err != nil {
		return HistoryResult{}, err
	}
	buckets, err := m.store.QueryBuckets(ctx, metricstore.HistoryQuery{
		HostID: hostID, From: q.From, To: q.To, BucketMS: q.BucketMS,
	})
	if err != nil {
		return HistoryResult{}, err
	}
	points := make([]Point, 0, len(buckets))
	for _, b := range buckets {
		points = append(points, pointFromBucket(b))
	}
	return HistoryResult{
		HostID: hostID, HostName: h.Name,
		From: q.From, To: q.To,
		BucketSeconds: q.BucketMS / 1000,
		Points:        points,
	}, nil
}

// statusFor derives the human-facing status from the persisted state and the
// in-memory backoff.
func (m *Manager) statusFor(hostID int64, state metricstore.HostState, hasState bool, now time.Time) (status string, backoff bool, backoffUntil *time.Time) {
	if !m.enabled {
		status = StatusDisabled
	} else {
		status = StatusPending
		if hasState {
			switch {
			case state.ConsecutiveFailures > 0:
				status = StatusFailing
			case state.LastSuccessAt != nil:
				status = StatusOK
			}
		}
	}
	m.mu.Lock()
	rt := m.runtime[hostID]
	if rt != nil && !rt.backoffUntil.IsZero() && now.Before(rt.backoffUntil) {
		backoff = true
		until := rt.backoffUntil
		backoffUntil = &until
		if status != StatusDisabled {
			status = StatusBackoff
		}
	}
	m.mu.Unlock()
	return status, backoff, backoffUntil
}

func (m *Manager) hostStatus(h hosts.HostView, states map[int64]metricstore.HostState, now time.Time) HostStatus {
	state, ok := states[h.ID]
	status, backoff, backoffUntil := m.statusFor(h.ID, state, ok, now)
	hs := HostStatus{
		HostID: h.ID, HostName: h.Name, Address: h.Address, Port: h.Port,
		Status: status, Enabled: m.enabled,
		LastSuccessAt: state.LastSuccessAt, LastFailureAt: state.LastFailureAt,
		LastErrorCode:       state.LastError,
		ConsecutiveFailures: state.ConsecutiveFailures,
		Backoff:             backoff, BackoffUntil: backoffUntil,
		NeverSampled: !ok || state.LastSuccessAt == nil,
	}
	if !ok {
		hs.LastErrorCode = ""
	}
	return hs
}

// Status returns the collection status of every saved host (ordered like the
// host list).
func (m *Manager) Status(ctx context.Context) (StatusList, error) {
	list, err := m.hosts.ListHosts(ctx)
	if err != nil {
		return StatusList{}, err
	}
	states, err := m.store.ListHostStates(ctx)
	if err != nil {
		return StatusList{}, err
	}
	byHost := make(map[int64]metricstore.HostState, len(states))
	for _, st := range states {
		byHost[st.HostID] = st
	}
	now := m.currentTime()
	out := StatusList{
		Enabled:          m.enabled,
		IntervalSeconds:  int64(m.interval / time.Second),
		RetentionSeconds: int64(m.retention / time.Second),
		TopN:             m.topN,
		Hosts:            make([]HostStatus, 0, len(list.Hosts)),
	}
	for _, h := range list.Hosts {
		out.Hosts = append(out.Hosts, m.hostStatus(h, byHost, now))
	}
	return out, nil
}

// Latest returns the current readings and last collection outcome of a host.
// When the host has never been sampled, sample is null and processes is null.
func (m *Manager) Latest(ctx context.Context, hostID int64) (Snapshot, error) {
	h, err := m.resolveHost(ctx, hostID)
	if err != nil {
		return Snapshot{}, err
	}
	state, err := m.store.HostState(ctx, hostID)
	hasState := true
	if errors.Is(err, metricstore.ErrNotFound) {
		hasState = false
		state = metricstore.HostState{}
	} else if err != nil {
		return Snapshot{}, err
	}
	sample, err := m.store.LatestSample(ctx, hostID)
	if errors.Is(err, metricstore.ErrNotFound) {
		sample = nil
	} else if err != nil {
		return Snapshot{}, err
	}
	now := m.currentTime()
	status, backoff, backoffUntil := m.statusFor(hostID, state, hasState, now)

	snapshot := Snapshot{
		HostID: hostID, HostName: h.Name,
		Enabled: m.enabled, Status: status,
		LastErrorCode:       state.LastError,
		LastError:           state.LastError,
		LastSuccessAt:       state.LastSuccessAt,
		LastFailureAt:       state.LastFailureAt,
		ConsecutiveFailures: state.ConsecutiveFailures,
		Backoff:             backoff,
		BackoffUntil:        backoffUntil,
		NeverSampled:        state.LastSuccessAt == nil,
	}
	if sample != nil {
		snapshot.Sample = pointFromSample(sample)
		_, procs, perr := m.store.LatestProcesses(ctx, hostID)
		if perr != nil && !errors.Is(perr, metricstore.ErrNotFound) {
			return Snapshot{}, perr
		}
		snapshot.Processes = processViews(procs)
		if snapshot.Processes == nil {
			snapshot.Processes = []ProcessView{}
		}
	}
	return snapshot, nil
}

// Processes returns the Top-N process snapshot of the latest sample (at
// empty or "latest") or of the sample at an exact RFC 3339 timestamp. A host
// with no samples yields an empty list with a null at timestamp; an exact
// timestamp that does not match a stored sample is CodeSampleNotFound.
func (m *Manager) Processes(ctx context.Context, hostID int64, at string) (time.Time, []ProcessView, error) {
	if _, err := m.resolveHost(ctx, hostID); err != nil {
		return time.Time{}, nil, err
	}
	at = trimSpace(at)
	if at == "" || at == "latest" {
		ts, procs, err := m.store.LatestProcesses(ctx, hostID)
		if errors.Is(err, metricstore.ErrNotFound) {
			return time.Time{}, []ProcessView{}, nil
		}
		if err != nil {
			return time.Time{}, nil, err
		}
		return ts, processViews(procs), nil
	}
	t, err := parseTimeParam("at", at)
	if err != nil {
		return time.Time{}, nil, err
	}
	// The stored timestamp is millisecond precision; a sample is matched at
	// its exact stored timestamp. Try the exact value and the truncated
	// seconds value (samples are stored at second precision).
	ts, procs, err := m.store.ProcessesAt(ctx, hostID, t)
	if errors.Is(err, metricstore.ErrNotFound) {
		return time.Time{}, nil, &Error{Code: CodeSampleNotFound, Message: "No process snapshot exists at the requested time."}
	}
	if err != nil {
		return time.Time{}, nil, err
	}
	return ts, processViews(procs), nil
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
