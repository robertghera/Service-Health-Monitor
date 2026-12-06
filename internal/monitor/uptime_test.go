package monitor

import "testing"

func TestUptimePercent(t *testing.T) {
	cases := []struct {
		up, checks int
		want       float64
	}{
		{3, 3, 100},
		{0, 5, 0},
		{1, 3, 33.33},
		{2, 3, 66.67},
		{201, 20000, 1.01}, // exactly 1.005: half away from zero
		{1, 20000, 0.01},   // exactly 0.005
	}
	for _, c := range cases {
		got := UptimePercent(c.up, c.checks)
		if got == nil || *got != c.want {
			t.Errorf("UptimePercent(%d, %d) = %v, want %v", c.up, c.checks, got, c.want)
		}
	}
}

func TestUptimePercentWithNoChecksIsNil(t *testing.T) {
	if got := UptimePercent(0, 0); got != nil {
		t.Errorf("UptimePercent(0, 0) = %v, want nil", *got)
	}
}
