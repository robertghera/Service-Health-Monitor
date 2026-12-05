package monitor

// State is what the service believes about a target. It is not what the last
// check saw: one observation alone never changes it.
type State string

const (
	StateUp   State = "up"
	StateDown State = "down"
)

// N is how many consecutive observations must disagree with the state before
// the state changes.
const N = 3

// Observe applies one observation to the target and reports whether the state
// changed. An observation that agrees with the state resets the count, so
// only N disagreeing observations in a row can change it: down, down, up, down
// leaves an up target up.
func (t *Target) Observe(up bool) (changed bool) {
	observed := StateDown
	if up {
		observed = StateUp
	}

	if observed == t.State {
		t.disagree = 0
		return false
	}

	t.disagree++
	if t.disagree < N {
		return false
	}
	t.State = observed
	t.disagree = 0
	return true
}
