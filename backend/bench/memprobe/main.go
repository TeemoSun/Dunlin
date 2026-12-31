// Command memprobe measures the resident set size (RSS) of the real Dunlin
// binary in a few reproducible scenarios, so the J14 "idle RSS 20-40 MB"
// target and the per-session / SFTP / monitoring increments can be checked
// without guesswork.
//
// It starts a fresh `dunlin` process per scenario on a temporary data
// directory and loopback listener, drives it through the public HTTP API, and
// samples /proc/<pid>/status. Each scenario runs in its own process, so the
// numbers are cold-start readings for that scenario and do not accumulate
// state from the others.
//
// Usage (from backend/):
//
//	go run ./bench/memprobe                    # all scenarios
//	go run ./bench/memprobe -only idle,sessions
//	go run ./bench/memprobe -sessions 10 -json
//	go run ./bench/memprobe -bin /path/to/dunlin
//
// The binary is built once with CGO_ENABLED=0 (or taken from -bin). A small
// in-process SSH server (internal/sshtest, test-only code compiled into this
// harness but not into the dunlin binary) provides the echo shell / exec / SFTP
// targets, so no external SSH host or network is needed.
//
// Measurement scope:
//   - RSS comes from /proc/<pid>/status VmRSS (and VmHWM/RssAnon/RssFile are
//     reported for context). It includes the Go heap, the SQLite (modernc)
//     page cache in the process, binary text and mappings.
//   - "idle" is sampled ~1.5s after startup + admin setup, with monitoring
//     disabled, no sessions and no requests in flight.
//   - The process is started cold each time; no warm-up beyond setup.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

// monitoringOutput is a deterministic collection result (same shape as the
// monitoring package tests). The exec handler returns it so no real Linux
// /proc is needed.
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

// rssSample is one /proc/<pid>/status reading.
type rssSample struct {
	RSSKiB  int64 `json:"rss_kib"`
	HWMKiB  int64 `json:"hwm_kib"`
	AnonKiB int64 `json:"anon_kib"`
	FileKiB int64 `json:"file_kib"`
}

func readRSS(pid int) (rssSample, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return rssSample{}, err
	}
	var s rssSample
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "VmRSS:":
			s.RSSKiB, _ = strconv.ParseInt(fields[1], 10, 64)
		case "VmHWM:":
			s.HWMKiB, _ = strconv.ParseInt(fields[1], 10, 64)
		case "RssAnon:":
			s.AnonKiB, _ = strconv.ParseInt(fields[1], 10, 64)
		case "RssFile:":
			s.FileKiB, _ = strconv.ParseInt(fields[1], 10, 64)
		}
	}
	if s.RSSKiB == 0 {
		return s, errors.New("VmRSS not found in /proc status")
	}
	return s, nil
}

// daemon is one running dunlin process plus an HTTP client logged in as admin.
type daemon struct {
	cmd     *exec.Cmd
	addr    string
	base    string
	client  *http.Client
	csrf    string
	dataDir string
	logPath string
}

type startOptions struct {
	MonitoringEnabled  bool
	MonitoringInterval string
	ReplayBytes        int
	MaxSessions        int
	OutputBufferBytes  int
	ScrollbackLines    int
}

func startDaemon(bin string, opts startOptions) (*daemon, error) {
	dataDir, err := os.MkdirTemp("", "dunlin-memprobe-")
	if err != nil {
		return nil, err
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i*7 + 3)
	}
	addr, err := freeAddr()
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(dataDir, "dunlin.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	interval := opts.MonitoringInterval
	if interval == "" {
		interval = "1h"
	}
	env := append(os.Environ(),
		"DUNLIN_LISTEN_ADDR="+addr,
		"DUNLIN_DATA_DIR="+dataDir,
		"DUNLIN_ENCRYPTION_KEY="+base64.StdEncoding.EncodeToString(key),
		fmt.Sprintf("DUNLIN_MONITORING_ENABLED=%t", opts.MonitoringEnabled),
		"DUNLIN_MONITORING_INTERVAL="+interval,
		"DUNLIN_MONITORING_MAX_BACKOFF=1h",
		"DUNLIN_LOG_LEVEL=warn",
	)
	if opts.ReplayBytes > 0 {
		env = append(env, fmt.Sprintf("DUNLIN_TERMINAL_REPLAY_BYTES=%d", opts.ReplayBytes))
	}
	if opts.MaxSessions > 0 {
		env = append(env, fmt.Sprintf("DUNLIN_TERMINAL_MAX_SESSIONS=%d", opts.MaxSessions))
	}
	if opts.OutputBufferBytes > 0 {
		env = append(env, fmt.Sprintf("DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES=%d", opts.OutputBufferBytes))
	}
	if opts.ScrollbackLines > 0 {
		env = append(env, fmt.Sprintf("DUNLIN_TERMINAL_SCROLLBACK_LINES=%d", opts.ScrollbackLines))
	}
	cmd := exec.Command(bin)
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, err
	}
	base := "http://" + addr
	ready := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		logFile.Close()
		return nil, fmt.Errorf("dunlin did not become healthy; log: %s", tailFile(logPath))
	}
	jar, _ := cookiejar.New(nil)
	return &daemon{
		cmd: cmd, addr: addr, base: base,
		client:  &http.Client{Jar: jar, Timeout: 60 * time.Second},
		dataDir: dataDir, logPath: logPath,
	}, nil
}

