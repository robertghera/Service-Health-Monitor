package scheduler

import (
	"log/slog"
	"net"
	"testing"
	"time"

	"atad-project/internal/alert"
	"atad-project/internal/monitor"
	"atad-project/internal/store"
)

// listening returns a local address that accepts connections.
func listening(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String()
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func oneSecond(t *testing.T, st *store.Store) (monitor.Target, int) {
	return st.AddTarget(monitor.TargetSpec{
		Name: "local", Type: monitor.KindTCP, Address: listening(t),
		IntervalSeconds: 1, TimeoutSeconds: 1,
	})
}

func checked(st *store.Store) bool {
	t, _ := st.Target(1)
	return t.LastResponseMs != nil
}

func TestFirstCheckComesOneIntervalLater(t *testing.T) {
	st := newStore(t)
	s := New(st, alert.New(slog.New(slog.DiscardHandler), ""))
	defer s.StopAll()
	s.Start(oneSecond(t, st))

	time.Sleep(500 * time.Millisecond)
	if checked(st) {
		t.Fatal("checked before one interval had passed")
	}

	deadline := time.Now().Add(3 * time.Second)
	for !checked(st) {
		if time.Now().After(deadline) {
			t.Fatal("no scheduled check within 3s of a 1s interval")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStopAllStopsChecks(t *testing.T) {
	st := newStore(t)
	s := New(st, alert.New(slog.New(slog.DiscardHandler), ""))
	s.Start(oneSecond(t, st))
	s.StopAll()

	time.Sleep(1500 * time.Millisecond)
	if checked(st) {
		t.Error("a target was checked after StopAll")
	}
}
