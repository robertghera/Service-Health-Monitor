// Package api is the HTTP layer: it turns requests into calls on the rest of
// the service and turns the results back into JSON or HTML. It holds no
// monitoring logic of its own.
package api

import (
	"net/http"
	"time"

	"atad-project/internal/store"
)

// Server owns the routes and the pieces they use.
type Server struct {
	started time.Time
	store   *store.Store
	mux     *http.ServeMux
}

// New builds the server and registers every route. started is when the process
// came up; /health reports the time since then.
func New(started time.Time, st *store.Store) *Server {
	s := &Server{started: started, store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP lets the server be used directly as an http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// The common contract: four routes, identical in every project.
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /version", s.handleVersion)
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("POST /reset", s.handleReset)

	// This project's routes.
	s.mux.HandleFunc("POST /targets", s.handleCreateTarget)
	s.mux.HandleFunc("GET /targets", s.handleListTargets)
	s.mux.HandleFunc("POST /targets/{id}/check", s.handleCheck)
	s.mux.HandleFunc("GET /incidents", s.handleIncidents)

	// Anything not matched above gets the contract's JSON error instead of the
	// standard library's plain-text 404.
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		notFound(w, "no route for "+r.Method+" "+r.URL.Path)
	})
}
