package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
	"github.com/teemosun/dunlin/backend/internal/terminal"
	"github.com/teemosun/dunlin/backend/internal/termstore"
)

// terminalHarness is an app test environment with a real in-process SSH server
// exposing an echo shell, a trusted host and a logged-in admin session.
type terminalHarness struct {
	e      *testEnv
	sess   *session
	ssh    *sshtest.Server
	host   hosts.HostView
	shells chan *sshtest.Shell
}

func newTerminalHarness(t *testing.T, mutate func(*config.Config)) *terminalHarness {
	t.Helper()
	shells := make(chan *sshtest.Shell, 16)
	srv := newSSHServer(t, sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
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
	host := e.createHost(sess, baseHostInput("Terminal", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("first host test = %+v, want host_key_unverified with token", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	return &terminalHarness{e: e, sess: sess, ssh: srv, host: host, shells: shells}
}

func (h *terminalHarness) waitShell(t *testing.T) *sshtest.Shell {
	t.Helper()
	select {
	case sh := <-h.shells:
		return sh
	case <-time.After(3 * time.Second):
		t.Fatal("remote shell did not start")
		return nil
	}
}

func (h *terminalHarness) createSession(t *testing.T, body map[string]any) terminal.SessionView {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	if _, ok := body["host_id"]; !ok {
		body["host_id"] = h.host.ID
	}
	resp := h.sess.post("/api/v1/terminal/sessions", body)
	expectStatus(t, resp, http.StatusCreated)
	var v terminal.SessionView
	decodeBody(t, resp, &v)
	if v.ID == "" || v.State != terminal.StateRunning {
		t.Fatalf("unexpected created session: %s", resp.Body)
	}
	return v
}

func (h *terminalHarness) getSession(t *testing.T, id string) terminal.SessionView {
	t.Helper()
	resp := h.sess.get("/api/v1/terminal/sessions/" + id)
	expectStatus(t, resp, http.StatusOK)
	var v terminal.SessionView
	decodeBody(t, resp, &v)
	return v
}

func (h *terminalHarness) waitSession(t *testing.T, id string, cond func(terminal.SessionView) bool) terminal.SessionView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last terminal.SessionView
	for {
		resp := h.sess.get("/api/v1/terminal/sessions/" + id)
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

func (h *terminalHarness) listSessions(t *testing.T, query string) []terminal.SessionView {
	t.Helper()
	resp := h.sess.get("/api/v1/terminal/sessions" + query)
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	return list.Sessions
}

func (h *terminalHarness) dialRaw(t *testing.T, client *http.Client, origin, id string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	u := strings.Replace(h.e.baseURL, "http://", "ws://", 1) + "/api/v1/terminal/sessions/" + id + "/ws"
	hdr := http.Header{}
	if origin != "" {
		hdr.Set("Origin", origin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: client, HTTPHeader: hdr})
}

func (h *terminalHarness) dialWS(t *testing.T, id string) *websocket.Conn {
	t.Helper()
	conn, resp, err := h.dialRaw(t, h.sess.client, h.e.baseURL, id)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("websocket dial: %v (HTTP %d)", err, status)
	}
	return conn
}

// wsEvent mirrors the JSON text frames in the terminal WebSocket protocol.
type wsEvent struct {
	Type                string               `json:"type"`
	State               string               `json:"state"`
	Reason              string               `json:"reason"`
	Title               string               `json:"title"`
	TS                  int64                `json:"ts"`
	Code                string               `json:"code"`
	Message             string               `json:"message"`
	Protocol            int                  `json:"protocol"`
	HeartbeatIntervalMS int64                `json:"heartbeat_interval_ms"`
	HeartbeatTimeoutMS  int64                `json:"heartbeat_timeout_ms"`
	ReplayBytes         int                  `json:"replay_bytes"`
	ReplayTruncated     bool                 `json:"replay_truncated"`
	Session             terminal.SessionView `json:"session"`
	Snapshot            struct {
		Cols            int    `json:"cols"`
		Rows            int    `json:"rows"`
		AlternateScreen bool   `json:"alternate_screen"`
		CursorHidden    bool   `json:"cursor_hidden"`
		CursorX         int    `json:"cursor_x"`
		CursorY         int    `json:"cursor_y"`
		Title           string `json:"title"`
	} `json:"snapshot"`
}

// wsProbe reads and classifies frames from a terminal WebSocket.
type wsProbe struct {
	t           *testing.T
	conn        *websocket.Conn
	events      []wsEvent
	hello       *wsEvent
	replay      bytes.Buffer
	snapshot    []byte
	live        bytes.Buffer
	closeStatus websocket.StatusCode
}

func newWSProbe(t *testing.T, conn *websocket.Conn) *wsProbe {
	return &wsProbe{t: t, conn: conn}
}

func (p *wsProbe) readOne(timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	typ, raw, err := p.conn.Read(ctx)
	if err != nil {
		p.closeStatus = websocket.CloseStatus(err)
		return err
	}
	if typ == websocket.MessageBinary {
		if len(raw) == 0 {
			p.t.Fatal("empty binary frame")
		}
		switch raw[0] {
		case terminal.TagReplay:
			p.replay.Write(raw[1:])
		case terminal.TagSnapshot:
			p.snapshot = append([]byte(nil), raw[1:]...)
		case terminal.TagOutput:
			p.live.Write(raw[1:])
		default:
			p.t.Fatalf("unknown binary frame tag %d", raw[0])
		}
		return nil
	}
	var ev wsEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		p.t.Fatalf("invalid JSON text frame %q: %v", raw, err)
	}
	p.events = append(p.events, ev)
	if ev.Type == "hello" {
		hello := ev
		p.hello = &hello
	}
	return nil
}

// pump reads frames until cond is true.
func (p *wsProbe) pump(cond func() bool, timeout time.Duration) {
	p.t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			p.t.Fatalf("timed out waiting for frame condition; events=%+v live=%q snapshot=%q replay=%q",
				p.events, p.live.String(), p.snapshot, p.replay.String())
		}
		if err := p.readOne(remaining + 2*time.Second); err != nil {
			p.t.Fatalf("websocket closed while waiting: %v (close status %d); events=%+v live=%q",
				err, p.closeStatus, p.events, p.live.String())
		}
	}
}

// pumpClose reads until the connection closes and returns its close status.
func (p *wsProbe) pumpClose(timeout time.Duration) websocket.StatusCode {
	p.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			p.t.Fatalf("timed out waiting for close; events=%+v live=%q", p.events, p.live.String())
		}
		if err := p.readOne(remaining + 2*time.Second); err != nil {
			return p.closeStatus
		}
	}
}

