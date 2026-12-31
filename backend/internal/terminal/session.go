package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

// session is one server-held SSH shell. All mutable state is guarded by mu.
type session struct {
	m   *Manager
	id  string
	now func() time.Time

	mu          sync.Mutex
	title       string
	hostID      *int64
	quick       bool
	hostName    string
	address     string
	port        int
	username    string
	term        string
	cols        int
	rows        int
	state       string
	endReason   string
	attached    *attachment
	attachedAt  *time.Time
	endedAt     *time.Time
	createdAt   time.Time
	updatedAt   time.Time
	remoteTitle string
	closed      bool
	endActor    Actor

	emulator *cvt.SafeEmulator
	replay   *replayRing

	sshConn      *sshconn.Conn
	sshSess      *ssh.Session
	stdin        io.WriteCloser
	stdinMu      sync.Mutex
	closeSSHOnce sync.Once

	keepaliveStop chan struct{}
	stopOnce      sync.Once
	done          chan struct{}
}

func newSession(m *Manager, id string, now time.Time, emulator *cvt.SafeEmulator) *session {
	return &session{
		m:             m,
		id:            id,
		now:           m.currentTime,
		state:         StateRunning,
		createdAt:     now,
		updatedAt:     now,
		emulator:      emulator,
		replay:        newReplayRing(m.replayBytes),
		keepaliveStop: make(chan struct{}),
		done:          make(chan struct{}),
	}
}

// onRemoteTitle is called by the VT emulator when the remote shell sets the
// window title. The emulator invokes callbacks synchronously from Write/Resize,
// which this package always performs with the session mutex held, so this
// method must not lock.
func (s *session) onRemoteTitle(title string) {
	s.remoteTitle = title
	att := s.attached
	if att == nil {
		return
	}
	data, err := json.Marshal(serverEvent{Type: msgTitle, Title: title})
	if err != nil {
		return
	}
	_ = att.queue.push(outFrame{text: true, data: data}, 0)
}

// viewLocked returns the live view of the session. mu must be held.
func (s *session) viewLocked() SessionView {
	v := SessionView{
		ID:         s.id,
		Title:      s.title,
		HostID:     s.hostID,
		Quick:      s.quick,
		HostName:   s.hostName,
		Address:    s.address,
		Port:       s.port,
		Username:   s.username,
		Term:       s.term,
		Cols:       s.cols,
		Rows:       s.rows,
		State:      s.state,
		EndReason:  s.endReason,
		Attached:   s.attached != nil,
		WSURL:      wsURL(s.id),
		CreatedAt:  s.createdAt,
		UpdatedAt:  s.updatedAt,
		AttachedAt: s.attachedAt,
		EndedAt:    s.endedAt,
	}
	return v
}

// view returns a snapshot of the session's current state.
func (s *session) view() SessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.viewLocked()
}

func (s *session) snapshotLocked() ([]byte, SnapshotInfo) {
	emu := s.emulator
	var b strings.Builder
	if emu.IsAltScreen() {
		b.WriteString("\x1b[?1049h")
	} else {
		b.WriteString("\x1b[?1049l")
	}
	b.WriteString("\x1b[2J\x1b[H")
	rendered := emu.Render()
	b.WriteString(strings.ReplaceAll(rendered, "\n", "\r\n"))
	pos := emu.CursorPosition()
	fmt.Fprintf(&b, "\x1b[%d;%dH", pos.Y+1, pos.X+1)
	hidden := emu.CursorHidden()
	if hidden {
		b.WriteString("\x1b[?25l")
	} else {
		b.WriteString("\x1b[?25h")
	}
	title := s.remoteTitle
	if title == "" {
		title = s.title
	}
	info := SnapshotInfo{
		Cols:            s.cols,
		Rows:            s.rows,
		AlternateScreen: emu.IsAltScreen(),
		CursorHidden:    hidden,
		CursorX:         pos.X,
		CursorY:         pos.Y,
		Title:           title,
	}
	return []byte(b.String()), info
}

// feed processes raw SSH output: it updates the VT emulator and replay ring
// and forwards the bytes to the attached browser. If the browser's queue is
// full the SSH reader blocks (backpressure); if it stays full past the slow
// consumer grace period the attachment is dropped and the session suspended.
func (s *session) feed(data []byte) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	_, _ = s.emulator.Write(data)
	s.replay.append(data)
	att := s.attached
	if att == nil {
		s.mu.Unlock()
		return
	}
	frame := outFrame{tag: TagOutput, data: append([]byte(nil), data...)}
	err := att.queue.push(frame, 0)
	s.mu.Unlock()
	if err == nil || errors.Is(err, errQueueClosed) {
		return
	}
	if errors.Is(err, errQueueWouldBlock) {
		// Wait outside the session lock so attach/detach/rename are not blocked.
		err = att.queue.push(frame, s.m.slowConsumerGrace())
		switch {
		case err == nil, errors.Is(err, errQueueClosed):
			return
		case errors.Is(err, errQueueTimeout):
			s.slowConsumer(att)
		}
	}
}

