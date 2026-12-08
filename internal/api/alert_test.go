package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"atad-project/internal/alert"
	"atad-project/internal/monitor"
)

func webhook(t *testing.T) (url string, got chan alert.Alert) {
	t.Helper()
	got = make(chan alert.Alert, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a alert.Alert
		if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
			t.Errorf("webhook body: %v", err)
		}
		got <- a
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func noAlert(t *testing.T, got chan alert.Alert, when string) {
	t.Helper()
	select {
	case a := <-got:
		t.Fatalf("%s: unexpected alert %+v", when, a)
	case <-time.After(200 * time.Millisecond):
	}
}

func nextAlert(t *testing.T, got chan alert.Alert) alert.Alert {
	t.Helper()
	select {
	case a := <-got:
		return a
	case <-time.After(2 * time.Second):
		t.Fatal("no alert within 2s")
		return alert.Alert{}
	}
}

// Alerts follow the state, not the checks: none on creation or on two
// failures, one when the 3rd failure turns it down, one on recovery.
func TestAlertsOnStateChangeOnly(t *testing.T) {
	url, got := webhook(t)
	s := newServerAlerting(time.Now(), url)
	addr := closedAddress(t)
	post(s, "/targets", fmt.Sprintf(
		`{"name":"ghost","type":"tcp","address":%q,"interval_seconds":60,"timeout_seconds":2}`, addr))
	noAlert(t, got, "after creation")

	checkOnce(t, s, 1)
	checkOnce(t, s, 1)
	noAlert(t, got, "after two failures")

	checkOnce(t, s, 1)
	if a := nextAlert(t, got); a.State != monitor.StateDown || a.TargetID != 1 || a.Text == "" {
		t.Fatalf("alert = %+v, want ghost down", a)
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for range monitor.N {
		checkOnce(t, s, 1)
	}
	if a := nextAlert(t, got); a.State != monitor.StateUp {
		t.Fatalf("alert = %+v, want ghost up again", a)
	}
	noAlert(t, got, "after recovery")
}
