// Package app wires Dunlin's components together: configuration, SQLite with
// migrations, the auth and audit services and the HTTP handler.
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/commands"
	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
	"github.com/teemosun/dunlin/backend/internal/httpapi"
	"github.com/teemosun/dunlin/backend/internal/metricstore"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/secretbox"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
	"github.com/teemosun/dunlin/backend/internal/store"
	"github.com/teemosun/dunlin/backend/internal/terminal"
	"github.com/teemosun/dunlin/backend/internal/termstore"
	"github.com/teemosun/dunlin/backend/internal/webui"
)

// Options configures the application.
type Options struct {
	Config config.Config
	Logger *slog.Logger
	// Now is injectable for tests; time.Now when nil.
	Now func() time.Time
	// WebUI overrides the embedded front-end bundle (tests use an in-memory
	// fs.FS). Nil means the bundle embedded at build time.
	WebUI fs.FS
}

// App holds the runtime dependencies of the process.
type App struct {
	handler    http.Handler
	db         *sql.DB
	log        *slog.Logger
	terminal   *terminal.Manager
	monitoring *monitoring.Manager
}

// New opens the database, applies migrations and builds the HTTP handler.
func New(ctx context.Context, opts Options) (*App, error) {
	cfg := opts.Config
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	clock := opts.Now
	if clock == nil {
		clock = time.Now
	}
	if len(cfg.EncryptionKey) != secretbox.KeySize {
		return nil, errors.New("app: encryption key must be 32 bytes")
	}
	if cfg.DataDir == "" {
		return nil, errors.New("app: data directory is required")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("app: create data directory: %w", err)
	}

	db, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			db.Close()
		}
	}()

	now := clock()
	if err := database.Migrate(ctx, db, now); err != nil {
		return nil, err
	}

	box, err := secretbox.New(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("app: create secret box: %w", err)
	}

	st := store.New(db)
	if cfg.UnlockOnStart {
		cleared, err := st.ClearLoginLocks(ctx)
		if err != nil {
			return nil, err
		}
		logger.Info("cleared login locks on start", "accounts", cleared)
	}
	if n, err := st.PurgeExpiredSessions(ctx, now); err != nil {
		logger.Warn("purge expired sessions failed", "error", err)
	} else if n > 0 {
		logger.Info("purged expired sessions", "count", n)
	}
	if n, err := st.PurgeMFAChallenges(ctx, now); err != nil {
		logger.Warn("purge expired mfa challenges failed", "error", err)
	} else if n > 0 {
		logger.Info("purged expired mfa challenges", "count", n)
	}

	auditSvc := audit.New(db, clock)
	authSvc, err := auth.New(auth.Options{
		Store:              st,
		Audit:              auditSvc,
		Box:                box,
		Logger:             logger,
		Now:                clock,
		Argon2:             cfg.Argon2,
		SessionTTL:         cfg.SessionTTL,
		SetupToken:         cfg.SetupToken,
		LoginMaxAttempts:   cfg.LoginMaxAttempts,
		LoginLockDuration:  cfg.LoginLockDuration,
		LoginIPMaxFailures: cfg.LoginIPMaxFailures,
		LoginIPWindow:      cfg.LoginIPWindow,
		LoginIPBlock:       cfg.LoginIPBlockDuration,
	})
	if err != nil {
		return nil, err
	}

	// Hosts, encrypted credentials, known_hosts and the unified SSH path.
	hostStore := hoststore.New(db)
	hostKeySigner, err := hostkey.NewTokenSigner(cfg.EncryptionKey, cfg.HostKeyPendingTTL)
	if err != nil {
		return nil, fmt.Errorf("app: create host key signer: %w", err)
	}
	dialer, err := sshconn.New(sshconn.Options{
		Lookup: func(ctx context.Context, hostKey string) (*hostkey.Info, error) {
			kh, err := hostStore.GetKnownHostByHostKey(ctx, hostKey)
			if errors.Is(err, hoststore.ErrNotFound) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return &hostkey.Info{
				HostKey:     kh.HostKey,
				Algorithm:   kh.Algorithm,
				PublicKey:   kh.PublicKey,
				Fingerprint: kh.FingerprintSHA256,
			}, nil
		},
		Timeout: cfg.SSHConnectTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create ssh dialer: %w", err)
	}
	hostSvc, err := hosts.New(hosts.Options{
		Store:  hostStore,
		Audit:  auditSvc,
		Box:    box,
		Dialer: dialer,
		Signer: hostKeySigner,
		Logger: logger,
		Now:    clock,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create host service: %w", err)
	}

	// Terminal sessions are memory-only; any row left active by a previous
	// process is closed out as ended(server_restart) and never restored.
	termStore := termstore.New(db)
	if n, err := termStore.MarkActiveEnded(ctx, terminal.EndServerRestart, clock().UTC()); err != nil {
		return nil, fmt.Errorf("app: close stale terminal sessions: %w", err)
	} else if n > 0 {
		logger.Info("closed stale terminal sessions from previous run", "count", n, "reason", terminal.EndServerRestart)
	}
	termMgr, err := terminal.New(terminal.Options{
		Store:                termStore,
		Hosts:                hostSvc,
		Audit:                auditSvc,
		Logger:               logger,
		Now:                  clock,
		HeartbeatInterval:    cfg.TerminalHeartbeatInterval,
		HeartbeatTimeout:     cfg.TerminalHeartbeatTimeout,
		SSHKeepaliveInterval: cfg.TerminalSSHKeepaliveInterval,
		SSHKeepaliveTimeout:  cfg.TerminalSSHKeepaliveTimeout,
		ReplayBytes:          cfg.TerminalReplayBytes,
		OutputBufferBytes:    cfg.TerminalOutputBufferBytes,
		ScrollbackLines:      cfg.TerminalScrollbackLines,
		MaxSessions:          cfg.TerminalMaxSessions,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create terminal manager: %w", err)
	}

	// SFTP file management: stateless per request, always through DialHost.
	sftpSvc, err := sftp.New(sftp.Options{
		Hosts:  hostSvc,
		Audit:  auditSvc,
		Logger: logger,
		Limits: sftp.Limits{
			MaxUploadBytes:   cfg.SFTPMaxUploadBytes,
			MaxDownloadBytes: cfg.SFTPMaxDownloadBytes,
			ZipMaxBytes:      cfg.SFTPZipMaxBytes,
			ZipMaxFiles:      cfg.SFTPZipMaxFiles,
			ListMaxEntries:   cfg.SFTPListMaxEntries,
			PreviewMaxBytes:  cfg.SFTPPreviewMaxBytes,
			MaxConcurrent:    cfg.SFTPMaxConcurrent,
			OpTimeout:        cfg.SFTPOpTimeout,
			TransferTimeout:  cfg.SFTPTransferTimeout,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("app: create sftp service: %w", err)
	}

	// Monitoring: samples and Top-N snapshots share one retention period and
	// are pruned automatically. The collector runs through hosts.DialHost, so
	// it uses the same host-key verification as the terminal (it never trusts
	// a key on its own); failures back off per host.
	monStore := metricstore.New(db)
	monMgr, err := monitoring.New(monitoring.Options{
		Store:           monStore,
		Hosts:           hostSvc,
		Logger:          logger,
		Now:             clock,
		Enabled:         cfg.MonitoringEnabled,
		Interval:        cfg.MonitoringInterval,
		Retention:       cfg.MonitoringRetention,
		TopN:            cfg.MonitoringTopN,
		Concurrency:     cfg.MonitoringConcurrency,
		Timeout:         cfg.MonitoringTimeout,
		SampleWindow:    cfg.MonitoringSampleWindow,
		MaxBackoff:      cfg.MonitoringMaxBackoff,
		CleanupInterval: cfg.MonitoringCleanupInterval,
		PruneBatch:      cfg.MonitoringPruneBatch,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create monitoring manager: %w", err)
	}

	apiKeySvc, err := apikeys.New(apikeys.Options{
		Store:  apikeys.NewStore(db),
		Audit:  auditSvc,
		Logger: logger,
		Now:    clock,
	})
	if err != nil {
		return nil, fmt.Errorf("app: create API key service: %w", err)
	}
	commandSvc, err := commands.New(hostSvc, auditSvc, logger)
	if err != nil {
		return nil, fmt.Errorf("app: create command service: %w", err)
	}

	webUI := opts.WebUI
	if webUI == nil {
		webUI = webui.Dist()
	}

	srv, err := httpapi.New(httpapi.Options{
		Auth:           authSvc,
		Audit:          auditSvc,
		Hosts:          hostSvc,
		Terminal:       termMgr,
		SFTP:           sftpSvc,
		Monitoring:     monMgr,
		APIKeys:        apiKeySvc,
		Commands:       commandSvc,
		Logger:         logger,
		PublicURL:      cfg.PublicURL,
		TrustedProxies: cfg.TrustedProxies,
		CookieSecure:   cfg.CookieSecure,
		Health:         db.PingContext,
		WebUI:          webUI,
	})
	if err != nil {
		return nil, err
	}

	// Start the background collector before serving HTTP. Disabled monitoring
	// makes Start a no-op; the read API still serves stored history.
	if err := monMgr.Start(ctx); err != nil {
		return nil, fmt.Errorf("app: start monitoring: %w", err)
	}

	ok = true
	return &App{handler: srv.Handler(), db: db, log: logger, terminal: termMgr, monitoring: monMgr}, nil
}

// Handler returns the HTTP handler.
func (a *App) Handler() http.Handler {
	return a.handler
}

// CollectMonitoringNow forces one collection pass over all saved hosts,
// ignoring backoff, and waits for it. It exists for tests and operational
// scripts; normal operation is driven by the background loop.
func (a *App) CollectMonitoringNow(ctx context.Context) error {
	if a == nil || a.monitoring == nil {
		return nil
	}
	return a.monitoring.CollectNow(ctx)
}

// SweepMonitoringNow runs one normal scheduler pass (honouring backoff) and
// waits for the collections it started. It exists for tests.
func (a *App) SweepMonitoringNow(ctx context.Context) error {
	if a == nil || a.monitoring == nil {
		return nil
	}
	return a.monitoring.SweepNow(ctx)
}

// PruneMonitoringNow runs one retention cleanup pass and waits for it. It
// exists for tests and operational scripts.
func (a *App) PruneMonitoringNow(ctx context.Context) error {
	if a == nil || a.monitoring == nil {
		return nil
	}
	_, err := a.monitoring.PruneNow(ctx)
	return err
}

// Shutdown stops the monitoring collector (cancelling in-flight collections
// and waiting for their writes to finish) and ends every live terminal session
// (closing its SSH shell and WebSocket) with reason server_shutdown, in
// parallel, waiting for both or for ctx to expire. Keep the database open
// until Shutdown returns; Close does that. Sessions are not restored after a
// restart.
func (a *App) Shutdown(ctx context.Context) error {
	if a == nil {
		return nil
	}
	var wg sync.WaitGroup
	var termErr, monErr error
	if a.terminal != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			termErr = a.terminal.Shutdown(ctx)
		}()
	}
	if a.monitoring != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			monErr = a.monitoring.Stop(ctx)
		}()
	}
	wg.Wait()
	return errors.Join(termErr, monErr)
}

// Close stops the monitoring collector, ends any live terminal sessions, then
// releases the database. It is safe to call more than once.
func (a *App) Close() error {
	if a == nil || a.db == nil {
		return nil
	}
	if a.monitoring != nil {
		if err := a.monitoring.Close(); err != nil {
			a.log.Warn("stopping monitoring collector failed", "error", err)
		}
		a.monitoring = nil
	}
	if a.terminal != nil {
		if err := a.terminal.Close(); err != nil {
			a.log.Warn("closing terminal sessions failed", "error", err)
		}
	}
	err := a.db.Close()
	a.db = nil
	return err
}
