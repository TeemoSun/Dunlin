package terminal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/cvt"
	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
	"github.com/teemosun/dunlin/backend/internal/termstore"
)

// Options configures the terminal manager. Zero durations/limits are
// replaced by defaults.
type Options struct {
	Store *termstore.Store
	Hosts *hosts.Service
	Audit *audit.Service
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil.
	Now func() time.Time

	HeartbeatInterval    time.Duration
	HeartbeatTimeout     time.Duration
	SSHKeepaliveInterval time.Duration
	SSHKeepaliveTimeout  time.Duration
	ReplayBytes          int
	OutputBufferBytes    int
	ScrollbackLines      int
	MaxSessions          int
	// SlowConsumerGrace is how long one output chunk may wait for room in a
	// full browser queue before the attachment is dropped and the session
	// suspended. Zero means 5s.
	SlowConsumerGrace time.Duration
	// WriteTimeout bounds a single WebSocket frame write. Zero means 10s.
	WriteTimeout time.Duration
}

// Manager owns the live terminal sessions and their metadata.
type Manager struct {
	store  *termstore.Store
	hosts  *hosts.Service
	audit  *audit.Service
	logger *slog.Logger
	now    func() time.Time

	heartbeatInterval    time.Duration
	heartbeatTimeout     time.Duration
	sshKeepaliveInterval time.Duration
	sshKeepaliveTimeout  time.Duration
	replayBytes          int
	outputBufferBytes    int
	scrollbackLines      int
	maxSessions          int
	slowConsumerGraceD   time.Duration
	writeTimeout         time.Duration

	mu           sync.Mutex
	live         map[string]*session
	shuttingDown bool

	wg sync.WaitGroup
}

// New creates a terminal manager.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil {
		return nil, errors.New("terminal: store is required")
	}
	if opts.Hosts == nil {
		return nil, errors.New("terminal: host service is required")
	}
	if opts.Audit == nil {
		return nil, errors.New("terminal: audit service is required")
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
		store:                opts.Store,
		hosts:                opts.Hosts,
		audit:                opts.Audit,
		logger:               logger,
		now:                  now,
		heartbeatInterval:    opts.HeartbeatInterval,
		heartbeatTimeout:     opts.HeartbeatTimeout,
		sshKeepaliveInterval: opts.SSHKeepaliveInterval,
		sshKeepaliveTimeout:  opts.SSHKeepaliveTimeout,
		replayBytes:          opts.ReplayBytes,
		outputBufferBytes:    opts.OutputBufferBytes,
		scrollbackLines:      opts.ScrollbackLines,
		maxSessions:          opts.MaxSessions,
		slowConsumerGraceD:   opts.SlowConsumerGrace,
		writeTimeout:         opts.WriteTimeout,
		live:                 make(map[string]*session),
	}
	if m.heartbeatInterval <= 0 {
		m.heartbeatInterval = 15 * time.Second
	}
	if m.heartbeatTimeout <= 0 {
		m.heartbeatTimeout = 45 * time.Second
	}
	if m.sshKeepaliveInterval <= 0 {
		m.sshKeepaliveInterval = 15 * time.Second
	}
	if m.sshKeepaliveTimeout <= 0 {
		m.sshKeepaliveTimeout = 45 * time.Second
	}
	if m.replayBytes <= 0 {
		m.replayBytes = 2 << 20
	}
	if m.outputBufferBytes <= 0 {
		m.outputBufferBytes = 256 << 10
	}
	if m.scrollbackLines <= 0 {
		m.scrollbackLines = 5000
	}
	if m.maxSessions <= 0 {
		m.maxSessions = 16
	}
	if m.slowConsumerGraceD <= 0 {
		m.slowConsumerGraceD = 5 * time.Second
	}
	if m.writeTimeout <= 0 {
		m.writeTimeout = 10 * time.Second
	}
	return m, nil
}

func (m *Manager) currentTime() time.Time { return m.now().UTC().Truncate(time.Second) }

func (m *Manager) slowConsumerGrace() time.Duration { return m.slowConsumerGraceD }