func (d *daemon) stop() {
	if d.cmd != nil && d.cmd.Process != nil {
		_ = d.cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() { _ = d.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = d.cmd.Process.Kill()
			<-done
		}
	}
	_ = os.RemoveAll(d.dataDir)
}

func (d *daemon) rss() (rssSample, error) { return readRSS(d.cmd.Process.Pid) }

func (d *daemon) do(method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, d.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if d.csrf != "" {
		req.Header.Set("X-CSRF-Token", d.csrf)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data, nil
}

func (d *daemon) setupAdmin() error {
	status, body, err := d.do("POST", "/api/v1/auth/setup", map[string]string{
		"username": "admin", "password": "correct-horse-battery",
	})
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("setup: %d %s", status, body)
	}
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return err
	}
	d.csrf = out.CSRFToken
	return nil
}

// addHost creates a host, sets its password and trusts its host key through
// the normal API flow. It returns the host id.
func (d *daemon) addHost(name string, srv *sshtest.Server) (int64, error) {
	status, body, err := d.do("POST", "/api/v1/hosts", map[string]any{
		"name": name, "address": srv.Host(), "port": srv.Port(), "username": "deploy",
		"term": "xterm-256color", "env": map[string]string{}, "group_id": nil, "sort_order": 0,
		"color": "", "icon": "", "notes": "", "auth_type": "password", "jump_host_id": nil,
		"proxy_type": "none", "proxy_host": "", "proxy_port": 0, "proxy_username": "",
	})
	if err != nil {
		return 0, err
	}
	if status != http.StatusCreated {
		return 0, fmt.Errorf("create host: %d %s", status, body)
	}
	var host struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &host); err != nil {
		return 0, err
	}
	status, body, err = d.do("PUT", fmt.Sprintf("/api/v1/hosts/%d/credential", host.ID), map[string]string{"password": "ssh-pass-123"})
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("set credential: %d %s", status, body)
	}
	status, body, err = d.do("POST", fmt.Sprintf("/api/v1/hosts/%d/test", host.ID), nil)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("host test: %d %s", status, body)
	}
	var test struct {
		OK           bool   `json:"ok"`
		Code         string `json:"code"`
		PendingToken string `json:"pending_token"`
	}
	if err := json.Unmarshal(body, &test); err != nil {
		return 0, err
	}
	if !test.OK {
		if test.Code != "host_key_unverified" || test.PendingToken == "" {
			return 0, fmt.Errorf("host test: %s", body)
		}
		status, body, err = d.do("POST", "/api/v1/known-hosts/trust", map[string]string{"token": test.PendingToken})
		if err != nil {
			return 0, err
		}
		if status != http.StatusOK {
			return 0, fmt.Errorf("trust: %d %s", status, body)
		}
	}
	return host.ID, nil
}

func (d *daemon) createSession(hostID int64) (string, error) {
	status, body, err := d.do("POST", "/api/v1/terminal/sessions", map[string]any{"host_id": hostID, "cols": 120, "rows": 40})
	if err != nil {
		return "", err
	}
	if status != http.StatusCreated {
		return "", fmt.Errorf("create session: %d %s", status, body)
	}
	var view struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &view); err != nil {
		return "", err
	}
	return view.ID, nil
}

// attachWS dials the session WebSocket and waits for its hello frame.
func (d *daemon) attachWS(id string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u := strings.Replace(d.base, "http://", "ws://", 1) + "/api/v1/terminal/sessions/" + id + "/ws"
	conn, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPClient: d.client, HTTPHeader: http.Header{"Origin": {d.base}},
	})
	if err != nil {
		return nil, err
	}
	// Drain the hello/replay/snapshot frames so the connection is fully set up.
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			conn.CloseNow()
			return nil, err
		}
		if typ == websocket.MessageText && bytes.Contains(data, []byte(`"type":"hello"`)) {
			return conn, nil
		}
	}
}

