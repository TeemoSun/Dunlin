package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/commands"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// --- Hosts (permission: hosts) ---

func (s *Server) handleAgentListHosts(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	list, err := s.hosts.ListHosts(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAgentCreateHost(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.Input
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.CreateHost(r.Context(), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleAgentGetHost(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	view, err := s.hosts.GetHost(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentUpdateHost(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.Input
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.UpdateHost(r.Context(), pathID(r), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentDeleteHost(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	if err := s.hosts.DeleteHost(r.Context(), pathID(r), agentHostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAgentSetHostCredential(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.CredentialInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.SetCredential(r.Context(), pathID(r), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentRemoveHostCredential(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	view, err := s.hosts.RemoveCredential(r.Context(), pathID(r), agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentSetHostProxyCredential(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.ProxyCredentialInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.SetProxyCredential(r.Context(), pathID(r), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentRemoveHostProxyCredential(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	view, err := s.hosts.RemoveProxyCredential(r.Context(), pathID(r), agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentTestHost(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	result, err := s.hosts.TestHost(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAgentListHostGroups(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	list, err := s.hosts.ListGroups(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAgentCreateHostGroup(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.GroupInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.CreateGroup(r.Context(), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleAgentUpdateHostGroup(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.GroupInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.UpdateGroup(r.Context(), pathID(r), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentDeleteHostGroup(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	if err := s.hosts.DeleteGroup(r.Context(), pathID(r), agentHostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAgentListKnownHosts(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	list, err := s.hosts.ListKnownHosts(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAgentTrustKnownHost(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in hosts.TrustInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	result, err := s.hosts.TrustKnownHost(r.Context(), in, agentHostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAgentDeleteKnownHost(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	if err := s.hosts.DeleteKnownHost(r.Context(), pathID(r), agentHostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Terminal sessions (permission: sessions; WebSocket: sessions + terminal_io) ---

func (s *Server) handleAgentListTerminalSessions(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	list, err := s.terminal.List(r.Context(), r.URL.Query().Get("state"))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAgentCreateTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in terminal.CreateInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.terminal.Create(r.Context(), in, agentTerminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleAgentGetTerminalSession(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	view, err := s.terminal.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentRenameTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in terminal.RenameInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.terminal.Rename(r.Context(), r.PathValue("id"), in.Title, agentTerminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentSuspendTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	view, err := s.terminal.Suspend(r.Context(), r.PathValue("id"), agentTerminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentResumeTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	view, err := s.terminal.Resume(r.Context(), r.PathValue("id"), agentTerminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentEndTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	view, err := s.terminal.End(r.Context(), r.PathValue("id"), agentTerminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleAgentDeleteTerminalSession(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	if err := s.terminal.Delete(r.Context(), r.PathValue("id"), agentTerminalActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAgentTerminalWS is the Agent API terminal WebSocket. Authentication is
// the API key bearer token (no cookie); the middleware has already required
// both the sessions and terminal_io permissions and rejected Origin-bearing
// requests. The terminal wire protocol is identical to the browser protocol.
func (s *Server) handleAgentTerminalWS(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	id := r.PathValue("id")
	if !isWebSocketUpgrade(r) {
		writeError(w, http.StatusBadRequest, "invalid_request", "A WebSocket upgrade request is required.")
		return
	}
	if err := s.terminal.WSReady(r.Context(), id); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	s.terminal.ServeAgentWS(w, r, id, agentTerminalActor(p, s.meta(r)))
}

// --- One-shot commands (permission: commands) ---

func (s *Server) handleAgentCommand(w http.ResponseWriter, r *http.Request, p *apikeys.Principal) {
	var in commands.Input
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	result, err := s.commands.Exec(r.Context(), in, commands.Actor{
		IP: s.clientIP(r), UserAgent: r.UserAgent(), RequestID: requestIDFrom(r.Context()),
		APIKeyID: p.KeyID, APIKeyName: p.Name,
	})
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// --- Audit log (permission: audit) ---

func (s *Server) handleAgentAuditLogs(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	s.serveAuditLogs(w, r)
}

// parseAuditFilter parses the shared audit query parameters: limit, before,
// action, outcome, since and until (RFC 3339 timestamps; since inclusive,
// until exclusive).
func parseAuditFilter(r *http.Request) (audit.Filter, int, error) {
	q := r.URL.Query()
	filter := audit.Filter{}
	effectiveLimit := audit.DefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > audit.MaxLimit {
			return filter, 0, newAPIError(http.StatusBadRequest, "validation_error",
				fmt.Sprintf("limit must be an integer between 1 and %d.", audit.MaxLimit))
		}
		filter.Limit = n
		effectiveLimit = n
	}
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return filter, 0, newAPIError(http.StatusBadRequest, "validation_error", "before must be a positive audit entry id.")
		}
		filter.BeforeID = n
	}
	if v := q.Get("action"); v != "" {
		if len(v) > 128 {
			return filter, 0, newAPIError(http.StatusBadRequest, "validation_error", "action is too long.")
		}
		filter.Action = v
	}
	if v := q.Get("outcome"); v != "" {
		if v != audit.OutcomeSuccess && v != audit.OutcomeFailure {
			return filter, 0, newAPIError(http.StatusBadRequest, "validation_error", "outcome must be success or failure.")
		}
		filter.Outcome = v
	}
	for _, param := range []struct {
		name string
		dst  *time.Time
	}{
		{"since", &filter.Since},
		{"until", &filter.Until},
	} {
		if v := q.Get(param.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return filter, 0, newAPIError(http.StatusBadRequest, "validation_error",
					param.name+" must be an RFC 3339 timestamp.")
			}
			*param.dst = t
		}
	}
	if !filter.Since.IsZero() && !filter.Until.IsZero() && !filter.Since.Before(filter.Until) {
		return filter, 0, newAPIError(http.StatusBadRequest, "validation_error", "since must be earlier than until.")
	}
	return filter, effectiveLimit, nil
}
