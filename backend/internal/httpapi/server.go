// Package httpapi implements Dunlin's HTTP surface: routing, middleware
// (security headers, request IDs, access logs, session resolution, CSRF and
// same-origin enforcement) and the authentication/audit handlers.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/commands"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/terminal"
	"github.com/teemosun/dunlin/backend/internal/webui"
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
	// APIKeys manages Agent API keys (management API and Bearer auth).
	APIKeys *apikeys.Service
	// Commands runs one-shot SSH commands for the Agent API.
	Commands *commands.Service
	Logger   *slog.Logger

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
	// WebUI is the built front-end bundle served at / and for client-side
	// routes. Nil means the embedded placeholder page (the binary was built
	// without a front-end); see internal/webui.
	WebUI fs.FS
}

// Server is the HTTP handler.
type Server struct {
	auth           *auth.Service
	audit          *audit.Service
	hosts          *hosts.Service
	terminal       *terminal.Manager
	sftp           *sftp.Service
	monitoring     *monitoring.Manager
	apiKeys        *apikeys.Service
	commands       *commands.Service
	log            *slog.Logger
	publicURL      string
	publicScheme   string
	trustedProxies []netip.Prefix
	cookieSecure   string
	health         func(context.Context) error
	web            *webui.Handler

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

	webFS := opts.WebUI
	webNotice := ""
	if !webui.HasIndex(webFS) {
		// No usable bundle: serve the embedded "front-end not built" page so a
		// fresh checkout still answers / with an explanatory document.
		webFS = webui.Placeholder()
		webNotice = "dunlin-frontend: placeholder-build"
	}
	webHandler, err := webui.New(webFS, webui.Options{Notice: webNotice})
	if err != nil {
		return nil, fmt.Errorf("httpapi: web UI: %w", err)
	}

	s := &Server{
		web:            webHandler,
		auth:           opts.Auth,
		audit:          opts.Audit,
		hosts:          opts.Hosts,
		terminal:       opts.Terminal,
		sftp:           opts.SFTP,
		monitoring:     opts.Monitoring,
		apiKeys:        opts.APIKeys,
		commands:       opts.Commands,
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

	m.HandleFunc("GET /api/v1/api-keys", s.requireAuth(s.handleListAPIKeys))
	m.HandleFunc("POST /api/v1/api-keys", s.requireAuth(s.handleCreateAPIKey))
	m.HandleFunc("GET /api/v1/api-keys/{id}", s.requireAuth(s.handleGetAPIKey))
	m.HandleFunc("PUT /api/v1/api-keys/{id}", s.requireAuth(s.handleUpdateAPIKey))
	m.HandleFunc("POST /api/v1/api-keys/{id}/revoke", s.requireAuth(s.handleRevokeAPIKey))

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
	m.HandleFunc("POST /api/v1/terminal/sessions/quick", s.requireAuth(s.handleCreateQuickTerminalSession))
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

	// Agent API: exclusively authenticated with an API key bearer token.
	// Every endpoint requires its own permission; the WebSocket additionally
	// needs both sessions and terminal_io. Management endpoints above are
	// cookie-only and never accept a bearer token.
	m.HandleFunc("GET /api/v1/agent/hosts", s.agentAuth(apikeys.PermHosts, s.handleAgentListHosts))
	m.HandleFunc("POST /api/v1/agent/hosts", s.agentAuth(apikeys.PermHosts, s.handleAgentCreateHost))
	m.HandleFunc("GET /api/v1/agent/hosts/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentGetHost))
	m.HandleFunc("PUT /api/v1/agent/hosts/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentUpdateHost))
	m.HandleFunc("DELETE /api/v1/agent/hosts/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentDeleteHost))
	m.HandleFunc("PUT /api/v1/agent/hosts/{id}/credential", s.agentAuth(apikeys.PermHosts, s.handleAgentSetHostCredential))
	m.HandleFunc("DELETE /api/v1/agent/hosts/{id}/credential", s.agentAuth(apikeys.PermHosts, s.handleAgentRemoveHostCredential))
	m.HandleFunc("PUT /api/v1/agent/hosts/{id}/proxy-credential", s.agentAuth(apikeys.PermHosts, s.handleAgentSetHostProxyCredential))
	m.HandleFunc("DELETE /api/v1/agent/hosts/{id}/proxy-credential", s.agentAuth(apikeys.PermHosts, s.handleAgentRemoveHostProxyCredential))
	m.HandleFunc("POST /api/v1/agent/hosts/{id}/test", s.agentAuth(apikeys.PermHosts, s.handleAgentTestHost))
	m.HandleFunc("GET /api/v1/agent/host-groups", s.agentAuth(apikeys.PermHosts, s.handleAgentListHostGroups))
	m.HandleFunc("POST /api/v1/agent/host-groups", s.agentAuth(apikeys.PermHosts, s.handleAgentCreateHostGroup))
	m.HandleFunc("PUT /api/v1/agent/host-groups/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentUpdateHostGroup))
	m.HandleFunc("DELETE /api/v1/agent/host-groups/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentDeleteHostGroup))
	m.HandleFunc("GET /api/v1/agent/known-hosts", s.agentAuth(apikeys.PermHosts, s.handleAgentListKnownHosts))
	m.HandleFunc("POST /api/v1/agent/known-hosts/trust", s.agentAuth(apikeys.PermHosts, s.handleAgentTrustKnownHost))
	m.HandleFunc("DELETE /api/v1/agent/known-hosts/{id}", s.agentAuth(apikeys.PermHosts, s.handleAgentDeleteKnownHost))

	m.HandleFunc("GET /api/v1/agent/terminal/sessions", s.agentAuth(apikeys.PermSessions, s.handleAgentListTerminalSessions))
	m.HandleFunc("POST /api/v1/agent/terminal/sessions", s.agentAuth(apikeys.PermSessions, s.handleAgentCreateTerminalSession))
	m.HandleFunc("GET /api/v1/agent/terminal/sessions/{id}", s.agentAuth(apikeys.PermSessions, s.handleAgentGetTerminalSession))
	m.HandleFunc("PUT /api/v1/agent/terminal/sessions/{id}", s.agentAuth(apikeys.PermSessions, s.handleAgentRenameTerminalSession))
	m.HandleFunc("POST /api/v1/agent/terminal/sessions/{id}/suspend", s.agentAuth(apikeys.PermSessions, s.handleAgentSuspendTerminalSession))
	m.HandleFunc("POST /api/v1/agent/terminal/sessions/{id}/resume", s.agentAuth(apikeys.PermSessions, s.handleAgentResumeTerminalSession))
	m.HandleFunc("POST /api/v1/agent/terminal/sessions/{id}/end", s.agentAuth(apikeys.PermSessions, s.handleAgentEndTerminalSession))
	m.HandleFunc("DELETE /api/v1/agent/terminal/sessions/{id}", s.agentAuth(apikeys.PermSessions, s.handleAgentDeleteTerminalSession))
	// Attaching requires both sessions (attach resumes the session and marks
	// it attached) and terminal_io (input/output/resize). The agentAuth wrapper
	// is applied twice to require both permissions.
	m.HandleFunc("GET /api/v1/agent/terminal/sessions/{id}/ws",
		s.agentAuthAll([]string{apikeys.PermSessions, apikeys.PermTerminalIO}, s.handleAgentTerminalWS))

	m.HandleFunc("POST /api/v1/agent/commands", s.agentAuth(apikeys.PermCommands, s.handleAgentCommand))
	m.HandleFunc("GET /api/v1/agent/audit-logs", s.agentAuth(apikeys.PermAudit, s.handleAgentAuditLogs))

	// Agent SFTP: the same paths, payloads and limits as the Web SFTP API
	// (5C) under the agent namespace, requiring the sftp permission. Reads
	// are not audited; writes are audited with the API key as actor.
	m.HandleFunc("GET /api/v1/agent/sftp/hosts/{host}/list", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPList))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/mkdir", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPMkdir))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/rename", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPRename))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/copy", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPCopy))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/move", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPMove))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/delete", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPDelete))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/chmod", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPChmod))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/upload", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPUpload))
	m.HandleFunc("GET /api/v1/agent/sftp/hosts/{host}/download", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPDownload))
	m.HandleFunc("HEAD /api/v1/agent/sftp/hosts/{host}/download", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPDownload))
	m.HandleFunc("POST /api/v1/agent/sftp/hosts/{host}/download/zip", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPDownloadZip))
	m.HandleFunc("GET /api/v1/agent/sftp/hosts/{host}/preview", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPPreview))
	m.HandleFunc("GET /api/v1/agent/sftp/hosts/{host}/preview/content", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPPreviewContent))
	m.HandleFunc("HEAD /api/v1/agent/sftp/hosts/{host}/preview/content", s.agentAuth(apikeys.PermSFTP, s.handleAgentSFTPPreviewContent))

	// Agent monitoring reads (5D): GET only, requiring the metrics
	// permission. Reads are not audited.
	m.HandleFunc("GET /api/v1/agent/monitoring/status", s.agentAuth(apikeys.PermMetrics, s.handleAgentMonitoringStatus))
	m.HandleFunc("GET /api/v1/agent/hosts/{id}/monitoring/history", s.agentAuth(apikeys.PermMetrics, s.handleAgentMonitoringHistory))
	m.HandleFunc("GET /api/v1/agent/hosts/{id}/monitoring/latest", s.agentAuth(apikeys.PermMetrics, s.handleAgentMonitoringLatest))
	m.HandleFunc("GET /api/v1/agent/hosts/{id}/monitoring/processes", s.agentAuth(apikeys.PermMetrics, s.handleAgentMonitoringProcesses))

	// Unknown API paths (any method) stay JSON 404. A methodless pattern is
	// used so a wrong method on a known API route still lands here, matching
	// the existing contract; the more specific method+path registrations win
	// over this pattern in ServeMux precedence.
	m.HandleFunc("/api", s.handleNotFound)
	m.HandleFunc("/api/", s.handleNotFound)
	// Non-GET methods on /healthz and unknown /healthz/... paths keep the old
	// JSON 404 (GET /healthz is handled above).
	m.HandleFunc("/healthz", s.handleNotFound)
	m.HandleFunc("/healthz/", s.handleNotFound)

	// Everything else is the embedded single-page app: static files under
	// assets/ and fonts/, and index.html for client-side routes.
	m.HandleFunc("/", s.handleWebUI)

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

// handleWebUI serves the embedded front-end. The handler enforces GET/HEAD,
// SPA fallback, static cache headers and path safety.
func (s *Server) handleWebUI(w http.ResponseWriter, r *http.Request) {
	s.web.ServeHTTP(w, r)
}