func (s *session) slowConsumer(att *attachment) {
	s.mu.Lock()
	if s.attached != att || s.closed {
		s.mu.Unlock()
		return
	}
	s.attached = nil
	now := s.now()
	s.state = StateSuspended
	s.updatedAt = now
	attachedAt := s.attachedAt
	s.mu.Unlock()

	att.queue.discard()
	att.beginClose(CloseHeartbeatTimeout, "slow_consumer", false)
	s.persistState(StateSuspended, "", attachedAt, nil)
	s.audit(att.actor, audit.ActionTerminalSuspended, map[string]any{"reason": ReasonSlowConsumer})
}

// attach makes the WebSocket the session's only viewer, resuming a suspended
// session. It returns the attachment; the caller drives the WebSocket.
func (s *session) attach(ws *websocket.Conn, actor Actor) (*attachment, error) {
	now := s.now()
	s.mu.Lock()
	if s.closed || s.state == StateEnded {
		s.mu.Unlock()
		return nil, newError(CodeSessionEnded, "The terminal session has ended.")
	}
	replay := s.replay.bytes()
	truncated := s.replay.wasTruncated()
	snapshot, snapInfo := s.snapshotLocked()
	wasSuspended := s.state == StateSuspended
	old := s.attached

	s.state = StateRunning
	s.updatedAt = now
	s.attachedAt = &now
	s.attached = nil // set after the attachment and its initial frames exist

	view := s.viewLocked()
	view.Attached = true
	hello := serverHello{
		Type:                msgHello,
		Protocol:            ProtocolVersion,
		Session:             view,
		HeartbeatIntervalMS: s.m.heartbeatInterval.Milliseconds(),
		HeartbeatTimeoutMS:  s.m.heartbeatTimeout.Milliseconds(),
		ReplayBytes:         len(replay),
		ReplayTruncated:     truncated,
		Snapshot:            snapInfo,
	}
	initial := buildInitialFrames(hello, replay, snapshot)
	att := newAttachment(s, ws, actor, initial, s.m.outputBufferBytes)
	s.attached = att
	s.mu.Unlock()

	if old != nil && old != att {
		old.queue.discard()
		old.beginClose(CloseReplaced, "replaced", false)
	}
	s.persistState(StateRunning, "", &now, nil)
	if wasSuspended {
		s.audit(actor, audit.ActionTerminalResumed, map[string]any{"reason": "attach"})
	}
	return att, nil
}

// detach is called when an attachment's WebSocket read loop ends. If the
// attachment is still the current one and nobody asked it to close, the
// browser went away by itself and the session is auto-suspended.
func (s *session) detach(att *attachment, reason string) {
	s.mu.Lock()
	if s.attached != att {
		s.mu.Unlock()
		return
	}
	s.attached = nil
	if s.closed {
		s.mu.Unlock()
		return
	}
	now := s.now()
	s.state = StateSuspended
	s.updatedAt = now
	attachedAt := s.attachedAt
	s.mu.Unlock()

	s.persistState(StateSuspended, "", attachedAt, nil)
	s.audit(att.actor, audit.ActionTerminalSuspended, map[string]any{"reason": reason})
}

// suspend detaches the current viewer (if any) and marks the session suspended
// while keeping the SSH shell alive.
func (s *session) suspend(reason string, actor Actor) (SessionView, error) {
	s.mu.Lock()
	if s.closed || s.state == StateEnded {
		s.mu.Unlock()
		return SessionView{}, newError(CodeSessionEnded, "The terminal session has ended.")
	}
	att := s.attached
	s.attached = nil
	now := s.now()
	changed := s.state != StateSuspended
	s.state = StateSuspended
	s.updatedAt = now
	attachedAt := s.attachedAt
	view := s.viewLocked()
	s.mu.Unlock()

	if att != nil {
		s.pushEvent(att, serverEvent{Type: msgState, State: StateSuspended, Reason: reason})
		att.beginClose(CloseSuspended, "suspended", true)
	}
	s.persistState(StateSuspended, "", attachedAt, nil)
	if changed {
		s.audit(actor, audit.ActionTerminalSuspended, map[string]any{"reason": reason})
	}
	return view, nil
}

