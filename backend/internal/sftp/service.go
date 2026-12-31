package sftp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	pkgsftp "github.com/pkg/sftp"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
)

// HostDialer is the subset of the host service the SFTP service needs. It is
// satisfied by *hosts.Service and is the only way SFTP obtains SSH
// connections: credentials, proxy/jump-host handling and per-hop known_hosts
// verification always go through hosts.DialHost.
type HostDialer interface {
	DialHost(ctx context.Context, id int64) (*sshconn.Conn, error)
	GetHost(ctx context.Context, id int64) (hosts.HostView, error)
}

// Options configures the SFTP service.
type Options struct {
	Hosts  HostDialer
	Audit  *audit.Service
	Logger *slog.Logger
	Limits Limits
}

// Service implements SFTP browsing, transfer, file operations and previews.
// It keeps no persistent state: every request opens and closes its own SSH
// connection, and transfers are driven by the HTTP request/response streams.
type Service struct {
	hosts  HostDialer
	audit  *audit.Service
	logger *slog.Logger
	limits Limits
	slots  chan struct{}
}

// New creates the SFTP service.
func New(opts Options) (*Service, error) {
	if opts.Hosts == nil {
		return nil, errors.New("sftp: host dialer is required")
	}
	if opts.Audit == nil {
		return nil, errors.New("sftp: audit service is required")
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Limits.MaxConcurrent <= 0 {
		return nil, errors.New("sftp: MaxConcurrent is required")
	}
	if opts.Limits.OpTimeout <= 0 || opts.Limits.TransferTimeout <= 0 {
		return nil, errors.New("sftp: timeouts are required")
	}
	if opts.Limits.MaxUploadBytes <= 0 || opts.Limits.MaxDownloadBytes <= 0 ||
		opts.Limits.ZipMaxBytes <= 0 || opts.Limits.PreviewMaxBytes <= 0 {
		return nil, errors.New("sftp: size limits are required")
	}
	if opts.Limits.ZipMaxFiles <= 0 || opts.Limits.ListMaxEntries <= 0 {
		return nil, errors.New("sftp: entry limits are required")
	}
	return &Service{
		hosts:  opts.Hosts,
		audit:  opts.Audit,
		logger: opts.Logger,
		limits: opts.Limits,
		slots:  make(chan struct{}, opts.Limits.MaxConcurrent),
	}, nil
}

// conn is a per-request SSH + SFTP connection. Close releases both. Closing
// also tears down any jump-host connections of the SSH client.
type conn struct {
	ssh  *sshconn.Conn
	sf   *pkgsftp.Client
	stop func() bool
}

func (c *conn) close() {
	if c.stop != nil {
		c.stop()
	}
	if c.sf != nil {
		_ = c.sf.Close()
	}
	if c.ssh != nil {
		_ = c.ssh.Close()
	}
}

// acquire reserves a concurrency slot. It never blocks: when the configured
// maximum number of simultaneous SFTP requests is already running, callers get
// a retryable busy error. The browser-side queue owns waiting and retries.
func (s *Service) acquire() (release func(), err error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	default:
		return nil, newError(CodeBusy, "Too many SFTP requests are in progress; retry shortly.")
	}
}

// open dials the host through hosts.DialHost, opens the SFTP subsystem and
// arranges for the connection to be closed when ctx is cancelled (which
// unblocks in-flight SFTP reads/writes). It returns the home directory (the
// target's working directory) as reported by the SFTP server.
func (s *Service) open(ctx context.Context, hostID int64) (*conn, string, error) {
	sshConn, err := s.hosts.DialHost(ctx, hostID)
	if err != nil {
		return nil, "", mapHostError(err)
	}
	c := &conn{ssh: sshConn}
	// A blocked SFTP read/write does not take a context. Closing the SSH
	// connection when the request context ends is the only reliable way to
	// abort it. stop() is stored so a normal path can cancel the callback.
	c.stop = context.AfterFunc(ctx, func() { _ = sshConn.Close() })
	sf, err := pkgsftp.NewClient(sshConn.Client, pkgsftp.UseConcurrentReads(false), pkgsftp.MaxConcurrentRequestsPerFile(1))
	if err != nil {
		c.close()
		return nil, "", mapRemoteError(err)
	}
	c.sf = sf
	home, err := sf.Getwd()
	if err != nil {
		c.close()
		return nil, "", mapRemoteError(err)
	}
	return c, cleanHome(home), nil
}