func (p *wsProbe) hasEvent(typ string, cond func(wsEvent) bool) bool {
	for _, ev := range p.events {
		if ev.Type == typ && cond(ev) {
			return true
		}
	}
	return false
}

func (p *wsProbe) sendText(t *testing.T, msg any) {
	t.Helper()
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal client message: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := p.conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("send text message: %v", err)
	}
}

func (p *wsProbe) sendBinary(t *testing.T, data []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := p.conn.Write(ctx, websocket.MessageBinary, data); err != nil {
		t.Fatalf("send binary frame: %v", err)
	}
}

func (p *wsProbe) expectHello(t *testing.T, id string, state string) wsEvent {
	t.Helper()
	p.pump(func() bool { return p.hello != nil && len(p.snapshot) > 0 }, 5*time.Second)
	h := *p.hello
	if h.Protocol != 1 {
		t.Fatalf("hello protocol = %d, want 1", h.Protocol)
	}
	if h.Session.ID != id || h.Session.State != state || h.Session.WSURL == "" {
		t.Fatalf("hello session = %+v, want id=%s state=%s", h.Session, id, state)
	}
	if h.HeartbeatIntervalMS <= 0 || h.HeartbeatTimeoutMS <= 0 {
		t.Fatalf("hello heartbeat = %d/%d ms", h.HeartbeatIntervalMS, h.HeartbeatTimeoutMS)
	}
	return h
}

