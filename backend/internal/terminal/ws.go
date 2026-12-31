package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/termstore"
)

const (
	maxInputFrameBytes = 1 << 20 // one browser input frame (paste, etc.)
	replayChunkBytes   = 64 << 10
)

// attachment is one browser WebSocket attached to a session. A session has at
// most one attachment (B10 is out of scope); a new attach replaces the old one.
type attachment struct {
	session *session
	ws      *websocket.Conn
	actor   Actor
	queue   *outQueue
	// attachedAt, inputBytes and resizes describe the attachment's activity;
	// they are used for the per-attachment audit entry written for Agent API
	// WebSocket clients (API-key actors).
	attachedAt time.Time
	inputBytes atomic.Int64
	resizes    atomic.Int64

	closing   atomic.Int32
	closeOnce sync.Once
	done      chan struct{}
}

func newAttachment(s *session, ws *websocket.Conn, actor Actor, initial []outFrame, outputBufferBytes int) *attachment {
	return &attachment{
		session:    s,
		ws:         ws,
		actor:      actor,
		queue:      newOutQueue(initial, outputBufferBytes),
		done:       make(chan struct{}),
		attachedAt: time.Now(),
	}
}

// beginClose sends a WebSocket close frame with the given application code.
// If drain is true it first waits briefly for queued frames (for example an
// "ended" or "state" event) to be written.
func (a *attachment) beginClose(code int, reason string, drain bool) {
	a.closing.Store(1)
	a.closeOnce.Do(func() {
		go func() {
			if drain {
				a.queue.waitDrained(2 * time.Second)
			}
			_ = a.ws.Close(websocket.StatusCode(code), reason)
			// Wake the writer if it is waiting for more frames.
			a.queue.close()
		}()
	})
}

// abort closes the socket immediately when no initiator has taken over the
// close handshake (for example after a write error or a client disconnect).
func (a *attachment) abort() {
	if a.closing.Load() == 0 {
		_ = a.ws.CloseNow()
	}
}

// writeFrame writes one queued frame to the socket.
func (a *attachment) writeFrame(ctx context.Context, f outFrame) error {
	if f.text {
		return a.ws.Write(ctx, websocket.MessageText, f.data)
	}
	w, err := a.ws.Writer(ctx, websocket.MessageBinary)
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte{f.tag}); err != nil {
		_ = w.Close()
		return err
	}
	if _, err := w.Write(f.data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

// writeLoop is the only goroutine that writes data frames to the socket. It
// drains the attachment queue with a per-frame timeout; if a write fails the
// socket is closed so the read loop wakes up and detaches the browser.
func (a *attachment) writeLoop() {
	m := a.session.m
	defer m.wg.Done()
	defer close(a.done)
	for {
		frames, ok := a.queue.next()
		if !ok {
			return
		}
		total := 0
		for _, f := range frames {
			total += len(f.data)
			ctx, cancel := context.WithTimeout(context.Background(), m.writeTimeout)
			err := a.writeFrame(ctx, f)
			cancel()
			if err != nil {
				a.abort()
				return
			}
		}
		a.queue.release(total)
	}
}

// pingLoop sends the application-level heartbeat: a JSON ping event. A client
// that does not send anything (a pong, a ping or any other message) within
// the heartbeat timeout is disconnected by the read loop and the session is
// auto-suspended.
func (a *attachment) pingLoop() {
	m := a.session.m
	defer m.wg.Done()
	ticker := time.NewTicker(m.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-ticker.C:
			data, err := json.Marshal(serverEvent{Type: msgPing, TS: time.Now().UnixMilli()})
			if err != nil {
				continue
			}
			_ = a.queue.push(outFrame{text: true, data: data}, 0)
		}
	}
}

