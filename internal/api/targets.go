package api

import (
	"encoding/json"
	"net/http"
	"time"

	"atad-project/internal/monitor"
)

// targetView is a target as GET /targets lists it, with its uptime over the
// default period, which is stated alongside.
type targetView struct {
	monitor.Target
	UptimePercent *float64 `json:"uptime_percent"`
	UptimePeriod  period   `json:"uptime_period"`
}

func (s *Server) handleCreateTarget(w http.ResponseWriter, r *http.Request) {
	var spec monitor.TargetSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		// Not JSON, or a field of the wrong type ("interval_seconds": "sixty").
		badRequest(w, "request body must be a JSON object with name, type, address, interval_seconds and timeout_seconds")
		return
	}

	spec = spec.Normalize()
	if err := spec.Validate(); err != nil {
		badRequest(w, err.Error())
		return
	}

	t, gen := s.store.AddTarget(spec)
	s.sched.Start(t, gen)
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleListTargets(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	p := period{From: now.Add(-defaultPeriod), To: now}

	targets := s.store.Targets()
	out := make([]targetView, len(targets))
	for i, t := range targets {
		checks, up, _ := s.store.Uptime(t.ID, p.From, p.To)
		out[i] = targetView{Target: t, UptimePercent: monitor.UptimePercent(up, checks), UptimePeriod: p}
	}
	writeJSON(w, http.StatusOK, out)
}
