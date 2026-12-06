package api

import (
	"encoding/json"
	"net/http"

	"atad-project/internal/monitor"
)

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
	writeJSON(w, http.StatusOK, s.store.Targets())
}
