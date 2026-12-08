package monitor

import (
	"fmt"
	"time"
)

// Incident is one period during which the service believed a target was down.
// Both times are when the monitor confirmed the change (the Nth check in a
// row), so the real outage began up to N-1 intervals before StartedAt.
type Incident struct {
	ID         int        `json:"id"`
	TargetID   int        `json:"target_id"`
	TargetName string     `json:"target_name"`
	StartedAt  time.Time  `json:"started_at"`
	EndedAt    *time.Time `json:"ended_at"` // null while the incident is open
	Observed   string     `json:"observed"`
}

// DownReason is what an incident and its alert say was observed.
func DownReason(lastReason string) string {
	return fmt.Sprintf("%d checks in a row failed, the last with: %s", N, lastReason)
}
