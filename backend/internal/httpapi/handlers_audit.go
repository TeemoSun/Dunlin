package httpapi

import (
	"net/http"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/auth"
)

// handleAuditLogs returns audit entries newest first.
//
// Query parameters: limit (1..200, default 50), before (entry id cursor),
// action (exact action name), outcome (success|failure), since and until
// (RFC 3339 timestamps; since inclusive, until exclusive).
func (s *Server) handleAuditLogs(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.serveAuditLogs(w, r)
}

// serveAuditLogs implements the shared audit query for the Web management API
// and the Agent API (same parameters and response shape).
func (s *Server) serveAuditLogs(w http.ResponseWriter, r *http.Request) {
	filter, effectiveLimit, err := parseAuditFilter(r)
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entries, err := s.audit.Query(r.Context(), filter)
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	var nextBefore *int64
	if len(entries) == effectiveLimit {
		id := entries[len(entries)-1].ID
		nextBefore = &id
	}
	writeJSON(w, http.StatusOK, struct {
		Items      []audit.Entry `json:"items"`
		NextBefore *int64        `json:"next_before"`
	}{
		Items:      entries,
		NextBefore: nextBefore,
	})
}
