package domain

// SetPenaltyStatsCap changes how many rows penalties.stats keeps and returns
// a function that puts the limit back.
func SetPenaltyStatsCap(n int) func() {
	old := penaltyStatsCap
	penaltyStatsCap = n
	return func() { penaltyStatsCap = old }
}