// fillReplay pushes approximately bytesWanted bytes of output through an
// attached session (the echo shell sends it back) so the replay ring and VT
// scrollback are populated. It then resizes the session and waits until the
// new size is visible through the API; the server handles client frames in
// order, so that acts as a barrier proving all earlier input was consumed and
// the echo was fed into the session.
func (d *daemon) fillReplay(id string, bytesWanted int) error {
	conn, err := d.attachWS(id)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	line := []byte("0123456789abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ\r\n")
	chunk := bytes.Repeat(line, 32) // 2.5 KiB
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	// Read frames in the background so the server's output queue never fills
	// and blocks (backpressure would otherwise make this slow).
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()
	sent := 0
	for sent < bytesWanted {
		if err := conn.Write(ctx, websocket.MessageBinary, chunk); err != nil {
			return err
		}
		sent += len(chunk)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":121,"rows":40}`)); err != nil {
		return err
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		status, body, err := d.do("GET", "/api/v1/terminal/sessions/"+id, nil)
		if err != nil {
			return err
		}
		if status == http.StatusOK && bytes.Contains(body, []byte(`"cols":121`)) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("session did not acknowledge input (status %d)", status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// newEchoSSHServer is an in-process SSH server that echoes shell input, returns
// a fixed monitoring sample for exec, and serves an SFTP root.
func newEchoSSHServer(root string) (*sshtest.Server, error) {
	return sshtest.NewServer(sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		SFTPRoot: root,
		ShellHandler: func(sh *sshtest.Shell) {
			buf := make([]byte, 32*1024)
			for {
				n, err := sh.Read(buf)
				if n > 0 {
					if _, werr := sh.Write(buf[:n]); werr != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		},
		ExecHandler: func(ex *sshtest.Exec, cmd string) {
			_, _ = io.Copy(io.Discard, ex)
			_, _ = ex.WriteString(monitoringOutput)
			_ = ex.Exit(0)
		},
	})
}

// result is one scenario's measurements.
type result struct {
	Scenario string         `json:"scenario"`
	Params   map[string]any `json:"params"`
	Idle     rssSample      `json:"idle"`
	After    rssSample      `json:"after"`
	DeltaKiB int64          `json:"delta_kib"`
	Extra    map[string]any `json:"extra,omitempty"`
}

func main() {
	only := flag.String("only", "", "comma-separated scenario names (default: all)")
	binFlag := flag.String("bin", "", "path to a prebuilt dunlin binary (default: build ./cmd/dunlin)")
	sessions := flag.Int("sessions", 5, "number of terminal sessions for the sessions scenario")
	sftpConcurrency := flag.Int("sftp", 2, "concurrent SFTP downloads")
	hostsCount := flag.Int("hosts", 1, "number of monitored hosts")
	scrollback := flag.Int("scrollback", 5000, "DUNLIN_TERMINAL_SCROLLBACK_LINES for the sessions scenario")
	jsonOut := flag.Bool("json", false, "print result as JSON")
	flag.Parse()

	bin := *binFlag
	if bin == "" {
		if _, err := os.Stat("go.mod"); err != nil {
			fmt.Fprintln(os.Stderr, "run from backend/ (go.mod not found) or pass -bin")
			os.Exit(1)
		}
		bin = filepath.Join(os.TempDir(), "dunlin-memprobe-bin")
		build := exec.Command("go", "build", "-o", bin, "./cmd/dunlin")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "build dunlin: %v\n%s", err, out)
			os.Exit(1)
		}
	}

	all := []string{"idle", "sessions", "sftp", "monitoring"}
	selected := all
	if *only != "" {
		selected = strings.Split(*only, ",")
	}

	var results []result
	failed := false
	for _, name := range selected {
		name = strings.TrimSpace(name)
		var res result
		var err error
		switch name {
		case "idle":
			res, err = scenarioIdle(bin)
		case "sessions":
			res, err = scenarioSessions(bin, *sessions, *scrollback)
		case "sftp":
			res, err = scenarioSFTP(bin, *sftpConcurrency)
		case "monitoring":
			res, err = scenarioMonitoring(bin, *hostsCount)
		default:
			err = fmt.Errorf("unknown scenario %q", name)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "scenario %s: %v\n", name, err)
			failed = true
			continue
		}
		results = append(results, res)
	}
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
	} else {
		for _, r := range results {
			fmt.Printf("== %s ==\n", r.Scenario)
			for k, v := range r.Params {
				fmt.Printf("  %s=%v\n", k, v)
			}
			fmt.Printf("  idle  RSS=%d KiB HWM=%d KiB anon=%d file=%d\n", r.Idle.RSSKiB, r.Idle.HWMKiB, r.Idle.AnonKiB, r.Idle.FileKiB)
			fmt.Printf("  after RSS=%d KiB HWM=%d KiB anon=%d file=%d\n", r.After.RSSKiB, r.After.HWMKiB, r.After.AnonKiB, r.After.FileKiB)
			fmt.Printf("  delta RSS=%+d KiB\n", r.DeltaKiB)
			for k, v := range r.Extra {
				fmt.Printf("  %s=%v\n", k, v)
			}
		}
	}
	if failed {
		os.Exit(1)
	}
}

