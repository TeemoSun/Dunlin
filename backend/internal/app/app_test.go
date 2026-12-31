package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/app"
	"github.com/teemosun/dunlin/backend/internal/config"
)

const (
	testAdminUsername = "admin"
	testPassword      = "correct-horse-battery"
	testNewPassword   = "another-secret-passw0rd"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type testEnv struct {
	t       *testing.T
	cfg     config.Config
	clock   *fakeClock
	logs    *bytes.Buffer
	app     *app.App
	server  *httptest.Server
	baseURL string
}

func defaultTestConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.DBPath = filepath.Join(cfg.DataDir, "dunlin.db")
	cfg.EncryptionKey = bytes.Repeat([]byte{0x7c}, 32)
	cfg.Argon2 = config.Argon2Params{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	cfg.LogLevel = slog.LevelDebug
	return cfg
}

func newTestEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	cfg := defaultTestConfig(t)
	if mutate != nil {
		mutate(&cfg)
	}
	return newTestEnvAt(t, cfg, newFakeClock())
}

func newTestEnvAt(t *testing.T, cfg config.Config, clock *fakeClock) *testEnv {
	t.Helper()
	return newTestEnvAtWebUI(t, cfg, clock, nil)
}

// newTestEnvAtWebUI is newTestEnvAt with an injectable front-end bundle.
// A nil webUI uses the bundle embedded at build time.
func newTestEnvAtWebUI(t *testing.T, cfg config.Config, clock *fakeClock, webUI fs.FS) *testEnv {
	t.Helper()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	application, err := app.New(context.Background(), app.Options{Config: cfg, Logger: logger, Now: clock.Now, WebUI: webUI})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	server := httptest.NewServer(application.Handler())
	t.Cleanup(func() { _ = application.Close() })
	t.Cleanup(server.Close)
	return &testEnv{
		t:       t,
		cfg:     cfg,
		clock:   clock,
		logs:    logs,
		app:     application,
		server:  server,
		baseURL: server.URL,
	}
}

