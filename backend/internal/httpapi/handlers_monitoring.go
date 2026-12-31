package httpapi

import (
	"net/http"
	"strconv"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
)

// Monitoring read endpoints. They are authenticated with the normal session
// cookie (GET, so no CSRF token) and are deliberately NOT audited: a monitor
// page polls history/snapshot endpoints frequently and audit rows for reads
// would drown out real changes. See API.md 5D.

// handleMonitoringStatus lists the collection status of every saved host.
func (s *Server) handleMonitoringStatus(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.serveMonitoringStatus(w, r)
}

func (s *Server) handleAgentMonitoringStatus(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	s.serveMonitoringStatus(w, r)
}

func (s *Server) serveMonitoringStatus(w http.ResponseWriter, r *http.Request) {
	if s.monitoring == nil {
		writeError(w, http.StatusServiceUnavailable, "monitoring_unavailable", "Monitoring is not available.")
		return
	}
	list, err := s.monitoring.Status(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleMonitoringHistory returns downsampled time series for one host.
//
// Query parameters: range (or from/to), bucket ("auto" or seconds), max_points.
func (s *Server) handleMonitoringHistory(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.serveMonitoringHistory(w, r)
}

func (s *Server) handleAgentMonitoringHistory(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	s.serveMonitoringHistory(w, r)
}

func (s *Server) serveMonitoringHistory(w http.ResponseWriter, r *http.Request) {
	if s.monitoring == nil {
		writeError(w, http.StatusServiceUnavailable, "monitoring_unavailable", "Monitoring is not available.")
		return
	}
	q := r.URL.Query()
	params := monitoring.HistoryParams{
		From:   q.Get("from"),
		To:     q.Get("to"),
		Range:  q.Get("range"),
		Bucket: q.Get("bucket"),
	}
	if v := q.Get("max_points"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > monitoring.MaxPointsLimit {
			writeError(w, http.StatusBadRequest, "validation_error",
				"max_points must be an integer between 1 and "+strconv.Itoa(monitoring.MaxPointsLimit)+".")
			return
		}
		params.MaxPoints = n
	}
	result, err := s.monitoring.History(r.Context(), pathID(r), params)
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// handleMonitoringLatest returns the current readings and collection state of
// one host.
func (s *Server) handleMonitoringLatest(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.serveMonitoringLatest(w, r)
}

func (s *Server) handleAgentMonitoringLatest(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	s.serveMonitoringLatest(w, r)
}

func (s *Server) serveMonitoringLatest(w http.ResponseWriter, r *http.Request) {
	if s.monitoring == nil {
		writeError(w, http.StatusServiceUnavailable, "monitoring_unavailable", "Monitoring is not available.")
		return
	}
	snapshot, err := s.monitoring.Latest(r.Context(), pathID(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

// handleMonitoringProcesses returns the Top-N process snapshot of the latest
// sample (default) or of a specific sample time (?at=RFC3339).
func (s *Server) handleMonitoringProcesses(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	s.serveMonitoringProcesses(w, r)
}

func (s *Server) handleAgentMonitoringProcesses(w http.ResponseWriter, r *http.Request, _ *apikeys.Principal) {
	s.serveMonitoringProcesses(w, r)
}

func (s *Server) serveMonitoringProcesses(w http.ResponseWriter, r *http.Request) {
	if s.monitoring == nil {
		writeError(w, http.StatusServiceUnavailable, "monitoring_unavailable", "Monitoring is not available.")
		return
	}
	ts, procs, err := s.monitoring.Processes(r.Context(), pathID(r), r.URL.Query().Get("at"))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	var tsValue any
	if !ts.IsZero() {
		tsValue = ts
	}
	writeJSON(w, http.StatusOK, struct {
		Timestamp any                      `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}{
		Timestamp: tsValue,
		Processes: procs,
	})
}
