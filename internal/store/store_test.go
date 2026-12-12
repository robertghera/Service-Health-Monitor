package store

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"atad-project/internal/check"
	"atad-project/internal/monitor"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newStore(t *testing.T) *Store {
	return open(t, ":memory:")
}

func spec(name string) monitor.TargetSpec {
	return monitor.TargetSpec{Name: name, Type: monitor.KindTCP, Address: "127.0.0.1:9", IntervalSeconds: 60, TimeoutSeconds: 2}
}

func TestIDsStartAtOneAndIncrease(t *testing.T) {
	s := newStore(t)
	a, _ := s.AddTarget(spec("a"))
	b, _ := s.AddTarget(spec("b"))

	if a.ID != 1 || b.ID != 2 {
		t.Errorf("ids = %d, %d, want 1, 2", a.ID, b.ID)
	}
}

func TestTargetsAreListedInIDOrder(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))

	got := s.Targets()
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("Targets() = %+v, want a then b", got)
	}
}

func TestTargetByID(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))

	if got, ok := s.Target(1); !ok || got.Name != "a" {
		t.Errorf("Target(1) = %+v, %v, want a, true", got, ok)
	}
	if _, ok := s.Target(2); ok {
		t.Error("Target(2) found a target that was never added")
	}
}

func TestNewTargetStartsUpWithNoResponseTime(t *testing.T) {
	got, _ := newStore(t).AddTarget(spec("a"))
	if got.State != monitor.StateUp || got.LastResponseMs != nil {
		t.Errorf("new target = state %s, last %v, want up and nil", got.State, got.LastResponseMs)
	}
}

var (
	fail = check.Result{Up: false, ResponseMs: 7, Reason: "connection refused"}
	pass = check.Result{Up: true, ResponseMs: 3}
	t0   = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
)

// record applies the same result n times, one minute apart starting at from,
// and returns the time of the last one.
func record(s *Store, id int, res check.Result, n int, from time.Time) time.Time {
	at := from
	for i := range n {
		at = from.Add(time.Duration(i) * time.Minute)
		s.RecordCheck(id, s.Generation(), res, at)
	}
	return at
}

func TestRecordCheckUpdatesStateAndResponseTime(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	record(s, 1, fail, monitor.N, t0)

	got, _ := s.Target(1)
	if got.State != monitor.StateDown || got.LastResponseMs == nil || *got.LastResponseMs != 7 {
		t.Errorf("after %d failures = state %s, last %v, want down and 7", monitor.N, got.State, got.LastResponseMs)
	}
	if _, _, ok := s.RecordCheck(99, s.Generation(), pass, t0); ok {
		t.Error("RecordCheck found a target that does not exist")
	}
}

func TestNoIncidentBeforeTheStateChanges(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	record(s, 1, fail, monitor.N-1, t0)

	if got := s.Incidents(); len(got) != 0 {
		t.Errorf("incidents after %d failures = %+v, want none", monitor.N-1, got)
	}
}

func TestIncidentOpensOnDownAndClosesOnRecovery(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	downAt := record(s, 1, fail, monitor.N, t0)

	open := s.Incidents()
	if len(open) != 1 || open[0].EndedAt != nil || !open[0].StartedAt.Equal(downAt) ||
		open[0].TargetName != "a" || !strings.Contains(open[0].Observed, "connection refused") {
		t.Fatalf("open incident = %+v, want one open incident for a, started %v", open, downAt)
	}

	upAt := record(s, 1, pass, monitor.N, downAt.Add(time.Minute))
	closed := s.Incidents()
	if len(closed) != 1 || closed[0].EndedAt == nil || !closed[0].EndedAt.Equal(upAt) {
		t.Errorf("closed incident = %+v, want ended at %v", closed, upAt)
	}
}

func TestIncidentsNewestFirstTiesByID(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))
	s.AddTarget(spec("c"))
	record(s, 1, fail, monitor.N, t0)                // incident 1, earliest
	record(s, 2, fail, monitor.N, t0.Add(time.Hour)) // incident 2, same start as 3
	record(s, 3, fail, monitor.N, t0.Add(time.Hour)) // incident 3

	got := s.Incidents()
	if len(got) != 3 || got[0].ID != 2 || got[1].ID != 3 || got[2].ID != 1 {
		t.Errorf("order = %+v, want ids 2, 3, 1", got)
	}
}

