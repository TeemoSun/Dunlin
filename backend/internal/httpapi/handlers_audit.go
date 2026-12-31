package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/auth"
)

// handleAuditLogs returns audit entries newest first.
//
// Query parameters: limit (1..200, default 50), before (entry id cursor),
// action (exact action name) and outcome (success|failure).
func (s *Server) handleAuditLogs(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	q := r.URL.Query()
	filter := audit.Filter{}

	effectiveLimit := audit.DefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > audit.MaxLimit {
			writeError(w, http.StatusBadRequest, "validation_error",
				fmt.Sprintf("limit must be an integer between 1 and %d.", audit.MaxLimit))
			return
		}
		filter.Limit = n
		effectiveLimit = n
	}
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "validation_error", "before must be a positive audit entry id.")
			return
		}
		filter.BeforeID = n
	}
	if v := q.Get("action"); v != "" {
		if len(v) > 128 {
			writeError(w, http.StatusBadRequest, "validation_error", "action is too long.")
			return
		}
		filter.Action = v
	}
	if v := q.Get("outcome"); v != "" {
		if v != audit.OutcomeSuccess && v != audit.OutcomeFailure {
			writeError(w, http.StatusBadRequest, "validation_error", "outcome must be success or failure.")
			return
		}
		filter.Outcome = v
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