// scenarioIdle starts the binary, waits for it to serve /healthz and samples
// RSS with no sessions, no SFTP and monitoring disabled. The admin is created
// first so the reading is that of a usable (initialized) instance.
func scenarioIdle(bin string) (result, error) {
	d, err := startDaemon(bin, startOptions{MonitoringEnabled: false})
	if err != nil {
		return result{}, err
	}
	defer d.stop()
	if err := d.setupAdmin(); err != nil {
		return result{}, err
	}
	// Let startup/GC/argon2 memory release settle.
	time.Sleep(1500 * time.Millisecond)
	idle, err := d.rss()
	if err != nil {
		return result{}, err
	}
	return result{
		Scenario: "idle",
		Params:   map[string]any{"monitoring": false, "sessions": 0, "state": "initialized, no requests in flight"},
		Idle:     idle, After: idle,
	}, nil
}

func scenarioSessions(bin string, count, scrollback int) (result, error) {
	root, err := os.MkdirTemp("", "dunlin-memprobe-sftp-")
	if err != nil {
		return result{}, err
	}
	defer os.RemoveAll(root)
	srv, err := newEchoSSHServer(root)
	if err != nil {
		return result{}, err
	}
	defer srv.Close()
	d, err := startDaemon(bin, startOptions{
		MonitoringEnabled: false,
		ReplayBytes:       2 << 20,
		MaxSessions:       maxInt(count+2, 4),
		ScrollbackLines:   scrollback,
	})
	if err != nil {
		return result{}, err
	}
	defer d.stop()
	if err := d.setupAdmin(); err != nil {
		return result{}, err
	}
	hostID, err := d.addHost("echo", srv)
	if err != nil {
		return result{}, err
	}
	time.Sleep(500 * time.Millisecond)
	idle, err := d.rss()
	if err != nil {
		return result{}, err
	}
	for i := 0; i < count; i++ {
		id, err := d.createSession(hostID)
		if err != nil {
			return result{}, fmt.Errorf("create session %d: %w", i, err)
		}
		if err := d.fillReplay(id, 512*1024); err != nil {
			return result{}, fmt.Errorf("fill replay %d: %w", i, err)
		}
	}
	// The sockets were closed by fillReplay, so the sessions are suspended
	// with their SSH shells, VT screens and replay rings still in memory.
	time.Sleep(700 * time.Millisecond)
	after, err := d.rss()
	if err != nil {
		return result{}, err
	}
	return result{
		Scenario: "sessions",
		Params: map[string]any{
			"sessions": count, "replay_bytes_per_session": 2 << 20,
			"output_filled_per_session_kib": 512, "scrollback_lines": scrollback,
			"state": "suspended (socket closed after output)",
		},
		Idle: idle, After: after, DeltaKiB: after.RSSKiB - idle.RSSKiB,
		Extra: map[string]any{"per_session_delta_kib": float64(after.RSSKiB-idle.RSSKiB) / float64(count)},
	}, nil
}

