package httpapi

import (
	"net/http"
	"strings"

	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// terminalActor derives the audit actor for terminal session operations.
func terminalActor(p *auth.Principal, meta auth.Meta) terminal.Actor {
	return terminal.Actor{
		UserID:    p.User.ID,
		Username:  p.User.Username,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		RequestID: meta.RequestID,
	}
}

func (s *Server) handleListTerminalSessions(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.terminal.List(r.Context(), r.URL.Query().Get("state"))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in terminal.CreateInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.terminal.Create(r.Context(), in, terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// handleCreateQuickTerminalSession starts a terminal session for an unsaved
// target. It reuses the same Manager and the same unified quick-connect path
// (hosts.DialQuick) as POST /ssh/test: nothing about the target or its
// credentials is persisted, and the session row has host_id NULL.
func (s *Server) handleCreateQuickTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in terminal.QuickCreateInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.terminal.CreateQuick(r.Context(), in, terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleGetTerminalSession(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	view, err := s.terminal.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRenameTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in terminal.RenameInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.terminal.Rename(r.Context(), r.PathValue("id"), in.Title, terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleSuspendTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.terminal.Suspend(r.Context(), r.PathValue("id"), terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleResumeTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.terminal.Resume(r.Context(), r.PathValue("id"), terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleEndTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.terminal.End(r.Context(), r.PathValue("id"), terminalActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleDeleteTerminalSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.terminal.Delete(r.Context(), r.PathValue("id"), terminalActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// isWebSocketUpgrade reports whether the request looks like a WebSocket
// handshake. The actual protocol validation happens in the WebSocket library.
func isWebSocketUpgrade(r *http.Request) bool {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	for _, part := range strings.Split(r.Header.Get("Connection"), ",") {
		if strings.EqualFold(strings.TrimSpace(part), "upgrade") {
			return true
		}
	}
	return false
}

// handleTerminalWS upgrades a request to the terminal WebSocket.
//
// Security: authentication is the HttpOnly session cookie (resolved by the
// session middleware and requireAuth); the Origin header must match the
// deployment origin (WebSocketOriginAllowed). No CSRF token is used because
// the WebSocket handshake is a safe GET and the Origin check prevents
// cross-site WebSocket hijacking.
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	if !s.WebSocketOriginAllowed(r) {
		writeError(w, http.StatusForbidden, "origin_not_allowed", "Cross-origin WebSocket connections are not allowed.")
		return
	}
	if !isWebSocketUpgrade(r) {
		writeError(w, http.StatusBadRequest, "invalid_request", "A WebSocket upgrade request is required.")
		return
	}
	if err := s.terminal.WSReady(r.Context(), id); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	s.terminal.ServeWS(w, r, id, terminalActor(p, s.meta(r)))
}
