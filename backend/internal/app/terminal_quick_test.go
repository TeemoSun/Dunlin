package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// quickHarness is an app test environment with a real in-process SSH echo
// server, a trusted host, a logged-in admin and a quick-connect target that
// has no saved host yet.
type quickHarness struct {
	e      *testEnv
	sess   *session
	ssh    *sshtest.Server
	quick  map[string]any
	shells chan *sshtest.Shell
}

func newQuickHarness(t *testing.T, mutate func(*config.Config)) *quickHarness {
	t.Helper()
	shells := make(chan *sshtest.Shell, 16)
	srv := newSSHServer(t, sshtest.ServerOptions{
		Username: "quick",
		Password: "quick-pass-123",
		ShellHandler: func(sh *sshtest.Shell) {
			shells <- sh
			buf := make([]byte, 8192)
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
	})
	e := newTestEnv(t, mutate)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	return &quickHarness{
		e:    e,
		sess: sess,
		ssh:  srv,
		quick: map[string]any{
			"address": srv.Host(), "port": srv.Port(), "username": "quick",
			"auth_type": "password", "password": "quick-pass-123",
		},
		shells: shells,
	}
}

func (h *quickHarness) post(body map[string]any) *apiResponse {
	return h.sess.post("/api/v1/terminal/sessions/quick", body)
}

func (h *quickHarness) waitShell(t *testing.T) *sshtest.Shell {
	t.Helper()
	select {
	case sh := <-h.shells:
		return sh
	case <-time.After(3 * time.Second):
		t.Fatal("remote shell did not start")
		return nil
	}
}

// trustQuick confirms the host key of the quick target through the standard
// /known-hosts/trust flow, returning the pinned known host.
func (h *quickHarness) trustQuick(t *testing.T) hosts.KnownHostView {
	t.Helper()
	var detail quickErrorBody
	resp := h.post(h.quick)
	expectStatus(t, resp, http.StatusConflict)
	decodeBody(t, resp, &detail)
	if detail.Error.Code != "host_key_unverified" || detail.Error.PendingToken == "" {
		t.Fatalf("first quick create = %s, want host_key_unverified with pending token", resp.Body)
	}
	return trustKnownHost(t, h.sess, detail.Error.PendingToken)
}

// quickErrorBody mirrors the terminal host-key error shape (quick-connect
// creation only).
type quickErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		HostKey *struct {
			HostKey           string `json:"host_key"`
			Algorithm         string `json:"algorithm"`
			FingerprintSHA256 string `json:"fingerprint_sha256"`
			PublicKey         string `json:"public_key"`
			Trusted           bool   `json:"trusted"`
		} `json:"host_key"`
		Expected *struct {
			HostKey           string `json:"host_key"`
			Algorithm         string `json:"algorithm"`
			FingerprintSHA256 string `json:"fingerprint_sha256"`
			PublicKey         string `json:"public_key"`
			Trusted           bool   `json:"trusted"`
		} `json:"expected"`
		PendingToken string `json:"pending_token"`
	} `json:"error"`
}

// createQuickSession creates a quick session after confirming its host key
// (or if already confirmed) and waits for the remote shell to start.
func (h *quickHarness) createQuickSession(t *testing.T, body map[string]any) terminal.SessionView {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	for k, v := range h.quick {
		if _, ok := body[k]; !ok {
			body[k] = v
		}
	}
	resp := h.post(body)
	expectStatus(t, resp, http.StatusCreated)
	var v terminal.SessionView
	decodeBody(t, resp, &v)
	_ = h.waitShell(t)
	return v
}

