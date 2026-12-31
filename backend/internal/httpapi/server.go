// Package httpapi implements Dunlin's HTTP surface: routing, middleware
// (security headers, request IDs, access logs, session resolution, CSRF and
// same-origin enforcement) and the authentication/audit handlers.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// SessionCookieName is the name of the session cookie. It is HttpOnly,
// SameSite=Lax and Secure when the deployment is served over HTTPS.
const SessionCookieName = "dunlin_session"

// Options configures the HTTP server.
type Options struct {
	Auth  *auth.Service
	Audit *audit.Service
	Hosts *hosts.Service
	// Terminal manages server-held terminal sessions and their WebSockets.
	Terminal *terminal.Manager
	// SFTP implements the SFTP file-management endpoints.
	SFTP *sftp.Service
	// Monitoring serves the stored host metrics and collection status (read
	// only; the collector itself runs inside the app).
	Monitoring *monitoring.Manager
	Logger     *slog.Logger

	// PublicURL is the canonical browser-facing origin (https://host[:port]).
	// Empty means "derive the expected origin from each request".
	PublicURL string
	// TrustedProxies lists reverse proxies whose forwarding headers are
	// trusted. Empty means forwarding headers are ignored.
	TrustedProxies []netip.Prefix
	// CookieSecure is "auto", "true" or "false".
	CookieSecure string
	// Health is called by GET /healthz (typically (*sql.DB).PingContext).
	Health func(context.Context) error
}

// Server is the HTTP handler.
type Server struct {
	auth           *auth.Service
	audit          *audit.Service
	hosts          *hosts.Service
	terminal       *terminal.Manager
	sftp           *sftp.Service
	monitoring     *monitoring.Manager
	log            *slog.Logger
	publicURL      string
	publicScheme   string
	trustedProxies []netip.Prefix
	cookieSecure   string
	health         func(context.Context) error

	mux     *http.ServeMux
	handler http.Handler
}

// New builds the HTTP server.
func New(opts Options) (*Server, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	cookieSecure := opts.CookieSecure
	if cookieSecure == "" {
		cookieSecure = "auto"
	}
	switch cookieSecure {
	case "auto", "true", "false":
	default:
		return nil, errors.New("httpapi: cookie secure mode must be auto, true or false")
	}

	var publicURL, publicScheme string
	if opts.PublicURL != "" {
		publicURL = normalizeOrigin(opts.PublicURL)
		if publicURL == "" {
			return nil, errors.New("httpapi: invalid public URL")
		}
		publicScheme = strings.SplitN(publicURL, "://", 2)[0]
	}

	s := &Server{
		auth:           opts.Auth,
		audit:          opts.Audit,
		hosts:          opts.Hosts,
		terminal:       opts.Terminal,
		sftp:           opts.SFTP,
		monitoring:     opts.Monitoring,
		log:            logger,
		publicURL:      publicURL,
		publicScheme:   publicScheme,
		trustedProxies: append([]netip.Prefix(nil), opts.TrustedProxies...),
		cookieSecure:   cookieSecure,
		health:         opts.Health,
	}
	s.routes()
	s.handler = s.requestID(s.accessLog(s.securityHeaders(s.recoverer(s.session(s.csrf(s.mux))))))
	return s, nil
}