func wsURL(id string) string { return "/api/v1/terminal/sessions/" + id + "/ws" }

func newSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func errShuttingDown() *Error {
	return newError(CodeShuttingDown, "The server is shutting down.")
}

func notFoundError() *Error {
	return newError(CodeNotFound, "The requested terminal session was not found.")
}

func sessionEndedError() *Error {
	return newError(CodeSessionEnded, "The terminal session has ended.")
}

func normalizeTitle(raw string, required bool) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		if required {
			return "", errors.New("title must not be empty")
		}
		return "", nil
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return "", fmt.Errorf("title must be at most %d characters long", maxTitleRunes)
	}
	for _, r := range title {
		if unicode.IsControl(r) {
			return "", errors.New("title must not contain control characters")
		}
	}
	return title, nil
}

func normalizeSize(cols, rows int) (int, int, error) {
	if cols == 0 {
		cols = 80
	}
	if rows == 0 {
		rows = 24
	}
	if cols < 1 || cols > maxSessionCols {
		return 0, 0, fmt.Errorf("cols must be between 1 and %d", maxSessionCols)
	}
	if rows < 1 || rows > maxSessionRows {
		return 0, 0, fmt.Errorf("rows must be between 1 and %d", maxSessionRows)
	}
	return cols, rows, nil
}

func viewFromRecord(r termstore.Record) SessionView {
	return SessionView{
		ID:         r.ID,
		Title:      r.Title,
		HostID:     r.HostID,
		Quick:      r.Quick,
		HostName:   r.HostName,
		Address:    r.Address,
		Port:       r.Port,
		Username:   r.Username,
		Term:       r.Term,
		Cols:       r.Cols,
		Rows:       r.Rows,
		State:      r.State,
		EndReason:  r.EndReason,
		Attached:   false,
		WSURL:      wsURL(r.ID),
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
		AttachedAt: r.AttachedAt,
		EndedAt:    r.EndedAt,
	}
}

func (m *Manager) session(id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.live[id]
}

func (m *Manager) remove(id string) {
	m.mu.Lock()
	delete(m.live, id)
	m.mu.Unlock()
}

func (m *Manager) recordAudit(actor Actor, action, targetID string, details map[string]any) {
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
		TargetID:      targetID,
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := m.audit.Record(context.Background(), ev); err != nil {
		m.logger.Error("audit write failed", "action", action, "error", err)
	}
}

// targetSpec describes the non-secret target snapshot and settings used to
// start a session. Saved-host sessions and quick-connect sessions both reduce
// to this shape so that the PTY, shell, persistence and goroutine setup stay
// in one code path.
type targetSpec struct {
	HostID   *int64
	Quick    bool
	HostName string
	Address  string
	Port     int
	Username string
	Term     string
	Env      map[string]string
}

// Create dials the host through the unified SSH path and starts a shell with a
// PTY. The returned session is running and ready for a WebSocket attachment.
func (m *Manager) Create(ctx context.Context, in CreateInput, actor Actor) (SessionView, error) {
	if in.HostID <= 0 {
		return SessionView{}, newError(CodeValidation, "host_id is required and must be a positive host id.")
	}
	cols, rows, title, err := m.validateCreate(in.Title, in.Cols, in.Rows)
	if err != nil {
		return SessionView{}, err
	}
	if err := m.checkCapacity(); err != nil {
		return SessionView{}, err
	}

	// Host lookup and SSH dial use the request context only for the connection
	// attempt; the session itself outlives the HTTP request.
	host, err := m.hosts.GetHost(ctx, in.HostID)
	if err != nil {
		return SessionView{}, err
	}
	if title == "" {
		title = host.Name
	}

	conn, err := m.hosts.DialHost(ctx, host.ID)
	if err != nil {
		var ce *hosts.ConnectionError
		if errors.As(err, &ce) {
			// Saved-host sessions keep their existing contract: the error
			// carries the result code and message but no host-key details or
			// pending token (use POST /hosts/{id}/test first).
			return SessionView{}, &Error{Code: ce.Code, Message: ce.Message}
		}
		return SessionView{}, err
	}

	hostID := host.ID
	spec := targetSpec{
		HostID:   &hostID,
		HostName: host.Name,
		Address:  host.Address,
		Port:     host.Port,
		Username: host.Username,
		Term:     host.Term,
		Env:      host.Env,
	}
	s, err := m.startSession(ctx, spec, conn, title, cols, rows)
	if err != nil {
		return SessionView{}, err
	}
	m.recordAudit(actor, audit.ActionTerminalCreated, s.id, map[string]any{
		"host_id":   host.ID,
		"host_name": host.Name,
		"title":     title,
	})
	return s.view(), nil
}

