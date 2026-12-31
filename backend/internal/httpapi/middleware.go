package httpapi

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/teemosun/dunlin/backend/internal/auth"
)

// contentSecurityPolicy is intentionally strict: no inline scripts, inline
// styles, plugins or framing. The future embedded SPA must ship external
// scripts/styles (Vite bundles satisfy this) and use blob:/data: images only.
const contentSecurityPolicy = "default-src 'self'; base-uri 'self'; form-action 'self'; " +
	"frame-ancestors 'none'; object-src 'none'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'"

type contextKey int

const (
	ctxKeyRequestID contextKey = iota
	ctxKeyPrincipal
)

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID).(string)
	return id
}

func principalFrom(ctx context.Context) *auth.Principal {
	p, _ := ctx.Value(ctxKeyPrincipal).(*auth.Principal)
	return p
}

var fallbackRequestID atomic.Uint64

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%x%x", time.Now().UnixNano(), fallbackRequestID.Add(1))
}

// requestID assigns a fresh request ID, exposes it on the response and in the
// request context. Client-supplied IDs are ignored so they cannot be used to
// forge log correlation.
func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), ctxKeyRequestID, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// statusWriter records the response status and byte count for the access log
// and preserves optional interfaces needed by streaming/WebSocket handlers.
type statusWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// HeaderWritten reports whether the response status/headers were already
// committed. Long-lived handlers use it to avoid writing a JSON error body
// into an already streaming response.
func (w *statusWriter) HeaderWritten() bool { return w.wroteHeader }

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

// accessLog emits one structured log line per request (except /healthz, which
// would otherwise spam logs on every probe). It never logs query strings,
// headers, cookies or bodies.
func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		attrs := []any{
			"request_id", requestIDFrom(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", float64(time.Since(start).Microseconds()) / 1000.0,
			"bytes", sw.bytes,
			"ip", s.clientIP(r),
		}
		if sw.status >= http.StatusInternalServerError {
			s.log.Error("http request", attrs...)
		} else {
			s.log.Info("http request", attrs...)
		}
	})
}

// securityHeaders adds defence-in-depth headers to every response, including
// errors and 404s.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		if s.scheme(r) == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// recoverer converts panics into a JSON 500 without crashing the process.
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic recovered",
					"request_id", requestIDFrom(r.Context()),
					"panic", fmt.Sprint(rec),
					"stack", string(debug.Stack()),
				)
				writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// session resolves the session cookie, if any, and attaches the principal to
// the request context. Unknown or expired tokens are treated as anonymous.
func (s *Server) session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.auth == nil {
			next.ServeHTTP(w, r)
			return
		}
		cookie, err := r.Cookie(SessionCookieName)
		if err == nil && cookie.Value != "" {
			p, authErr := s.auth.Authenticate(r.Context(), cookie.Value)
			if authErr != nil {
				s.log.Error("session lookup failed",
					"request_id", requestIDFrom(r.Context()),
					"error", authErr,
				)
				writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred.")
				return
			}
			if p != nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyPrincipal, p))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// csrf enforces same-origin checks for every unsafe method and requires the
// per-session CSRF token (sent as X-CSRF-Token, never as a cookie) for
// authenticated cookie requests.
func (s *Server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}
		if !s.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "origin_not_allowed", "Cross-origin requests are not allowed.")
			return
		}
		if p := principalFrom(r.Context()); p != nil {
			token := r.Header.Get("X-CSRF-Token")
			if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(p.Session.CSRF)) != 1 {
				writeError(w, http.StatusForbidden, "csrf_failed", "Missing or invalid CSRF token.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
