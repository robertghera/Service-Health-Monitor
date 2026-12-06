// Package store keeps everything the service holds, in memory. A restart
// loses it; /reset clears it.
package store

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"atad-project/internal/check"
	"atad-project/internal/monitor"
)

// Store is safe to use from several goroutines at once (HTTP handlers and,
// later, the scheduler).
type Store struct {
	mu             sync.Mutex
	targets        []monitor.Target // kept in id order, because ids only grow
	nextID         int
	incidents      []monitor.Incident
	nextIncidentID int
}

// New returns an empty store whose first ids will be 1.
func New() *Store {
	return &Store{nextID: 1, nextIncidentID: 1}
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

// RecordCheck applies one check's result, made at time at, to a target. It
// opens an incident when the state turns down and closes it when the state
// turns up again. It returns the target as it is afterwards and whether its
// state changed; ok is false if the target no longer exists.
//
// Doing all of this under the lock means two checks of the same target
// arriving at once are applied one after the other, never interleaved.
func (s *Store) RecordCheck(id int, res check.Result, at time.Time) (t monitor.Target, changed, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	i := slices.IndexFunc(s.targets, func(t monitor.Target) bool { return t.ID == id })
	if i < 0 {
		return monitor.Target{}, false, false
	}
	target := &s.targets[i]

	changed = target.Observe(res.Up)
	ms := res.ResponseMs
	target.LastResponseMs = &ms

	if changed && target.State == monitor.StateDown {
		s.incidents = append(s.incidents, monitor.Incident{
			ID:         s.nextIncidentID,
			TargetID:   target.ID,
			TargetName: target.Name,
			StartedAt:  at,
			Observed:   fmt.Sprintf("%d checks in a row failed, the last with: %s", monitor.N, res.Reason),
		})
		s.nextIncidentID++
	}
	if changed && target.State == monitor.StateUp {
		for j := range s.incidents {
			if s.incidents[j].TargetID == id && s.incidents[j].EndedAt == nil {
				end := at
				s.incidents[j].EndedAt = &end
			}
		}
	}
	return *target, changed, true
}

// Incidents returns a copy of all incidents, newest first; incidents that
// started at the same moment are ordered by ascending id.
func (s *Store) Incidents() []monitor.Incident {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := slices.Clone(s.incidents)
	if out == nil {
		out = []monitor.Incident{} // so the JSON is [], not null
	}
	slices.SortStableFunc(out, func(a, b monitor.Incident) int {
		if c := b.StartedAt.Compare(a.StartedAt); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	return out
}

// Reset discards everything and makes the next ids 1 again.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.targets = nil
	s.nextID = 1
	s.incidents = nil
	s.nextIncidentID = 1
}