// CreateQuick dials an unsaved target through DialQuick (the same unified
// path, per-hop known_hosts verification, proxy and saved jump host as
// POST /ssh/test) and starts a shell with a PTY. Nothing about the target or
// its credentials is written to the database: the session row has host_id
// NULL and quick=true and stores only the target snapshot (address, port,
// username, term). The request credentials live in memory for the connection
// attempt and are dropped afterwards.
//
// A host_key_unverified error carries the observed key and a pending token
// (like POST /ssh/test) so the client can confirm it with
// POST /known-hosts/trust and retry. A host_key_mismatch error carries the
// observed and expected keys and never a token.
func (m *Manager) CreateQuick(ctx context.Context, in QuickCreateInput, actor Actor) (SessionView, error) {
	term, err := hosts.NormalizeTerm(in.Term)
	if err != nil {
		return SessionView{}, newError(CodeValidation, err.Error())
	}
	cols, rows, title, err := m.validateCreate(in.Title, in.Cols, in.Rows)
	if err != nil {
		return SessionView{}, err
	}
	// Validate with the shared quick-connect rules before checking capacity or
	// dialing. This maps the validation errors that have a more specific
	// terminal meaning (missing credential, unknown jump host) and checks the
	// jump chain with the same code as POST /ssh/test.
	target, err := m.hosts.ValidateQuick(ctx, in.QuickInput)
	if err != nil {
		return SessionView{}, quickError(err)
	}
	if err := m.checkCapacity(); err != nil {
		return SessionView{}, err
	}

	conn, err := m.hosts.DialQuick(ctx, in.QuickInput)
	if err != nil {
		return SessionView{}, quickError(err)
	}

	if title == "" {
		title = quickTitle(target)
	}
	spec := targetSpec{
		Quick:    true,
		HostName: quickTitle(target),
		Address:  target.Address,
		Port:     target.Port,
		Username: target.Username,
		Term:     term,
	}
	s, err := m.startSession(ctx, spec, conn, title, cols, rows)
	if err != nil {
		return SessionView{}, err
	}
	m.recordAudit(actor, audit.ActionTerminalCreated, s.id, map[string]any{
		"host_id":   nil,
		"host_name": spec.HostName,
		"address":   spec.Address,
		"port":      spec.Port,
		"username":  spec.Username,
		"title":     title,
		"quick":     true,
	})
	return s.view(), nil
}

// quickTitle builds the display label for a quick session. There is no saved
// host name, so the label is the target's user@address:port rather than a
// fabricated name.
func quickTitle(t hosts.QuickTarget) string {
	return t.Username + "@" + net.JoinHostPort(t.Address, strconv.Itoa(t.Port))
}

// quickError converts errors from the shared quick-connect path into the
// terminal domain error, preserving host-key details and the pending token.
func quickError(err error) error {
	var missing *hosts.QuickCredentialMissing
	if errors.As(err, &missing) {
		return newError(CodeCredentialMissing, missing.Validation.Message)
	}
	var jumpMissing *hosts.JumpHostMissing
	if errors.As(err, &jumpMissing) {
		return newError(CodeNotFound, jumpMissing.Validation.Message)
	}
	var ce *hosts.ConnectionError
	if errors.As(err, &ce) {
		return &Error{
			Code:         ce.Code,
			Message:      ce.Message,
			HostKey:      ce.HostKey,
			Expected:     ce.Expected,
			PendingToken: ce.PendingToken,
		}
	}
	var hostErr *hosts.Error
	if errors.As(err, &hostErr) {
		switch hostErr.Code {
		case hosts.CodeValidation:
			return newError(CodeValidation, hostErr.Message)
		case hosts.CodeNotFound:
			return newError(CodeNotFound, hostErr.Message)
		default:
			return &Error{Code: hostErr.Code, Message: hostErr.Message}
		}
	}
	return err
}