// resume clears a suspension. A resumed session is held without a viewer until
// a browser attaches (which also resumes automatically).
func (s *session) resume(actor Actor) (SessionView, error) {
	s.mu.Lock()
	if s.closed || s.state == StateEnded {
		s.mu.Unlock()
		return SessionView{}, newError(CodeSessionEnded, "The terminal session has ended.")
	}
	if s.state == StateRunning {
		view := s.viewLocked()
		s.mu.Unlock()
		return view, nil
	}
	now := s.now()
	s.state = StateRunning
	s.updatedAt = now
	attachedAt := s.attachedAt
	view := s.viewLocked()
	s.mu.Unlock()
	s.persistState(StateRunning, "", attachedAt, nil)
	s.audit(actor, audit.ActionTerminalResumed, map[string]any{"reason": ReasonManual})
	return view, nil
}

func (s *session) rename(title string, actor Actor) (SessionView, error) {
	s.mu.Lock()
	s.title = title
	now := s.now()
	s.updatedAt = now
	view := s.viewLocked()
	s.mu.Unlock()
	if err := s.m.store.Rename(context.Background(), s.id, title, now); err != nil {
		s.m.logger.Error("rename terminal session failed", "session_id", s.id, "error", err)
		return SessionView{}, newError(CodeInternal, "Could not rename the terminal session.")
	}
	s.audit(actor, audit.ActionTerminalRenamed, map[string]any{"title": title})
	return view, nil
}

// terminate ends a live session with the given reason and waits until its SSH
// session and metadata have been closed out. It is idempotent.
func (s *session) terminate(reason string, actor Actor) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.done
		return
	}
	s.closed = true
	s.endReason = reason
	if actor.UserID != 0 || actor.Username != "" || actor.APIKeyID != 0 {
		s.endActor = actor
	}
	att := s.attached
	s.attached = nil
	s.mu.Unlock()

	if att != nil {
		s.pushEventBlocking(att, serverEvent{Type: msgEnded, Reason: reason})
		att.beginClose(closeCodeForEnd(reason), reason, true)
	}
	s.closeSSH()
	<-s.done
}

// closeSSH closes the SSH session, its stdin and the underlying connection.
// Closing the connection unblocks the stdout reader and the waiter.
func (s *session) closeSSH() {
	s.closeSSHOnce.Do(func() {
		if s.sshSess != nil {
			_ = s.sshSess.Close()
		}
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
		if s.sshConn != nil {
			_ = s.sshConn.Close()
		}
	})
}

// complete is called by the SSH waiter goroutine once the remote shell exits
// or the connection breaks. It closes out the session exactly once.
func (s *session) complete(waitErr error) {
	now := s.now()
	s.mu.Lock()
	if s.endReason == "" {
		s.endReason = classifyEndReason(waitErr)
	}
	reason := s.endReason
	actor := s.endActor
	s.closed = true
	s.state = StateEnded
	s.endedAt = &now
	s.updatedAt = now
	att := s.attached
	s.attached = nil
	attachedAt := s.attachedAt
	s.mu.Unlock()

	s.stopOnce.Do(func() { close(s.keepaliveStop) })
	if s.emulator != nil {
		_ = s.emulator.Close()
	}
	s.closeSSH()

	if att != nil {
		s.pushEventBlocking(att, serverEvent{Type: msgEnded, Reason: reason})
		att.beginClose(closeCodeForEnd(reason), reason, true)
	}

	s.persistState(StateEnded, reason, attachedAt, &now)
	s.audit(actor, audit.ActionTerminalEnded, map[string]any{"reason": reason})
	s.m.remove(s.id)
	close(s.done)
}

func classifyEndReason(waitErr error) string {
	if waitErr == nil {
		return EndShellExited
	}
	var exitErr *ssh.ExitError
	if errors.As(waitErr, &exitErr) {
		return EndShellExited
	}
	var missing *ssh.ExitMissingError
	if errors.As(waitErr, &missing) {
		return EndShellExited
	}
	return EndConnectionLost
}

func closeCodeForEnd(reason string) int {
	if reason == EndServerShutdown {
		return CloseServerShutdown
	}
	return CloseSessionEnded
}

// writeInput forwards terminal input (from the browser or from VT replies) to
// the SSH shell.
func (s *session) writeInput(data []byte) {
	if len(data) == 0 {
		return
	}
	s.stdinMu.Lock()
	defer s.stdinMu.Unlock()
	if s.stdin == nil {
		return
	}
	if _, err := s.stdin.Write(data); err != nil {
		s.m.logger.Debug("terminal input write failed", "session_id", s.id, "error", err)
	}
}