func TestTerminalSessionSuspendReattachAndSnapshot(t *testing.T) {
	h := newTerminalHarness(t, nil)

	created := h.createSession(t, map[string]any{"title": "  build logs ", "cols": 100, "rows": 30})
	if created.Title != "build logs" || created.Cols != 100 || created.Rows != 30 {
		t.Fatalf("created session = %+v", created)
	}
	if created.Attached || created.HostID == nil || *created.HostID != h.host.ID || created.HostName != "Terminal" {
		t.Fatalf("created session metadata = %+v", created)
	}
	if created.WSURL != "/api/v1/terminal/sessions/"+created.ID+"/ws" {
		t.Fatalf("ws_url = %q", created.WSURL)
	}
	sh := h.waitShell(t)

	// Attach: hello + snapshot, then live output and input echo.
	conn := h.dialWS(t, created.ID)
	p := newWSProbe(t, conn)
	hello := p.expectHello(t, created.ID, terminal.StateRunning)
	if hello.Session.Attached != true {
		t.Fatalf("hello attached = %v", hello.Session.Attached)
	}
	if hello.HeartbeatIntervalMS != 15000 || hello.HeartbeatTimeoutMS != 45000 {
		t.Fatalf("default heartbeat = %d/%d ms", hello.HeartbeatIntervalMS, hello.HeartbeatTimeoutMS)
	}
	if hello.Snapshot.Cols != 100 || hello.Snapshot.Rows != 30 {
		t.Fatalf("hello snapshot size = %+v", hello.Snapshot)
	}
	if !bytes.Contains(p.snapshot, []byte("\x1b[2J")) {
		t.Fatalf("snapshot frame does not clear the screen: %q", p.snapshot)
	}
	p.sendBinary(t, []byte("hello-from-browser\r\n"))
	p.pump(func() bool { return bytes.Contains(p.live.Bytes(), []byte("hello-from-browser")) }, 5*time.Second)

	// Resize is applied to the session metadata and the PTY.
	p.sendText(t, map[string]any{"type": "resize", "cols": 132, "rows": 43})
	resized := h.waitSession(t, created.ID, func(v terminal.SessionView) bool {
		return v.Cols == 132 && v.Rows == 43
	})
	if !resized.Attached {
		t.Fatalf("session lost attachment after resize: %+v", resized)
	}

	// Application-level ping/pong.
	p.sendText(t, map[string]any{"type": "ping", "ts": 4242})
	p.pump(func() bool {
		return p.hasEvent("pong", func(ev wsEvent) bool { return ev.TS == 4242 })
	}, 5*time.Second)

	// Remote output and the remote window title flow through the VT emulator.
	if _, err := sh.WriteString("\x1b]0;remote-title\x07from-the-shell\r\n"); err != nil {
		t.Fatalf("shell write: %v", err)
	}
	p.pump(func() bool {
		return bytes.Contains(p.live.Bytes(), []byte("from-the-shell")) &&
			p.hasEvent("title", func(ev wsEvent) bool { return ev.Title == "remote-title" })
	}, 5*time.Second)

	// Abrupt browser disconnect: the SSH session survives and the session is
	// auto-suspended.
	_ = conn.CloseNow()
	h.waitSession(t, created.ID, func(v terminal.SessionView) bool {
		return v.State == terminal.StateSuspended && !v.Attached
	})

	// Output produced while suspended is kept in the replay ring and VT screen.
	if _, err := sh.WriteString("while-the-browser-was-away\r\n"); err != nil {
		t.Fatalf("shell write while detached: %v", err)
	}
	// Give the reader a moment to consume the output before reattaching.
	time.Sleep(100 * time.Millisecond)

	// Reattach the same session id (as a page refresh would): hello reports
	// running again, replay plus snapshot restore the screen, live resumes.
	conn2 := h.dialWS(t, created.ID)
	p2 := newWSProbe(t, conn2)
	hello2 := p2.expectHello(t, created.ID, terminal.StateRunning)
	if hello2.ReplayBytes <= 0 || !bytes.Contains(p2.replay.Bytes(), []byte("hello-from-browser")) {
		t.Fatalf("replay missing earlier output: bytes=%d replay=%q", hello2.ReplayBytes, p2.replay.Bytes())
	}
	if !bytes.Contains(p2.snapshot, []byte("while-the-browser-was-away")) {
		t.Fatalf("snapshot missing output written while away: %q", p2.snapshot)
	}
	p2.sendBinary(t, []byte("second-echo\r\n"))
	p2.pump(func() bool { return bytes.Contains(p2.live.Bytes(), []byte("second-echo")) }, 5*time.Second)

	// Manual suspend: the attached browser is detached with close code 4000 and
	// the audit log records the reason.
	resp := h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/suspend", nil)
	expectStatus(t, resp, http.StatusOK)
	var suspended terminal.SessionView
	decodeBody(t, resp, &suspended)
	if suspended.State != terminal.StateSuspended || suspended.Attached {
		t.Fatalf("suspend response = %+v", suspended)
	}
	status := p2.pumpClose(5 * time.Second)
	if status != terminal.CloseSuspended {
		t.Fatalf("suspend close status = %d, want %d", status, terminal.CloseSuspended)
	}
	if !p2.hasEvent("state", func(ev wsEvent) bool {
		return ev.State == terminal.StateSuspended && ev.Reason == terminal.ReasonManual
	}) {
		t.Fatalf("suspend did not send a state event: %+v", p2.events)
	}

	// Manual resume clears the suspension; the session stays held without a
	// viewer until a browser attaches.
	resp = h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/resume", nil)
	expectStatus(t, resp, http.StatusOK)
	var resumed terminal.SessionView
	decodeBody(t, resp, &resumed)
	if resumed.State != terminal.StateRunning || resumed.Attached {
		t.Fatalf("resume response = %+v", resumed)
	}

	// Closing the tab with "suspend" keeps the SSH session.
	conn3 := h.dialWS(t, created.ID)
	p3 := newWSProbe(t, conn3)
	p3.expectHello(t, created.ID, terminal.StateRunning)
	p3.sendText(t, map[string]any{"type": "close", "action": "suspend"})
	if status := p3.pumpClose(5 * time.Second); status != terminal.CloseSuspended {
		t.Fatalf("close action suspend status = %d, want %d", status, terminal.CloseSuspended)
	}
	h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateSuspended })

	// The SSH shell is still alive after all of that.
	if _, err := sh.WriteString("still-alive\r\n"); err != nil {
		t.Fatalf("shell write after suspend: %v", err)
	}

	// Audit trail covers create / suspend / resume.
	if items := h.e.hostAudit(h.sess, "terminal.session.created"); len(items) != 1 {
		t.Fatalf("terminal.session.created audit = %d, want 1", len(items))
	}
	if items := h.e.hostAudit(h.sess, "terminal.session.suspended"); len(items) < 2 {
		t.Fatalf("terminal.session.suspended audit = %d, want at least 2", len(items))
	}
	if items := h.e.hostAudit(h.sess, "terminal.session.resumed"); len(items) < 2 {
		t.Fatalf("terminal.session.resumed audit = %d, want at least 2", len(items))
	}
}

