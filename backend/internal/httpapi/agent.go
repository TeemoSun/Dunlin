package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// ctxKeyAPIKey holds the authenticated API key for Agent API requests.
const ctxKeyAPIKey contextKey = ctxKeyPrincipal + 1

// apiKeyPrincipalFrom returns the API key attached by agentAuth, if any.
func apiKeyPrincipalFrom(ctx context.Context) *apikeys.Principal {
	p, _ := ctx.Value(ctxKeyAPIKey).(*apikeys.Principal)
	return p
}

type agentHandler func(http.ResponseWriter, *http.Request, *apikeys.Principal)

// agentAuth enforces the Agent API authentication and authorization rules:
//
//   - Only "Authorization: Bearer <api-key>" is accepted. Management session
//     cookies are never accepted for Agent endpoints, even together with a
//     bearer token (403 cookie_not_allowed), so the two surfaces cannot be
//     confused.
//   - Browser-originated requests are refused: any request carrying an Origin
//     header is rejected (403 origin_not_allowed). Browsers always send Origin
//     for cross-origin requests and for WebSocket handshakes; API keys are
//     meant for scripts and agents, which do not send Origin.
//   - A missing, malformed, unknown or revoked key returns 401 invalid_api_key.
//   - A valid key without the required permission returns 403
//     permission_denied with the required_permissions list in the error body.
func (s *Server) agentAuth(permission string, h agentHandler) http.HandlerFunc {
	return s.agentAuthAll([]string{permission}, h)
}

// agentAuthAll is agentAuth for an endpoint that requires several permissions
// at once (for example the terminal WebSocket: sessions + terminal_io). All
// required permissions are checked in one pass; the 403 body lists all missing
// ones.
func (s *Server) agentAuthAll(required []string, h agentHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if principalFrom(r.Context()) != nil {
			writeError(w, http.StatusForbidden, "cookie_not_allowed",
				"Agent API requests must authenticate with an API key bearer token; session cookies are not accepted.")
			return
		}
		if r.Header.Get("Origin") != "" {
			writeError(w, http.StatusForbidden, "origin_not_allowed",
				"The Agent API does not accept browser-originated requests (Origin header present).")
			return
		}
		token, ok := bearerToken(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="dunlin-agent-api"`)
			writeError(w, http.StatusUnauthorized, "invalid_api_key",
				"A valid API key is required in the Authorization: Bearer header.")
			return
		}
		if s.apiKeys == nil {
			s.writeRequestError(w, r, errors.New("httpapi: API key service is not configured"))
			return
		}
		p, err := s.apiKeys.Authenticate(r.Context(), token)
		if err != nil {
			if errors.Is(err, apikeys.ErrInvalidKey) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="dunlin-agent-api"`)
				writeError(w, http.StatusUnauthorized, "invalid_api_key",
					"The API key is invalid or has been revoked.")
				return
			}
			s.writeRequestError(w, r, err)
			return
		}
		if err := apikeys.Require(p, required...); err != nil {
			var authz *apikeys.AuthorizationError
			if errors.As(err, &authz) {
				writePermissionDenied(w, authz.Missing)
				return
			}
			s.writeRequestError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyAPIKey, p)
		h(w, r.WithContext(ctx), p)
	}
}

// bearerToken extracts the API key from "Authorization: Bearer <token>". The
// scheme is matched case-insensitively. Multiple Authorization headers or a
// non-Bearer scheme are rejected.
func bearerToken(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(strings.TrimSpace(values[0]), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	return token, true
}

// writePermissionDenied renders the 403 body for a missing API key permission.
func writePermissionDenied(w http.ResponseWriter, missing []string) {
	body := struct {
		Error struct {
			Code                string   `json:"code"`
			Message             string   `json:"message"`
			RequiredPermissions []string `json:"required_permissions"`
		} `json:"error"`
	}{}
	body.Error.Code = "permission_denied"
	body.Error.Message = "The API key does not have the required permission: " + strings.Join(missing, ", ") + "."
	body.Error.RequiredPermissions = missing
	writeJSON(w, http.StatusForbidden, body)
}

// agentHostActor builds the audit actor for an Agent host operation.
func agentHostActor(p *apikeys.Principal, meta auth.Meta) hosts.Actor {
	return hosts.Actor{
		IP: meta.IP, UserAgent: meta.UserAgent, RequestID: meta.RequestID,
		APIKeyID: p.KeyID, APIKeyName: p.Name,
	}
}

// agentTerminalActor builds the audit actor for an Agent terminal operation.
func agentTerminalActor(p *apikeys.Principal, meta auth.Meta) terminal.Actor {
	return terminal.Actor{
		IP: meta.IP, UserAgent: meta.UserAgent, RequestID: meta.RequestID,
		APIKeyID: p.KeyID, APIKeyName: p.Name,
	}
}
