package api

import (
	"net/http"
	"strconv"
	"time"

	"atad-project/internal/check"
	"atad-project/internal/monitor"
)

type checkResponse struct {
	Observed   monitor.State `json:"observed"`
	ResponseMs int64         `json:"response_ms"`
	State      monitor.State `json:"state"`
}

// handleCheck handles POST /targets/{id}/check: one check now, applied to the
// target's state exactly like a scheduled check would be.
func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}
	t, ok := s.store.Target(id)
	if !ok {
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}

	// The check itself runs without holding the store's lock: it can take up
	// to the target's timeout.
	res := check.Run(t)

	t, _, ok = s.store.RecordCheck(id, res, time.Now().UTC())
	if !ok { // removed by /reset while the check was running
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}

	observed := monitor.StateDown
	if res.Up {
		observed = monitor.StateUp
	}
	writeJSON(w, http.StatusOK, checkResponse{Observed: observed, ResponseMs: res.ResponseMs, State: t.State})
}