func TestTerminalSessionEndRenameListAndDelete(t *testing.T) {
	h := newTerminalHarness(t, nil)
	created := h.createSession(t, nil)
	_ = h.waitShell(t)

	// Close the tab with "end": the SSH shell is ended and the record kept.
	conn := h.dialWS(t, created.ID)
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)
	p.sendText(t, map[string]any{"type": "close", "action": "end"})
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseSessionEnded {
		t.Fatalf("close action end status = %d, want %d", status, terminal.CloseSessionEnded)
	}
	if !p.hasEvent("ended", func(ev wsEvent) bool { return ev.Reason == terminal.EndUserRequested }) {
		t.Fatalf("missing ended event: %+v", p.events)
	}
	ended := h.waitSession(t, created.ID, func(v terminal.SessionView) bool {
		return v.State == terminal.StateEnded
	})
	if ended.EndReason != terminal.EndUserRequested || ended.EndedAt == nil || ended.Attached {
		t.Fatalf("ended session = %+v", ended)
	}

	// State filters.
	if got := h.listSessions(t, "?state=running"); len(got) != 0 {
		t.Fatalf("running sessions = %+v, want none", got)
	}
	if got := h.listSessions(t, "?state=suspended"); len(got) != 0 {
		t.Fatalf("suspended sessions = %+v, want none", got)
	}
	if got := h.listSessions(t, "?state=ended"); len(got) != 1 || got[0].ID != created.ID {
		t.Fatalf("ended sessions = %+v", got)
	}
	if got := h.listSessions(t, ""); len(got) != 1 {
		t.Fatalf("all sessions = %+v", got)
	}

	// Rename an ended record.
	resp := h.sess.put("/api/v1/terminal/sessions/"+created.ID, map[string]any{"title": "renamed"})
	expectStatus(t, resp, http.StatusOK)
	var renamed terminal.SessionView
	decodeBody(t, resp, &renamed)
	if renamed.Title != "renamed" || renamed.State != terminal.StateEnded {
		t.Fatalf("rename response = %+v", renamed)
	}
	if got := h.getSession(t, created.ID); got.Title != "renamed" || got.EndReason != terminal.EndUserRequested {
		t.Fatalf("get after rename = %+v", got)
	}

	// Manual cleanup: deleting an ended record removes it permanently.
	resp = h.sess.delete("/api/v1/terminal/sessions/" + created.ID)
	expectStatus(t, resp, http.StatusNoContent)
	expectError(t, h.sess.get("/api/v1/terminal/sessions/"+created.ID), http.StatusNotFound, "not_found")
	expectError(t, h.sess.delete("/api/v1/terminal/sessions/"+created.ID), http.StatusNotFound, "not_found")

	// A live session cannot be deleted until it is ended.
	second := h.createSession(t, nil)
	_ = h.waitShell(t)
	expectError(t, h.sess.delete("/api/v1/terminal/sessions/"+second.ID), http.StatusConflict, "session_active")
	resp = h.sess.post("/api/v1/terminal/sessions/"+second.ID+"/end", nil)
	expectStatus(t, resp, http.StatusOK)
	var endedSecond terminal.SessionView
	decodeBody(t, resp, &endedSecond)
	if endedSecond.State != terminal.StateEnded || endedSecond.EndReason != terminal.EndUserRequested {
		t.Fatalf("end response = %+v", endedSecond)
	}
	// Ending an already ended session is idempotent.
	resp = h.sess.post("/api/v1/terminal/sessions/"+second.ID+"/end", nil)
	expectStatus(t, resp, http.StatusOK)
	expectError(t, h.sess.post("/api/v1/terminal/sessions/"+second.ID+"/suspend", nil), http.StatusConflict, "session_ended")
	expectError(t, h.sess.post("/api/v1/terminal/sessions/"+second.ID+"/resume", nil), http.StatusConflict, "session_ended")
	h.sess.delete("/api/v1/terminal/sessions/" + second.ID)

	// Audits for end / rename / delete.
	if items := h.e.hostAudit(h.sess, "terminal.session.ended"); len(items) < 2 {
		t.Fatalf("terminal.session.ended audit = %d, want at least 2", len(items))
	}
	if items := h.e.hostAudit(h.sess, "terminal.session.renamed"); len(items) != 1 {
		t.Fatalf("terminal.session.renamed audit = %d, want 1", len(items))
	}
	if items := h.e.hostAudit(h.sess, "terminal.session.deleted"); len(items) != 2 {
		t.Fatalf("terminal.session.deleted audit = %d, want 2", len(items))
	}
}

func TestTerminalRemoteShellExitEndsSession(t *testing.T) {
	h := newTerminalHarness(t, nil)
	created := h.createSession(t, nil)
	sh := h.waitShell(t)

	conn := h.dialWS(t, created.ID)
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)

	// The remote shell exits on its own: the session ends as shell_exited, the
	// attached page gets an ended event and close code 4003.
	if err := sh.Exit(0); err != nil {
		t.Fatalf("shell exit: %v", err)
	}
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseSessionEnded {
		t.Fatalf("shell exit close status = %d, want %d", status, terminal.CloseSessionEnded)
	}
	if !p.hasEvent("ended", func(ev wsEvent) bool { return ev.Reason == terminal.EndShellExited }) {
		t.Fatalf("missing shell_exited ended event: %+v", p.events)
	}
	ended := h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateEnded })
	if ended.EndReason != terminal.EndShellExited {
		t.Fatalf("end reason = %q, want shell_exited", ended.EndReason)
	}
	// An ended session cannot be attached again.
	_, resp, err := h.dialRaw(t, h.sess.client, h.e.baseURL, created.ID)
	if err == nil {
		t.Fatal("dialing an ended session succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("ended session websocket status = %v, want 409", resp)
	}
}

