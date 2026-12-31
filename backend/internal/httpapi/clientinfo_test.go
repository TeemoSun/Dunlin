package httpapi

import (
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func newTestServer(t *testing.T, mutate func(*Options)) *Server {
	t.Helper()
	opts := Options{}
	if mutate != nil {
		mutate(&opts)
	}
	s, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestNormalizeOrigin(t *testing.T) {
	cases := map[string]string{
		"https://Example.COM:443":     "https://example.com",
		"http://example.com:80":       "http://example.com",
		"http://example.com:8080":     "http://example.com:8080",
		"https://example.com:80":      "https://example.com:80",
		"http://[::1]:80":             "http://[::1]",
		"https://[::1]:8443":          "https://[::1]:8443",
		"https://example.com/path":    "https://example.com",
		"null":                        "",
		"":                            "",
		"ftp://example.com":           "",
		"not a url":                   "",
		"https://example.com/?q=x":    "https://example.com",
		"https://user:pw@example.com": "https://example.com",
	}
	for in, want := range cases {
		if got := normalizeOrigin(in); got != want {
			t.Errorf("normalizeOrigin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	s := newTestServer(t, nil)

	cases := []struct {
		name    string
		host    string
		headers map[string]string
		want    bool
	}{
		{"no origin or referer", "example.com", nil, true},
		{"same origin", "example.com", map[string]string{"Origin": "http://example.com"}, true},
		{"same origin with default port", "example.com", map[string]string{"Origin": "http://example.com:80"}, true},
		{"port mismatch", "example.com", map[string]string{"Origin": "http://example.com:8080"}, false},
		{"scheme mismatch", "example.com", map[string]string{"Origin": "https://example.com"}, false},
		{"different host", "example.com", map[string]string{"Origin": "http://evil.example"}, false},
		{"null origin", "example.com", map[string]string{"Origin": "null"}, false},
		{"referer same origin", "example.com", map[string]string{"Referer": "http://example.com/some/path"}, true},
		{"referer other origin", "example.com", map[string]string{"Referer": "http://evil.example/page"}, false},
		{"origin takes precedence over referer", "example.com", map[string]string{"Origin": "http://example.com", "Referer": "http://evil.example/"}, true},
		{"malformed referer", "example.com", map[string]string{"Referer": "::::"}, false},
		{"host with port", "example.com:8080", map[string]string{"Origin": "http://example.com:8080"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://"+c.host+"/api/v1/auth/login", nil)
			r.Host = c.host
			r.RemoteAddr = "192.0.2.10:4567"
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			if got := s.sameOrigin(r); got != c.want {
				t.Errorf("sameOrigin = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSameOriginWithTrustedProxyAndPublicURL(t *testing.T) {
	trusted := newTestServer(t, func(o *Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})

	r := httptest.NewRequest("POST", "http://example.com/x", nil)
	r.Host = "example.com"
	r.RemoteAddr = "127.0.0.1:9999"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Origin", "https://example.com")
	if !trusted.sameOrigin(r) {
		t.Error("trusted proxy X-Forwarded-Proto=https should allow https origin")
	}
	r.Header.Set("Origin", "http://example.com")
	if trusted.sameOrigin(r) {
		t.Error("http origin must not match an https forwarded request")
	}

	// The same headers from an untrusted peer must be ignored.
	r.RemoteAddr = "192.0.2.10:9999"
	r.Header.Set("Origin", "https://example.com")
	if trusted.sameOrigin(r) {
		t.Error("X-Forwarded-Proto from an untrusted peer must be ignored")
	}

	// DUNLIN_PUBLIC_URL pins the expected origin.
	pinned := newTestServer(t, func(o *Options) { o.PublicURL = "https://dunlin.example.com:443" })
	r = httptest.NewRequest("POST", "http://internal:8080/x", nil)
	r.Host = "internal:8080"
	r.RemoteAddr = "192.0.2.10:9999"
	r.Header.Set("Origin", "https://dunlin.example.com")
	if !pinned.sameOrigin(r) {
		t.Error("origin matching the pinned public URL should be allowed")
	}
	r.Header.Set("Origin", "http://internal:8080")
	if pinned.sameOrigin(r) {
		t.Error("origin differing from the pinned public URL must be rejected")
	}
}

func TestWebSocketOriginAllowed(t *testing.T) {
	s := newTestServer(t, nil)
	r := httptest.NewRequest("GET", "http://example.com/ws", nil)
	r.Host = "example.com"
	r.RemoteAddr = "192.0.2.10:4567"
	if s.WebSocketOriginAllowed(r) {
		t.Error("missing Origin must be rejected")
	}
	r.Header.Set("Origin", "http://example.com")
	if !s.WebSocketOriginAllowed(r) {
		t.Error("same-origin WebSocket handshake should be allowed")
	}
	r.Header.Set("Origin", "http://evil.example")
	if s.WebSocketOriginAllowed(r) {
		t.Error("cross-origin WebSocket handshake must be rejected")
	}
	r.Header.Set("Origin", "null")
	if s.WebSocketOriginAllowed(r) {
		t.Error("null Origin must be rejected")
	}

	trusted := newTestServer(t, func(o *Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})
	r = httptest.NewRequest("GET", "http://example.com/ws", nil)
	r.Host = "example.com"
	r.RemoteAddr = "127.0.0.1:9999"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Origin", "https://example.com")
	if !trusted.WebSocketOriginAllowed(r) {
		t.Error("trusted https WebSocket origin should be allowed")
	}
}

func TestClientIP(t *testing.T) {
	noProxy := newTestServer(t, nil)
	trusted := newTestServer(t, func(o *Options) {
		o.TrustedProxies = []netip.Prefix{
			netip.MustParsePrefix("127.0.0.0/8"),
			netip.MustParsePrefix("10.0.0.0/8"),
		}
	})

	cases := []struct {
		name       string
		server     *Server
		remoteAddr string
		xff        []string
		want       string
	}{
		{"untrusted peer ignores XFF", noProxy, "192.0.2.10:1234", []string{"203.0.113.9"}, "192.0.2.10"},
		{"no XFF uses peer", trusted, "127.0.0.1:1234", nil, "127.0.0.1"},
		{"single forwarded address", trusted, "127.0.0.1:1234", []string{"203.0.113.9"}, "203.0.113.9"},
		{"rightmost untrusted address wins", trusted, "127.0.0.1:1234", []string{"198.51.100.7, 203.0.113.9"}, "203.0.113.9"},
		{"trusted hops on the right are skipped", trusted, "127.0.0.1:1234", []string{"203.0.113.9, 127.0.0.1"}, "203.0.113.9"},
		{"multiple XFF headers are joined", trusted, "127.0.0.1:1234", []string{"198.51.100.7", "203.0.113.9"}, "203.0.113.9"},
		{"address with port is accepted", trusted, "127.0.0.1:1234", []string{"203.0.113.9:5555"}, "203.0.113.9"},
		{"invalid XFF falls back to peer", trusted, "127.0.0.1:1234", []string{"not-an-ip"}, "127.0.0.1"},
		{"trusted peer itself if no chain", trusted, "10.1.2.3:80", nil, "10.1.2.3"},
		{"ipv6 peer", trusted, "[2001:db8::1]:443", nil, "2001:db8::1"},
		{"ipv6 forwarded", trusted, "127.0.0.1:1234", []string{"2001:db8::5"}, "2001:db8::5"},
		{"unparsable peer", trusted, "garbage", nil, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://example.com/", nil)
			r.RemoteAddr = c.remoteAddr
			for _, v := range c.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := c.server.clientIP(r); got != c.want {
				t.Errorf("clientIP = %q, want %q", got, c.want)
			}
		})
	}
}

func TestSchemeAndSecureCookie(t *testing.T) {
	auto := newTestServer(t, nil)
	trusted := newTestServer(t, func(o *Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})

	r := httptest.NewRequest("GET", "http://example.com/", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	if got := auto.scheme(r); got != "http" {
		t.Errorf("plain request scheme = %q", got)
	}
	if auto.secureCookie(r) {
		t.Error("plain http request must not get a Secure cookie in auto mode")
	}
	r.TLS = &tls.ConnectionState{}
	if got := auto.scheme(r); got != "https" {
		t.Errorf("TLS request scheme = %q", got)
	}
	if !auto.secureCookie(r) {
		t.Error("TLS request must get a Secure cookie in auto mode")
	}
	r.TLS = nil
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-Proto", "https")
	if got := trusted.scheme(r); got != "https" {
		t.Errorf("trusted forwarded scheme = %q", got)
	}
	if !trusted.secureCookie(r) {
		t.Error("trusted X-Forwarded-Proto=https must yield a Secure cookie in auto mode")
	}
	r.Header.Set("X-Forwarded-Proto", "https, http")
	if got := trusted.scheme(r); got != "https" {
		t.Errorf("multi-valued X-Forwarded-Proto scheme = %q", got)
	}
	r.RemoteAddr = "192.0.2.10:1234"
	if got := trusted.scheme(r); got != "http" {
		t.Errorf("untrusted peer X-Forwarded-Proto must be ignored, got %q", got)
	}

	// Explicit overrides.
	always := newTestServer(t, func(o *Options) { o.CookieSecure = "true" })
	r = httptest.NewRequest("GET", "http://example.com/", nil)
	if !always.secureCookie(r) {
		t.Error("CookieSecure=true must always set Secure")
	}
	never := newTestServer(t, func(o *Options) { o.CookieSecure = "false" })
	r.TLS = &tls.ConnectionState{}
	if never.secureCookie(r) {
		t.Error("CookieSecure=false must never set Secure")
	}

	// DUNLIN_PUBLIC_URL decides the scheme.
	pinned := newTestServer(t, func(o *Options) { o.PublicURL = "https://dunlin.example.com" })
	r = httptest.NewRequest("GET", "http://example.com/", nil)
	if got := pinned.scheme(r); got != "https" {
		t.Errorf("pinned public URL scheme = %q", got)
	}
	if !pinned.secureCookie(r) {
		t.Error("pinned https public URL must yield a Secure cookie")
	}
}

func TestNewRejectsInvalidOptions(t *testing.T) {
	if _, err := New(Options{CookieSecure: "sometimes"}); err == nil {
		t.Error("expected error for invalid CookieSecure")
	}
	if _, err := New(Options{PublicURL: "ftp://example.com"}); err == nil {
		t.Error("expected error for invalid PublicURL")
	}
}