// validateCreate validates the title and initial size shared by both create
// endpoints.
func (m *Manager) validateCreate(rawTitle string, inCols, inRows int) (int, int, string, error) {
	cols, rows, err := normalizeSize(inCols, inRows)
	if err != nil {
		return 0, 0, "", newError(CodeValidation, err.Error())
	}
	title, err := normalizeTitle(rawTitle, false)
	if err != nil {
		return 0, 0, "", newError(CodeValidation, err.Error())
	}
	return cols, rows, title, nil
}

// checkCapacity rejects a new session when the server is shutting down or at
// the live-session limit. It is a fast pre-check; startSession re-checks under
// the lock when the session is registered.
func (m *Manager) checkCapacity() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shuttingDown {
		return errShuttingDown()
	}
	if len(m.live) >= m.maxSessions {
		return newError(CodeTooManySessions, "Too many live terminal sessions; end or delete one first.")
	}
	return nil
}

// startSession opens the SSH session, PTY and shell, registers the session and
// starts its goroutines. On failure the SSH connection is closed.
func (m *Manager) startSession(ctx context.Context, spec targetSpec, conn *sshconn.Conn, title string, cols, rows int) (*session, error) {
	sshSess, err := conn.Client.NewSession()
	if err != nil {
		_ = conn.Close()
		m.logger.Error("open ssh session failed", "host_id", spec.HostID, "error", err)
		return nil, newError(CodeConnectionFailed, "Could not open a shell session on the host.")
	}
	fail := func(code, message string) (*session, error) {
		_ = sshSess.Close()
		_ = conn.Close()
		return nil, newError(code, message)
	}
	for _, k := range slices.Sorted(maps.Keys(spec.Env)) {
		if err := sshSess.Setenv(k, spec.Env[k]); err != nil {
			m.logger.Debug("terminal setenv failed", "host_id", spec.HostID, "name", k, "error", err)
		}
	}
	if err := sshSess.RequestPty(spec.Term, rows, cols, ssh.TerminalModes{}); err != nil {
		return fail(CodeConnectionFailed, "Could not allocate a pseudo-terminal on the host.")
	}
	stdin, err := sshSess.StdinPipe()
	if err != nil {
		return fail(CodeConnectionFailed, "Could not open the shell input stream.")
	}
	stdout, err := sshSess.StdoutPipe()
	if err != nil {
		return fail(CodeConnectionFailed, "Could not open the shell output stream.")
	}
	if err := sshSess.Shell(); err != nil {
		return fail(CodeConnectionFailed, "Could not start a shell on the host.")
	}

	id, err := newSessionID()
	if err != nil {
		return fail(CodeInternal, "Could not create a session id.")
	}
	now := m.currentTime()
	emu := cvt.NewSafeEmulator(cols, rows)
	emu.SetScrollbackSize(m.scrollbackLines)

	s := newSession(m, id, now, emu)
	s.title = title
	var hostID *int64
	if spec.HostID != nil {
		idCopy := *spec.HostID
		hostID = &idCopy
	}
	s.hostID = hostID
	s.quick = spec.Quick
	s.hostName = spec.HostName
	s.address = spec.Address
	s.port = spec.Port
	s.username = spec.Username
	s.term = spec.Term
	s.cols, s.rows = cols, rows
	s.sshConn = conn
	s.sshSess = sshSess
	s.stdin = stdin
	emu.SetCallbacks(cvt.Callbacks{Title: s.onRemoteTitle})

	rec := &termstore.Record{
		ID:        id,
		Title:     title,
		HostID:    hostID,
		Quick:     spec.Quick,
		HostName:  spec.HostName,
		Address:   spec.Address,
		Port:      spec.Port,
		Username:  spec.Username,
		Term:      spec.Term,
		Cols:      cols,
		Rows:      rows,
		State:     StateRunning,
		CreatedAt: now,
		UpdatedAt: now,
	}

	m.mu.Lock()
	if m.shuttingDown || len(m.live) >= m.maxSessions {
		m.mu.Unlock()
		_ = emu.Close()
		_ = sshSess.Close()
		_ = conn.Close()
		if m.shuttingDown {
			return nil, errShuttingDown()
		}
		return nil, newError(CodeTooManySessions, "Too many live terminal sessions; end or delete one first.")
	}
	m.live[id] = s
	m.wg.Add(4)
	m.mu.Unlock()

	dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.store.Create(dbCtx, rec); err != nil {
		m.remove(id)
		m.wg.Add(-4)
		_ = emu.Close()
		_ = sshSess.Close()
		_ = conn.Close()
		m.logger.Error("create terminal session row failed", "error", err)
		return nil, newError(CodeInternal, "Could not save the terminal session.")
	}

	go s.readLoop(stdout)
	go s.waitLoop()
	go s.keepaliveLoop()
	go s.drainEmulator()
	return s, nil
}