// buildInitialFrames builds the ordered frames sent to a newly attached
// browser: hello, replay chunks, then the VT snapshot.
func buildInitialFrames(hello serverHello, replay, snapshot []byte) []outFrame {
	frames := make([]outFrame, 0, 4+len(replay)/replayChunkBytes)
	data, err := json.Marshal(hello)
	if err != nil {
		data = []byte(`{"type":"hello"}`)
	}
	frames = append(frames, outFrame{text: true, data: data})
	for len(replay) > 0 {
		n := len(replay)
		if n > replayChunkBytes {
			n = replayChunkBytes
		}
		frames = append(frames, outFrame{tag: TagReplay, data: replay[:n]})
		replay = replay[n:]
	}
	if len(snapshot) > 0 {
		frames = append(frames, outFrame{tag: TagSnapshot, data: snapshot})
	}
	return frames
}

// WSReady checks whether a session can be attached over WebSocket before the
// HTTP handler upgrades the request. It returns nil when ready.
func (m *Manager) WSReady(ctx context.Context, id string) *Error {
	m.mu.Lock()
	shuttingDown := m.shuttingDown
	live := m.live[id]
	m.mu.Unlock()
	if shuttingDown {
		return errShuttingDown()
	}
	if live != nil {
		return nil
	}
	if _, err := m.store.Get(ctx, id); err != nil {
		if errors.Is(err, termstore.ErrNotFound) {
			return newError(CodeNotFound, "The requested terminal session was not found.")
		}
		return newError(CodeInternal, "Could not load the terminal session.")
	}
	return newError(CodeSessionEnded, "The terminal session has ended.")
}

// ServeWS upgrades the request to a WebSocket and attaches it to the session.
// The caller must already have authenticated the session cookie, checked the
// Origin (WebSocketOriginAllowed), validated WSReady and verified that the
// request is a WebSocket upgrade.
func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request, id string, actor Actor) {
	m.serveWS(w, r, id, actor)
}

// ServeAgentWS is ServeWS for Agent API WebSocket clients. Authentication and
// authorization (Bearer API key with the terminal_io permission) and the
// Origin policy are enforced by the caller before this point. The terminal
// protocol itself is identical to the browser protocol; the actor is the API
// key, so audit entries are attributed to the key rather than the admin.
func (m *Manager) ServeAgentWS(w http.ResponseWriter, r *http.Request, id string, actor Actor) {
	m.serveWS(w, r, id, actor)
}

func (m *Manager) serveWS(w http.ResponseWriter, r *http.Request, id string, actor Actor) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Origin is enforced by (*httpapi.Server).WebSocketOriginAllowed
		// before this point, because the deployment origin may come from
		// DUNLIN_PUBLIC_URL and differs from the request host behind proxies.
		InsecureSkipVerify: true,
	})
	if err != nil {
		m.logger.Debug("terminal websocket accept failed", "error", err)
		return
	}
	ws.SetReadLimit(maxInputFrameBytes)

	sess := m.session(id)
	if sess == nil {
		_ = ws.Write(context.Background(), websocket.MessageText,
			[]byte(`{"type":"ended","reason":"server_restart"}`))
		_ = ws.Close(websocket.StatusCode(CloseSessionEnded), "ended")
		return
	}
	// Register the WebSocket goroutines before attaching, while holding the
	// manager lock, so Shutdown cannot start waiting on m.wg between the
	// attachment becoming visible and the goroutine counter being bumped.
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		_ = ws.Write(context.Background(), websocket.MessageText,
			[]byte(`{"type":"ended","reason":"server_shutdown"}`))
		_ = ws.Close(websocket.StatusCode(CloseServerShutdown), "server_shutdown")
		return
	}
	m.wg.Add(2)
	m.mu.Unlock()
	att, err := sess.attach(ws, actor)
	if err != nil {
		m.wg.Add(-2)
		reason := EndUserRequested
		if v, gerr := m.Get(context.Background(), id); gerr == nil {
			reason = v.EndReason
		}
		data, _ := json.Marshal(serverEvent{Type: msgEnded, Reason: reason})
		_ = ws.Write(context.Background(), websocket.MessageText, data)
		_ = ws.Close(websocket.StatusCode(CloseSessionEnded), "ended")
		return
	}

	if actor.APIKeyID != 0 {
		view := sess.view()
		m.recordAudit(actor, audit.ActionAgentTerminalAttached, id, map[string]any{
			"host_id":   view.HostID,
			"host_name": view.HostName,
			"cols":      view.Cols,
			"rows":      view.Rows,
		})
	}
	go att.writeLoop()
	go att.pingLoop()
	m.serveAttached(sess, att)
}

