package api

import (
	"fmt"
	"html"
	"net/http"
	"time"

	"atad-project/internal/version"
)

// Identity shown on the index page; the marking script reads it.
const (
	studentName  = "Gherasim-Piroska Robert"
	studentGroup = "SE"
	projectLine  = "Project 7: Service Health Monitor"
)

type healthResponse struct {
	Status        string `json:"status"`
	UptimeSeconds int    `json:"uptime_seconds"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:        "ok",
		UptimeSeconds: int(time.Since(s.started).Seconds()),
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, version.Current())
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	app := html.EscapeString(version.Current().App)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8">
<title>%s</title><body>
<h1>%s</h1>
<p>%s, group %s</p>
<p>%s</p>
</body></html>`, app, app, studentName, studentGroup, projectLine)
}

// handleReset discards everything the service holds. There is no state yet;
// the target store, history and incidents will be cleared here as they arrive.
func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
