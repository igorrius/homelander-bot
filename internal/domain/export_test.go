package domain

// SetPenaltyStatsCap changes how many rows penalties.stats keeps and returns
// a function that puts the limit back.
func SetPenaltyStatsCap(n int) func() {
	old := penaltyStatsCap
	penaltyStatsCap = n
	return func() { penaltyStatsCap = old }
}

// Poll rendering, for golden tests.
var (
	RenderAnnouncement = renderAnnouncement
	RenderBallot       = renderBallot
	RenderResults      = renderResults
	PollButton         = pollButton
	ParsePollButton    = parsePollButton
	PollTime           = pollTime
)

// Ballot steps.
const (
	StepChoose    = stepChoose
	StepAccepted  = stepAccepted
	StepConfirm   = stepConfirm
	StepClosed    = stepClosed
	StepCancelled = stepCancelled
	StepStale     = stepStale
)
