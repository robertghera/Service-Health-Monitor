package api

import (
	_ "embed"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"atad-project/internal/monitor"
)

//go:embed status.html
var statusHTML string

// html/template escapes target names, which come from whoever created them.
var statusPage = template.Must(template.New("status").Parse(statusHTML))

type statusData struct {
	Summary   string
	Services  []serviceRow
	Incidents []incidentRow
	N         int
	Updated   string
}

type serviceRow struct {
	Name   string
	Status string
	Class  string
	Uptime string
	Bars   []bar
}

type bar struct {
	Class string
	Title string
}

type incidentRow struct {
	Name     string
	Started  string
	Ended    string
	Lasted   string
	Observed string
}

// days is how many daily bars the status page draws, today included.
const days = 30

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), now.Day()-(days-1), 0, 0, 0, 0, time.UTC)

	data := statusData{N: monitor.N, Updated: readableTime(now)}
	down := 0
	for _, t := range s.store.Targets() {
		row := serviceRow{Name: t.Name, Status: "Working", Class: "up"}
		switch {
		case t.LastResponseMs == nil:
			row.Status, row.Class = "Not checked yet", "unknown"
		case t.State == monitor.StateDown:
			row.Status, row.Class = "Not working", "down"
			down++
		}

		checks, up, _ := s.store.Uptime(t.ID, from, now)
		if p := monitor.UptimePercent(up, checks); p != nil {
			row.Uptime = fmt.Sprintf("Worked in %s%% of %d checks in the last %d days",
				strconv.FormatFloat(*p, 'f', -1, 64), checks, days)
		} else {
			row.Uptime = fmt.Sprintf("No checks in the last %d days", days)
		}
		row.Bars = s.dayBars(t.ID, from, now)
		data.Services = append(data.Services, row)
	}

	switch {
	case len(data.Services) == 0:
		data.Summary = "No services are being monitored yet."
	case down == 0:
		data.Summary = "All services are working."
	case down == 1:
		data.Summary = fmt.Sprintf("1 of %d services is not working.", len(data.Services))
	default:
		data.Summary = fmt.Sprintf("%d of %d services are not working.", down, len(data.Services))
	}

	for _, inc := range s.store.Incidents() {
		row := incidentRow{Name: inc.TargetName, Started: readableTime(inc.StartedAt), Observed: inc.Observed}
		if inc.EndedAt != nil {
			row.Ended = readableTime(*inc.EndedAt)
			row.Lasted = lasted(inc.EndedAt.Sub(inc.StartedAt))
		}
		data.Incidents = append(data.Incidents, row)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = statusPage.Execute(w, data)
}

// dayBars draws one bar per UTC day from midnight at from, oldest first; the
// last bar is today so far.
func (s *Server) dayBars(id int, from, now time.Time) []bar {
	bars := make([]bar, days)
	for i := range bars {
		start := from.AddDate(0, 0, i)
		end := start.AddDate(0, 0, 1).Add(-time.Microsecond) // Uptime includes both ends and stores µs; count an edge check once
		if i == days-1 {
			end = now
		}

		checks, up, _ := s.store.Uptime(id, start, end)
		bars[i].Class = barClass(checks, up)
		day := start.Format("2 Jan 2006") + ": "
		if checks == 0 {
			bars[i].Title = day + "no checks"
		} else {
			bars[i].Title = day + fmt.Sprintf("%d of %d checks worked", up, checks)
		}
	}
	return bars
}

func barClass(checks, up int) string {
	switch {
	case checks == 0:
		return "none"
	case up == checks:
		return "ok"
	case up == 0:
		return "bad"
	default:
		return "some"
	}
}

func readableTime(t time.Time) string {
	return t.UTC().Format("2 Jan 2006, 15:04 UTC")
}

func lasted(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 1:
		return "less than a minute"
	case m < 60:
		return plural(m, "minute")
	case m%60 == 0:
		return plural(m/60, "hour")
	default:
		return plural(m/60, "hour") + " " + plural(m%60, "minute")
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