func TestTerminalWSHeartbeatTimeoutAutoSuspends(t *testing.T) {
	h := newTerminalHarness(t, func(cfg *config.Config) {
		cfg.TerminalHeartbeatInterval = 30 * time.Millisecond
		cfg.TerminalHeartbeatTimeout = 180 * time.Millisecond
	})
	created := h.createSession(t, nil)
	_ = h.waitShell(t)

	conn := h.dialWS(t, created.ID)
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)
	if p.hello.HeartbeatIntervalMS != 30 || p.hello.HeartbeatTimeoutMS != 180 {
		t.Fatalf("hello heartbeat = %d/%d ms", p.hello.HeartbeatIntervalMS, p.hello.HeartbeatTimeoutMS)
	}

	// Read but never answer: the server sends JSON pings, then closes with 4002
	// and auto-suspends the session.
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseHeartbeatTimeout {
		t.Fatalf("heartbeat timeout close status = %d, want %d", status, terminal.CloseHeartbeatTimeout)
	}
	if !p.hasEvent("ping", func(wsEvent) bool { return true }) {
		t.Fatalf("server sent no heartbeat pings: %+v", p.events)
	}
	v := h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateSuspended })
	if v.Attached {
		t.Fatalf("heartbeat timeout left the session attached: %+v", v)
	}
	items := h.e.hostAudit(h.sess, "terminal.session.suspended")
	if len(items) == 0 || items[0].Details["reason"] != terminal.ReasonHeartbeatTimeout {
		t.Fatalf("heartbeat suspend audit = %+v", items)
	}

	// Reconnecting and answering pings keeps the session alive and resumed.
	conn2 := h.dialWS(t, created.ID)
	p2 := newWSProbe(t, conn2)
	p2.expectHello(t, created.ID, terminal.StateRunning)
	// Answer heartbeats for several intervals: the connection must stay open.
	for i := 0; i < 8; i++ {
		p2.sendText(t, map[string]any{"type": "pong", "ts": int64(i)})
		if err := p2.readOne(2 * time.Second); err != nil {
			t.Fatalf("connection closed while answering heartbeats: %v (status %d)", err, p2.closeStatus)
		}
	}
	p2.sendText(t, map[string]any{"type": "ping", "ts": 77})
	p2.pump(func() bool {
		return p2.hasEvent("pong", func(ev wsEvent) bool { return ev.TS == 77 })
	}, 3*time.Second)
	if v := h.getSession(t, created.ID); v.State != terminal.StateRunning || !v.Attached {
		t.Fatalf("session after heartbeat exchanges = %+v", v)
	}
	_ = conn2.CloseNow()
}

func TestTerminalWSAuthOriginAndErrors(t *testing.T) {
	h := newTerminalHarness(t, nil)
	created := h.createSession(t, nil)
	_ = h.waitShell(t)

	// Unauthenticated handshake: 401 from the session middleware.
	noCookie := h.e.newClient()
	_, resp, err := h.dialRaw(t, noCookie, h.e.baseURL, created.ID)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated websocket = %v / %v, want 401", resp, err)
	}

	// Cross-origin and origin-less handshakes are rejected with 403.
	for _, origin := range []string{"http://evil.example", ""} {
		_, resp, err := h.dialRaw(t, h.sess.client, origin, created.ID)
		if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("origin %q websocket = %v / %v, want 403", origin, resp, err)
		}
	}

	// A non-upgrade GET is a JSON 400, not a hijacked connection.
	plain := h.e.request(h.sess.client, "GET", "/api/v1/terminal/sessions/"+created.ID+"/ws", nil,
		map[string]string{"Origin": h.e.baseURL})
	expectError(t, plain, http.StatusBadRequest, "invalid_request")

	// Unknown and malformed ids.
	expectError(t, h.sess.get("/api/v1/terminal/sessions/doesnotexist"), http.StatusNotFound, "not_found")
	expectError(t, h.sess.post("/api/v1/terminal/sessions/doesnotexist/suspend", nil), http.StatusNotFound, "not_found")
	expectError(t, h.sess.post("/api/v1/terminal/sessions/doesnotexist/resume", nil), http.StatusNotFound, "not_found")
	expectError(t, h.sess.post("/api/v1/terminal/sessions/doesnotexist/end", nil), http.StatusNotFound, "not_found")
	expectError(t, h.sess.delete("/api/v1/terminal/sessions/doesnotexist"), http.StatusNotFound, "not_found")
	expectError(t, h.sess.put("/api/v1/terminal/sessions/doesnotexist", map[string]any{"title": "x"}), http.StatusNotFound, "not_found")
	expectError(t, h.sess.get("/api/v1/terminal/sessions?state=bogus"), http.StatusBadRequest, "validation_error")

	// Create validation.
	post := func(body any) *apiResponse { return h.sess.post("/api/v1/terminal/sessions", body) }
	expectError(t, post(map[string]any{"host_id": 0}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "cols": 5000}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "rows": -1}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "title": "bad\nname"}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "unknown": true}), http.StatusBadRequest, "invalid_request")
	expectError(t, post(map[string]any{"host_id": 99999}), http.StatusNotFound, "not_found")
	expectError(t, h.sess.put("/api/v1/terminal/sessions/"+created.ID, map[string]any{"title": "   "}), http.StatusBadRequest, "validation_error")

	// CSRF is required for unsafe methods.
	csrfResp := h.e.request(h.sess.client, "POST", "/api/v1/terminal/sessions", map[string]any{"host_id": h.host.ID}, nil)
	expectError(t, csrfResp, http.StatusForbidden, "csrf_failed")

	// A host whose key has not been trusted cannot start a terminal session.
	untrusted := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123"})
	untrustedHost := h.e.createHost(h.sess, baseHostInput("Untrusted", untrusted.Host(), untrusted.Port(), "deploy"))
	setHostCredential(t, h.sess, untrustedHost.ID, map[string]string{"password": "ssh-pass-123"})
	expectError(t, post(map[string]any{"host_id": untrustedHost.ID}), http.StatusConflict, "host_key_unverified")

	// Wrong credentials surface as auth_failed (502).
	badHost := h.e.createHost(h.sess, baseHostInput("BadAuth", h.ssh.Host(), h.ssh.Port(), "deploy"))
	setHostCredential(t, h.sess, badHost.ID, map[string]string{"password": "wrong-password"})
	expectError(t, post(map[string]any{"host_id": badHost.ID}), http.StatusBadGateway, "auth_failed")

	// Unknown WebSocket message types close with 1008 after an error event.
	conn := h.dialWS(t, created.ID)
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)
	p.sendText(t, map[string]any{"type": "bogus"})
	if status := p.pumpClose(5 * time.Second); status != websocket.StatusPolicyViolation {
		t.Fatalf("protocol error close status = %d, want 1008", status)
	}
	if !p.hasEvent("error", func(ev wsEvent) bool { return ev.Code == "invalid_message" }) {
		t.Fatalf("protocol error event missing: %+v", p.events)
	}
	h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateSuspended })
}

