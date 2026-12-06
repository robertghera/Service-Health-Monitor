// Package scheduler checks every target in the background on its own interval.
package scheduler

import (
	"context"
	"sync"
	"time"

	"atad-project/internal/check"
	"atad-project/internal/monitor"
	"atad-project/internal/store"
)

// Scheduler runs one goroutine per target.
type Scheduler struct {
	store *store.Store

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
}

func New(st *store.Store) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{store: st, ctx: ctx, cancel: cancel}
}

// Start checks t every interval until StopAll. The first check comes one
// interval later, not at once: an immediate check would be the 3rd failure in
// the project's own test and turn the target down.
func (s *Scheduler) Start(t monitor.Target, gen int) {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()

	go s.run(ctx, t, gen)
}

func (s *Scheduler) run(ctx context.Context, t monitor.Target, gen int) {
	ticker := time.NewTicker(t.Interval())
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		res := check.Run(t)
		if _, _, ok := s.store.RecordCheck(t.ID, gen, res, time.Now().UTC()); !ok {
			return // discarded by /reset
		}
	}
}

// StopAll stops every goroutine started so far.
func (s *Scheduler) StopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
}