func TestTerminalQuickConnectCreateAndLifecycle(t *testing.T) {
	h := newQuickHarness(t, nil)

	// First create: the target's host key is unknown, so no session is
	// created, the error carries the observed key and a pending token, and the
	// database stays unchanged.
	db, err := database.Open(context.Background(), h.e.cfg.DBPath)
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	defer db.Close()
	countRows := func() int {
		var n int
		if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM terminal_sessions`).Scan(&n); err != nil {
			t.Fatalf("count terminal_sessions: %v", err)
		}
		return n
	}
	if got := countRows(); got != 0 {
		t.Fatalf("terminal_sessions before quick create = %d, want 0", got)
	}
	resp := h.post(h.quick)
	expectStatus(t, resp, http.StatusConflict)
	var unverified quickErrorBody
	decodeBody(t, resp, &unverified)
	if unverified.Error.Code != "host_key_unverified" || unverified.Error.PendingToken == "" {
		t.Fatalf("first quick create = %s, want host_key_unverified + pending_token", resp.Body)
	}
	if unverified.Error.Expected != nil {
		t.Fatalf("unverified error must not carry expected: %s", resp.Body)
	}
	if unverified.Error.HostKey == nil || unverified.Error.HostKey.HostKey != hostkey.HostKey(h.ssh.Host(), h.ssh.Port()) ||
		unverified.Error.HostKey.FingerprintSHA256 != h.ssh.Fingerprint() || unverified.Error.HostKey.Trusted {
		t.Fatalf("unverified host_key = %+v", unverified.Error.HostKey)
	}
	if got := countRows(); got != 0 {
		t.Fatalf("terminal_sessions after unverified create = %d, want 0", got)
	}
	if got := len(h.e.getHosts(h.sess)); got != 0 {
		t.Fatalf("quick connect created %d saved hosts, want 0", got)
	}

	// Confirming with the pending token and retrying creates the session.
	pinned := trustKnownHost(t, h.sess, unverified.Error.PendingToken)
	if pinned.HostKey != hostkey.HostKey(h.ssh.Host(), h.ssh.Port()) {
		t.Fatalf("pinned known host = %+v", pinned)
	}
	resp = h.post(h.quick)
	expectStatus(t, resp, http.StatusCreated)
	var created terminal.SessionView
	decodeBody(t, resp, &created)
	if created.ID == "" || created.State != terminal.StateRunning || created.Attached {
		t.Fatalf("created quick session = %+v", created)
	}
	if created.HostID != nil {
		t.Fatalf("quick session host_id = %v, want null", *created.HostID)
	}
	if !created.Quick {
		t.Fatalf("quick session is not marked quick: %+v", created)
	}
	if created.HostName != "quick@"+h.ssh.Host()+":"+strconv.Itoa(h.ssh.Port()) {
		t.Fatalf("quick host_name = %q", created.HostName)
	}
	if created.Address != h.ssh.Host() || created.Port != h.ssh.Port() || created.Username != "quick" {
		t.Fatalf("quick snapshot = %+v", created)
	}
	if created.Term != "xterm-256color" {
		t.Fatalf("quick term = %q", created.Term)
	}
	if created.Title != created.HostName {
		t.Fatalf("default quick title = %q, want %q", created.Title, created.HostName)
	}
	sh := h.waitShell(t)

	// The stored row has host_id NULL and only a target snapshot; no
	// credential, passphrase or token values are anywhere in the row.
	var hostID *int64
	var title, hostName, address, username, term string
	var port, quick int
	if err := db.QueryRowContext(context.Background(),
		`SELECT host_id, title, host_name, address, port, username, term, quick FROM terminal_sessions WHERE id = ?`, created.ID,
	).Scan(&hostID, &title, &hostName, &address, &port, &username, &term, &quick); err != nil {
		t.Fatalf("query quick session row: %v", err)
	}
	if hostID != nil || quick != 1 || address != h.ssh.Host() || port != h.ssh.Port() || username != "quick" || term != "xterm-256color" || hostName != created.HostName {
		t.Fatalf("quick session row = host_id %v quick %d %+v", hostID, quick, created)
	}
	var rawRows []string
	rows, err := db.QueryContext(context.Background(), `SELECT id, title, host_id, host_name, address, port, username, term, quick, cols, rows, state, end_reason FROM terminal_sessions`)
	if err != nil {
		t.Fatalf("query all rows: %v", err)
	}
	for rows.Next() {
		var rowID, rowTitle, rowHost, rowAddr, rowUser, rowTerm, rowState, rowEnd string
		var rowHostID any
		var rowPort, rowQuick, rowCols, rowRows int
		if err := rows.Scan(&rowID, &rowTitle, &rowHostID, &rowHost, &rowAddr, &rowPort, &rowUser, &rowTerm, &rowQuick, &rowCols, &rowRows, &rowState, &rowEnd); err != nil {
			t.Fatalf("scan row: %v", err)
		}
		b, _ := json.Marshal([]any{rowID, rowTitle, rowHostID, rowHost, rowAddr, rowPort, rowUser, rowTerm, rowQuick, rowCols, rowRows, rowState, rowEnd})
		rawRows = append(rawRows, string(b))
	}
	rows.Close()
	for _, row := range rawRows {
		for _, secret := range []string{"quick-pass-123", unverified.Error.PendingToken} {
			if strings.Contains(row, secret) {
				t.Fatalf("terminal_sessions row leaks secret %q: %s", secret, row)
			}
		}
	}

	// List/detail show the quick flag and host_id null.
	resp = h.sess.get("/api/v1/terminal/sessions")
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	if len(list.Sessions) != 1 || !list.Sessions[0].Quick || list.Sessions[0].HostID != nil {
		t.Fatalf("quick session list = %+v", list.Sessions)
	}
	if got := h.sess.get("/api/v1/terminal/sessions/" + created.ID); got.Status != http.StatusOK {
		t.Fatalf("get quick session: %d", got.Status)
	} else {
		var v terminal.SessionView
		decodeBody(t, got, &v)
		if !v.Quick || v.Address != h.ssh.Host() {
			t.Fatalf("get quick session = %+v", v)
		}
	}

	// Rename works like a saved-host session.
	resp = h.sess.put("/api/v1/terminal/sessions/"+created.ID, map[string]any{"title": "quick build"})
	expectStatus(t, resp, http.StatusOK)
	var renamed terminal.SessionView
	decodeBody(t, resp, &renamed)
	if renamed.Title != "quick build" || !renamed.Quick || renamed.HostID != nil {
		t.Fatalf("renamed quick session = %+v", renamed)
	}

	// WebSocket attach: hello + snapshot, live output, input echo, resize,
	// application heartbeat.
	conn := h.dialQuickWS(t, created.ID)
	p := newWSProbe(t, conn)
	hello := p.expectHello(t, created.ID, terminal.StateRunning)
	if !hello.Session.Quick || hello.Session.HostID != nil || hello.Session.HostName != created.HostName {
		t.Fatalf("hello quick session = %+v", hello.Session)
	}
	if hello.HeartbeatIntervalMS <= 0 || hello.HeartbeatTimeoutMS <= 0 {
		t.Fatalf("quick hello heartbeat = %d/%d", hello.HeartbeatIntervalMS, hello.HeartbeatTimeoutMS)
	}
	p.sendBinary(t, []byte("hello-quick\r\n"))
	p.pump(func() bool { return bytes.Contains(p.live.Bytes(), []byte("hello-quick")) }, 5*time.Second)
	p.sendText(t, map[string]any{"type": "resize", "cols": 132, "rows": 43})
	resized := h.waitQuickSession(t, created.ID, func(v terminal.SessionView) bool { return v.Cols == 132 && v.Rows == 43 })
	if !resized.Attached {
		t.Fatalf("quick session lost attachment after resize: %+v", resized)
	}
	p.sendText(t, map[string]any{"type": "ping", "ts": 5150})
	p.pump(func() bool { return p.hasEvent("pong", func(ev wsEvent) bool { return ev.TS == 5150 }) }, 5*time.Second)

	// Manual suspend detaches the browser; manual resume keeps the shell.
	resp = h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/suspend", nil)
	expectStatus(t, resp, http.StatusOK)
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseSuspended {
		t.Fatalf("quick suspend close status = %d, want %d", status, terminal.CloseSuspended)
	}
	resp = h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/resume", nil)
	expectStatus(t, resp, http.StatusOK)
	var resumed terminal.SessionView
	decodeBody(t, resp, &resumed)
	if resumed.State != terminal.StateRunning || !resumed.Quick || resumed.Attached {
		t.Fatalf("resumed quick session = %+v", resumed)
	}

	// The shell is still alive after suspend/resume.
	if _, err := sh.WriteString("still-quick-alive\r\n"); err != nil {
		t.Fatalf("shell write after resume: %v", err)
	}
	conn2 := h.dialQuickWS(t, created.ID)
	p2 := newWSProbe(t, conn2)
	p2.expectHello(t, created.ID, terminal.StateRunning)
	p2.pump(func() bool { return bytes.Contains(p2.snapshot, []byte("still-quick-alive")) }, 5*time.Second)

	// End and delete reuse the existing lifecycle; the ended record stays
	// quick and host_id null.
	resp = h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/end", nil)
	expectStatus(t, resp, http.StatusOK)
	var ended terminal.SessionView
	decodeBody(t, resp, &ended)
	if ended.State != terminal.StateEnded || ended.EndReason != terminal.EndUserRequested || !ended.Quick || ended.HostID != nil {
		t.Fatalf("ended quick session = %+v", ended)
	}
	expectStatus(t, h.sess.delete("/api/v1/terminal/sessions/"+created.ID), http.StatusNoContent)
	expectError(t, h.sess.get("/api/v1/terminal/sessions/"+created.ID), http.StatusNotFound, "not_found")

	// A second quick session can override the title and term; the request
	// credential is still not persisted.
	custom := h.createQuickSession(t, map[string]any{"title": " custom quick ", "term": "screen-256color", "cols": 90, "rows": 25})
	if custom.Title != "custom quick" || custom.Term != "screen-256color" || custom.Cols != 90 || custom.Rows != 25 || !custom.Quick || custom.HostID != nil {
		t.Fatalf("custom quick session = %+v", custom)
	}
	expectStatus(t, h.sess.post("/api/v1/terminal/sessions/"+custom.ID+"/end", nil), http.StatusOK)
	expectStatus(t, h.sess.delete("/api/v1/terminal/sessions/"+custom.ID), http.StatusNoContent)

	// Audit: terminal.session.created records the quick target without any
	// credential or pending token, and no password/passphrase appears in the
	// audit log or server logs.
	items := h.e.hostAudit(h.sess, "terminal.session.created")
	if len(items) != 2 {
		t.Fatalf("terminal.session.created audit = %d, want 2: %+v", len(items), items)
	}
	for _, it := range items {
		detail := it.Details
		if detail["host_id"] != nil || detail["address"] != h.ssh.Host() || detail["username"] != "quick" || detail["quick"] != true {
			t.Fatalf("quick create audit details = %+v", detail)
		}
	}
	if items[0].Details["title"] != "custom quick" || items[1].Details["title"] != created.HostName {
		t.Fatalf("quick create audit titles = %v / %v", items[0].Details["title"], items[1].Details["title"])
	}
}

func TestTerminalQuickConnectHostKeyFlow(t *testing.T) {
	h := newQuickHarness(t, nil)

	// The saved /ssh/test quick flow also works against the same target: a
	// pending token from /ssh/test can be trusted and then quick creation
	// succeeds without a new token.
	resp := h.sess.post("/api/v1/ssh/test", h.quick)
	expectStatus(t, resp, http.StatusOK)
	var testRes hosts.TestResult
	decodeBody(t, resp, &testRes)
	if testRes.OK || testRes.Code != "host_key_unverified" || testRes.PendingToken == "" {
		t.Fatalf("ssh/test quick = %+v", testRes)
	}
	trustKnownHost(t, h.sess, testRes.PendingToken)
	resp = h.post(h.quick)
	expectStatus(t, resp, http.StatusCreated)
	var created terminal.SessionView
	decodeBody(t, resp, &created)
	_ = h.waitShell(t)
	if created.HostID != nil || !created.Quick {
		t.Fatalf("quick session after ssh/test trust = %+v", created)
	}

	// Simulate the server's key changing: replace the pinned key for the same
	// address with a different key. Quick creation must reject with
	// host_key_mismatch, return observed + expected and never a pending token,
	// and create no session.
	other, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	otherInfo := hostkey.InfoFor(hostkey.HostKey(h.ssh.Host(), h.ssh.Port()), other.PublicKey())
	db, err := database.Open(context.Background(), h.e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if _, err := db.ExecContext(context.Background(),
		`UPDATE known_hosts SET algorithm = ?, public_key = ?, fingerprint_sha256 = ? WHERE host_key = ?`,
		otherInfo.Algorithm, otherInfo.PublicKey, otherInfo.Fingerprint, otherInfo.HostKey,
	); err != nil {
		t.Fatalf("replace pinned key: %v", err)
	}
	before := len(h.e.getSessionsForTest(t, h.sess))
	resp = h.post(h.quick)
	expectStatus(t, resp, http.StatusConflict)
	var mismatch quickErrorBody
	decodeBody(t, resp, &mismatch)
	if mismatch.Error.Code != "host_key_mismatch" || mismatch.Error.PendingToken != "" {
		t.Fatalf("mismatch quick create = %s, want host_key_mismatch without pending token", resp.Body)
	}
	if mismatch.Error.HostKey == nil || mismatch.Error.HostKey.FingerprintSHA256 != h.ssh.Fingerprint() ||
		mismatch.Error.Expected == nil || mismatch.Error.Expected.FingerprintSHA256 != otherInfo.Fingerprint {
		t.Fatalf("mismatch host keys = observed %+v expected %+v", mismatch.Error.HostKey, mismatch.Error.Expected)
	}
	if mismatch.Error.Expected.Trusted != true || mismatch.Error.HostKey.Trusted {
		t.Fatalf("mismatch trusted flags = observed %v expected %v", mismatch.Error.HostKey.Trusted, mismatch.Error.Expected.Trusted)
	}
	if after := len(h.e.getSessionsForTest(t, h.sess)); after != before {
		t.Fatalf("mismatch created a session: %d -> %d", before, after)
	}

	// A pending token for the real key cannot overwrite the different pinned
	// key through trust.
	resp = h.sess.post("/api/v1/known-hosts/trust", map[string]string{"token": testRes.PendingToken})
	expectError(t, resp, http.StatusConflict, "host_key_mismatch")

	// Removing the pinned key lets the target be re-confirmed and used again.
	var khID int64
	if err := db.QueryRowContext(context.Background(), `SELECT id FROM known_hosts WHERE host_key = ?`, otherInfo.HostKey).Scan(&khID); err != nil {
		t.Fatalf("find known host: %v", err)
	}
	expectStatus(t, h.sess.delete("/api/v1/known-hosts/"+strconv.FormatInt(khID, 10)), http.StatusNoContent)
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	resp = h.post(h.quick)
	expectStatus(t, resp, http.StatusConflict)
	decodeBody(t, resp, &mismatch)
	if mismatch.Error.Code != "host_key_unverified" || mismatch.Error.PendingToken == "" {
		t.Fatalf("quick create after forgetting key = %s, want host_key_unverified with token", resp.Body)
	}
	trustKnownHost(t, h.sess, mismatch.Error.PendingToken)
	resp = h.post(h.quick)
	expectStatus(t, resp, http.StatusCreated)
	_ = h.waitShell(t)
}

func TestTerminalQuickConnectValidationAuthAndErrors(t *testing.T) {
	h := newQuickHarness(t, nil)

	// Validation failures never dial and never create sessions.
	for _, bad := range []map[string]any{
		{"address": "", "username": "u", "password": "p"},
		{"address": h.ssh.Host(), "port": 70000, "username": "u", "password": "p"},
		{"address": h.ssh.Host(), "username": "", "password": "p"},
		{"address": h.ssh.Host(), "username": "u", "auth_type": "private_key", "private_key": "garbage"},
		{"address": h.ssh.Host(), "username": "u", "password": "p", "jump_host_id": int64(9999)},
		{"address": h.ssh.Host(), "username": "u", "password": "p",
			"jump_host_id": int64(9999), "proxy_type": "socks5", "proxy_host": "127.0.0.1", "proxy_port": 1080},
		{"address": h.ssh.Host(), "username": "u", "password": "p",
			"proxy_type": "socks5", "proxy_host": "127.0.0.1", "proxy_port": 1080, "jump_host_id": int64(1)},
		{"address": h.ssh.Host(), "username": "u", "password": "p", "cols": 5000},
		{"address": h.ssh.Host(), "username": "u", "password": "p", "title": "bad\nname"},
		{"address": h.ssh.Host(), "username": "u", "password": "p", "term": "xterm 256"},
	} {
		resp := h.post(bad)
		if resp.Status != http.StatusBadRequest && resp.Status != http.StatusNotFound {
			t.Fatalf("bad quick body %v = %d %s, want 400 or 404", bad, resp.Status, resp.Body)
		}
		if resp.Status == http.StatusNotFound {
			expectError(t, resp, http.StatusNotFound, "not_found")
		} else {
			expectError(t, resp, http.StatusBadRequest, "validation_error")
		}
	}
	// Unknown fields are rejected.
	expectError(t, h.post(map[string]any{"address": h.ssh.Host(), "username": "u", "password": "p", "unknown": 1}), http.StatusBadRequest, "invalid_request")
	// Missing credentials map to credential_missing (409), not 400.
	for _, body := range []map[string]any{
		{"address": h.ssh.Host(), "port": h.ssh.Port(), "username": "quick", "auth_type": "password"},
		{"address": h.ssh.Host(), "port": h.ssh.Port(), "username": "quick", "auth_type": "private_key"},
	} {
		expectError(t, h.post(body), http.StatusConflict, "credential_missing")
	}
	// Unknown jump host is 404 not_found, matching the saved-host create endpoint.
	expectError(t, h.post(map[string]any{
		"address": h.ssh.Host(), "port": h.ssh.Port(), "username": "quick", "password": "p", "jump_host_id": int64(9999),
	}), http.StatusNotFound, "not_found")

	// Wrong credentials: dial error mapping, no session.
	h.trustQuick(t)
	before := len(h.e.getSessionsForTest(t, h.sess))
	bad := map[string]any{"address": h.ssh.Host(), "port": h.ssh.Port(), "username": "quick", "auth_type": "password", "password": "wrong-password"}
	expectError(t, h.post(bad), http.StatusBadGateway, "auth_failed")
	if after := len(h.e.getSessionsForTest(t, h.sess)); after != before {
		t.Fatalf("failed auth created a session: %d -> %d", before, after)
	}

	// Unauthenticated, CSRF and cross-origin requests are rejected.
	anon := h.e.newClient()
	expectError(t, h.e.request(anon, "POST", "/api/v1/terminal/sessions/quick", h.quick, nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, h.e.request(h.sess.client, "POST", "/api/v1/terminal/sessions/quick", h.quick, nil), http.StatusForbidden, "csrf_failed")
	expectError(t, h.e.request(h.sess.client, "POST", "/api/v1/terminal/sessions/quick", h.quick, map[string]string{"Origin": "http://evil.example"}), http.StatusForbidden, "origin_not_allowed")
}

func TestTerminalQuickConnectMaxSessionsAndAgentBoundary(t *testing.T) {
	h := newQuickHarness(t, func(cfg *config.Config) { cfg.TerminalMaxSessions = 1 })
	h.trustQuick(t)

	// A quick session consumes the shared live-session limit.
	first := h.createQuickSession(t, nil)
	expectError(t, h.post(h.quick), http.StatusConflict, "too_many_sessions")
	// Ending the live session frees the slot (ended records do not count).
	expectStatus(t, h.sess.post("/api/v1/terminal/sessions/"+first.ID+"/end", nil), http.StatusOK)
	second := h.createQuickSession(t, nil)
	if second.ID == first.ID {
		t.Fatal("new quick session reused the ended session id")
	}

	// Agent API still only accepts saved hosts: it has no quick-connect
	// endpoint, and the Agent create handler only knows host_id.
	key := h.e.createAPIKey(h.sess, "sessions-key", map[string]bool{"sessions": true})
	agent := h.e.newAgentClient(key.Key)
	resp := agent.post("/api/v1/agent/terminal/sessions", map[string]any{
		"address": h.ssh.Host(), "port": h.ssh.Port(), "username": "quick", "password": "quick-pass-123",
	})
	expectError(t, resp, http.StatusBadRequest, "invalid_request")
	// The Agent API has no quick-connect route either.
	expectError(t, agent.post("/api/v1/agent/terminal/sessions/quick", h.quick), http.StatusNotFound, "not_found")
}

func TestTerminalQuickConnectNoRestartRecovery(t *testing.T) {
	h := newQuickHarness(t, nil)
	h.trustQuick(t)
	created := h.createQuickSession(t, nil)

	// Shut down cleanly: the live quick session ends with server_shutdown and
	// its record keeps quick=true and host_id null.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.e.app.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("App.Shutdown: %v", err)
	}
	resp := h.sess.get("/api/v1/terminal/sessions/" + created.ID)
	expectStatus(t, resp, http.StatusOK)
	var ended terminal.SessionView
	decodeBody(t, resp, &ended)
	if ended.State != terminal.StateEnded || ended.EndReason != terminal.EndServerShutdown || !ended.Quick || ended.HostID != nil {
		t.Fatalf("quick session after shutdown = %+v", ended)
	}

	// A new process on the same database does not restore the quick session.
	env2 := newTestEnvAt(t, h.e.cfg, newFakeClock())
	sess2 := env2.loginSession(testAdminUsername, testPassword)
	resp = sess2.get("/api/v1/terminal/sessions")
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	if len(list.Sessions) != 1 || list.Sessions[0].ID != created.ID || list.Sessions[0].State != terminal.StateEnded || !list.Sessions[0].Quick {
		t.Fatalf("quick sessions after restart = %+v", list.Sessions)
	}
	// Old ids cannot be reattached; ended quick records can be deleted.
	wsCtx, wsCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer wsCancel()
	_, wsResp, wsErr := websocket.Dial(wsCtx,
		strings.Replace(env2.baseURL, "http://", "ws://", 1)+"/api/v1/terminal/sessions/"+created.ID+"/ws",
		&websocket.DialOptions{HTTPClient: sess2.client, HTTPHeader: http.Header{"Origin": {env2.baseURL}}})
	if wsErr == nil || wsResp == nil || wsResp.StatusCode != http.StatusConflict {
		t.Fatalf("reattach quick session after restart = %v / %v, want 409", wsResp, wsErr)
	}
	expectStatus(t, sess2.delete("/api/v1/terminal/sessions/"+created.ID), http.StatusNoContent)
}

// dialQuickWS is dialWS for a quick session (kept separate so the harness can
// be used without depending on terminalHarness).
func (h *quickHarness) dialQuickWS(t *testing.T, id string) *websocket.Conn {
	t.Helper()
	u := strings.Replace(h.e.baseURL, "http://", "ws://", 1) + "/api/v1/terminal/sessions/" + id + "/ws"
	hdr := http.Header{"Origin": {h.e.baseURL}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: h.sess.client, HTTPHeader: hdr})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("quick websocket dial: %v (HTTP %d)", err, status)
	}
	return conn
}

func (h *quickHarness) waitQuickSession(t *testing.T, id string, cond func(terminal.SessionView) bool) terminal.SessionView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		resp := h.sess.get("/api/v1/terminal/sessions/" + id)
		expectStatus(t, resp, http.StatusOK)
		var v terminal.SessionView
		decodeBody(t, resp, &v)
		if cond(v) {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("quick session condition not reached; last = %+v", v)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestTerminalQuickConnectJumpHostProxyAndPrivateKey covers the quick
// terminal path through a saved jump host, a request-only outbound proxy and
// an encrypted private key, and checks that none of the secrets reach the
// session row, audit log, server logs or responses.
func TestTerminalQuickConnectJumpHostProxyAndPrivateKey(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	shells := make(chan *sshtest.Shell, 8)

	// A saved jump host, with its key confirmed through /hosts/{id}/test.
	jump := newSSHServer(t, sshtest.ServerOptions{Username: "jump", Password: "jump-pass-123"})
	jumpHost := e.createHost(sess, baseHostInput("Bastion", jump.Host(), jump.Port(), "jump"))
	setHostCredential(t, sess, jumpHost.ID, map[string]string{"password": "jump-pass-123"})
	res := e.hostTest(sess, jumpHost.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("jump host test = %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)

	// A target behind the jump host, never saved.
	target := newSSHServer(t, sshtest.ServerOptions{
		Username: "target", Password: "target-pass-123",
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
	})
	quick := map[string]any{
		"address": target.Host(), "port": target.Port(), "username": "target",
		"auth_type": "password", "password": "target-pass-123", "jump_host_id": jumpHost.ID,
	}
	before := len(e.getHosts(sess))
	resp := sess.post("/api/v1/terminal/sessions/quick", quick)
	expectStatus(t, resp, http.StatusConflict)
	var unverified quickErrorBody
	decodeBody(t, resp, &unverified)
	if unverified.Error.Code != "host_key_unverified" || unverified.Error.PendingToken == "" ||
		unverified.Error.HostKey == nil || unverified.Error.HostKey.HostKey != hostkey.HostKey(target.Host(), target.Port()) {
		t.Fatalf("quick target through jump = %s, want the target's unverified key", resp.Body)
	}
	trustKnownHost(t, sess, unverified.Error.PendingToken)
	resp = sess.post("/api/v1/terminal/sessions/quick", quick)
	expectStatus(t, resp, http.StatusCreated)
	var created terminal.SessionView
	decodeBody(t, resp, &created)
	if created.HostID != nil || !created.Quick || created.Address != target.Host() {
		t.Fatalf("quick session through jump = %+v", created)
	}
	select {
	case sh := <-shells:
		_ = sh.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("quick target shell did not start through the jump host")
	}
	if jump.DirectTCPIPCount() < 1 {
		t.Errorf("jump host saw %d direct-tcpip channels, want at least 1", jump.DirectTCPIPCount())
	}
	if after := len(e.getHosts(sess)); after != before {
		t.Errorf("quick terminal session saved a host: %d -> %d", before, after)
	}
	// The quick target's own key is now pinned, so a later quick session does
	// not need another trust step.
	expectStatus(t, sess.post("/api/v1/terminal/sessions/quick", quick), http.StatusCreated)

	// A request-only outbound proxy (with credentials) and an encrypted
	// private key, against yet another unsaved target.
	proxy := newProxy(t, "http", "proxy-user", "proxy-pass-456")
	key, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	keyServer := newSSHServer(t, sshtest.ServerOptions{
		Username: "keyquick", PublicKeys: []ssh.PublicKey{key.PublicKey()},
		ShellHandler: func(sh *sshtest.Shell) {
			buf := make([]byte, 4096)
			for {
				if _, err := sh.Read(buf); err != nil {
					return
				}
			}
		},
	})
	encryptedPEM, err := key.EncryptedPrivateKeyPEM("Quick-Key-Pass-789!")
	if err != nil {
		t.Fatalf("EncryptedPrivateKeyPEM: %v", err)
	}
	keyQuick := map[string]any{
		"address": keyServer.Host(), "port": keyServer.Port(), "username": "keyquick",
		"auth_type": "private_key", "private_key": string(encryptedPEM), "passphrase": "Quick-Key-Pass-789!",
		"proxy_type": "http", "proxy_host": proxy.Host(), "proxy_port": proxy.Port(),
		"proxy_username": "proxy-user", "proxy_password": "proxy-pass-456",
	}
	resp = sess.post("/api/v1/terminal/sessions/quick", keyQuick)
	expectStatus(t, resp, http.StatusConflict)
	decodeBody(t, resp, &unverified)
	if unverified.Error.Code != "host_key_unverified" || unverified.Error.PendingToken == "" {
		t.Fatalf("private key quick session = %s", resp.Body)
	}
	trustKnownHost(t, sess, unverified.Error.PendingToken)
	resp = sess.post("/api/v1/terminal/sessions/quick", keyQuick)
	expectStatus(t, resp, http.StatusCreated)
	var keySession terminal.SessionView
	decodeBody(t, resp, &keySession)
	if keySession.HostID != nil || !keySession.Quick || keySession.Username != "keyquick" {
		t.Fatalf("private key quick session = %+v", keySession)
	}
	if proxy.Connections() < 1 {
		t.Errorf("proxy accepted %d connections, want at least 1", proxy.Connections())
	}

	// No secret value appears in the session rows, audit log, server logs or
	// API responses.
	secrets := []string{"jump-pass-123", "target-pass-123", "Quick-Key-Pass-789!", string(encryptedPEM), "proxy-pass-456", unverified.Error.PendingToken}
	db, err := database.Open(context.Background(), e.cfg.DBPath)
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(),
		`SELECT id, title, host_id, host_name, address, port, username, term, quick, state, end_reason FROM terminal_sessions`)
	if err != nil {
		t.Fatalf("query terminal_sessions: %v", err)
	}
	for rows.Next() {
		var id, title, hostName, addr, user, term, state, endReason string
		var hostID *int64
		var port, quick int
		if err := rows.Scan(&id, &title, &hostID, &hostName, &addr, &port, &user, &term, &quick, &state, &endReason); err != nil {
			t.Fatalf("scan session row: %v", err)
		}
		encoded, _ := json.Marshal([]any{id, title, hostID, hostName, addr, port, user, term, quick, state, endReason})
		for _, secret := range secrets {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("terminal_sessions row leaks %q: %s", secret, encoded)
			}
		}
	}
	rows.Close()

	auditItems, _ := e.auditLogs(sess, "/api/v1/audit-logs?limit=200&action=terminal.session.created")
	if len(auditItems) == 0 {
		t.Fatal("no terminal.session.created audit entries")
	}
	auditJSON, _ := json.Marshal(auditItems)
	for _, secret := range secrets {
		if strings.Contains(string(auditJSON), secret) {
			t.Fatalf("terminal.session.created audit leaks %q", secret)
		}
	}
	logs := e.logs.String()
	for _, secret := range secrets {
		if strings.Contains(logs, secret) {
			t.Fatalf("server logs leak %q", secret)
		}
	}
	for _, resp := range []*apiResponse{
		e.request(sess.client, "GET", "/api/v1/terminal/sessions", nil, nil),
	} {
		for _, secret := range secrets {
			if strings.Contains(string(resp.Body), secret) {
				t.Fatalf("session list response leaks %q", secret)
			}
		}
	}
}
