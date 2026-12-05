package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"atad-project/internal/monitor"
	"atad-project/internal/store"
)

const ghost = `{"name":"ghost","type":"tcp","address":"127.0.0.1:9","interval_seconds":60,"timeout_seconds":2}`

// post sends a JSON body; the project's examples always set Content-Type, but
// the handler does not depend on it.
func post(s *Server, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return rec
}

func TestCreateTargetReturns201WithID(t *testing.T) {
	s := New(time.Now(), store.New())
	rec := post(s, "/targets", ghost)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", rec.Code, rec.Body)
	}
	var got monitor.Target
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != 1 || got.Name != "ghost" || got.Address != "127.0.0.1:9" {
		t.Errorf("created = %+v, want id 1 named ghost", got)
	}
}

func TestCreateTargetRejectsBadInput(t *testing.T) {
	cases := map[string]string{
		"not JSON":           `name=ghost`,
		"empty body":         ``,
		"wrong field type":   `{"name":"ghost","type":"tcp","address":"127.0.0.1:9","interval_seconds":"sixty","timeout_seconds":2}`,
		"fails validation":   `{"name":"ghost","type":"icmp","address":"127.0.0.1:9","interval_seconds":60,"timeout_seconds":2}`,
		"missing everything": `{}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := post(New(time.Now(), store.New()), "/targets", body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var e errorBody
			if err := json.NewDecoder(rec.Body).Decode(&e); err != nil || e.Error != codeValidation {
				t.Errorf("body = %+v (%v), want error=validation", e, err)
			}
		})
	}
}

func TestListTargets(t *testing.T) {
	s := New(time.Now(), store.New())

	// An empty list is [], not null.
	rec := do(t, s, http.MethodGet, "/targets")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty list = %d %s, want 200 []", rec.Code, rec.Body)
	}

	post(s, "/targets", ghost)
	post(s, "/targets", strings.Replace(ghost, "ghost", "second", 1))

	rec = do(t, s, http.MethodGet, "/targets")
	var got []monitor.Target
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("list = %+v, want ids 1 and 2 in order", got)
	}
}

func TestResetClearsTargetsAndRestartsIDs(t *testing.T) {
	s := New(time.Now(), store.New())
	post(s, "/targets", ghost)
	post(s, "/targets", ghost)

	if rec := post(s, "/reset", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("reset status = %d, want 204", rec.Code)
	}
	if rec := do(t, s, http.MethodGet, "/targets"); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("after reset, list = %s, want []", rec.Body)
	}
	var got monitor.Target
	_ = json.NewDecoder(post(s, "/targets", ghost).Body).Decode(&got)
	if got.ID != 1 {
		t.Errorf("first id after reset = %d, want 1", got.ID)
	}
}
