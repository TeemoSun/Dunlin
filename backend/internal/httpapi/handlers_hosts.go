package httpapi

import (
	"net/http"
	"strconv"

	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/hosts"
)

// hostActor derives the audit actor for host operations from the authenticated
// principal and request metadata.
func hostActor(p *auth.Principal, meta auth.Meta) hosts.Actor {
	return hosts.Actor{
		UserID:    p.User.ID,
		Username:  p.User.Username,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		RequestID: meta.RequestID,
	}
}

// pathID extracts the {id} path segment. Invalid ids become 0, which the
// services treat as "not found".
func pathID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		return 0
	}
	return id
}

func (s *Server) handleListHosts(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.hosts.ListHosts(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateHost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.Input
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.CreateHost(r.Context(), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleGetHost(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	view, err := s.hosts.GetHost(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleUpdateHost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.Input
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.UpdateHost(r.Context(), pathID(r), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.hosts.DeleteHost(r.Context(), pathID(r), hostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetHostCredential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.CredentialInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.SetCredential(r.Context(), pathID(r), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRemoveHostCredential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.hosts.RemoveCredential(r.Context(), pathID(r), hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleSetHostProxyCredential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.ProxyCredentialInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.SetProxyCredential(r.Context(), pathID(r), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRemoveHostProxyCredential(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	view, err := s.hosts.RemoveProxyCredential(r.Context(), pathID(r), hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleTestHost(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	result, err := s.hosts.TestHost(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleTestQuickConnection(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	var in hosts.QuickInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	result, err := s.hosts.TestQuick(r.Context(), in)
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListHostGroups(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.hosts.ListGroups(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateHostGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.GroupInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.CreateGroup(r.Context(), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) handleUpdateHostGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.GroupInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	view, err := s.hosts.UpdateGroup(r.Context(), pathID(r), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleDeleteHostGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.hosts.DeleteGroup(r.Context(), pathID(r), hostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListKnownHosts(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	list, err := s.hosts.ListKnownHosts(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleTrustKnownHost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in hosts.TrustInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	result, err := s.hosts.TrustKnownHost(r.Context(), in, hostActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleDeleteKnownHost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.hosts.DeleteKnownHost(r.Context(), pathID(r), hostActor(p, s.meta(r))); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
