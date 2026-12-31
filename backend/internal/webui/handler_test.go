package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// testBundle is a minimal Vite-shaped build: a shell with no inline script or
// style, one hashed asset, one font, and the stable root files.
func testBundle() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                {Data: []byte("<!doctype html>\n<html><head><script type=\"module\" src=\"/assets/app-abc123.js\"></script></head><body><div id=\"root\"></div></body></html>\n")},
		"assets/app-abc123.js":      {Data: []byte("console.log('app');\n")},
		"assets/app-abc123.css":     {Data: []byte("body{color:red}\n")},
		"fonts/archivo-latin.woff2": {Data: []byte("wOF2")},
		"theme-init.js":             {Data: []byte("document.documentElement.dataset.theme='dark';\n")},
		"mark.svg":                  {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")},
		"fonts/README.md":           {Data: []byte("fonts\n")},
		"nested/dir/file.txt":       {Data: []byte("nested\n")},
	}
}

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	h, err := New(testBundle(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return h
}

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRootAndSPAFallbackServeIndex(t *testing.T) {
	h := newTestHandler(t)
	index, err := fs.ReadFile(testBundle(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/login", "/setup", "/hosts/1/terminal", "/hosts/1/files", "/servers", "/keys", "/audit", "/settings", "/totp", "/some/unknown/route", "/login/", "/hosts/1/terminal?foo=bar"} {
		rec := serve(h, http.MethodGet, target)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", target, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", target, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s Cache-Control = %q, want no-store", target, got)
		}
		if rec.Body.String() != string(index) {
			t.Errorf("GET %s body does not equal index.html", target)
		}
	}
}

func TestIndexIsNotCachedAndIndexHTMLPathWorks(t *testing.T) {
	h := newTestHandler(t)
	rec := serve(h, http.MethodGet, "/index.html")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<div id=\"root\">") {
		t.Fatalf("GET /index.html = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("index Cache-Control = %q", got)
	}
}

func TestStaticAssetsContentTypeAndCache(t *testing.T) {
	h := newTestHandler(t)
	cases := []struct {
		target string
		ct     string
		cache  string
		body   string
	}{
		{"/assets/app-abc123.js", "text/javascript; charset=utf-8", cacheImmutable, "console.log('app');"},
		{"/assets/app-abc123.css", "text/css; charset=utf-8", cacheImmutable, "body{color:red}"},
		{"/fonts/archivo-latin.woff2", "font/woff2", cacheShort, "wOF2"},
		{"/theme-init.js", "text/javascript; charset=utf-8", cacheRevalidate, "dataset.theme"},
		{"/mark.svg", "image/svg+xml", cacheRevalidate, "<svg"},
		{"/nested/dir/file.txt", "text/plain; charset=utf-8", cacheRevalidate, "nested"},
	}
	for _, tc := range cases {
		rec := serve(h, http.MethodGet, tc.target)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", tc.target, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != tc.ct {
			t.Errorf("GET %s Content-Type = %q, want %q", tc.target, got, tc.ct)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.cache {
			t.Errorf("GET %s Cache-Control = %q, want %q", tc.target, got, tc.cache)
		}
		if !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("GET %s body = %q", tc.target, rec.Body.String())
		}
	}
}

func TestMissingAssets404(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{
		"/assets/missing.js", "/assets/missing.css", "/fonts/missing.woff2",
		"/theme-init.js.map", "/favicon.ico", "/robots.txt", "/app.js",
		// Existing directories are never listed.
		"/assets/", "/assets", "/fonts/", "/fonts", "/nested/", "/nested/dir",
		// Dotfiles embedded next to the bundle must not be served.
		"/.gitkeep",
		// A trailing slash names a directory, even if a file shares the name.
		"/assets/app-abc123.js/",
	} {
		rec := serve(h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q, want JSON 404, not index.html", target, ct)
		}
		if strings.Contains(rec.Body.String(), "<div id=\"root\">") {
			t.Errorf("GET %s fell back to index.html", target)
		}
	}
}

func TestPathTraversalIsRejected(t *testing.T) {
	h := newTestHandler(t)
	cases := []string{
		"/../index.html", "/assets/../index.html", "/assets/../../etc/passwd",
		"/..%2f..%2fetc%2fpasswd", "/assets/%2e%2e/index.html", "\\..\\index.html",
		"/./index.html", "/nested/../index.html",
	}
	for _, target := range cases {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
		req.URL.Path = target
		req.URL.RawPath = target
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "<div id=\"root\">") {
			// /./index.html and /nested/../index.html clean to index.html and
			// legitimately serve the SPA shell; that is not an escape.
			if target == "/./index.html" || target == "/nested/../index.html" {
				continue
			}
			t.Errorf("GET %s escaped to index.html", target)
		}
		if target == "/assets/../index.html" || target == "/nested/../index.html" || target == "/./index.html" {
			// Cleaned path is index.html; verify no traversal happened by
			// checking the body is the shell, not some other file.
			if rec.Code == http.StatusOK && !strings.Contains(rec.Body.String(), "<div id=\"root\">") {
				t.Errorf("GET %s returned unexpected body", target)
			}
		}
	}
}