func (e *testEnv) newClient() *http.Client {
	e.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		e.t.Fatalf("cookiejar.New: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 15 * time.Second}
}

type apiResponse struct {
	Status  int
	Header  http.Header
	Body    []byte
	Cookies []*http.Cookie
}

func (r *apiResponse) cookie(name string) *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (r *apiResponse) errorInfo() (code, message string, retryAfter int) {
	var body struct {
		Error struct {
			Code       string `json:"code"`
			Message    string `json:"message"`
			RetryAfter int    `json:"retry_after"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &body)
	return body.Error.Code, body.Error.Message, body.Error.RetryAfter
}

func (e *testEnv) request(client *http.Client, method, path string, body any, headers map[string]string) *apiResponse {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, e.baseURL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return &apiResponse{Status: resp.StatusCode, Header: resp.Header, Body: data, Cookies: resp.Cookies()}
}

func decodeBody(t *testing.T, resp *apiResponse, v any) {
	t.Helper()
	if err := json.Unmarshal(resp.Body, v); err != nil {
		t.Fatalf("decode response body %q: %v", resp.Body, err)
	}
}

func expectStatus(t *testing.T, resp *apiResponse, want int) {
	t.Helper()
	if resp.Status != want {
		t.Fatalf("status = %d, want %d; body = %s", resp.Status, want, resp.Body)
	}
}

func expectError(t *testing.T, resp *apiResponse, wantStatus int, wantCode string) {
	t.Helper()
	expectStatus(t, resp, wantStatus)
	code, message, _ := resp.errorInfo()
	if code != wantCode {
		t.Fatalf("error code = %q, want %q; body = %s", code, wantCode, resp.Body)
	}
	if message == "" {
		t.Errorf("error message is empty; body = %s", resp.Body)
	}
}

// session is an authenticated browser-like client.
type session struct {
	e      *testEnv
	client *http.Client
	csrf   string
}

func (s *session) get(path string) *apiResponse {
	return s.e.request(s.client, "GET", path, nil, nil)
}

func (s *session) post(path string, body any) *apiResponse {
	return s.e.request(s.client, "POST", path, body, map[string]string{"X-CSRF-Token": s.csrf})
}

func (s *session) delete(path string) *apiResponse {
	return s.e.request(s.client, "DELETE", path, nil, map[string]string{"X-CSRF-Token": s.csrf})
}

func (e *testEnv) setupAdmin(username, password string) *session {
	e.t.Helper()
	client := e.newClient()
	resp := e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": username, "password": password,
	}, nil)
	expectStatus(e.t, resp, http.StatusCreated)
	var out struct {
		CSRFToken string `json:"csrf_token"`
		User      struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	decodeBody(e.t, resp, &out)
	if out.CSRFToken == "" {
		e.t.Fatal("setup response is missing csrf_token")
	}
	if out.User.Username != username {
		e.t.Fatalf("setup returned username %q", out.User.Username)
	}
	if resp.cookie("dunlin_session") == nil {
		e.t.Fatal("setup response did not set the session cookie")
	}
	return &session{e: e, client: client, csrf: out.CSRFToken}
}

func (e *testEnv) loginSession(username, password string) *session {
	e.t.Helper()
	client := e.newClient()
	resp := e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": username, "password": password,
	}, nil)
	expectStatus(e.t, resp, http.StatusOK)
	var out struct {
		MFARequired bool   `json:"mfa_required"`
		CSRFToken   string `json:"csrf_token"`
	}
	decodeBody(e.t, resp, &out)
	if out.MFARequired {
		e.t.Fatal("login unexpectedly requires MFA")
	}
	if out.CSRFToken == "" {
		e.t.Fatal("login response is missing csrf_token")
	}
	return &session{e: e, client: client, csrf: out.CSRFToken}
}

type mePayload struct {
	User struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		TOTPEnabled bool   `json:"totp_enabled"`
	} `json:"user"`
	CSRFToken string `json:"csrf_token"`
	Session   struct {
		ID        string    `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		ExpiresAt time.Time `json:"expires_at"`
	} `json:"session"`
}

func (e *testEnv) me(s *session) mePayload {
	e.t.Helper()
	resp := s.get("/api/v1/auth/me")
	expectStatus(e.t, resp, http.StatusOK)
	var out mePayload
	decodeBody(e.t, resp, &out)
	if out.CSRFToken == "" || out.Session.ID == "" {
		e.t.Fatalf("unexpected /auth/me response: %s", resp.Body)
	}
	return out
}

type sessionListEntry struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	Current    bool      `json:"current"`
}

func (e *testEnv) sessions(s *session) []sessionListEntry {
	e.t.Helper()
	resp := s.get("/api/v1/auth/sessions")
	expectStatus(e.t, resp, http.StatusOK)
	var out struct {
		Sessions []sessionListEntry `json:"sessions"`
	}
	decodeBody(e.t, resp, &out)
	return out.Sessions
}

type auditItem struct {
	ID            int64          `json:"id"`
	CreatedAt     time.Time      `json:"created_at"`
	ActorUserID   *int64         `json:"actor_user_id"`
	ActorUsername string         `json:"actor_username"`
	Action        string         `json:"action"`
	Outcome       string         `json:"outcome"`
	IP            string         `json:"ip"`
	UserAgent     string         `json:"user_agent"`
	TargetType    string         `json:"target_type"`
	TargetID      string         `json:"target_id"`
	Details       map[string]any `json:"details"`
	RequestID     string         `json:"request_id"`
}

func (e *testEnv) auditLogs(s *session, pathAndQuery string) ([]auditItem, *int64) {
	e.t.Helper()
	resp := s.get(pathAndQuery)
	expectStatus(e.t, resp, http.StatusOK)
	var out struct {
		Items      []auditItem `json:"items"`
		NextBefore *int64      `json:"next_before"`
	}
	decodeBody(e.t, resp, &out)
	return out.Items, out.NextBefore
}

func TestHealthSecurityHeadersAndNotFound(t *testing.T) {
	e := newTestEnv(t, nil)
	client := e.newClient()

	health := e.request(client, "GET", "/healthz", nil, nil)
	expectStatus(t, health, http.StatusOK)
	var body struct {
		Status string `json:"status"`
	}
	decodeBody(t, health, &body)
	if body.Status != "ok" {
		t.Errorf("health status = %q", body.Status)
	}
	if ct := health.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}

	headers := []struct {
		name string
		want string
	}{
		{"X-Content-Type-Options", "nosniff"},
		{"X-Frame-Options", "DENY"},
		{"Referrer-Policy", "no-referrer"},
		{"Cache-Control", "no-store"},
	}
	for _, h := range headers {
		if got := health.Header.Get(h.name); got != h.want {
			t.Errorf("%s = %q, want %q", h.name, got, h.want)
		}
	}
	csp := health.Header.Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'self'", "frame-ancestors 'none'", "object-src 'none'", "script-src 'self'", "base-uri 'self'"} {
		if !strings.Contains(csp, part) {
			t.Errorf("CSP %q is missing %q", csp, part)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP must not allow unsafe-inline/unsafe-eval: %q", csp)
	}
	if health.Header.Get("Permissions-Policy") == "" {
		t.Error("Permissions-Policy header is missing")
	}
	if got := health.Header.Get("X-Request-ID"); len(got) != 32 {
		t.Errorf("X-Request-ID = %q, want 32 hex chars", got)
	}
	if got := health.Header.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS must not be sent over plain HTTP, got %q", got)
	}

	// Headers are also present on API responses and errors.
	status := e.request(client, "GET", "/api/v1/auth/status", nil, nil)
	expectStatus(t, status, http.StatusOK)
	var st struct {
		Initialized        bool `json:"initialized"`
		SetupTokenRequired bool `json:"setup_token_required"`
	}
	decodeBody(t, status, &st)
	if st.Initialized || st.SetupTokenRequired {
		t.Errorf("unexpected initial status: %+v", st)
	}
	if status.Header.Get("X-Frame-Options") != "DENY" || status.Header.Get("Content-Security-Policy") == "" {
		t.Error("security headers missing on API response")
	}

	missing := e.request(client, "GET", "/api/v1/does-not-exist", nil, nil)
	expectError(t, missing, http.StatusNotFound, "not_found")
	if missing.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing on 404")
	}

	unauth := e.request(client, "GET", "/api/v1/auth/me", nil, nil)
	expectError(t, unauth, http.StatusUnauthorized, "unauthenticated")

	// Wrong method on a known path is also a JSON 404 (no 405 responses).
	wrongMethod := e.request(client, "POST", "/api/v1/auth/me", nil, nil)
	expectError(t, wrongMethod, http.StatusNotFound, "not_found")
}

