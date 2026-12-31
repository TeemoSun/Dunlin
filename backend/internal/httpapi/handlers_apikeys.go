package httpapi

import (
	"net/http"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/auth"
)

// apiKeyActor derives the audit actor for API key management operations.
func apiKeyActor(p *auth.Principal, meta auth.Meta) apikeys.Actor {
	return apikeys.Actor{
		UserID:    p.User.ID,
		Username:  p.User.Username,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		RequestID: meta.RequestID,
	}
}

// apiKeyInput mirrors the request body of POST /api/v1/api-keys and
// PUT /api/v1/api-keys/{id}. Permissions is a map so unknown permission names
// can be rejected with a clear message.
type apiKeyInput struct {
	Name        string          `json:"name"`
	Permissions map[string]bool `json:"permissions"`
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.apiKeys.List(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in apiKeyInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	res, err := s.apiKeys.Create(r.Context(), apikeys.Input{Name: in.Name, Permissions: in.Permissions}, apiKeyActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleGetAPIKey(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	view, err := s.apiKeys.Get(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleUpdateAPIKey(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in apiKeyInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.apiKeys.Update(r.Context(), pathID(r), apikeys.Input{Name: in.Name, Permissions: in.Permissions}, apiKeyActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.apiKeys.Revoke(r.Context(), pathID(r), apiKeyActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
