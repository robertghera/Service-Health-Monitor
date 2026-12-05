package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"atad-project/internal/store"
)

// do sends one request to a fresh server and returns the recorded response.
func do(t *testing.T, s *Server, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestHealthReportsStatusAndUptime(t *testing.T) {
	s := New(time.Now().Add(-5*time.Second), store.New())
	rec := do(t, s, http.MethodGet, "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body struct {
		Status        string `json:"status"`
		UptimeSeconds *int   `json:"uptime_seconds"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("status field = %q, want ok", body.Status)
	}
	if body.UptimeSeconds == nil || *body.UptimeSeconds < 5 {
		t.Errorf("uptime_seconds = %v, want an integer >= 5", body.UptimeSeconds)
	}
}

func TestVersionHasContractFields(t *testing.T) {
	rec := do(t, New(time.Now(), store.New()), http.MethodGet, "/version")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, field := range []string{"app", "version", "commit", "built_at"} {
		if _, ok := body[field]; !ok {
			t.Errorf("missing field %q in %v", field, body)
		}
	}
}

func TestIndexNamesStudentAndProject(t *testing.T) {
	rec := do(t, New(time.Now(), store.New()), http.MethodGet, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	page := rec.Body.String()
	for _, want := range []string{studentName, "group " + studentGroup, "Project 7", "Service Health Monitor"} {
		if !strings.Contains(page, want) {
			t.Errorf("index page does not mention %q", want)
		}
	}
}

func TestResetReturnsNoContent(t *testing.T) {
	rec := do(t, New(time.Now(), store.New()), http.MethodPost, "/reset")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 must have an empty body, got %q", rec.Body.String())
	}
}

func TestUnknownRouteGivesJSONNotFound(t *testing.T) {
	rec := do(t, New(time.Now(), store.New()), http.MethodGet, "/no-such-route")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error != codeNotFound || body.Message == "" {
		t.Errorf("error body = %+v, want error=not_found with a message", body)
	}
}

func TestErrorHelpersPairCodeWithStatus(t *testing.T) {
	cases := []struct {
		name   string
		write  func(http.ResponseWriter, string)
		status int
		code   string
	}{
		{"validation", badRequest, http.StatusBadRequest, codeValidation},
		{"not found", notFound, http.StatusNotFound, codeNotFound},
		{"conflict", conflict, http.StatusConflict, codeConflict},
		{"unprocessable", unprocessable, http.StatusUnprocessableEntity, codeUnprocessable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.write(rec, "explanation")

			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
			var body errorBody
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body.Error != tc.code || body.Message != "explanation" {
				t.Errorf("body = %+v, want error=%s message=explanation", body, tc.code)
			}
		})
	}
}