func TestTerminalSSHKeepalive(t *testing.T) {
	h := newTerminalHarness(t, func(cfg *config.Config) {
		cfg.TerminalSSHKeepaliveInterval = 25 * time.Millisecond
		cfg.TerminalSSHKeepaliveTimeout = 500 * time.Millisecond
	})
	created := h.createSession(t, nil)
	_ = h.waitShell(t)

	deadline := time.Now().Add(3 * time.Second)
	for h.ssh.Keepalives() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no SSH keepalive requests reached the server")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Keepalives continue for suspended sessions too.
	h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/suspend", nil)
	before := h.ssh.Keepalives()
	deadline = time.Now().Add(3 * time.Second)
	for h.ssh.Keepalives() == before {
		if time.Now().After(deadline) {
			t.Fatal("no SSH keepalives while the session was suspended")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// The session is still alive and can be resumed.
	v := h.getSession(t, created.ID)
	if v.State != terminal.StateSuspended {
		t.Fatalf("session state = %s, want suspended", v.State)
	}
	resp := h.sess.post("/api/v1/terminal/sessions/"+created.ID+"/resume", nil)
	expectStatus(t, resp, http.StatusOK)
}

func TestTerminalMaxSessions(t *testing.T) {
	h := newTerminalHarness(t, func(cfg *config.Config) { cfg.TerminalMaxSessions = 1 })
	first := h.createSession(t, nil)
	_ = h.waitShell(t)
	resp := h.sess.post("/api/v1/terminal/sessions", map[string]any{"host_id": h.host.ID})
	expectError(t, resp, http.StatusConflict, "too_many_sessions")
	// Ending the live session frees the slot (ended records do not count).
	expectStatus(t, h.sess.post("/api/v1/terminal/sessions/"+first.ID+"/end", nil), http.StatusOK)
	second := h.createSession(t, nil)
	if second.ID == first.ID {
		t.Fatal("new session reused the ended session id")
	}
}

// TestTerminalWSReplacedByNewAttachment covers the single-viewer takeover rule
// (B10): a second WebSocket attaching to the same session replaces the first
// one, the old browser is closed with 4001, and the session stays running and
// attached to the new viewer instead of being suspended by the old detach.
func TestTerminalWSReplacedByNewAttachment(t *testing.T) {
	h := newTerminalHarness(t, nil)
	created := h.createSession(t, nil)
	sh := h.waitShell(t)

	first := h.dialWS(t, created.ID)
	p1 := newWSProbe(t, first)
	p1.expectHello(t, created.ID, terminal.StateRunning)

	// Output that the first viewer receives is retained for the replay ring.
	if _, err := sh.WriteString("before-takeover\r\n"); err != nil {
		t.Fatalf("shell write: %v", err)
	}
	p1.pump(func() bool { return bytes.Contains(p1.live.Bytes(), []byte("before-takeover")) }, 5*time.Second)

	second := h.dialWS(t, created.ID)
	p2 := newWSProbe(t, second)
	hello2 := p2.expectHello(t, created.ID, terminal.StateRunning)
	if !hello2.Session.Attached {
		t.Fatalf("second attachment hello = %+v, want attached", hello2.Session)
	}

	// The first viewer is closed with 4001 and does not suspend the session.
	if status := p1.pumpClose(5 * time.Second); status != terminal.CloseReplaced {
		t.Fatalf("replaced close status = %d, want %d", status, terminal.CloseReplaced)
	}
	// Give the old read loop a moment to observe its close; a stale detach
	// must not clear the new attachment or flip the state to suspended.
	time.Sleep(150 * time.Millisecond)
	live := h.getSession(t, created.ID)
	if live.State != terminal.StateRunning || !live.Attached {
		t.Fatalf("session after takeover = %+v, want running + attached", live)
	}

	// The new viewer's replay contains the pre-takeover output, and live
	// output continues to it after the takeover.
	if !bytes.Contains(p2.replay.Bytes(), []byte("before-takeover")) {
		t.Fatalf("second viewer replay = %q, want earlier output", p2.replay.Bytes())
	}
	if _, err := sh.WriteString("after-takeover\r\n"); err != nil {
		t.Fatalf("shell write after takeover: %v", err)
	}
	p2.pump(func() bool { return bytes.Contains(p2.live.Bytes(), []byte("after-takeover")) }, 5*time.Second)
	// The replaced viewer never receives the new output.
	if bytes.Contains(p1.live.Bytes(), []byte("after-takeover")) {
		t.Fatalf("replaced viewer received output after takeover: %q", p1.live.Bytes())
	}

	_ = second.CloseNow()
	h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateSuspended })
}