func scenarioSFTP(bin string, concurrency int) (result, error) {
	root, err := os.MkdirTemp("", "dunlin-memprobe-sftp-")
	if err != nil {
		return result{}, err
	}
	defer os.RemoveAll(root)
	// 8 MiB file to transfer; with a 32 KiB streaming buffer the expected
	// resident cost is tiny, and the probe proves it.
	const fileSize = 8 << 20
	payload := bytes.Repeat([]byte("dunlin sftp streaming payload\n"), fileSize/30+2)[:fileSize]
	if err := os.WriteFile(filepath.Join(root, "big.bin"), payload, 0o644); err != nil {
		return result{}, err
	}
	srv, err := newEchoSSHServer(root)
	if err != nil {
		return result{}, err
	}
	defer srv.Close()
	d, err := startDaemon(bin, startOptions{MonitoringEnabled: false})
	if err != nil {
		return result{}, err
	}
	defer d.stop()
	if err := d.setupAdmin(); err != nil {
		return result{}, err
	}
	hostID, err := d.addHost("sftp", srv)
	if err != nil {
		return result{}, err
	}
	time.Sleep(500 * time.Millisecond)
	idle, err := d.rss()
	if err != nil {
		return result{}, err
	}
	downloadURL := fmt.Sprintf("%s/api/v1/sftp/hosts/%d/download?path=big.bin", d.base, hostID)
	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, concurrency)
	var total int64
	var mu sync.Mutex
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := d.client.Get(downloadURL)
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("download status %d", resp.StatusCode)
				return
			}
			n, err := io.Copy(io.Discard, resp.Body)
			if err != nil {
				errs <- err
				return
			}
			mu.Lock()
			total += n
			mu.Unlock()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		return result{}, err
	}
	elapsed := time.Since(start)
	time.Sleep(500 * time.Millisecond)
	after, err := d.rss()
	if err != nil {
		return result{}, err
	}
	throughputMiB := float64(total) / (1 << 20) / elapsed.Seconds()
	return result{
		Scenario: "sftp",
		Params: map[string]any{
			"concurrent_downloads": concurrency, "file_size_bytes": fileSize,
			"stream_buffer_bytes": 32 << 10,
		},
		Idle: idle, After: after, DeltaKiB: after.RSSKiB - idle.RSSKiB,
		Extra: map[string]any{
			"bytes_transferred":     total,
			"elapsed_ms":            elapsed.Milliseconds(),
			"throughput_mib_s":      throughputMiB,
			"per_request_delta_kib": float64(after.RSSKiB-idle.RSSKiB) / float64(concurrency),
		},
	}, nil
}

func scenarioMonitoring(bin string, hostsCount int) (result, error) {
	root, err := os.MkdirTemp("", "dunlin-memprobe-sftp-")
	if err != nil {
		return result{}, err
	}
	defer os.RemoveAll(root)
	srv, err := newEchoSSHServer(root)
	if err != nil {
		return result{}, err
	}
	defer srv.Close()
	// The collector's first scheduled sweep happens one interval after start;
	// 2s keeps the probe fast. Production default is 60s.
	d, err := startDaemon(bin, startOptions{MonitoringEnabled: true, MonitoringInterval: "2s"})
	if err != nil {
		return result{}, err
	}
	defer d.stop()
	if err := d.setupAdmin(); err != nil {
		return result{}, err
	}
	for i := 0; i < hostsCount; i++ {
		if _, err := d.addHost(fmt.Sprintf("mon-%d", i), srv); err != nil {
			return result{}, err
		}
	}
	time.Sleep(300 * time.Millisecond)
	idle, err := d.rss()
	if err != nil {
		return result{}, err
	}
	// Wait until each host has a stored sample, then read history/latest/
	// processes a few times, as the monitoring UI would.
	deadline := time.Now().Add(20 * time.Second)
	for i := 0; i < hostsCount; i++ {
		for {
			st, latest, err := d.do("GET", fmt.Sprintf("/api/v1/hosts/%d/monitoring/latest", i+1), nil)
			if err == nil && st == http.StatusOK &&
				bytes.Contains(latest, []byte(`"sample"`)) && !bytes.Contains(latest, []byte(`"sample":null`)) {
				break
			}
			if time.Now().After(deadline) {
				return result{}, fmt.Errorf("monitoring never collected for host %d; log: %s", i+1, tailFile(d.logPath))
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	for i := 0; i < 5; i++ {
		for h := 0; h < hostsCount; h++ {
			_, _, _ = d.do("GET", fmt.Sprintf("/api/v1/hosts/%d/monitoring/history?range=1h", h+1), nil)
			_, _, _ = d.do("GET", fmt.Sprintf("/api/v1/hosts/%d/monitoring/latest", h+1), nil)
			_, _, _ = d.do("GET", fmt.Sprintf("/api/v1/hosts/%d/monitoring/processes", h+1), nil)
		}
	}
	time.Sleep(500 * time.Millisecond)
	after, err := d.rss()
	if err != nil {
		return result{}, err
	}
	return result{
		Scenario: "monitoring",
		Params: map[string]any{
			"hosts": hostsCount, "interval": "2s (probe; production 60s)", "top_n": 5,
			"retention": "8760h", "samples_per_host": ">=1",
		},
		Idle: idle, After: after, DeltaKiB: after.RSSKiB - idle.RSSKiB,
	}, nil
}

func freeAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr, nil
}

func tailFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	return strings.Join(lines, " | ")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
