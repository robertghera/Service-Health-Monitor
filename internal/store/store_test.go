package store

import (
	"testing"

	"atad-project/internal/monitor"
)

func spec(name string) monitor.TargetSpec {
	return monitor.TargetSpec{Name: name, Type: monitor.KindTCP, Address: "127.0.0.1:9", IntervalSeconds: 60, TimeoutSeconds: 2}
}

func TestIDsStartAtOneAndIncrease(t *testing.T) {
	s := New()
	a := s.AddTarget(spec("a"))
	b := s.AddTarget(spec("b"))

	if a.ID != 1 || b.ID != 2 {
		t.Errorf("ids = %d, %d, want 1, 2", a.ID, b.ID)
	}
}

func TestTargetsAreListedInIDOrder(t *testing.T) {
	s := New()
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))

	got := s.Targets()
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("Targets() = %+v, want a then b", got)
	}
}

func TestTargetByID(t *testing.T) {
	s := New()
	s.AddTarget(spec("a"))

	if got, ok := s.Target(1); !ok || got.Name != "a" {
		t.Errorf("Target(1) = %+v, %v, want a, true", got, ok)
	}
	if _, ok := s.Target(2); ok {
		t.Error("Target(2) found a target that was never added")
	}
}

func TestNewTargetStartsUpWithNoResponseTime(t *testing.T) {
	got := New().AddTarget(spec("a"))
	if got.State != monitor.StateUp || got.LastResponseMs != nil {
		t.Errorf("new target = state %s, last %v, want up and nil", got.State, got.LastResponseMs)
	}
}

func TestRecordCheckUpdatesStateAndResponseTime(t *testing.T) {
	s := New()
	s.AddTarget(spec("a"))

	var got monitor.Target
	for range monitor.N {
		got, _ = s.RecordCheck(1, false, 7)
	}
	if got.State != monitor.StateDown || got.LastResponseMs == nil || *got.LastResponseMs != 7 {
		t.Errorf("after %d failures = state %s, last %v, want down and 7", monitor.N, got.State, got.LastResponseMs)
	}
	if _, ok := s.RecordCheck(99, true, 1); ok {
		t.Error("RecordCheck found a target that does not exist")
	}
}

func TestResetClearsAndRestartsIDs(t *testing.T) {
	s := New()
	s.AddTarget(spec("a"))
	s.AddTarget(spec("b"))
	s.Reset()

	if n := len(s.Targets()); n != 0 {
		t.Errorf("after reset there are %d targets, want 0", n)
	}
	if got := s.AddTarget(spec("c")); got.ID != 1 {
		t.Errorf("first id after reset = %d, want 1", got.ID)
	}
}
