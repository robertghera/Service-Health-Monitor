// Package store keeps everything the service holds, in memory. A restart
// loses it; /reset clears it.
package store

import (
	"sync"

	"atad-project/internal/monitor"
)

// Store is safe to use from several goroutines at once (HTTP handlers and,
// later, the scheduler).
type Store struct {
	mu      sync.Mutex
	targets []monitor.Target // kept in id order, because ids only grow
	nextID  int
}

// New returns an empty store whose first id will be 1.
func New() *Store {
	return &Store{nextID: 1}
}

// AddTarget stores an already validated spec and returns it with its new id.
func (s *Store) AddTarget(spec monitor.TargetSpec) monitor.Target {
	s.mu.Lock()
	defer s.mu.Unlock()

	// A new target is assumed up until N checks in a row say otherwise.
	t := monitor.Target{ID: s.nextID, TargetSpec: spec, State: monitor.StateUp}
	s.nextID++
	s.targets = append(s.targets, t)
	return t
}

// Targets returns a copy of all targets, ordered by id.
func (s *Store) Targets() []monitor.Target {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]monitor.Target, len(s.targets))
	copy(out, s.targets)
	return out
}

// Target returns the target with this id, and false if there is none.
func (s *Store) Target(id int) (monitor.Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.targets {
		if t.ID == id {
			return t, true
		}
	}
	return monitor.Target{}, false
}

// RecordCheck applies one check's result to a target and returns the target as
// it is afterwards. Doing it under the lock means two checks of the same
// target arriving at once are applied one after the other, never interleaved.
// It returns false if the target no longer exists.
func (s *Store) RecordCheck(id int, up bool, responseMs int64) (monitor.Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.targets {
		t := &s.targets[i]
		if t.ID == id {
			t.Observe(up)
			t.LastResponseMs = &responseMs
			return *t, true
		}
	}
	return monitor.Target{}, false
}

// Reset discards everything and makes the next id 1 again.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.targets = nil
	s.nextID = 1
}