// mapHostError converts errors from hosts.DialHost/GetHost into SFTP domain
// errors with the same stable codes used by host tests and terminal sessions.
func mapHostError(err error) error {
	var hostErr *hosts.Error
	if errors.As(err, &hostErr) {
		if hostErr.Code == hosts.CodeNotFound {
			return newError(CodeNotFound, "The requested host was not found.")
		}
		return newError(CodeValidation, hostErr.Message)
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
	return err
}

// mapRemoteError maps errors returned by the SFTP client to stable codes. It
// never exposes file content or local paths. The underlying message is only
// kept for genuinely unexpected failures and is logged at debug level.
func mapRemoteError(err error) error {
	if err == nil {
		return nil
	}
	var sftpErr *Error
	if errors.As(err, &sftpErr) {
		return sftpErr
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return newError(CodeTransferTimeout, "The SFTP operation was cancelled or timed out.")
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return newError(CodeRemoteIO, "The SFTP connection closed unexpectedly.")
	}
	if errors.Is(err, os.ErrNotExist) {
		return newError(CodeNoSuchFile, "The remote file or directory does not exist.")
	}
	if errors.Is(err, os.ErrPermission) {
		return newError(CodePermissionDenied, "The remote server denied permission.")
	}
	var statusErr *pkgsftp.StatusError
	if errors.As(err, &statusErr) {
		switch statusErr.FxCode() {
		case pkgsftp.ErrSSHFxNoSuchFile:
			return newError(CodeNoSuchFile, "The remote file or directory does not exist.")
		case pkgsftp.ErrSSHFxPermissionDenied:
			return newError(CodePermissionDenied, "The remote server denied permission.")
		case pkgsftp.ErrSSHFxOpUnsupported:
			return newError(CodeNotSupported, "The remote server does not support this operation.")
		case pkgsftp.ErrSSHFxConnectionLost, pkgsftp.ErrSSHFxNoConnection:
			return newError(CodeRemoteIO, "The SFTP connection closed unexpectedly.")
		}
		return newError(CodeRemoteFailure, "The remote SFTP server rejected the operation.")
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		switch {
		case errors.Is(pathErr.Err, os.ErrNotExist):
			return newError(CodeNoSuchFile, "The remote file or directory does not exist.")
		case errors.Is(pathErr.Err, os.ErrPermission):
			return newError(CodePermissionDenied, "The remote server denied permission.")
		}
	}
	// Link errors (rename/remove) are common for conflicts.
	if errors.Is(err, os.ErrExist) {
		return newError(CodeFileExists, "A file or directory with that name already exists.")
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "file exists"):
		return newError(CodeFileExists, "A file or directory with that name already exists.")
	case strings.Contains(msg, "directory not empty"):
		return newError(CodeDirectoryNotEmpty, "The directory is not empty.")
	case strings.Contains(msg, "is a directory"):
		return newError(CodeIsDirectory, "The target is a directory.")
	case strings.Contains(msg, "not a directory"):
		return newError(CodeNotDirectory, "A path component is not a directory.")
	case strings.Contains(msg, "permission denied"):
		return newError(CodePermissionDenied, "The remote server denied permission.")
	}
	return newError(CodeRemoteFailure, "The remote SFTP operation failed.")
}

func (s *Service) withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d)
}

// TransferTimeout is the configured per-transfer timeout. The HTTP layer uses
// it to extend its own connection deadlines for streaming responses.
func (s *Service) TransferTimeout() time.Duration { return s.limits.TransferTimeout }

// recordAudit writes one best-effort audit entry. Details must never include
// file contents or credentials.
func (s *Service) recordAudit(ctx context.Context, actor Actor, action, targetID string, details map[string]any) {
	actorIDPtr, actorUsername := actor.auditIdentity()
	if actor.APIKeyID != 0 {
		if details == nil {
			details = map[string]any{}
		}
		details["api_key_id"] = actor.APIKeyID
	}
	ev := audit.Event{
		ActorUserID:   actorIDPtr,
		ActorUsername: actorUsername,
		Action:        action,
		Outcome:       audit.OutcomeSuccess,
		IP:            actor.IP,
		UserAgent:     actor.UserAgent,
		TargetType:    "host",
		TargetID:      targetID,
		Details:       details,
		RequestID:     actor.RequestID,
	}
	if err := s.audit.Record(ctx, ev); err != nil {
		s.logger.Error("audit write failed", "error", err, "action", action)
	}
}

// hostContext fetches the host view for non-audit metadata (name) and maps
// errors the same way as DialHost.
func (s *Service) hostName(ctx context.Context, hostID int64) string {
	if v, err := s.hosts.GetHost(ctx, hostID); err == nil {
		return v.Name
	}
	return ""
}

// statEntry converts an SFTP FileInfo into the API entry shape. Link targets
// are resolved for symlinks when the server allows ReadLink.
func statEntry(sf *pkgsftp.Client, p string, fi os.FileInfo) Entry {
	e := Entry{
		Name:       fi.Name(),
		Path:       p,
		Type:       TypeOther,
		Size:       fi.Size(),
		Mode:       formatOctalMode(uint32(fi.Mode().Perm())),
		ModifiedAt: fi.ModTime().UTC(),
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		e.Type = TypeSymlink
		if target, err := sf.ReadLink(p); err == nil {
			e.LinkTarget = target
		}
	case fi.IsDir():
		e.Type = TypeDirectory
	case fi.Mode().IsRegular():
		e.Type = TypeFile
	}
	return e
}