// Handler returns the fully wrapped HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) routes() {
	m := http.NewServeMux()

	m.HandleFunc("GET /healthz", s.handleHealth)

	m.HandleFunc("GET /api/v1/auth/status", s.handleStatus)
	m.HandleFunc("POST /api/v1/auth/setup", s.handleSetup)
	m.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	m.HandleFunc("POST /api/v1/auth/login/totp", s.handleLoginTOTP)
	m.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	m.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	m.HandleFunc("POST /api/v1/auth/password", s.requireAuth(s.handleChangePassword))
	m.HandleFunc("GET /api/v1/auth/sessions", s.requireAuth(s.handleListSessions))
	m.HandleFunc("DELETE /api/v1/auth/sessions/{id}", s.requireAuth(s.handleRevokeSession))
	m.HandleFunc("POST /api/v1/auth/totp/setup", s.requireAuth(s.handleTOTPSetup))
	m.HandleFunc("POST /api/v1/auth/totp/enable", s.requireAuth(s.handleTOTPEnable))
	m.HandleFunc("POST /api/v1/auth/totp/disable", s.requireAuth(s.handleTOTPDisable))

	m.HandleFunc("GET /api/v1/audit-logs", s.requireAuth(s.handleAuditLogs))

	m.HandleFunc("GET /api/v1/hosts", s.requireAuth(s.handleListHosts))
	m.HandleFunc("POST /api/v1/hosts", s.requireAuth(s.handleCreateHost))
	m.HandleFunc("GET /api/v1/hosts/{id}", s.requireAuth(s.handleGetHost))
	m.HandleFunc("PUT /api/v1/hosts/{id}", s.requireAuth(s.handleUpdateHost))
	m.HandleFunc("DELETE /api/v1/hosts/{id}", s.requireAuth(s.handleDeleteHost))
	m.HandleFunc("PUT /api/v1/hosts/{id}/credential", s.requireAuth(s.handleSetHostCredential))
	m.HandleFunc("DELETE /api/v1/hosts/{id}/credential", s.requireAuth(s.handleRemoveHostCredential))
	m.HandleFunc("PUT /api/v1/hosts/{id}/proxy-credential", s.requireAuth(s.handleSetHostProxyCredential))
	m.HandleFunc("DELETE /api/v1/hosts/{id}/proxy-credential", s.requireAuth(s.handleRemoveHostProxyCredential))
	m.HandleFunc("POST /api/v1/hosts/{id}/test", s.requireAuth(s.handleTestHost))
	m.HandleFunc("POST /api/v1/ssh/test", s.requireAuth(s.handleTestQuickConnection))
	m.HandleFunc("GET /api/v1/host-groups", s.requireAuth(s.handleListHostGroups))
	m.HandleFunc("POST /api/v1/host-groups", s.requireAuth(s.handleCreateHostGroup))
	m.HandleFunc("PUT /api/v1/host-groups/{id}", s.requireAuth(s.handleUpdateHostGroup))
	m.HandleFunc("DELETE /api/v1/host-groups/{id}", s.requireAuth(s.handleDeleteHostGroup))
	m.HandleFunc("GET /api/v1/known-hosts", s.requireAuth(s.handleListKnownHosts))
	m.HandleFunc("POST /api/v1/known-hosts/trust", s.requireAuth(s.handleTrustKnownHost))
	m.HandleFunc("DELETE /api/v1/known-hosts/{id}", s.requireAuth(s.handleDeleteKnownHost))

	m.HandleFunc("GET /api/v1/terminal/sessions", s.requireAuth(s.handleListTerminalSessions))
	m.HandleFunc("POST /api/v1/terminal/sessions", s.requireAuth(s.handleCreateTerminalSession))
	m.HandleFunc("GET /api/v1/terminal/sessions/{id}", s.requireAuth(s.handleGetTerminalSession))
	m.HandleFunc("PUT /api/v1/terminal/sessions/{id}", s.requireAuth(s.handleRenameTerminalSession))
	m.HandleFunc("DELETE /api/v1/terminal/sessions/{id}", s.requireAuth(s.handleDeleteTerminalSession))
	m.HandleFunc("POST /api/v1/terminal/sessions/{id}/suspend", s.requireAuth(s.handleSuspendTerminalSession))
	m.HandleFunc("POST /api/v1/terminal/sessions/{id}/resume", s.requireAuth(s.handleResumeTerminalSession))
	m.HandleFunc("POST /api/v1/terminal/sessions/{id}/end", s.requireAuth(s.handleEndTerminalSession))
	m.HandleFunc("GET /api/v1/terminal/sessions/{id}/ws", s.requireAuth(s.handleTerminalWS))

	m.HandleFunc("GET /api/v1/sftp/hosts/{host}/list", s.requireAuth(s.handleSFTPList))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/mkdir", s.requireAuth(s.handleSFTPMkdir))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/rename", s.requireAuth(s.handleSFTPRename))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/copy", s.requireAuth(s.handleSFTPCopy))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/move", s.requireAuth(s.handleSFTPMove))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/delete", s.requireAuth(s.handleSFTPDelete))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/chmod", s.requireAuth(s.handleSFTPChmod))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/upload", s.requireAuth(s.handleSFTPUpload))
	m.HandleFunc("GET /api/v1/sftp/hosts/{host}/download", s.requireAuth(s.handleSFTPDownload))
	m.HandleFunc("HEAD /api/v1/sftp/hosts/{host}/download", s.requireAuth(s.handleSFTPDownload))
	m.HandleFunc("POST /api/v1/sftp/hosts/{host}/download/zip", s.requireAuth(s.handleSFTPDownloadZip))
	m.HandleFunc("GET /api/v1/sftp/hosts/{host}/preview", s.requireAuth(s.handleSFTPPreview))
	m.HandleFunc("GET /api/v1/sftp/hosts/{host}/preview/content", s.requireAuth(s.handleSFTPPreviewContent))
	m.HandleFunc("HEAD /api/v1/sftp/hosts/{host}/preview/content", s.requireAuth(s.handleSFTPPreviewContent))
	m.HandleFunc("GET /api/v1/monitoring/status", s.requireAuth(s.handleMonitoringStatus))
	m.HandleFunc("GET /api/v1/hosts/{id}/monitoring/history", s.requireAuth(s.handleMonitoringHistory))
	m.HandleFunc("GET /api/v1/hosts/{id}/monitoring/latest", s.requireAuth(s.handleMonitoringLatest))
	m.HandleFunc("GET /api/v1/hosts/{id}/monitoring/processes", s.requireAuth(s.handleMonitoringProcesses))

	// API-only for now: the embedded SPA will replace this fallback in a
	// later milestone.
	m.HandleFunc("/", s.handleNotFound)

	s.mux = m
}

type authedHandler func(http.ResponseWriter, *http.Request, *auth.Principal)

// requireAuth rejects requests without a valid session.
func (s *Server) requireAuth(h authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r.Context())
		if p == nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Authentication required.")
			return
		}
		h(w, r, p)
	}
}

// meta collects per-request metadata for sessions and audit entries.
func (s *Server) meta(r *http.Request) auth.Meta {
	return auth.Meta{
		IP:        s.clientIP(r),
		UserAgent: r.UserAgent(),
		RequestID: requestIDFrom(r.Context()),
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	maxAge := int(sess.ExpiresAt.Sub(sess.CreatedAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sess.Token,
		Path:     "/",
		Expires:  sess.ExpiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookie(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.secureCookie(r),
		SameSite: http.SameSiteLaxMode,
	})
}

type healthResponse struct {
	Status string `json:"status"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.health != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.health(ctx); err != nil {
			s.log.Warn("health check failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
}
