package domain

import (
	"context"
	"time"
)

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

// ParseAmountForTest exposes parseAmount with the projects' maximum.
func ParseAmountForTest(s string) (int64, bool) { return parseAmount(s, maxTarget) }

// ParseDayForTest exposes parseTypedDay.
func ParseDayForTest(s string, today time.Time) (string, bool) { return parseTypedDay(s, today) }

// MenuBackoff exposes menuBackoff to the tests.
var MenuBackoff = menuBackoff

// LoadOutboxFile loads the file a queued message carries, as the worker does at send time.
func LoadOutboxFile(ctx context.Context, w *OutboxWorker, m *OutMessage) error { return w.loadImage(ctx, m) }
