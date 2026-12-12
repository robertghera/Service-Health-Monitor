// Entry point: wires the pieces together and runs the HTTP server.
// --version must keep working: it prints one line of JSON and exits 0.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"atad-project/internal/alert"
	"atad-project/internal/api"
	"atad-project/internal/scheduler"
	"atad-project/internal/store"
	"atad-project/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	for _, a := range os.Args[1:] {
		if a == "--version" || a == "-v" {
			return version.WriteJSON(os.Stdout)
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "monitor.db"
	}
	st, err := store.Open(dbPath, log)
	if err != nil {
		return fmt.Errorf("open database %s: %w", dbPath, err)
	}
	defer st.Close()

	sched := scheduler.New(st, alert.New(log, os.Getenv("ALERT_WEBHOOK_URL")))
	defer sched.StopAll()

	// Targets saved by an earlier run are checked again.
	targets := st.Targets()
	for _, t := range targets {
		sched.Start(t, st.Generation())
	}
	log.Info("database opened", "path", dbPath, "targets", len(targets))

	srv := &http.Server{
		Addr:        ":8080",
		Handler:     api.New(time.Now(), st, sched),
		ReadTimeout: 10 * time.Second,
		// Above monitor.MaxTimeoutSeconds: a manual check answers only when done.
		WriteTimeout: 45 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Ctrl-C or docker stop: let in-flight requests finish.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "commit", version.Current().Commit)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
