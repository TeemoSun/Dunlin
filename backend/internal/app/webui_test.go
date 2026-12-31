package app_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// webUIBundle is a stand-in for the Vite build: the shell references a hashed
// asset, a stable early theme script and a font, mirroring the real bundle.
func webUIBundle() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                {Data: []byte("<!doctype html>\n<html lang=\"en\" data-theme=\"dark\">\n<head><title>Dunlin</title><script src=\"/theme-init.js\"></script><script type=\"module\" src=\"/assets/index-abc123.js\"></script><link rel=\"stylesheet\" href=\"/assets/index-abc123.css\"></head>\n<body><div id=\"root\"></div></body>\n</html>\n")},
		"assets/index-abc123.js":    {Data: []byte("console.log('dunlin');\n")},
		"assets/index-abc123.css":   {Data: []byte(":root{color-scheme:dark light}\n")},
		"theme-init.js":             {Data: []byte("document.documentElement.dataset.theme='dark';\n")},
		"mark.svg":                  {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")},
		"fonts/archivo-latin.woff2": {Data: []byte("wOF2")},
	}
}

func newWebUITestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvAtWebUI(t, defaultTestConfig(t), newFakeClock(), webUIBundle())
}

// TestEmbeddedWebUIServesShellAndStaticFiles covers the production contract:
// the SPA shell for / and deep links, real assets with their content types
// and cache policy, and the security headers on every response.
func TestEmbeddedWebUIServesShellAndStaticFiles(t *testing.T) {
	e := newWebUITestEnv(t)
	client := e.newClient()

	shell := e.request(client, "GET", "/", nil, nil)
	expectStatus(t, shell, http.StatusOK)
	if ct := shell.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("GET / Content-Type = %q", ct)
	}
	if !strings.Contains(string(shell.Body), "<div id=\"root\"></div>") {
		t.Errorf("GET / body is not the SPA shell: %q", shell.Body)
	}
	if got := shell.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET / Cache-Control = %q, want no-store", got)
	}
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Permissions-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy"} {
		if shell.Header.Get(h) == "" {
			t.Errorf("GET / missing %s", h)
		}
	}
	csp := shell.Header.Get("Content-Security-Policy")
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP must stay strict: %q", csp)
	}

	for _, path := range []string{"/login", "/setup", "/totp", "/hosts/1/terminal", "/hosts/1/files", "/hosts/1/monitor", "/servers", "/keys", "/audit", "/settings", "/login/", "/some/deep/unknown"} {
		resp := e.request(client, "GET", path, nil, nil)
		expectStatus(t, resp, http.StatusOK)
		if ct := resp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
		if !strings.Contains(string(resp.Body), "<div id=\"root\"></div>") {
			t.Errorf("GET %s did not return the SPA shell", path)
		}
		if resp.Header.Get("Content-Security-Policy") == "" {
			t.Errorf("GET %s missing CSP", path)
		}
	}

	js := e.request(client, "GET", "/assets/index-abc123.js", nil, nil)
	expectStatus(t, js, http.StatusOK)
	if ct := js.Header.Get("Content-Type"); ct != "text/javascript; charset=utf-8" {
		t.Errorf("asset Content-Type = %q", ct)
	}
	if got := js.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("asset Cache-Control = %q", got)
	}
	if !strings.Contains(string(js.Body), "console.log('dunlin')") {
		t.Errorf("asset body = %q", js.Body)
	}

	css := e.request(client, "GET", "/assets/index-abc123.css", nil, nil)
	expectStatus(t, css, http.StatusOK)
	if ct := css.Header.Get("Content-Type"); ct != "text/css; charset=utf-8" {
		t.Errorf("css Content-Type = %q", ct)
	}
	if got := css.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("css Cache-Control = %q", got)
	}

	font := e.request(client, "GET", "/fonts/archivo-latin.woff2", nil, nil)
	expectStatus(t, font, http.StatusOK)
	if ct := font.Header.Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("font Content-Type = %q", ct)
	}
	if got := font.Header.Get("Cache-Control"); got != "public, max-age=86400" {
		t.Errorf("font Cache-Control = %q", got)
	}

	for _, path := range []string{"/theme-init.js", "/mark.svg"} {
		resp := e.request(client, "GET", path, nil, nil)
		expectStatus(t, resp, http.StatusOK)
		if got := resp.Header.Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache", path, got)
		}
	}
}

// TestEmbeddedWebUIMissingAssetsDoNotFallBack ensures a missing script or font
// is a 404, not an HTML page with a JavaScript MIME expectation.
func TestEmbeddedWebUIMissingAssetsDoNotFallBack(t *testing.T) {
	e := newWebUITestEnv(t)
	client := e.newClient()
	for _, path := range []string{"/assets/missing.js", "/fonts/missing.woff2", "/favicon.ico", "/missing.txt", "/assets/", "/fonts", "/.gitkeep"} {
		resp := e.request(client, "GET", path, nil, nil)
		expectStatus(t, resp, http.StatusNotFound)
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("GET %s Content-Type = %q, want JSON 404", path, ct)
		}
		if strings.Contains(string(resp.Body), "<div id=\"root\">") {
			t.Errorf("GET %s fell back to index.html", path)
		}
	}
}

