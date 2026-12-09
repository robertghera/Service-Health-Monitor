// Package api is the HTTP layer; it holds no monitoring logic.
package api

import (
	"net/http"
	"time"

	"atad-project/internal/scheduler"
	"atad-project/internal/store"
)

type Server struct {
	started time.Time
	store   *store.Store
	sched   *scheduler.Scheduler
	mux     *http.ServeMux
}

// New registers every route; /health reports the time since started.
func New(started time.Time, st *store.Store, sched *scheduler.Scheduler) *Server {
	s := &Server{started: started, store: st, sched: sched, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Common contract.
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /version", s.handleVersion)
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("POST /reset", s.handleReset)

	s.mux.HandleFunc("POST /targets", s.handleCreateTarget)
	s.mux.HandleFunc("GET /targets", s.handleListTargets)
	s.mux.HandleFunc("POST /targets/{id}/check", s.handleCheck)
	s.mux.HandleFunc("GET /targets/{id}/uptime", s.handleUptime)
	s.mux.HandleFunc("GET /incidents", s.handleIncidents)
	s.mux.HandleFunc("GET /status", s.handleStatus)

	// JSON 404 instead of the standard library's plain text.
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		notFound(w, "no route for "+r.Method+" "+r.URL.Path)
	})
}