func TestSetupValidationAndSessionLifecycle(t *testing.T) {
	e := newTestEnv(t, nil)
	client := e.newClient()

	// Input validation.
	resp := e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": "too-short",
	}, nil)
	expectError(t, resp, http.StatusBadRequest, "validation_error")
	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": "a", "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusBadRequest, "validation_error")
	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": "bad name", "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusBadRequest, "validation_error")
	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword, "extra": "field",
	}, nil)
	expectError(t, resp, http.StatusBadRequest, "invalid_request")

	// A body with the wrong content type is rejected before JSON decoding.
	rawReq, err := http.NewRequest("POST", e.baseURL+"/api/v1/auth/setup",
		strings.NewReader(`{"username":"admin","password":"`+testPassword+`"}`))
	if err != nil {
		t.Fatalf("new raw request: %v", err)
	}
	rawReq.Header.Set("Content-Type", "text/plain")
	rawResp, err := client.Do(rawReq)
	if err != nil {
		t.Fatalf("raw request: %v", err)
	}
	rawBody, _ := io.ReadAll(rawResp.Body)
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain body status = %d, want 415; body = %s", rawResp.StatusCode, rawBody)
	}

	// Oversized bodies are rejected.
	huge := `{"username":"` + strings.Repeat("a", 1<<20) + `","password":"` + testPassword + `"}`
	resp = e.request(client, "POST", "/api/v1/auth/setup", json.RawMessage(huge), nil)
	expectError(t, resp, http.StatusRequestEntityTooLarge, "request_too_large")

	// Successful setup creates the account, signs in and sets a safe cookie.
	setupReq, err := http.NewRequest("POST", e.baseURL+"/api/v1/auth/setup",
		strings.NewReader(`{"username":"`+testAdminUsername+`","password":"`+testPassword+`"}`))
	if err != nil {
		t.Fatalf("new setup request: %v", err)
	}
	setupReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	setupResp, err := client.Do(setupReq)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	setupBody, _ := io.ReadAll(setupResp.Body)
	setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d, body = %s", setupResp.StatusCode, setupBody)
	}
	var setupOut struct {
		CSRFToken string `json:"csrf_token"`
		User      struct {
			ID          int64  `json:"id"`
			Username    string `json:"username"`
			TOTPEnabled bool   `json:"totp_enabled"`
		} `json:"user"`
		Session struct {
			ID        string    `json:"id"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"session"`
	}
	if err := json.Unmarshal(setupBody, &setupOut); err != nil {
		t.Fatalf("decode setup response: %v", err)
	}
	if setupOut.User.ID != 1 || setupOut.User.Username != testAdminUsername || setupOut.User.TOTPEnabled {
		t.Errorf("unexpected setup user: %+v", setupOut.User)
	}
	if setupOut.CSRFToken == "" || setupOut.Session.ID == "" {
		t.Errorf("setup response missing fields: %s", setupBody)
	}
	var sessionCookie *http.Cookie
	for _, c := range setupResp.Cookies() {
		if c.Name == "dunlin_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("setup did not set the session cookie")
	}
	if sessionCookie.Value == "" || !sessionCookie.HttpOnly {
		t.Errorf("session cookie must be HttpOnly with a value: %+v", sessionCookie)
	}
	if sessionCookie.Secure {
		t.Error("session cookie must not be Secure for a plain HTTP request in auto mode")
	}
	if sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie SameSite = %v, want Lax", sessionCookie.SameSite)
	}
	if sessionCookie.Path != "/" {
		t.Errorf("session cookie Path = %q", sessionCookie.Path)
	}
	if sessionCookie.Domain != "" {
		t.Errorf("session cookie must not set a Domain, got %q", sessionCookie.Domain)
	}
	if sessionCookie.MaxAge != int((7 * 24 * time.Hour).Seconds()) {
		t.Errorf("session cookie MaxAge = %d, want 604800", sessionCookie.MaxAge)
	}
	sess := &session{e: e, client: client, csrf: setupOut.CSRFToken}

	// Setup cannot run twice. A fresh (anonymous) client is used because an
	// authenticated client would first have to pass the CSRF check.
	resp = e.request(e.newClient(), "POST", "/api/v1/auth/setup", map[string]string{
		"username": "other", "password": testNewPassword,
	}, nil)
	expectError(t, resp, http.StatusConflict, "already_initialized")

	// /auth/me reflects the new session.
	me := e.me(sess)
	if me.User.Username != testAdminUsername || me.User.TOTPEnabled {
		t.Errorf("unexpected /auth/me: %+v", me.User)
	}
	if me.Session.ID != setupOut.Session.ID {
		t.Errorf("me session id = %q, want %q", me.Session.ID, setupOut.Session.ID)
	}

	// Logout needs CSRF; the session survives a rejected logout.
	resp = e.request(client, "POST", "/api/v1/auth/logout", nil, nil)
	expectError(t, resp, http.StatusForbidden, "csrf_failed")
	expectStatus(t, sess.get("/api/v1/auth/me"), http.StatusOK)

	resp = sess.post("/api/v1/auth/logout", nil)
	expectStatus(t, resp, http.StatusNoContent)
	cleared := resp.cookie("dunlin_session")
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("logout did not clear the session cookie: %+v", cleared)
	}
	expectError(t, sess.get("/api/v1/auth/me"), http.StatusUnauthorized, "unauthenticated")

	// Wrong password: generic error, no cookie, no account disclosure.
	anon := e.newClient()
	resp = e.request(anon, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": "wrong-password-123",
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")
	if got := resp.Header.Get("Set-Cookie"); got != "" {
		t.Errorf("failed login must not set a cookie, got %q", got)
	}
	// Nonexistent user gets the same error.
	resp = e.request(anon, "POST", "/api/v1/auth/login", map[string]string{
		"username": "nobody", "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")

	// Correct login creates a new session.
	loggedIn := e.loginSession(testAdminUsername, testPassword)
	me = e.me(loggedIn)
	if me.User.Username != testAdminUsername {
		t.Errorf("unexpected /auth/me after login: %+v", me.User)
	}
	if me.Session.ID == me.Session.ID && me.Session.ID == "" {
		t.Error("missing session id")
	}
}

func TestSetupToken(t *testing.T) {
	const token = "setup-token-1234567890"
	e := newTestEnv(t, func(cfg *config.Config) { cfg.SetupToken = token })
	client := e.newClient()

	resp := e.request(client, "GET", "/api/v1/auth/status", nil, nil)
	expectStatus(t, resp, http.StatusOK)
	var st struct {
		Initialized        bool `json:"initialized"`
		SetupTokenRequired bool `json:"setup_token_required"`
	}
	decodeBody(t, resp, &st)
	if st.Initialized || !st.SetupTokenRequired {
		t.Fatalf("unexpected status: %+v", st)
	}

	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusForbidden, "setup_token_required")

	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, map[string]string{"X-Setup-Token": "wrong-token-1234567890"})
	expectError(t, resp, http.StatusForbidden, "invalid_setup_token")

	resp = e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, map[string]string{"X-Setup-Token": token})
	expectStatus(t, resp, http.StatusCreated)
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &out)
	sess := &session{e: e, client: client, csrf: out.CSRFToken}

	items, _ := e.auditLogs(sess, "/api/v1/audit-logs?action=auth.setup")
	if len(items) != 3 {
		t.Fatalf("auth.setup audit entries = %d, want 3: %s", len(items), resp.Body)
	}
	// Newest first: success, invalid token, missing token.
	if items[0].Outcome != "success" || items[0].ActorUsername != testAdminUsername {
		t.Errorf("unexpected newest auth.setup entry: %+v", items[0])
	}
	if items[1].Outcome != "failure" || items[1].Details["reason"] != "invalid_setup_token" {
		t.Errorf("unexpected invalid-token entry: %+v", items[1])
	}
	if items[2].Outcome != "failure" || items[2].Details["reason"] != "setup_token_required" {
		t.Errorf("unexpected missing-token entry: %+v", items[2])
	}
}