// List returns all session records (running, suspended and ended), overlaying
// live state for sessions still held in memory. An empty state returns all;
// otherwise only sessions in that state are returned.
func (m *Manager) List(ctx context.Context, state string) (SessionList, error) {
	if state != "" && state != StateRunning && state != StateSuspended && state != StateEnded {
		return SessionList{}, newError(CodeValidation, "state must be running, suspended or ended.")
	}
	recs, err := m.store.List(ctx, "")
	if err != nil {
		return SessionList{}, err
	}
	m.mu.Lock()
	liveSessions := make([]*session, 0, len(m.live))
	for _, s := range m.live {
		liveSessions = append(liveSessions, s)
	}
	m.mu.Unlock()
	live := make(map[string]SessionView, len(liveSessions))
	for _, s := range liveSessions {
		v := s.view()
		live[v.ID] = v
	}
	views := make([]SessionView, 0, len(recs))
	seen := make(map[string]bool, len(recs))
	for _, r := range recs {
		seen[r.ID] = true
		v, ok := live[r.ID]
		if !ok {
			v = viewFromRecord(r)
		}
		if state != "" && v.State != state {
			continue
		}
		views = append(views, v)
	}
	for id, v := range live {
		if seen[id] {
			continue
		}
		if state != "" && v.State != state {
			continue
		}
		views = append(views, v)
	}
	sort.SliceStable(views, func(i, j int) bool {
		ri, rj := stateRank(views[i].State), stateRank(views[j].State)
		if ri != rj {
			return ri < rj
		}
		if !views[i].CreatedAt.Equal(views[j].CreatedAt) {
			return views[i].CreatedAt.After(views[j].CreatedAt)
		}
		return views[i].ID < views[j].ID
	})
	return SessionList{Sessions: views}, nil
}

func stateRank(state string) int {
	switch state {
	case StateRunning:
		return 0
	case StateSuspended:
		return 1
	default:
		return 2
	}
}

// Get returns one session's current view.
func (m *Manager) Get(ctx context.Context, id string) (SessionView, error) {
	if s := m.session(id); s != nil {
		return s.view(), nil
	}
	rec, err := m.store.Get(ctx, id)
	if errors.Is(err, termstore.ErrNotFound) {
		return SessionView{}, notFoundError()
	}
	if err != nil {
		return SessionView{}, err
	}
	return viewFromRecord(*rec), nil
}

