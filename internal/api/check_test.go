package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"atad-project/internal/monitor"
)

// closedAddress returns a local address where nothing is listening.
func closedAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func checkOnce(t *testing.T, s *Server, id int) checkResponse {
	t.Helper()
	rec := post(s, fmt.Sprintf("/targets/%d/check", id), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("check status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var got checkResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return got
}

// The project's own manual test: after two failures out of the three needed,
// every observation is down but the state is still up.
func TestOfficialScenarioTwoFailuresStayUp(t *testing.T) {
	s := newServer()
	post(s, "/targets", fmt.Sprintf(
		`{"name":"ghost","type":"tcp","address":%q,"interval_seconds":60,"timeout_seconds":2}`, closedAddress(t)))

	for i := 1; i <= 2; i++ {
		got := checkOnce(t, s, 1)
		if got.Observed != monitor.StateDown || got.State != monitor.StateUp {
			t.Fatalf("check %d = %+v, want observed down, state up", i, got)
		}
	}

	var list []monitor.Target
	_ = json.NewDecoder(do(t, s, http.MethodGet, "/targets").Body).Decode(&list)
	if len(list) != 1 || list[0].State != monitor.StateUp || list[0].LastResponseMs == nil {
		t.Fatalf("GET /targets = %+v, want ghost still up with a response time", list)
	}
	if got := incidents(t, s); len(got) != 0 {
		t.Fatalf("GET /incidents = %+v, want none after two failures", got)
	}

	if got := checkOnce(t, s, 1); got.State != monitor.StateDown {
		t.Errorf("third check = %+v, want state down", got)
	}
	got := incidents(t, s)
	if len(got) != 1 || got[0].TargetID != 1 || got[0].EndedAt != nil || got[0].Observed == "" {
		t.Errorf("GET /incidents = %+v, want one open incident for target 1", got)
	}
}

func incidents(t *testing.T, s *Server) []monitor.Incident {
	t.Helper()
	rec := do(t, s, http.MethodGet, "/incidents")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /incidents status = %d, want 200", rec.Code)
	}
	var got []monitor.Incident
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return got
}

func TestIncidentsEmptyIsJSONArray(t *testing.T) {
	rec := do(t, newServer(), http.MethodGet, "/incidents")
	if body := rec.Body.String(); rec.Code != http.StatusOK || body != "[]\n" {
		t.Errorf("GET /incidents = %d %q, want 200 []", rec.Code, body)
	}
}

func TestCheckUnknownTargetIs404(t *testing.T) {
	s := newServer()
	for _, path := range []string{"/targets/1/check", "/targets/abc/check", "/targets/-1/check"} {
		if rec := post(s, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
}

// After /reset, the old target 1 must not keep being checked into the new one.
func TestResetStopsOldTargetsBeingChecked(t *testing.T) {
	s := newServer()
	post(s, "/targets", fmt.Sprintf(
		`{"name":"old","type":"tcp","address":%q,"interval_seconds":1,"timeout_seconds":1}`, closedAddress(t)))
	if rec := post(s, "/reset", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("reset = %d, want 204", rec.Code)
	}
	post(s, "/targets", ghost) // id 1 again, 60 s interval

	time.Sleep(1500 * time.Millisecond)

	var list []monitor.Target
	_ = json.NewDecoder(do(t, s, http.MethodGet, "/targets").Body).Decode(&list)
	if len(list) != 1 || list[0].Name != "ghost" || list[0].LastResponseMs != nil {
		t.Errorf("GET /targets = %+v, want ghost never checked", list)
	}
}