func TestCSRFAndOriginEnforcement(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	changePassword := map[string]string{"current_password": "wrong-current-password", "new_password": testNewPassword}

	// Authenticated unsafe request without / with a wrong CSRF token.
	resp := e.request(sess.client, "POST", "/api/v1/auth/password", changePassword, nil)
	expectError(t, resp, http.StatusForbidden, "csrf_failed")
	resp = e.request(sess.client, "POST", "/api/v1/auth/password", changePassword, map[string]string{"X-CSRF-Token": "not-the-token"})
	expectError(t, resp, http.StatusForbidden, "csrf_failed")
	resp = e.request(sess.client, "DELETE", "/api/v1/auth/sessions/some-id", nil, nil)
	expectError(t, resp, http.StatusForbidden, "csrf_failed")

	// Cross-origin requests are rejected even with a valid CSRF token.
	resp = e.request(sess.client, "POST", "/api/v1/auth/password", changePassword, map[string]string{
		"X-CSRF-Token": sess.csrf, "Origin": "https://evil.example",
	})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")
	resp = e.request(sess.client, "POST", "/api/v1/auth/password", changePassword, map[string]string{
		"X-CSRF-Token": sess.csrf, "Referer": "https://evil.example/page",
	})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")

	// Same-origin requests with a valid CSRF token reach the handler. The
	// current password is wrong, so this is a 400 rather than 403.
	resp = e.request(sess.client, "POST", "/api/v1/auth/password", changePassword, map[string]string{
		"X-CSRF-Token": sess.csrf, "Origin": e.baseURL,
	})
	expectError(t, resp, http.StatusBadRequest, "invalid_current_password")

	// Safe methods are not subject to same-origin enforcement.
	resp = e.request(sess.client, "GET", "/api/v1/auth/me", nil, map[string]string{"Origin": "https://evil.example"})
	expectStatus(t, resp, http.StatusOK)

	// Pre-session login CSRF: a cross-origin login attempt is rejected and
	// sets no cookie; a same-origin one succeeds.
	anon := e.newClient()
	credentials := map[string]string{"username": testAdminUsername, "password": testPassword}
	resp = e.request(anon, "POST", "/api/v1/auth/login", credentials, map[string]string{"Origin": "https://evil.example"})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")
	if got := resp.Header.Get("Set-Cookie"); got != "" {
		t.Errorf("rejected login set a cookie: %q", got)
	}
	resp = e.request(anon, "POST", "/api/v1/auth/login", credentials, map[string]string{"Origin": e.baseURL})
	expectStatus(t, resp, http.StatusOK)
	if resp.cookie("dunlin_session") == nil {
		t.Error("same-origin login did not set a session cookie")
	}

	// Unknown JSON fields and trailing data are rejected.
	resp = e.request(e.newClient(), "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword, "unknown": "x",
	}, nil)
	expectError(t, resp, http.StatusBadRequest, "invalid_request")
	rawReq, err := http.NewRequest("POST", e.baseURL+"/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"x"}{"extra":1}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	rawReq.Header.Set("Content-Type", "application/json")
	rawResp, err := e.newClient().Do(rawReq)
	if err != nil {
		t.Fatalf("trailing data request: %v", err)
	}
	rawBody, _ := io.ReadAll(rawResp.Body)
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusBadRequest {
		t.Errorf("trailing JSON status = %d, want 400; body = %s", rawResp.StatusCode, rawBody)
	}
}