func TestResetClearsAndRestartsIDs(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))
	record(s, 1, fail, monitor.N, t0)
	s.Reset()

	if n := len(s.Targets()); n != 0 {
		t.Errorf("after reset there are %d targets, want 0", n)
	}
	if n := len(s.Incidents()); n != 0 {
		t.Errorf("after reset there are %d incidents, want 0", n)
	}
	if got, _ := s.AddTarget(spec("c")); got.ID != 1 {
		t.Errorf("first id after reset = %d, want 1", got.ID)
	}
}

func TestCheckFromBeforeResetIsRefused(t *testing.T) {
	s := newStore(t)
	_, oldGen := s.AddTarget(spec("old"))
	s.Reset()
	s.AddTarget(spec("new")) // id 1 again

	if _, _, ok := s.RecordCheck(1, oldGen, fail, t0); ok {
		t.Error("RecordCheck accepted a check from before the reset")
	}
	if got, _ := s.Target(1); got.Name != "new" || got.LastResponseMs != nil {
		t.Errorf("new target = %+v, want it untouched", got)
	}
}

func TestUptimeCountsOnlyChecksInsideThePeriod(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))
	record(s, 1, fail, 2, t0)                    // t0, t0+1m
	record(s, 1, pass, 3, t0.Add(2*time.Minute)) // t0+2m .. t0+4m
	record(s, 2, fail, 5, t0)                    // other target

	checks, up, ok := s.Uptime(1, t0.Add(time.Minute), t0.Add(4*time.Minute))
	if !ok || checks != 4 || up != 3 {
		t.Errorf("Uptime = %d checks, %d up, %v; want 4, 3, true (both ends included)", checks, up, ok)
	}
	if _, _, ok := s.Uptime(9, t0, t0.Add(time.Hour)); ok {
		t.Error("Uptime found a target that does not exist")
	}
}

func TestResetClearsHistory(t *testing.T) {
	s := newStore(t)
	s.AddTarget(spec("a"))
	record(s, 1, pass, 3, t0)
	s.Reset()
	s.AddTarget(spec("b"))

	if checks, _, _ := s.Uptime(1, t0, t0.Add(time.Hour)); checks != 0 {
		t.Errorf("checks after reset = %d, want 0", checks)
	}
}

func TestEverythingSurvivesReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "monitor.db")
	s := open(t, path)
	s.AddTarget(spec("a"))
	downAt := record(s, 1, fail, monitor.N, t0)
	s.Close()

	s = open(t, path)
	got, ok := s.Target(1)
	if !ok || got.Name != "a" || got.State != monitor.StateDown || got.LastResponseMs == nil || *got.LastResponseMs != 7 {
		t.Errorf("target after reopening = %+v, %v; want a, down, 7 ms", got, ok)
	}
	if inc := s.Incidents(); len(inc) != 1 || inc[0].EndedAt != nil || !inc[0].StartedAt.Equal(downAt) {
		t.Errorf("incidents after reopening = %+v, want one open incident started %v", inc, downAt)
	}
	if checks, up, _ := s.Uptime(1, t0, downAt); checks != monitor.N || up != 0 {
		t.Errorf("uptime after reopening = %d checks, %d up; want %d, 0", checks, up, monitor.N)
	}
	if b, _ := s.AddTarget(spec("b")); b.ID != 2 {
		t.Errorf("next id after reopening = %d, want 2", b.ID)
	}
}

func TestResetEmptiesTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "monitor.db")
	s := open(t, path)
	s.AddTarget(spec("a"))
	record(s, 1, fail, monitor.N, t0)
	s.Reset()
	s.Close()

	s = open(t, path)
	if len(s.Targets()) != 0 || len(s.Incidents()) != 0 {
		t.Errorf("after reset and reopening: %d targets, %d incidents; want none", len(s.Targets()), len(s.Incidents()))
	}
	if got, _ := s.AddTarget(spec("b")); got.ID != 1 {
		t.Errorf("first id after reset and reopening = %d, want 1", got.ID)
	}
}