// resize changes the PTY window size and the server-side VT size.
func (s *session) resize(cols, rows int) SessionView {
	now := s.now()
	s.mu.Lock()
	if s.cols == cols && s.rows == rows {
		view := s.viewLocked()
		s.mu.Unlock()
		return view
	}
	s.cols = cols
	s.rows = rows
	s.emulator.Resize(cols, rows)
	s.updatedAt = now
	sess := s.sshSess
	view := s.viewLocked()
	s.mu.Unlock()

	if sess != nil {
		if err := sess.WindowChange(rows, cols); err != nil {
			s.m.logger.Debug("terminal window change failed", "session_id", s.id, "error", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.m.store.SetSize(ctx, s.id, cols, rows, now); err != nil {
		s.m.logger.Warn("persist terminal session size failed", "session_id", s.id, "error", err)
	}
	return view
}

// pushEvent queues a JSON event for one attachment without blocking.
func (s *session) pushEvent(att *attachment, ev serverEvent) {
	if att == nil {
		return
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_ = att.queue.push(outFrame{text: true, data: data}, 0)
}

// pushEventBlocking queues a JSON event, waiting briefly for queue space.
func (s *session) pushEventBlocking(att *attachment, ev serverEvent) {
	if att == nil {
		return
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_ = att.queue.push(outFrame{text: true, data: data}, 200*time.Millisecond)
}

func (s *session) persistState(state, endReason string, attachedAt, endedAt *time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.m.store.SetState(ctx, s.id, state, endReason, attachedAt, endedAt, s.now()); err != nil {
		s.m.logger.Error("persist terminal session state failed",
			"session_id", s.id, "state", state, "error", err)
	}
}

func (s *session) audit(actor Actor, action string, details map[string]any) {
	actorID, actorUsername := actor.auditIdentity()
	if actor.APIKeyID != 0 {
		if details == nil {
			details = map[string]any{}
		}
		details["api_key_id"] = actor.APIKeyID
	}
	ev := audit.Event{
		ActorUserID:   actorID,
		ActorUsername: actorUsername,
		Action:        action,
		Outcome:       audit.OutcomeSuccess,
		IP:            actor.IP,
		UserAgent:     actor.UserAgent,
		TargetType:    "terminal_session",
		TargetID:      s.id,
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := s.m.audit.Record(context.Background(), ev); err != nil {
		s.m.logger.Error("audit write failed", "action", action, "error", err)
	}
}

// keepaliveLoop periodically sends an SSH keepalive to the remote server. A
// failed keepalive (error or no reply within the timeout) closes the SSH
// connection, which ends the session as connection_lost.
func (s *session) keepaliveLoop() {
	defer s.m.wg.Done()
	interval := s.m.sshKeepaliveInterval
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.keepaliveStop:
			return
		case <-s.done:
			return
		case <-ticker.C:
		}
		if !s.sendKeepalive() {
			s.m.logger.Warn("ssh keepalive failed; closing terminal session", "session_id", s.id)
			s.closeSSH()
			return
		}
	}
}

func (s *session) sendKeepalive() bool {
	client := s.sshConn
	if client == nil {
		return false
	}
	reply := make(chan error, 1)
	go func() {
		_, _, err := client.Client.SendRequest("keepalive@openssh.com", true, nil)
		reply <- err
	}()
	timer := time.NewTimer(s.m.sshKeepaliveTimeout)
	defer timer.Stop()
	select {
	case err := <-reply:
		return err == nil
	case <-timer.C:
		return false
	case <-s.done:
		return true
	}
}

// readLoop pumps SSH output into feed until the stream ends.
func (s *session) readLoop(stdout io.Reader) {
	defer s.m.wg.Done()
	buf := make([]byte, 32*1024)
	for {
		n, err := stdout.Read(buf)
		if n > 0 {
			s.feed(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// waitLoop waits for the remote shell to exit and closes out the session.
func (s *session) waitLoop() {
	defer s.m.wg.Done()
	var waitErr error
	if s.sshSess != nil {
		waitErr = s.sshSess.Wait()
	}
	s.complete(waitErr)
}

// drainEmulator forwards VT replies (cursor position reports, device
// attributes, ...) back to the SSH shell.
func (s *session) drainEmulator() {
	defer s.m.wg.Done()
	buf := make([]byte, 4096)
	for {
		n, err := s.emulator.Read(buf)
		if n > 0 {
			s.writeInput(buf[:n])
		}
		if err != nil {
			return
		}
	}
}