func TestChangePasswordAndSessionManagement(t *testing.T) {
	e := newTestEnv(t, nil)
	sessA := e.setupAdmin(testAdminUsername, testPassword)
	sessB := e.loginSession(testAdminUsername, testPassword)

	before := e.sessions(sessA)
	if len(before) != 2 {
		t.Fatalf("sessions = %d, want 2: %+v", len(before), before)
	}
	var idA, idB string
	for _, s := range before {
		if s.Current {
			idA = s.ID
		} else {
			idB = s.ID
		}
		if s.IP == "" || s.CreatedAt.IsZero() || s.ExpiresAt.IsZero() {
			t.Errorf("session metadata is incomplete: %+v", s)
		}
	}
	if idA == "" || idB == "" || idA == idB {
		t.Fatalf("session ids not as expected: A=%q B=%q", idA, idB)
	}

	// Wrong current password: rejected, no sessions revoked.
	resp := sessA.post("/api/v1/auth/password", map[string]string{
		"current_password": "definitely-not-the-password", "new_password": testNewPassword,
	})
	expectError(t, resp, http.StatusBadRequest, "invalid_current_password")
	expectStatus(t, sessB.get("/api/v1/auth/me"), http.StatusOK)

	// Too-short new password: validation error.
	resp = sessA.post("/api/v1/auth/password", map[string]string{
		"current_password": testPassword, "new_password": "short",
	})
	expectError(t, resp, http.StatusBadRequest, "validation_error")

	// Successful change revokes the other session but keeps the current one.
	resp = sessA.post("/api/v1/auth/password", map[string]string{
		"current_password": testPassword, "new_password": testNewPassword,
	})
	expectStatus(t, resp, http.StatusOK)
	var changed struct {
		SessionsRevoked int64 `json:"sessions_revoked"`
	}
	decodeBody(t, resp, &changed)
	if changed.SessionsRevoked != 1 {
		t.Errorf("sessions_revoked = %d, want 1", changed.SessionsRevoked)
	}
	expectError(t, sessB.get("/api/v1/auth/me"), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, sessA.get("/api/v1/auth/me"), http.StatusOK)

	// Old password fails, new password works.
	resp = e.request(e.newClient(), "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")
	sessC := e.loginSession(testAdminUsername, testNewPassword)
	after := e.sessions(sessA)
	if len(after) != 2 {
		t.Fatalf("sessions after change = %d, want 2", len(after))
	}
	var idC string
	for _, s := range after {
		if !s.Current {
			idC = s.ID
		}
	}
	if idC == "" || idC == idA {
		t.Fatalf("unexpected non-current session ids: %+v", after)
	}

	// Revoke another session.
	resp = sessA.delete("/api/v1/auth/sessions/" + idC)
	expectStatus(t, resp, http.StatusNoContent)
	expectError(t, sessC.get("/api/v1/auth/me"), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, sessA.get("/api/v1/auth/me"), http.StatusOK)

	// Revoking an unknown session is a 404.
	resp = sessA.delete("/api/v1/auth/sessions/does-not-exist")
	expectError(t, resp, http.StatusNotFound, "not_found")

	// Revoking the current session clears the cookie and logs out.
	resp = sessA.delete("/api/v1/auth/sessions/" + idA)
	expectStatus(t, resp, http.StatusNoContent)
	if c := resp.cookie("dunlin_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("revoking the current session did not clear the cookie: %+v", c)
	}
	expectError(t, sessA.get("/api/v1/auth/me"), http.StatusUnauthorized, "unauthenticated")

	// Audit trail: a failed and a successful password change, then session
	// revocations. Query with a fresh login.
	fresh := e.loginSession(testAdminUsername, testNewPassword)
	items, _ := e.auditLogs(fresh, "/api/v1/audit-logs?action=auth.password.change")
	if len(items) != 2 {
		t.Fatalf("password.change audit entries = %d, want 2", len(items))
	}
	if items[0].Outcome != "success" || items[0].Details["sessions_revoked"] != float64(1) {
		t.Errorf("unexpected success audit entry: %+v", items[0])
	}
	if items[1].Outcome != "failure" || items[1].Details["reason"] != "invalid_current_password" {
		t.Errorf("unexpected failure audit entry: %+v", items[1])
	}
	revokes, _ := e.auditLogs(fresh, "/api/v1/audit-logs?action=session.revoked")
	if len(revokes) != 2 {
		t.Fatalf("session.revoked audit entries = %d, want 2", len(revokes))
	}
	for _, it := range revokes {
		if it.Outcome != "success" || it.ActorUsername != testAdminUsername || it.TargetType != "session" || it.TargetID == "" {
			t.Errorf("unexpected session.revoked entry: %+v", it)
		}
	}
}

