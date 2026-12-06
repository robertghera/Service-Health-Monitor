// Package check runs one check of one target. Deciding the state is not its job.
package check

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"atad-project/internal/monitor"
)

type Result struct {
	Up         bool
	ResponseMs int64  // time the check took, also when it failed
	Reason     string // why it was down; empty when up

	CertExpiresAt *time.Time // https only
}

// certWarning: a certificate expiring sooner than this counts as down now,
// while there is still time to renew it.
const certWarning = 7 * 24 * time.Hour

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

// HTTP is up if a GET answers within timeout with 2xx or 3xx, judged after
// following redirects.
func HTTP(url string, timeout time.Duration) Result {
	client := &http.Client{Timeout: timeout}

	start := time.Now()
	resp, err := client.Get(url)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return Result{ResponseMs: ms, Reason: describe(err, timeout)}
	}
	resp.Body.Close()

	res := Result{Up: true, ResponseMs: ms}
	if resp.TLS != nil {
		exp := earliestExpiry(resp.TLS.PeerCertificates)
		res.CertExpiresAt = &exp
	}

	switch {
	case resp.StatusCode >= 400:
		res.Up, res.Reason = false, fmt.Sprintf("answered with HTTP %d", resp.StatusCode)
	case res.CertExpiresAt != nil:
		if reason := certExpiring(*res.CertExpiresAt, time.Now()); reason != "" {
			res.Up, res.Reason = false, reason
		}
	}
	return res
}

// earliestExpiry is when the first certificate of the chain expires: an
// expired intermediate breaks the site as surely as an expired leaf.
func earliestExpiry(chain []*x509.Certificate) time.Time {
	earliest := chain[0].NotAfter
	for _, c := range chain[1:] {
		if c.NotAfter.Before(earliest) {
			earliest = c.NotAfter
		}
	}
	return earliest.UTC()
}

func certExpiring(notAfter, now time.Time) string {
	if notAfter.Sub(now) >= certWarning {
		return ""
	}
	return fmt.Sprintf("certificate expires on %s, less than %d days away",
		notAfter.Format(time.DateOnly), int(certWarning.Hours()/24))
}

// describe gives the reason text used in incidents and alerts.
func describe(err error, timeout time.Duration) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Sprintf("no answer within %s", timeout)
	}
	return err.Error()
}
