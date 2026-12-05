// Package check performs one check of one target and reports what it saw.
// It does not decide whether the target is up: that is the state machine's job.
package check

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"atad-project/internal/monitor"
)

// Result is what a single check observed.
type Result struct {
	Up         bool
	ResponseMs int64  // time the check took, also when it failed
	Reason     string // why it was down; empty when up
}

// Run checks a target by the method its type asks for.
func Run(t monitor.Target) Result {
	if t.Type == monitor.KindHTTP {
		return HTTP(t.Address, t.Timeout())
	}
	return TCP(t.Address, t.Timeout())
}

// TCP is up if a connection to address opens within timeout.
func TCP(address string, timeout time.Duration) Result {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", address, timeout)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return Result{ResponseMs: ms, Reason: describe(err, timeout)}
	}
	conn.Close()
	return Result{Up: true, ResponseMs: ms}
}

// HTTP is up if a GET of url answers within timeout with a 2xx or 3xx status.
// Redirects are followed, so the status judged is the final one.
func HTTP(url string, timeout time.Duration) Result {
	client := &http.Client{Timeout: timeout}

	start := time.Now()
	resp, err := client.Get(url)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return Result{ResponseMs: ms, Reason: describe(err, timeout)}
	}
	resp.Body.Close()

	if resp.StatusCode >= 400 {
		return Result{ResponseMs: ms, Reason: fmt.Sprintf("answered with HTTP %d", resp.StatusCode)}
	}
	return Result{Up: true, ResponseMs: ms}
}

// describe turns a network error into a short sentence for incidents and alerts.
func describe(err error, timeout time.Duration) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Sprintf("no answer within %s", timeout)
	}
	return err.Error()
}