// TestTerminalReplayTruncatedOnLargeOutput verifies the replay ring bound:
// once a session has produced more than DUNLIN_TERMINAL_REPLAY_BYTES, a
// reattach reports replay_truncated and the replay holds the newest bytes.
func TestTerminalReplayTruncatedOnLargeOutput(t *testing.T) {
	const replayBytes = 8192
	h := newTerminalHarness(t, func(cfg *config.Config) {
		cfg.TerminalReplayBytes = replayBytes
		cfg.TerminalScrollbackLines = 50
	})
	created := h.createSession(t, nil)
	sh := h.waitShell(t)

	conn := h.dialWS(t, created.ID)
	conn.SetReadLimit(1 << 20) // live output frames can exceed the 32 KiB library default
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)

	// Produce ~4x the replay budget with distinct markers at the start and the
	// end, then wait for the last marker to arrive on the live stream.
	firstMarker := "marker-first-"
	lastMarker := "marker-last-"
	payload := strings.Repeat("0123456789abcdef", 64) // 1 KiB per line
	for i := 0; i < 32; i++ {
		prefix := ""
		if i == 0 {
			prefix = firstMarker
		}
		marker := ""
		if i == 31 {
			marker = lastMarker
		}
		if _, err := sh.WriteString(prefix + marker + payload + "\r\n"); err != nil {
			t.Fatalf("shell write %d: %v", i, err)
		}
	}
	p.pump(func() bool { return bytes.Contains(p.live.Bytes(), []byte(lastMarker)) }, 5*time.Second)
	_ = conn.CloseNow()
	h.waitSession(t, created.ID, func(v terminal.SessionView) bool { return v.State == terminal.StateSuspended })

	// Reattach: the hello reports truncation, the replay is bounded, it keeps
	// the newest bytes and dropped the oldest.
	conn2 := h.dialWS(t, created.ID)
	conn2.SetReadLimit(1 << 20) // replay chunks are sent in 64 KiB frames
	p2 := newWSProbe(t, conn2)
	hello := p2.expectHello(t, created.ID, terminal.StateRunning)
	if !hello.ReplayTruncated {
		t.Fatalf("replay_truncated = false after %d+ bytes of output", 32*1024)
	}
	if hello.ReplayBytes > replayBytes {
		t.Fatalf("replay_bytes = %d, want <= %d", hello.ReplayBytes, replayBytes)
	}
	if bytes.Contains(p2.replay.Bytes(), []byte(firstMarker)) {
		t.Fatalf("replay still contains the oldest marker; ring did not drop old bytes")
	}
	if !bytes.Contains(p2.replay.Bytes(), []byte(lastMarker)) {
		t.Fatalf("replay does not contain the newest marker (bytes=%d)", hello.ReplayBytes)
	}
	_ = conn2.CloseNow()
}

