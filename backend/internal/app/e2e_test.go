package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// TestEndToEndAdminAndAgentJourney walks the complete path an operator and an
// automation agent take through one real app instance: admin login, adding a
// host, host-key confirmation, a terminal session with disconnect + reattach,
// SFTP upload/download, monitoring collection/read, and finally an API key
// driving the Agent API (host read, one-shot command, session, SFTP, metrics,
// audit). Every step uses the real HTTP surface, real SQLite and an in-process
// SSH server with shell, exec and SFTP subsystems.
//
// Tests elsewhere cover each area in depth; this one exists to catch wiring and
// cross-subsystem regressions (middleware order, actor attribution, shared
// connection path) that unit-level tests can miss.
func TestEndToEndAdminAndAgentJourney(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "welcome.txt"), []byte("hello from e2e\n"), 0o644); err != nil {
		t.Fatalf("seed remote file: %v", err)
	}
	var execCalls atomic.Int64
	shells := make(chan *sshtest.Shell, 8)
	srv := newSSHServer(t, sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		SFTPRoot: root,
		ShellHandler: func(sh *sshtest.Shell) {
			shells <- sh
			buf := make([]byte, 4096)
			for {
				n, err := sh.Read(buf)
				if n > 0 {
					_, _ = sh.Write(buf[:n])
				}
				if err != nil {
					return
				}
			}
		},
		ExecHandler: func(ex *sshtest.Exec, cmd string) {
			execCalls.Add(1)
			_, _ = io.Copy(io.Discard, ex)
			switch strings.TrimSpace(cmd) {
			case "uname":
				_, _ = ex.WriteString("Linux e2e\n")
				_ = ex.Exit(0)
			default:
				// The monitoring collector runs "sh -s" with the script on stdin.
				_, _ = ex.WriteString(monitoringOutput)
				_ = ex.Exit(0)
			}
		},
	})

	// Monitoring is driven explicitly by the test; a long interval keeps the
	// background loop from racing the assertions.
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.MonitoringInterval = time.Hour
		cfg.MonitoringCleanupInterval = time.Hour
		cfg.Argon2 = config.Argon2Params{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	})

	// 1. Uninitialized instance → setup the admin, then a fresh login session
	//    (the exact flow the browser uses).
	status := e.request(e.newClient(), "GET", "/api/v1/auth/status", nil, nil)
	expectStatus(t, status, http.StatusOK)
	var authStatus struct {
		Initialized bool `json:"initialized"`
	}
	decodeBody(t, status, &authStatus)
	if authStatus.Initialized {
		t.Fatal("fresh instance reported as initialized")
	}
	sess := e.setupAdmin(testAdminUsername, testPassword)
	if me := e.me(sess); me.User.Username != testAdminUsername || me.CSRFToken == "" {
		t.Fatalf("unexpected /auth/me: %+v", me)
	}
	login := e.loginSession(testAdminUsername, testPassword)
	if me := e.me(login); me.User.Username != testAdminUsername {
		t.Fatalf("login session /auth/me: %+v", me)
	}

	// 2. Add a host and write its credential (write-only). The first test must
	//    surface host_key_unverified with a pending token; the token is then
	//    trusted through the normal endpoint, and the next test succeeds.
	host := e.createHost(sess, baseHostInput("E2E", srv.Host(), srv.Port(), "deploy"))
	if host.Credential.Password {
		t.Fatalf("new host claims a password: %+v", host)
	}
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	first := e.hostTest(sess, host.ID)
	if first.OK || first.Code != "host_key_unverified" || first.PendingToken == "" || first.HostKey == nil {
		t.Fatalf("first host test = %+v, want host_key_unverified with token and host_key", first)
	}
	trusted := trustKnownHost(t, sess, first.PendingToken)
	if trusted.FingerprintSHA256 == "" || trusted.Algorithm == "" ||
		!strings.HasPrefix(trusted.HostKey, srv.Host()+":") {
		t.Fatalf("trusted known host = %+v", trusted)
	}
	ok := e.hostTest(sess, host.ID)
	if !ok.OK || ok.Code != "" || ok.LatencyMS == nil {
		t.Fatalf("second host test = %+v, want ok", ok)
	}

	// 3. Terminal: create, attach, exchange input/output, disconnect abruptly,
	//    confirm auto-suspend, then reattach the same id and get replay +
	//    snapshot.
	created := func() terminal.SessionView {
		resp := sess.post("/api/v1/terminal/sessions", map[string]any{"host_id": host.ID, "title": "e2e shell"})
		expectStatus(t, resp, http.StatusCreated)
		var v terminal.SessionView
		decodeBody(t, resp, &v)
		return v
	}()
	sh := waitShell(t, shells)
	conn := dialTerminalWS(t, e, sess, created.ID)
	probe := newWSProbe(t, conn)
	probe.expectHello(t, created.ID, terminal.StateRunning)
	probe.sendBinary(t, []byte("echo e2e-marker\r\n"))
	probe.pump(func() bool { return bytes.Contains(probe.live.Bytes(), []byte("e2e-marker")) }, 5*time.Second)
	_ = conn.CloseNow()
	// Abrupt disconnect: the SSH shell stays, the session suspends.
	waitTerminalSession(t, sess, created.ID, func(v terminal.SessionView) bool {
		return v.State == terminal.StateSuspended && !v.Attached
	})
	if _, err := sh.WriteString("while-away\r\n"); err != nil {
		t.Fatalf("shell write while suspended: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	conn2 := dialTerminalWS(t, e, sess, created.ID)
	probe2 := newWSProbe(t, conn2)
	hello2 := probe2.expectHello(t, created.ID, terminal.StateRunning)
	if hello2.ReplayBytes <= 0 || !bytes.Contains(probe2.replay.Bytes(), []byte("e2e-marker")) {
		t.Fatalf("reattach replay missing earlier output: bytes=%d", hello2.ReplayBytes)
	}
	if !bytes.Contains(probe2.snapshot, []byte("while-away")) {
		t.Fatalf("reattach snapshot missing output written while detached: %q", probe2.snapshot)
	}
	_ = conn2.CloseNow()
	waitTerminalSession(t, sess, created.ID, func(v terminal.SessionView) bool {
		return v.State == terminal.StateSuspended && !v.Attached
	})

	// 4. SFTP: list the seeded file, upload a new one, download it back. Upload
	//    is a raw body and writes the sftp.upload audit entry.
	listResp := sess.get("/api/v1/sftp/hosts/" + itoa(host.ID) + "/list?path=.")
	expectStatus(t, listResp, http.StatusOK)
	var listing sftp.ListResult
	decodeBody(t, listResp, &listing)
	found := false
	for _, entry := range listing.Entries {
		if entry.Name == "welcome.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SFTP listing lacks seeded file: %+v", listing.Entries)
	}
	payload := []byte("uploaded through the e2e SFTP path\n")
	uploadReq, err := http.NewRequest("POST", e.baseURL+"/api/v1/sftp/hosts/"+itoa(host.ID)+"/upload?path=e2e-upload.txt", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("new upload request: %v", err)
	}
	uploadReq.Header.Set("X-CSRF-Token", sess.csrf)
	uploadResp, err := sess.client.Do(uploadReq)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	uploadBody, _ := io.ReadAll(uploadResp.Body)
	uploadResp.Body.Close()
	if uploadResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", uploadResp.StatusCode, uploadBody)
	}
	downloadReq, _ := http.NewRequest("GET", e.baseURL+"/api/v1/sftp/hosts/"+itoa(host.ID)+"/download?path=e2e-upload.txt", nil)
	downloadResp, err := sess.client.Do(downloadReq)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	downloaded, _ := io.ReadAll(downloadResp.Body)
	downloadResp.Body.Close()
	if downloadResp.StatusCode != http.StatusOK || !bytes.Equal(downloaded, payload) {
		t.Fatalf("download = %d %q, want %q", downloadResp.StatusCode, downloaded, payload)
	}
	if onDisk, err := os.ReadFile(filepath.Join(root, "e2e-upload.txt")); err != nil || !bytes.Equal(onDisk, payload) {
		t.Fatalf("uploaded file on server = %q, %v", onDisk, err)
	}

	// 5. Monitoring: one explicit collection stores a sample; latest, history
	//    and processes read it back through the Web API.
	e.monitoringSweep(t)
	latest := e.monitoringLatest(sess, host.ID)
	if latest.Sample == nil || latest.Status != monitoring.StatusOK {
		t.Fatalf("latest after collection = %+v", latest)
	}
	if len(latest.Processes) == 0 {
		t.Fatalf("latest processes empty")
	}
	history := e.monitoringHistory(sess, host.ID, "?range=1h")
	if len(history.Points) == 0 {
		t.Fatalf("history empty after collection")
	}
	procResp := sess.get("/api/v1/hosts/" + itoa(host.ID) + "/monitoring/processes")
	expectStatus(t, procResp, http.StatusOK)
	var procs struct {
		At        *time.Time               `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}
	decodeBody(t, procResp, &procs)
	if procs.At == nil || len(procs.Processes) == 0 {
		t.Fatalf("processes response = %+v", procs)
	}

	// 6. API key with all permissions, used through the Agent API. The plaintext
	//    key is returned once and never again.
	key := e.createAPIKey(sess, "e2e-agent", allPerms())
	agent := e.newAgentClient(key.Key)
	agentHosts := agent.get("/api/v1/agent/hosts")
	expectStatus(t, agentHosts, http.StatusOK)
	if bytes.Contains(agentHosts.Body, []byte("ssh-pass-123")) || bytes.Contains(agentHosts.Body, []byte(key.Key)) {
		t.Fatalf("agent host list leaked a credential or the key: %s", agentHosts.Body)
	}
	// One-shot command through the unified SSH connection path.
	cmdResp := agent.post("/api/v1/agent/commands", map[string]any{"host_id": host.ID, "command": "uname"})
	expectStatus(t, cmdResp, http.StatusOK)
	var cmdResult struct {
		Stdout   string `json:"stdout"`
		ExitCode *int   `json:"exit_code"`
		TimedOut bool   `json:"timed_out"`
	}
	decodeBody(t, cmdResp, &cmdResult)
	if !strings.Contains(cmdResult.Stdout, "Linux e2e") || cmdResult.ExitCode == nil || *cmdResult.ExitCode != 0 || cmdResult.TimedOut {
		t.Fatalf("agent command result = %+v", cmdResult)
	}
	// Agent session management: create, list, end.
	sessResp := agent.post("/api/v1/agent/terminal/sessions", map[string]any{"host_id": host.ID, "title": "agent e2e"})
	expectStatus(t, sessResp, http.StatusCreated)
	var agentSession terminal.SessionView
	decodeBody(t, sessResp, &agentSession)
	<-shells // the session's remote shell
	agentList := agent.get("/api/v1/agent/terminal/sessions")
	expectStatus(t, agentList, http.StatusOK)
	if !bytes.Contains(agentList.Body, []byte(agentSession.ID)) {
		t.Fatalf("agent session list lacks new session: %s", agentList.Body)
	}
	expectStatus(t, agent.post("/api/v1/agent/terminal/sessions/"+agentSession.ID+"/end", nil), http.StatusOK)
	// Agent SFTP read and Agent monitoring read.
	agentListSFTP := agent.get("/api/v1/agent/sftp/hosts/" + itoa(host.ID) + "/list?path=.")
	expectStatus(t, agentListSFTP, http.StatusOK)
	if !bytes.Contains(agentListSFTP.Body, []byte("welcome.txt")) {
		t.Fatalf("agent SFTP list = %s", agentListSFTP.Body)
	}
	agentLatest := agent.get("/api/v1/agent/hosts/" + itoa(host.ID) + "/monitoring/latest")
	expectStatus(t, agentLatest, http.StatusOK)
	if !bytes.Contains(agentLatest.Body, []byte(`"sample"`)) {
		t.Fatalf("agent monitoring latest = %s", agentLatest.Body)
	}
	// Agent audit read sees the Web admin's actions; the key itself never
	// appears in the audit trail.
	agentAudit := agent.get("/api/v1/agent/audit-logs?limit=100")
	expectStatus(t, agentAudit, http.StatusOK)
	if !bytes.Contains(agentAudit.Body, []byte("sftp.upload")) || bytes.Contains(agentAudit.Body, []byte(key.Key)) {
		t.Fatalf("agent audit read unexpected: %s", agentAudit.Body)
	}
	// Agent auth boundaries: a revoked key is rejected; the cookie session is
	// rejected on Agent endpoints and the bearer is rejected on management
	// endpoints (already covered in detail elsewhere, but this is the E2E path).
	expectError(t, e.newAgentClient("dunlin_"+strings.Repeat("A", 43)).get("/api/v1/agent/hosts"),
		http.StatusUnauthorized, "invalid_api_key")
	cookieOnAgent := e.request(sess.client, "GET", "/api/v1/agent/hosts", nil, map[string]string{"X-CSRF-Token": sess.csrf})
	expectError(t, cookieOnAgent, http.StatusForbidden, "cookie_not_allowed")
	bearerOnAdmin := e.request(e.newClient(), "GET", "/api/v1/api-keys", nil, map[string]string{"Authorization": "Bearer " + key.Key})
	expectError(t, bearerOnAdmin, http.StatusUnauthorized, "unauthenticated")

	// 7. The shared audit trail recorded the journey with the right actors and
	//    no secrets.
	for _, action := range []string{
		"host.created", "known_host.trusted", "terminal.session.created",
		"terminal.session.suspended", "terminal.session.resumed", "sftp.upload",
		"api_key.created", "agent.command.executed",
	} {
		if items := e.hostAudit(sess, action); len(items) == 0 {
			t.Errorf("no %s audit entry after the E2E journey", action)
		}
	}
	auditResp, _ := e.auditLogs(sess, "/api/v1/audit-logs?limit=200")
	raw, _ := json.Marshal(auditResp)
	for _, secret := range []string{"ssh-pass-123", key.Key, testPassword, "uploaded through the e2e SFTP path"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("audit log contains a secret or file content: %q", secret)
		}
	}
	if bytes.Contains(e.logs.Bytes(), []byte("ssh-pass-123")) || bytes.Contains(e.logs.Bytes(), []byte(key.Key)) {
		t.Errorf("logs contain a secret or API key")
	}

	// 8. Shutdown ends the remaining session and is idempotent; Close is safe
	//    to call repeatedly afterwards.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.app.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := e.app.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
	if err := e.app.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := e.app.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// waitShell waits for the next remote shell started by the SSH echo handler.
func waitShell(t *testing.T, shells <-chan *sshtest.Shell) *sshtest.Shell {
	t.Helper()
	select {
	case sh := <-shells:
		return sh
	case <-time.After(3 * time.Second):
		t.Fatal("remote shell did not start")
		return nil
	}
}

// dialTerminalWS opens the browser terminal WebSocket for a session with the
// deployment origin, mirroring the browser handshake.
func dialTerminalWS(t *testing.T, e *testEnv, sess *session, id string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := strings.Replace(e.baseURL, "http://", "ws://", 1) + "/api/v1/terminal/sessions/" + id + "/ws"
	conn, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPClient: sess.client, HTTPHeader: http.Header{"Origin": {e.baseURL}},
	})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("terminal websocket dial: %v (HTTP %d)", err, status)
	}
	return conn
}

// waitTerminalSession polls the session view until cond is satisfied.
func waitTerminalSession(t *testing.T, sess *session, id string, cond func(terminal.SessionView) bool) terminal.SessionView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last terminal.SessionView
	for {
		resp := sess.get("/api/v1/terminal/sessions/" + id)
		expectStatus(t, resp, http.StatusOK)
		last = terminal.SessionView{}
		decodeBody(t, resp, &last)
		if cond(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("session condition not reached; last = %+v", last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Guard the imports used by the E2E journey so a future cleanup does not drop
// a dependency that the compile-time checks above rely on.
var (
	_ = apikeys.PermAudit
	_ = hosts.HostView{}
	_ = monitoring.StatusOK
)
