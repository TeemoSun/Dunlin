package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// parseIP parses an IP address, optionally with a port. IPv4-mapped IPv6
// addresses are unmapped and zones are dropped so prefix matching behaves
// predictably.
func parseIP(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap().WithZone(""), true
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap().WithZone(""), true
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// clientIP returns the client address used for rate limiting, session
// metadata and audit records.
//
// Without configured trusted proxies the TCP peer address is authoritative and
// X-Forwarded-For is ignored. With trusted proxies, X-Forwarded-For is walked
// from right to left and the first address that is not itself a trusted proxy
// is the client. This ignores client-supplied entries to the left of the
// proxy chain.
func (s *Server) clientIP(r *http.Request) string {
	peer, ok := parseIP(r.RemoteAddr)
	if !ok {
		return "unknown"
	}
	if len(s.trustedProxies) == 0 || !s.isTrustedProxy(peer) {
		return peer.String()
	}
	var chain []netip.Addr
	for _, header := range r.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(header, ",") {
			if addr, ok := parseIP(part); ok {
				chain = append(chain, addr)
			}
		}
	}
	client := peer
	for i := len(chain) - 1; i >= 0; i-- {
		client = chain[i]
		if !s.isTrustedProxy(chain[i]) {
			break
		}
	}
	return client.String()
}

// scheme returns the browser-facing scheme. DUNLIN_PUBLIC_URL wins; otherwise
// TLS, or X-Forwarded-Proto when the TCP peer is a trusted proxy.
func (s *Server) scheme(r *http.Request) string {
	if s.publicURL != "" {
		return s.publicScheme
	}
	if r.TLS != nil {
		return "https"
	}
	if peer, ok := parseIP(r.RemoteAddr); ok && s.isTrustedProxy(peer) {
		if xfp := r.Header.Get("X-Forwarded-Proto"); xfp != "" {
			first := strings.ToLower(strings.TrimSpace(strings.Split(xfp, ",")[0]))
			if first == "https" || first == "http" {
				return first
			}
		}
	}
	return "http"
}

// secureCookie reports whether the session cookie should carry the Secure
// attribute.
func (s *Server) secureCookie(r *http.Request) bool {
	switch s.cookieSecure {
	case "true":
		return true
	case "false":
		return false
	default:
		return s.scheme(r) == "https"
	}
}

// normalizeOrigin canonicalizes an origin (scheme://host[:port]) for
// comparison. It returns "" for "null", malformed values and non-http(s)
// schemes.
func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "null") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if host == "" {
		return ""
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		if (scheme == "http" && p == "80") || (scheme == "https" && p == "443") {
			if strings.Contains(h, ":") {
				host = "[" + h + "]"
			} else {
				host = h
			}
		}
	}
	return scheme + "://" + host
}

// allowedOrigin returns the origin this deployment expects browsers to use.
func (s *Server) allowedOrigin(r *http.Request) string {
	if s.publicURL != "" {
		return s.publicURL
	}
	if r.Host == "" {
		return ""
	}
	return normalizeOrigin(s.scheme(r) + "://" + r.Host)
}

// requestOrigin extracts the request's claimed origin from Origin, falling
// back to the origin of Referer. present is false when neither header is sent.
func requestOrigin(r *http.Request) (origin string, present bool) {
	if origin := r.Header.Get("Origin"); origin != "" {
		return origin, true
	}
	if referer := r.Header.Get("Referer"); referer != "" {
		u, err := url.Parse(referer)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return "", true
		}
		return u.Scheme + "://" + u.Host, true
	}
	return "", false
}

// sameOrigin reports whether an unsafe request may proceed: requests with no
// Origin/Referer (non-browser clients) pass; when one is present it must match
// the deployment's origin.
func (s *Server) sameOrigin(r *http.Request) bool {
	origin, present := requestOrigin(r)
	if !present {
		return true
	}
	allowed := s.allowedOrigin(r)
	if allowed == "" {
		return false
	}
	return normalizeOrigin(origin) == allowed
}

// WebSocketOriginAllowed reports whether a WebSocket upgrade request carries
// an Origin header matching this deployment's origin.
//
// Browsers always send Origin for WebSocket handshakes, so a missing Origin is
// rejected. Future WebSocket handlers must call this before upgrading when the
// connection is authenticated by the session cookie. (Non-browser clients that
// authenticate with API keys in a later milestone are not susceptible to
// cross-site WebSocket hijacking and need not send Origin.)
func (s *Server) WebSocketOriginAllowed(r *http.Request) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		return false
	}
	allowed := s.allowedOrigin(r)
	if allowed == "" {
		return false
	}
	return normalizeOrigin(raw) == allowed
}