func TestTerminalGracefulShutdownAndNoRestartRecovery(t *testing.T) {
	cfg := defaultTestConfig(t)
	clock := newFakeClock()
	shells := make(chan *sshtest.Shell, 8)
	srv, err := sshtest.NewServer(sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		ShellHandler: func(sh *sshtest.Shell) {
			shells <- sh
			buf := make([]byte, 4096)
			for {
				n, rerr := sh.Read(buf)
				if n > 0 {
					_, _ = sh.Write(buf[:n])
				}
				if rerr != nil {
					return
				}
			}
		},
	})
	if err != nil {
		t.Fatalf("sshtest.NewServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	env1 := newTestEnvAt(t, cfg, clock)
	sess1 := env1.setupAdmin(testAdminUsername, testPassword)
	host := env1.createHost(sess1, baseHostInput("Terminal", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess1, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := env1.hostTest(sess1, host.ID)
	if res.Code != "host_key_unverified" {
		t.Fatalf("host test = %+v", res)
	}
	trustKnownHost(t, sess1, res.PendingToken)

	resp := sess1.post("/api/v1/terminal/sessions", map[string]any{"host_id": host.ID})
	expectStatus(t, resp, http.StatusCreated)
	var created terminal.SessionView
	decodeBody(t, resp, &created)
	<-shells
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	conn, _, derr := websocket.Dial(dialCtx,
		strings.Replace(env1.baseURL, "http://", "ws://", 1)+"/api/v1/terminal/sessions/"+created.ID+"/ws",
		&websocket.DialOptions{HTTPClient: sess1.client, HTTPHeader: http.Header{"Origin": {env1.baseURL}}})
	if derr != nil {
		t.Fatalf("dial websocket: %v", derr)
	}
	p := newWSProbe(t, conn)
	p.expectHello(t, created.ID, terminal.StateRunning)

	// Graceful shutdown ends live sessions with server_shutdown and closes the
	// browser WebSocket with 4004.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	shutdownErr := make(chan error, 1)
	go func() { shutdownErr <- env1.app.Shutdown(shutdownCtx) }()
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseServerShutdown {
		t.Fatalf("shutdown close status = %d, want %d", status, terminal.CloseServerShutdown)
	}
	if err := <-shutdownErr; err != nil {
		t.Fatalf("App.Shutdown: %v", err)
	}
	if !p.hasEvent("ended", func(ev wsEvent) bool { return ev.Reason == terminal.EndServerShutdown }) {
		t.Fatalf("missing server_shutdown ended event: %+v", p.events)
	}
	ended := terminal.SessionView{}
	resp = sess1.get("/api/v1/terminal/sessions/" + created.ID)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &ended)
	if ended.State != terminal.StateEnded || ended.EndReason != terminal.EndServerShutdown {
		t.Fatalf("session after shutdown = %+v", ended)
	}
	// New sessions and attaches are refused while shutting down.
	expectError(t, sess1.post("/api/v1/terminal/sessions", map[string]any{"host_id": host.ID}), http.StatusServiceUnavailable, "server_shutting_down")

	// A new process on the same database starts with no live sessions: the old
	// session stays ended and cannot be reattached (B12: no restart recovery).
	env2 := newTestEnvAt(t, cfg, newFakeClock())
	sess2 := env2.loginSession(testAdminUsername, testPassword)
	resp = sess2.get("/api/v1/terminal/sessions")
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	if len(list.Sessions) != 1 || list.Sessions[0].ID != created.ID || list.Sessions[0].State != terminal.StateEnded {
		t.Fatalf("sessions after restart = %+v", list.Sessions)
	}
	if list.Sessions[0].EndReason != terminal.EndServerShutdown {
		t.Fatalf("end reason after restart = %q", list.Sessions[0].EndReason)
	}
	wsCtx, wsCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer wsCancel()
	_, wsResp, wsErr := websocket.Dial(wsCtx,
		strings.Replace(env2.baseURL, "http://", "ws://", 1)+"/api/v1/terminal/sessions/"+created.ID+"/ws",
		&websocket.DialOptions{HTTPClient: sess2.client, HTTPHeader: http.Header{"Origin": {env2.baseURL}}})
	if wsErr == nil || wsResp == nil || wsResp.StatusCode != http.StatusConflict {
		t.Fatalf("reattach after restart = %v / %v, want 409", wsResp, wsErr)
	}
	// New sessions work on the restarted process.
	resp = sess2.post("/api/v1/terminal/sessions", map[string]any{"host_id": host.ID})
	expectStatus(t, resp, http.StatusCreated)
	var fresh terminal.SessionView
	decodeBody(t, resp, &fresh)
	if fresh.ID == created.ID {
		t.Fatal("restart reused an old session id")
	}
}

func TestTerminalStaleActiveRowsClosedOnStartup(t *testing.T) {
	ctx := context.Background()
	cfg := defaultTestConfig(t)
	db, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	if err := database.Migrate(ctx, db, time.Now()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	ts := termstore.New(db)
	now := time.Now().UTC().Truncate(time.Second)
	if err := ts.Create(ctx, &termstore.Record{
		ID: "stale-running", Title: "stale", HostName: "old-host", Address: "192.0.2.10",
		Port: 22, Username: "deploy", Term: "xterm-256color", Cols: 80, Rows: 24,
		State: termstore.StateRunning, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed running row: %v", err)
	}
	if err := ts.Create(ctx, &termstore.Record{
		ID: "stale-suspended", Title: "stale2", HostName: "old-host", Address: "192.0.2.10",
		Port: 22, Username: "deploy", Term: "xterm-256color", Cols: 80, Rows: 24,
		State: termstore.StateSuspended, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed suspended row: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	env := newTestEnvAt(t, cfg, newFakeClock())
	sess := env.setupAdmin(testAdminUsername, testPassword)
	resp := sess.get("/api/v1/terminal/sessions")
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	if len(list.Sessions) != 2 {
		t.Fatalf("sessions after startup = %d, want 2: %+v", len(list.Sessions), list.Sessions)
	}
	for _, v := range list.Sessions {
		if v.State != terminal.StateEnded || v.EndReason != terminal.EndServerRestart || v.Attached {
			t.Fatalf("stale session not closed out as server_restart: %+v", v)
		}
		if v.EndedAt == nil {
			t.Fatalf("stale session has no ended_at: %+v", v)
		}
	}
	// Old ids cannot be attached; ended records can be removed manually.
	wsCtx, wsCancel := context.WithTimeout(ctx, 5*time.Second)
	defer wsCancel()
	_, wsResp, wsErr := websocket.Dial(wsCtx,
		strings.Replace(env.baseURL, "http://", "ws://", 1)+"/api/v1/terminal/sessions/stale-running/ws",
		&websocket.DialOptions{HTTPClient: sess.client, HTTPHeader: http.Header{"Origin": {env.baseURL}}})
	if wsErr == nil || wsResp == nil || wsResp.StatusCode != http.StatusConflict {
		t.Fatalf("attach stale session = %v / %v, want 409", wsResp, wsErr)
	}
	expectStatus(t, sess.delete("/api/v1/terminal/sessions/stale-running"), http.StatusNoContent)
	// Manual cleanup of the other ended record as well.
	expectStatus(t, sess.delete("/api/v1/terminal/sessions/stale-suspended"), http.StatusNoContent)
	if got := len(env.getSessionsForTest(t, sess)); got != 0 {
		t.Fatalf("sessions after cleanup = %d, want 0", got)
	}
}

// getSessionsForTest is a small helper for counting remaining sessions.
func (e *testEnv) getSessionsForTest(t *testing.T, s *session) []terminal.SessionView {
	t.Helper()
	resp := s.get("/api/v1/terminal/sessions")
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	return list.Sessions
}
