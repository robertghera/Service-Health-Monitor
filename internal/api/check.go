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

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}
	// Read before Target, so a reset in between makes gen stale, not t.
	gen := s.store.Generation()
	t, ok := s.store.Target(id)
	if !ok {
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}

	// Outside the store lock: it can take up to the timeout.
	res := check.Run(t)

	t, _, ok = s.store.RecordCheck(id, gen, res, time.Now().UTC())
	if !ok { // removed by /reset meanwhile
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}

	observed := monitor.StateDown
	if res.Up {
		observed = monitor.StateUp
	}
	writeJSON(w, http.StatusOK, checkResponse{Observed: observed, ResponseMs: res.ResponseMs, State: t.State})
}