// TestAPI404StillJSONAndNonAPI404IsHTML guards the routing boundary: unknown
// API paths stay JSON 404 (any method), /healthz is unchanged, and unknown
// non-API paths are the SPA shell.
func TestAPI404StillJSONAndNonAPI404IsHTML(t *testing.T) {
	e := newWebUITestEnv(t)
	client := e.newClient()

	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/nope"},
		{"GET", "/api/v1/agent/nope"},
		{"POST", "/api/v1/nope"},
		{"GET", "/api"},
		{"GET", "/api/"},
		{"GET", "/api/v1"},
		{"GET", "/apiary"},
	} {
		if tc.path == "/apiary" {
			continue // not under /api; asserted as HTML below
		}
		resp := e.request(client, tc.method, tc.path, nil, nil)
		expectError(t, resp, http.StatusNotFound, "not_found")
		if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("%s %s Content-Type = %q", tc.method, tc.path, ct)
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s Cache-Control = %q", tc.method, tc.path, got)
		}
	}

	// A non-API path that merely shares a prefix is a front-end route.
	prefix := e.request(client, "GET", "/apiary", nil, nil)
	expectStatus(t, prefix, http.StatusOK)
	if ct := prefix.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("GET /apiary Content-Type = %q", ct)
	}

	// /healthz is unchanged.
	health := e.request(client, "GET", "/healthz", nil, nil)
	expectStatus(t, health, http.StatusOK)
	if got := health.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /healthz Cache-Control = %q", got)
	}
	// Non-GET /healthz keeps the JSON 404 contract.
	badHealth := e.request(client, "POST", "/healthz", nil, nil)
	expectError(t, badHealth, http.StatusNotFound, "not_found")

	// Unauthenticated API calls still 401, never the SPA shell or a redirect.
	unauth := e.request(client, "GET", "/api/v1/auth/me", nil, nil)
	expectError(t, unauth, http.StatusUnauthorized, "unauthenticated")
	unauthHosts := e.request(client, "GET", "/api/v1/hosts", nil, nil)
	expectError(t, unauthHosts, http.StatusUnauthorized, "unauthenticated")
}

// TestWebUIMethodsAreRestricted checks that non-GET/HEAD front-end requests
// are rejected with a JSON 405 rather than serving HTML.
func TestWebUIMethodsAreRestricted(t *testing.T) {
	e := newWebUITestEnv(t)
	client := e.newClient()
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		resp := e.request(client, method, "/login", nil, nil)
		expectStatus(t, resp, http.StatusMethodNotAllowed)
		code, _, _ := resp.errorInfo()
		if code != "method_not_allowed" {
			t.Errorf("%s /login error code = %q", method, code)
		}
		if got := resp.Header.Get("Allow"); got != "GET, HEAD" {
			t.Errorf("%s /login Allow = %q", method, got)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s /login Content-Type = %q", method, ct)
		}
	}
}

// TestHeadAndTraversalThroughServer verifies HEAD and encoded traversal on the
// full middleware stack.
func TestHeadAndTraversalThroughServer(t *testing.T) {
	e := newWebUITestEnv(t)
	client := e.newClient()

	head := e.request(client, "HEAD", "/", nil, nil)
	expectStatus(t, head, http.StatusOK)
	if len(head.Body) != 0 {
		t.Errorf("HEAD / returned %d body bytes", len(head.Body))
	}
	if ct := head.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("HEAD / Content-Type = %q", ct)
	}
	if head.Header.Get("Content-Security-Policy") == "" {
		t.Error("HEAD / missing CSP")
	}

	// Encoded traversal is rejected by the handler (404) before any FS access.
	for _, path := range []string{"/assets/..%2f..%2fetc%2fpasswd", "/..%2fsecret"} {
		resp := e.request(client, "GET", path, nil, nil)
		if resp.Status == http.StatusOK && strings.Contains(string(resp.Body), "passwd") {
			t.Errorf("GET %s leaked a file", path)
		}
		if resp.Status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, resp.Status)
		}
	}
}

// TestBuildWithoutFrontendServesPlaceholder documents the fresh-checkout path:
// with no bundle the server still answers / and /login with an explanatory
// HTML page (not JSON 404), and the API is unaffected.
func TestBuildWithoutFrontendServesPlaceholder(t *testing.T) {
	e := newTestEnvAtWebUI(t, defaultTestConfig(t), newFakeClock(), fstest.MapFS{})
	client := e.newClient()

	for _, path := range []string{"/", "/login"} {
		resp := e.request(client, "GET", path, nil, nil)
		expectStatus(t, resp, http.StatusOK)
		if ct := resp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
		if !strings.Contains(string(resp.Body), "make build") {
			t.Errorf("GET %s placeholder body missing build hint", path)
		}
		if strings.Contains(string(resp.Body), "<div id=\"root\">") {
			t.Errorf("GET %s unexpectedly served a real SPA shell", path)
		}
	}
	// Missing assets still 404 rather than serving the placeholder.
	resp := e.request(client, "GET", "/assets/app.js", nil, nil)
	expectError(t, resp, http.StatusNotFound, "not_found")
	// The API remains JSON.
	api := e.request(client, "GET", "/api/v1/nope", nil, nil)
	expectError(t, api, http.StatusNotFound, "not_found")
}
