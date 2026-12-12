package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func statusBody(t *testing.T, s *Server) string {
	t.Helper()
	rec := do(t, s, http.MethodGet, "/status")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	return rec.Body.String()
}

func mustContain(t *testing.T, body string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("page does not contain %q", w)
		}
	}
}

func TestStatusPageWithNoTargets(t *testing.T) {
	mustContain(t, statusBody(t, newServer()), "No services are being monitored yet.", "No problems recorded.")
}

func TestStatusPageFollowsTheState(t *testing.T) {
	s := newServer()
	post(s, "/targets", fmt.Sprintf(
		`{"name":"ghost","type":"tcp","address":%q,"interval_seconds":60,"timeout_seconds":2}`, closedAddress(t)))

	mustContain(t, statusBody(t, s), "Not checked yet", "No checks in the last 30 days")

	checkOnce(t, s, 1)
	checkOnce(t, s, 1)
	body := statusBody(t, s)
	mustContain(t, body, "All services are working.", "Worked in 0% of 2 checks", "No problems recorded.")

	checkOnce(t, s, 1)
	mustContain(t, statusBody(t, s), "1 of 1 services is not working.", "Not working",
		"<strong>ghost</strong> stopped working", "It is still not working.")
}

func TestStatusPageEscapesNames(t *testing.T) {
	s := newServer()
	post(s, "/targets", `{"name":"<script>x</script>","type":"tcp","address":"127.0.0.1:9","interval_seconds":60,"timeout_seconds":2}`)

	body := statusBody(t, s)
	if strings.Contains(body, "<script>x") {
		t.Error("target name was written into the page unescaped")
	}
	mustContain(t, body, "&lt;script&gt;x")
}

func TestStatusPageShowsDayBars(t *testing.T) {
	s := newServer()
	post(s, "/targets", fmt.Sprintf(
		`{"name":"ghost","type":"tcp","address":%q,"interval_seconds":60,"timeout_seconds":2}`, closedAddress(t)))

	if n := strings.Count(statusBody(t, s), `class="bar none"`); n != 30 {
		t.Errorf("grey bars before any check = %d, want 30", n)
	}

	checkOnce(t, s, 1)
	checkOnce(t, s, 1)
	body := statusBody(t, s)
	if n := strings.Count(body, `class="bar none"`); n != 29 {
		t.Errorf("grey bars = %d, want 29", n)
	}
	if n := strings.Count(body, `class="bar bad"`); n != 1 {
		t.Errorf("red bars = %d, want 1", n)
	}
	mustContain(t, body, "0 of 2 checks worked")
}

func TestBarClass(t *testing.T) {
	cases := []struct {
		checks, up int
		want       string
	}{{0, 0, "none"}, {5, 5, "ok"}, {5, 3, "some"}, {5, 0, "bad"}}
	for _, c := range cases {
		if got := barClass(c.checks, c.up); got != c.want {
			t.Errorf("barClass(%d, %d) = %q, want %q", c.checks, c.up, got, c.want)
		}
	}
}

func TestLasted(t *testing.T) {
	cases := map[time.Duration]string{
		30 * time.Second:              "less than a minute",
		time.Minute:                   "1 minute",
		45 * time.Minute:              "45 minutes",
		2 * time.Hour:                 "2 hours",
		time.Hour + 5*time.Minute + 9: "1 hour 5 minutes",
	}
	for d, want := range cases {
		if got := lasted(d); got != want {
			t.Errorf("lasted(%v) = %q, want %q", d, got, want)
		}
	}
}
