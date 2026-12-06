package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"atad-project/internal/monitor"
)

const defaultPeriod = 24 * time.Hour

// period includes both ends: with to = now, a check made in the same clock
// tick as the request (common on Windows) must still count.
type period struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

type uptimeResponse struct {
	Period        period   `json:"period"`
	Checks        int      `json:"checks"`
	Up            int      `json:"up"`
	UptimePercent *float64 `json:"uptime_percent"`
}

func (s *Server) handleUptime(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if _, ok := s.store.Target(id); err != nil || !ok {
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}

	p, err := parsePeriod(r.URL.Query(), time.Now().UTC())
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if p.From.After(p.To) {
		unprocessable(w, "from is after to: there is no period to compute uptime over")
		return
	}

	checks, up, ok := s.store.Uptime(id, p.From, p.To)
	if !ok { // removed by /reset meanwhile
		notFound(w, "no target with id "+r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, uptimeResponse{
		Period: p, Checks: checks, Up: up, UptimePercent: monitor.UptimePercent(up, checks),
	})
}

// parsePeriod reads from and to. A missing to is now; a missing from is one
// default period before to. A bare date as to means the end of that day.
func parsePeriod(q url.Values, now time.Time) (period, error) {
	p := period{To: now}
	if v := q.Get("to"); v != "" {
		t, err := parseInstant(v, true)
		if err != nil {
			return period{}, errors.New("to must be a date (YYYY-MM-DD) or an ISO 8601 instant")
		}
		p.To = t
	}

	p.From = p.To.Add(-defaultPeriod)
	if v := q.Get("from"); v != "" {
		t, err := parseInstant(v, false)
		if err != nil {
			return period{}, errors.New("from must be a date (YYYY-MM-DD) or an ISO 8601 instant")
		}
		p.From = t
	}
	return p, nil
}

func parseInstant(v string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), nil
	}
	d, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		d = d.AddDate(0, 0, 1)
	}
	return d, nil
}
