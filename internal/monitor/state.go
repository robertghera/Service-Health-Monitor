package monitor

// State is what the service believes about a target. It is not what the last
// check saw: one observation alone never changes it.
type State string

const (
	StateUp   State = "up"
	StateDown State = "down"
)

// N consecutive disagreeing observations change the state.
const N = 3

// Observe applies one observation and reports whether the state changed. An
// agreeing observation resets the count: down, down, up, down stays up.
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
