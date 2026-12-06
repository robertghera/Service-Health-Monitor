package api

import "net/http"

// handleIncidents handles GET /incidents: newest first, ties by ascending id.
func (s *Server) handleIncidents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Incidents())
}
