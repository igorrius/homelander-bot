package domain

import "context"

// deliver sends a poll's ballots and chat announcements (filled in by the bot part).
func (s *PollService) deliver(context.Context, Poll) error { return nil }

// finish edits, unpins and posts the results of a closed or cancelled poll.
func (s *PollService) finish(context.Context, Poll) error { return nil }
