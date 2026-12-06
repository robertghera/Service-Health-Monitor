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

// Store is safe for concurrent use.
type Store struct {
	mu             sync.Mutex
	targets        []monitor.Target // kept in id order, because ids only grow
	nextID         int
	incidents      []monitor.Incident
	nextIncidentID int
	history        []checkRecord

	// gen counts resets: ids restart at 1, so a check begun before a reset
	// is told apart by its older gen.
	gen int
}

type checkRecord struct {
	targetID int
	at       time.Time
	up       bool
}

func New() *Store {
	return &Store{nextID: 1, nextIncidentID: 1}
}

// AddTarget stores a validated spec; it returns the target and the generation.
func (s *Store) AddTarget(spec monitor.TargetSpec) (monitor.Target, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Assumed up until N checks in a row say otherwise.
	t := monitor.Target{ID: s.nextID, TargetSpec: spec, State: monitor.StateUp}
	s.nextID++
	s.targets = append(s.targets, t)
	return t, s.gen
}

// Generation changes on every reset.
func (s *Store) Generation() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

// Targets returns a copy of all targets, ordered by id.
func (s *Store) Targets() []monitor.Target {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]monitor.Target, len(s.targets))
	copy(out, s.targets)
	return out
}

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

// RecordCheck applies one check made at time at, opening an incident when the
// state turns down and closing it on recovery. ok is false if the target is
// gone or gen is stale. One lock throughout: two checks never interleave.
func (s *Store) RecordCheck(id, gen int, res check.Result, at time.Time) (t monitor.Target, changed, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if gen != s.gen {
		return monitor.Target{}, false, false
	}
	i := slices.IndexFunc(s.targets, func(t monitor.Target) bool { return t.ID == id })
	if i < 0 {
		return monitor.Target{}, false, false
	}
	target := &s.targets[i]
	s.history = append(s.history, checkRecord{targetID: id, at: at, up: res.Up})

	changed = target.Observe(res.Up)
	ms := res.ResponseMs
	target.LastResponseMs = &ms
	if res.CertExpiresAt != nil {
		target.CertExpiresAt = res.CertExpiresAt
	}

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

// Incidents returns a copy, newest first, ties by ascending id.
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

// Uptime counts the checks of a target made in [from, to], and how many were
// up. ok is false if there is no such target.
func (s *Store) Uptime(id int, from, to time.Time) (checks, up int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !slices.ContainsFunc(s.targets, func(t monitor.Target) bool { return t.ID == id }) {
		return 0, 0, false
	}
	for _, c := range s.history {
		if c.targetID == id && !c.at.Before(from) && !c.at.After(to) {
			checks++
			if c.up {
				up++
			}
		}
	}
	return checks, up, true
}

// Reset discards everything and makes the next ids 1 again.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.targets = nil
	s.nextID = 1
	s.incidents = nil
	s.nextIncidentID = 1
	s.history = nil
	s.gen++
}