func TestAuditLogQueryAndPagination(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	s2 := e.loginSession(testAdminUsername, testPassword)
	expectStatus(t, s2.post("/api/v1/auth/logout", nil), http.StatusNoContent)
	_ = e.loginSession(testAdminUsername, testPassword)

	// Authentication is required.
	resp := e.request(e.newClient(), "GET", "/api/v1/audit-logs", nil, nil)
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")

	all, next := e.auditLogs(sess, "/api/v1/audit-logs")
	if len(all) != 4 {
		t.Fatalf("audit entries = %d, want 4 (setup, login, logout, login)", len(all))
	}
	if next != nil {
		t.Errorf("next_before = %v, want nil when fewer than limit items are returned", *next)
	}
	for i := 1; i < len(all); i++ {
		if all[i].ID >= all[i-1].ID {
			t.Errorf("audit entries are not newest-first: %d then %d", all[i-1].ID, all[i].ID)
		}
	}
	if all[0].Action != "auth.login" || all[0].Outcome != "success" {
		t.Errorf("newest entry = %+v, want auth.login success", all[0])
	}
	if all[0].Details["method"] != "password" {
		t.Errorf("login details = %+v, want method password", all[0].Details)
	}
	if all[0].ActorUsername != testAdminUsername || all[0].ActorUserID == nil || *all[0].ActorUserID != 1 {
		t.Errorf("login entry actor = %+v", all[0])
	}
	if all[0].RequestID == "" || all[0].IP == "" || all[0].CreatedAt.IsZero() {
		t.Errorf("login entry is missing request metadata: %+v", all[0])
	}
	if all[1].Action != "auth.logout" {
		t.Errorf("second entry = %+v, want auth.logout", all[1])
	}
	if all[2].Action != "auth.login" || all[3].Action != "auth.setup" {
		t.Errorf("unexpected older entries: %+v / %+v", all[2], all[3])
	}

	// Pagination with limit and before.
	page1, next1 := e.auditLogs(sess, "/api/v1/audit-logs?limit=2")
	if len(page1) != 2 || next1 == nil {
		t.Fatalf("page1 = %d items, next=%v", len(page1), next1)
	}
	if page1[0].ID != all[0].ID || page1[1].ID != all[1].ID {
		t.Errorf("page1 ids = %d,%d; want %d,%d", page1[0].ID, page1[1].ID, all[0].ID, all[1].ID)
	}
	page2, next2 := e.auditLogs(sess, "/api/v1/audit-logs?limit=2&before="+itoa(*next1))
	if len(page2) != 2 || next2 == nil {
		t.Fatalf("page2 = %d items, next=%v", len(page2), next2)
	}
	if page2[0].ID != all[2].ID || page2[1].ID != all[3].ID {
		t.Errorf("page2 ids = %d,%d; want %d,%d", page2[0].ID, page2[1].ID, all[2].ID, all[3].ID)
	}
	page3, next3 := e.auditLogs(sess, "/api/v1/audit-logs?limit=2&before="+itoa(*next2))
	if len(page3) != 0 || next3 != nil {
		t.Errorf("page3 = %d items, next=%v; want empty and nil", len(page3), next3)
	}

	// Filters.
	logins, _ := e.auditLogs(sess, "/api/v1/audit-logs?action=auth.login")
	if len(logins) != 2 {
		t.Fatalf("auth.login entries = %d, want 2", len(logins))
	}
	for _, it := range logins {
		if it.Action != "auth.login" || it.Outcome != "success" {
			t.Errorf("action filter returned %+v", it)
		}
	}
	failures, _ := e.auditLogs(sess, "/api/v1/audit-logs?outcome=failure")
	if len(failures) != 0 {
		t.Errorf("failure filter returned %d entries, want 0", len(failures))
	}
	both, _ := e.auditLogs(sess, "/api/v1/audit-logs?action=auth.logout&outcome=success")
	if len(both) != 1 || both[0].Action != "auth.logout" {
		t.Errorf("combined filter returned %+v", both)
	}

	// Invalid query parameters.
	for _, q := range []string{
		"limit=0", "limit=201", "limit=abc", "before=0", "before=abc",
		"outcome=maybe", "action=" + strings.Repeat("a", 129),
	} {
		resp = sess.get("/api/v1/audit-logs?" + q)
		expectError(t, resp, http.StatusBadRequest, "validation_error")
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