// serveAttached runs the read side of an attached WebSocket until the client
// goes away, the server closes the connection, or the protocol is violated.
func (m *Manager) serveAttached(sess *session, att *attachment) {
	defer func() {
		if att.closing.Load() == 0 {
			att.queue.discard()
			_ = att.ws.CloseNow()
		}
		if att.actor.APIKeyID != 0 {
			m.recordAudit(att.actor, audit.ActionAgentTerminalDetached, sess.id, map[string]any{
				"input_bytes": att.inputBytes.Load(),
				"resizes":     att.resizes.Load(),
				"duration_ms": time.Since(att.attachedAt).Milliseconds(),
			})
		}
	}()

	// Application-level heartbeat watchdog: if the client sends nothing (no
	// pong, ping or other message) for the heartbeat timeout, close the
	// WebSocket with 4002. Every received message resets the timer.
	var timedOut atomic.Bool
	watchdog := time.AfterFunc(m.heartbeatTimeout, func() {
		timedOut.Store(true)
		att.beginClose(CloseHeartbeatTimeout, "heartbeat_timeout", false)
	})
	defer watchdog.Stop()

	for {
		typ, data, err := att.ws.Read(context.Background())
		if err != nil {
			reason := ReasonClientDisconnected
			if timedOut.Load() {
				reason = ReasonHeartbeatTimeout
			}
			sess.detach(att, reason)
			return
		}
		watchdog.Reset(m.heartbeatTimeout)
		switch typ {
		case websocket.MessageBinary:
			sess.writeInput(data)
			att.inputBytes.Add(int64(len(data)))
		case websocket.MessageText:
			if !m.handleClientText(sess, att, data) {
				// Protocol violation: tell the client, close with 1008 and
				// suspend the session (the browser is gone).
				att.beginClose(int(websocket.StatusPolicyViolation), "protocol_error", true)
				sess.detach(att, ReasonClientDisconnected)
				return
			}
		default:
			// Control frames are handled by the WebSocket library.
		}
	}
}

// handleClientText processes one JSON text frame. It returns false when the
// frame violates the protocol (the caller closes with 1008).
func (m *Manager) handleClientText(sess *session, att *attachment, data []byte) bool {
	var msg clientMessage
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&msg); err != nil {
		sess.pushEvent(att, serverEvent{Type: msgError, Code: "invalid_message", Message: "The message is not valid JSON."})
		return false
	}
	switch msg.Type {
	case msgPong:
		// Any message, including a pong, resets the read deadline.
		return true
	case msgPing:
		out, _ := json.Marshal(serverEvent{Type: msgPong, TS: msg.TS})
		_ = att.queue.push(outFrame{text: true, data: out}, 0)
		return true
	case msgResize:
		if msg.Cols < 1 || msg.Cols > maxSessionCols || msg.Rows < 1 || msg.Rows > maxSessionRows {
			sess.pushEvent(att, serverEvent{Type: msgError, Code: "invalid_resize", Message: "cols and rows must be between 1 and 1000."})
			return true
		}
		sess.resize(msg.Cols, msg.Rows)
		att.resizes.Add(1)
		return true
	case msgClose:
		switch msg.Action {
		case "suspend":
			if _, err := sess.suspend(ReasonClientClosed, att.actor); err != nil {
				sess.pushEvent(att, serverEvent{Type: msgEnded, Reason: EndUserRequested})
				return true
			}
			return true
		case "end":
			sess.terminate(EndUserRequested, att.actor)
			return true
		default:
			sess.pushEvent(att, serverEvent{Type: msgError, Code: "invalid_action", Message: "close action must be suspend or end."})
			return false
		}
	default:
		sess.pushEvent(att, serverEvent{Type: msgError, Code: "invalid_message", Message: "Unknown message type."})
		return false
	}
}
