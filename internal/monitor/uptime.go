package monitor

// UptimePercent is up/checks as a percentage rounded to two decimals, half away
// from zero, or nil when there were no checks. Computed in integers:
// math.Round(x*100)/100 on floats turns 1.005 into 1.00.
func UptimePercent(up, checks int) *float64 {
	if checks == 0 {
		return nil
	}
	hundredths := (up*10000*2 + checks) / (2 * checks)
	p := float64(hundredths) / 100
	return &p
}