// recordOrNotFound loads the persisted row for a session that is not live.
func (m *Manager) recordOrNotFound(ctx context.Context, id string) (*termstore.Record, error) {
	rec, err := m.store.Get(ctx, id)
	if errors.Is(err, termstore.ErrNotFound) {
		return nil, notFoundError()
	}
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// Rename changes a session title. Ended records can be renamed too.
func (m *Manager) Rename(ctx context.Context, id, rawTitle string, actor Actor) (SessionView, error) {
	title, err := normalizeTitle(rawTitle, true)
	if err != nil {
		return SessionView{}, newError(CodeValidation, err.Error())
	}
	if s := m.session(id); s != nil {
		return s.rename(title, actor)
	}
	rec, err := m.recordOrNotFound(ctx, id)
	if err != nil {
		return SessionView{}, err
	}
	now := m.currentTime()
	if err := m.store.Rename(ctx, id, title, now); err != nil {
		if errors.Is(err, termstore.ErrNotFound) {
			return SessionView{}, notFoundError()
		}
		return SessionView{}, err
	}
	rec.Title = title
	rec.UpdatedAt = now
	m.recordAudit(actor, audit.ActionTerminalRenamed, id, map[string]any{"title": title})
	return viewFromRecord(*rec), nil
}

// Suspend detaches the attached browser (if any) and marks the session
// suspended while keeping the SSH shell alive.
func (m *Manager) Suspend(ctx context.Context, id string, actor Actor) (SessionView, error) {
	if s := m.session(id); s != nil {
		return s.suspend(ReasonManual, actor)
	}
	rec, err := m.recordOrNotFound(ctx, id)
	if err != nil {
		return SessionView{}, err
	}
	if rec.State == StateEnded {
		return SessionView{}, sessionEndedError()
	}
	return SessionView{}, notFoundError()
}

// Resume clears a suspension. A live session becomes running; a browser that
// attaches later resumes it automatically as well.
func (m *Manager) Resume(ctx context.Context, id string, actor Actor) (SessionView, error) {
	if s := m.session(id); s != nil {
		return s.resume(actor)
	}
	rec, err := m.recordOrNotFound(ctx, id)
	if err != nil {
		return SessionView{}, err
	}
	if rec.State == StateEnded {
		return SessionView{}, sessionEndedError()
	}
	return SessionView{}, notFoundError()
}

// End ends a live session (closing its SSH shell) and returns the ended view.
// Ending an already ended session is idempotent.
func (m *Manager) End(ctx context.Context, id string, actor Actor) (SessionView, error) {
	if s := m.session(id); s != nil {
		s.terminate(EndUserRequested, actor)
	}
	rec, err := m.recordOrNotFound(ctx, id)
	if err != nil {
		return SessionView{}, err
	}
	return viewFromRecord(*rec), nil
}

// Delete removes an ended session record (manual cleanup). Live sessions must
// be ended first.
func (m *Manager) Delete(ctx context.Context, id string, actor Actor) error {
	if m.session(id) != nil {
		return newError(CodeSessionActive, "The terminal session is still active; end it before deleting it.")
	}
	rec, err := m.recordOrNotFound(ctx, id)
	if err != nil {
		return err
	}
	if rec.State != StateEnded {
		return newError(CodeSessionActive, "The terminal session is still active; end it before deleting it.")
	}
	ok, err := m.store.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return notFoundError()
	}
	m.recordAudit(actor, audit.ActionTerminalDeleted, id, map[string]any{
		"title":     rec.Title,
		"host_name": rec.HostName,
		"state":     rec.State,
	})
	return nil
}

// Shutdown ends every live session with reason server_shutdown and waits for
// their goroutines (including WebSocket writers) to finish, or for ctx to
// expire. Sessions are not restored after a restart.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.shuttingDown = true
	sessions := make([]*session, 0, len(m.live))
	for _, s := range m.live {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()

	m.logger.Info("closing terminal sessions", "count", len(sessions))
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for _, s := range sessions {
			wg.Add(1)
			go func(s *session) {
				defer wg.Done()
				s.terminate(EndServerShutdown, Actor{})
			}(s)
		}
		wg.Wait()
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close shuts down the manager with a bounded wait. It is intended for tests
// and process cleanup.
func (m *Manager) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Shutdown(ctx)
}