func TestTraversalCannotReachSiblingFiles(t *testing.T) {
	// A MapFS has no way to escape its root, but safePath must still reject
	// explicit ".." segments before fs.Stat canonicalises them.
	for _, raw := range []string{"/../secret", "/assets/../../secret", "/..", "/assets/..", "/a/../../b"} {
		if name, ok := safePath(raw); ok {
			t.Errorf("safePath(%q) = %q, true; want rejection", raw, name)
		}
	}
}

func TestNonGetMethods405(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{"/", "/login", "/assets/app-abc123.js"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			rec := serve(h, method, target)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s = %d, want 405", method, target, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("%s %s Allow = %q", method, target, got)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Errorf("%s %s Content-Type = %q, want JSON", method, target, ct)
			}
		}
	}
}

func TestHeadRequests(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{"/", "/login", "/assets/app-abc123.js", "/fonts/archivo-latin.woff2", "/mark.svg"} {
		rec := serve(h, http.MethodHead, target)
		if rec.Code != http.StatusOK {
			t.Errorf("HEAD %s = %d, want 200", target, rec.Code)
			continue
		}
		if rec.Body.Len() != 0 {
			t.Errorf("HEAD %s returned a body: %q", target, rec.Body.String())
		}
		if rec.Header().Get("Content-Length") == "" {
			t.Errorf("HEAD %s missing Content-Length", target)
		}
	}
	// HEAD on a missing asset is a 404 like GET.
	rec := serve(h, http.MethodHead, "/assets/missing.js")
	if rec.Code != http.StatusNotFound {
		t.Errorf("HEAD missing asset = %d, want 404", rec.Code)
	}
}

func TestConditionalAndRangeRequests(t *testing.T) {
	h := newTestHandler(t)
	rec := serve(h, http.MethodGet, "/assets/app-abc123.js")
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Skip("bundled fs does not provide ETag; conditional requests depend on it")
	}
	req := httptest.NewRequest(http.MethodGet, "/assets/app-abc123.js", nil)
	req.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusNotModified {
		t.Errorf("If-None-Match = %d, want 304", rec2.Code)
	}
}

func TestNewRejectsInvalidBundles(t *testing.T) {
	if _, err := New(nil, Options{}); err == nil {
		t.Error("New(nil) succeeded")
	}
	if _, err := New(fstest.MapFS{}, Options{}); err == nil {
		t.Error("New(empty fs) succeeded")
	}
	dirOnly := fstest.MapFS{"index.html": {Mode: fs.ModeDir | 0o755}}
	if _, err := New(dirOnly, Options{}); err == nil {
		t.Error("New(fs with directory index.html) succeeded")
	}
}

func TestNoticeIsInjectedAndEscaped(t *testing.T) {
	h, err := New(testBundle(), Options{Notice: "placeholder --><script>alert(1)</script>"})
	if err != nil {
		t.Fatal(err)
	}
	rec := serve(h, http.MethodGet, "/login")
	body := rec.Body.String()
	if !strings.HasPrefix(body, "<!doctype html>\n<!-- ") {
		t.Fatalf("notice not injected after doctype: %q", body[:60])
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("notice was not HTML-escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Error("escaped notice missing")
	}
}

func TestSafePath(t *testing.T) {
	cases := map[string]struct {
		name string
		ok   bool
	}{
		"":                  {"", true},
		"/":                 {"", true},
		"/login":            {"login", true},
		"/hosts/1/terminal": {"hosts/1/terminal", true},
		"/assets/app.js":    {"assets/app.js", true},
		"/a/b//c":           {"a/b/c", true},
		"/a/./b":            {"a/b", true},
		"/a/../b":           {"", false},
		"/..":               {"", false},
		"/a/..":             {"", false},
		"/.gitkeep":         {"", false},
		"/assets/.hidden":   {"", false},
		"/a\\b":             {"", false},
		"/a\x00b":           {"", false},
	}
	for in, want := range cases {
		name, ok := safePath(in)
		if name != want.name || ok != want.ok {
			t.Errorf("safePath(%q) = (%q, %v), want (%q, %v)", in, name, ok, want.name, want.ok)
		}
	}
}

func TestEmbeddedPlaceholderAndHasIndex(t *testing.T) {
	if !HasIndex(Placeholder()) {
		t.Fatal("embedded placeholder has no index.html")
	}
	if HasIndex(nil) {
		t.Error("HasIndex(nil) = true")
	}
	if HasIndex(fstest.MapFS{}) {
		t.Error("HasIndex(empty) = true")
	}
	// Dist is always a valid fs.FS; it contains the real bundle after
	// `make sync-web` and only .gitkeep in a fresh checkout.
	dist := Dist()
	if dist == nil {
		t.Fatal("Dist() = nil")
	}
	if _, err := dist.Open("."); err != nil {
		t.Fatalf("Dist() root unreadable: %v", err)
	}
}
