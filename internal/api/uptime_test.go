package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func uptime(t *testing.T, s *Server, query string) (int, map[string]any) {
	t.Helper()
	rec := do(t, s, http.MethodGet, "/targets/1/uptime"+query)
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return rec.Code, body
}

func ghostAt(t *testing.T, s *Server) {
	t.Helper()
	post(s, "/targets", fmt.Sprintf(
		`{"name":"ghost","type":"tcp","address":%q,"interval_seconds":60,"timeout_seconds":2}`, closedAddress(t)))
}

func TestUptimeDefaultsToTheLast24Hours(t *testing.T) {
	s := newServer()
	ghostAt(t, s)
	checkOnce(t, s, 1)
	checkOnce(t, s, 1)

	code, body := uptime(t, s, "")
	if code != http.StatusOK || body["checks"] != 2.0 || body["up"] != 0.0 || body["uptime_percent"] != 0.0 {
		t.Fatalf("uptime = %d %v, want 200 with 2 checks, 0 up, 0%%", code, body)
	}
	p := body["period"].(map[string]any)
	from, _ := time.Parse(time.RFC3339, p["from"].(string))
	to, _ := time.Parse(time.RFC3339, p["to"].(string))
	if to.Sub(from) != 24*time.Hour {
		t.Errorf("period = %v, want 24 hours", p)
	}
}

func TestUptimeWithNoChecksIsNull(t *testing.T) {
	s := newServer()
	ghostAt(t, s)

	code, body := uptime(t, s, "")
	if code != http.StatusOK || body["checks"] != 0.0 || body["uptime_percent"] != nil {
		t.Errorf("uptime = %d %v, want 200 with 0 checks and uptime_percent null", code, body)
	}
}

func TestUptimeDateOnlyCoversWholeDays(t *testing.T) {
	s := newServer()
	ghostAt(t, s)

	_, body := uptime(t, s, "?from=2026-12-01&to=2026-12-06")
	p := body["period"].(map[string]any)
	if p["from"] != "2026-12-01T00:00:00Z" || p["to"] != "2026-12-07T00:00:00Z" {
		t.Errorf("period = %v, want 2026-12-01T00:00:00Z to 2026-12-07T00:00:00Z", p)
	}
}

func TestUptimeErrors(t *testing.T) {
	s := newServer()
	ghostAt(t, s)

	cases := []struct {
		path string
		code int
		err  string
	}{
		{"/targets/1/uptime?from=yesterday", http.StatusBadRequest, "validation"},
		{"/targets/1/uptime?to=2026-13-01", http.StatusBadRequest, "validation"},
		{"/targets/1/uptime?from=2026-12-06T10:00:00Z&to=2026-12-06T09:00:00Z", http.StatusUnprocessableEntity, "unprocessable"},
		{"/targets/2/uptime", http.StatusNotFound, "not_found"},
		{"/targets/abc/uptime", http.StatusNotFound, "not_found"},
	}
	for _, c := range cases {
		rec := do(t, s, http.MethodGet, c.path)
		var body errorBody
		_ = json.NewDecoder(rec.Body).Decode(&body)
		if rec.Code != c.code || body.Error != c.err {
			t.Errorf("GET %s = %d %q, want %d %q", c.path, rec.Code, body.Error, c.code, c.err)
		}
	}
}

func TestTargetListShowsUptimeAndItsPeriod(t *testing.T) {
	s := newServer()
	ghostAt(t, s)
	checkOnce(t, s, 1)

	var list []map[string]any
	_ = json.NewDecoder(do(t, s, http.MethodGet, "/targets").Body).Decode(&list)
	if len(list) != 1 || list[0]["uptime_percent"] != 0.0 || list[0]["uptime_period"] == nil {
		t.Errorf("GET /targets = %v, want uptime_percent 0 and uptime_period", list)
	}
}
