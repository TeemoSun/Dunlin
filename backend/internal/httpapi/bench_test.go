package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

func BenchmarkWriteJSONHostList(b *testing.B) {
	// A typical authenticated list response: 20 hosts with optional fields.
	list := make([]hosts.HostView, 20)
	for i := range list {
		list[i] = hosts.HostView{
			ID: int64(i + 1), Name: "prod-web-01", Address: "192.0.2.10", Port: 22,
			Username: "deploy", Term: "xterm-256color", Color: "#2f6f6a", Icon: "server",
			SortOrder: i, AuthType: "password",
		}
	}
	body := struct {
		Hosts []hosts.HostView `json:"hosts"`
	}{Hosts: list}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		writeJSON(rec, http.StatusOK, body)
		if rec.Body.Len() == 0 {
			b.Fatal("empty response")
		}
	}
}

func BenchmarkWriteJSONTerminalView(b *testing.B) {
	view := terminal.SessionView{
		ID: "0123456789abcdef0123456789abcdef", Title: "build logs", HostName: "prod-web-01",
		Address: "192.0.2.10", Port: 22, Username: "deploy", Term: "xterm-256color",
		Cols: 120, Rows: 40, State: terminal.StateRunning, Attached: true,
		WSURL: "/api/v1/terminal/sessions/0123456789abcdef0123456789abcdef/ws",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(view); err != nil {
			b.Fatalf("marshal session view: %v", err)
		}
	}
}

func BenchmarkWriteJSONMonitoringHistory(b *testing.B) {
	// 1440 points of a 24h range, the default max-points response.
	points := make([]monitoring.Point, 1440)
	for i := range points {
		points[i] = monitoring.Point{Ts: time.Unix(int64(i)*60, 0).UTC(), SampleCount: 20}
	}
	result := monitoring.HistoryResult{Points: points}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		writeJSON(rec, http.StatusOK, result)
	}
}

func BenchmarkDecodeJSONHostInput(b *testing.B) {
	payload := []byte(`{"name":"prod-web-01","address":"192.0.2.10","port":22,"username":"deploy",` +
		`"term":"xterm-256color","env":{"LANG":"C.UTF-8"},"group_id":null,"sort_order":3,` +
		`"color":"#2f6f6a","icon":"server","notes":"","auth_type":"password","jump_host_id":null,` +
		`"proxy_type":"none","proxy_host":"","proxy_port":0,"proxy_username":""}`)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst hosts.Input
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hosts", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if err := decodeJSON(rec, req, &dst); err != nil {
			b.Fatalf("decodeJSON: %v", err)
		}
	}
}

func BenchmarkDecodeJSONError(b *testing.B) {
	// Malformed input is the error path of every JSON endpoint.
	payload := []byte(`{"name":"x","unknown":true}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst hosts.Input
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hosts", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if err := decodeJSON(rec, req, &dst); err == nil {
			b.Fatal("unknown field accepted")
		}
	}
}

func BenchmarkNormalizeOrigin(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := normalizeOrigin("HTTPS://Dunlin.Example.com:443/"); got != "https://dunlin.example.com" {
			b.Fatalf("normalizeOrigin = %q", got)
		}
	}
}

func benchmarkServer(b *testing.B) *Server {
	b.Helper()
	opts := Options{
		PublicURL:      "https://dunlin.example.com",
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		CookieSecure:   "auto",
	}
	// Build the server without running routes' handlers: benchmarks below call
	// the helpers directly instead of serving real requests.
	return &Server{publicURL: normalizeOrigin(opts.PublicURL), trustedProxies: opts.TrustedProxies, cookieSecure: opts.CookieSecure}
}

func BenchmarkSameOrigin(b *testing.B) {
	s := benchmarkServer(b)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hosts", nil)
	req.Header.Set("Origin", "https://dunlin.example.com")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !s.sameOrigin(req) {
			b.Fatal("same-origin rejected")
		}
	}
}

func BenchmarkClientIP(b *testing.B) {
	s := benchmarkServer(b)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.7, 127.0.0.1")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := s.clientIP(req); got != "198.51.100.7" {
			b.Fatalf("clientIP = %q", got)
		}
	}
}

func BenchmarkWebSocketOriginAllowed(b *testing.B) {
	s := benchmarkServer(b)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/terminal/sessions/x/ws", nil)
	req.Header.Set("Origin", "https://dunlin.example.com")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !s.WebSocketOriginAllowed(req) {
			b.Fatal("origin rejected")
		}
	}
}

func BenchmarkNewRequestID(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if id := newRequestID(); len(id) != 32 {
			b.Fatalf("request id length = %d", len(id))
		}
	}
}

func BenchmarkRequirePermission(b *testing.B) {
	p := &apikeys.Principal{Permissions: apikeys.PermissionSet{
		Hosts: true, Sessions: true, TerminalIO: true, Commands: true, SFTP: true, Metrics: true, Audit: true,
	}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := apikeys.Require(p, apikeys.PermSFTP); err != nil {
			b.Fatalf("Require: %v", err)
		}
	}
}

func BenchmarkRequestIDMiddleware(b *testing.B) {
	s := &Server{}
	h := s.requestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("X-Request-ID") == "" {
			b.Fatal("missing request id header")
		}
	}
}
