package monitor

import "testing"

func TestObserve(t *testing.T) {
	const u, d = true, false

	cases := []struct {
		name         string
		observations []bool
		wantState    State
		wantChanges  int // how many times the state changed along the way
	}{
		{"no observations", nil, StateUp, 0},
		{"one blip is not an outage", []bool{d}, StateUp, 0},
		{"two failures are not an outage", []bool{d, d}, StateUp, 0},
		{"three failures in a row are", []bool{d, d, d}, StateDown, 1},
		{"an up in between resets the count", []bool{d, d, u, d, d}, StateUp, 0},
		{"more failures change nothing more", []bool{d, d, d, d, d}, StateDown, 1},
		{"one success does not recover", []bool{d, d, d, u}, StateDown, 1},
		{"three successes recover", []bool{d, d, d, u, u, u}, StateUp, 2},
		{"a failure during recovery resets it", []bool{d, d, d, u, u, d, u, u}, StateDown, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tg := Target{State: StateUp}
			changes := 0
			for _, up := range tc.observations {
				if tg.Observe(up) {
					changes++
				}
			}
			if tg.State != tc.wantState || changes != tc.wantChanges {
				t.Errorf("state = %s after %d changes, want %s after %d", tg.State, changes, tc.wantState, tc.wantChanges)
			}
		})
	}
}
