package domain

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

// PollOrigin is the outbox origin of everything sent for a poll.
func PollOrigin(id int64) string { return PollTarget(id) }

// Deliveries returns the messages sent for a poll (ballots, announcements,
// results and notices); edits and unpins of them are not deliveries.
func (s *PollService) Deliveries(ctx context.Context, id int64) ([]OutboxItem, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	rows, err := s.R.Outbox.ListByOrigin(ctx, PollOrigin(id))
	if err != nil {
		return nil, err
	}
	out := rows[:0]
	for _, r := range rows {
		if r.Msg.Edit == "" && r.Msg.Unpin == "" {
			out = append(out, r)
		}
	}
	return out, nil
}

// History returns every cast and change of a poll's ballots, oldest first.
func (s *PollService) History(ctx context.Context, id int64) ([]BallotChange, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	return s.R.Polls.Changes(ctx, id, "")
}

// Ballots returns a poll's ballots by unit.
func (s *PollService) Ballots(ctx context.Context, id int64) ([]Ballot, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	return s.R.Polls.Ballots(ctx, id)
}

// HouseTurnout is how many premises of a house voted, of those that may.
type HouseTurnout struct {
	HouseID  int64 // 0 = community premises
	Voted    int
	Eligible int
}

// TurnoutByHouse splits an apartment-mode poll's turnout by house (nil in person mode).
func (s *PollService) TurnoutByHouse(ctx context.Context, p Poll) ([]HouseTurnout, error) {
	if p.Count != CountApartment {
		return nil, nil
	}
	voters, err := s.Voters(ctx, p)
	if err != nil {
		return nil, err
	}
	ballots, err := s.R.Polls.Ballots(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	seen := map[PollUnit]bool{}
	var ids []int64
	for _, units := range voters {
		for _, u := range units {
			if !seen[u] {
				seen[u] = true
				ids = append(ids, u.PremiseID)
			}
		}
	}
	for _, b := range ballots {
		ids = append(ids, b.Unit.PremiseID)
	}
	premises, err := s.R.Premises.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	by := map[int64]*HouseTurnout{}
	get := func(premise int64) *HouseTurnout {
		id := premises[premise].HouseID
		if by[id] == nil {
			by[id] = &HouseTurnout{HouseID: id}
		}
		return by[id]
	}
	for u := range seen {
		get(u.PremiseID).Eligible++
	}
	for _, b := range ballots {
		get(b.Unit.PremiseID).Voted++
	}
	out := make([]HouseTurnout, 0, len(by))
	for _, t := range by {
		out = append(out, *t)
	}
	// Houses by id, community premises last.
	slices.SortFunc(out, func(a, b HouseTurnout) int {
		if (a.HouseID == 0) != (b.HouseID == 0) {
			return cmp.Compare(b.HouseID, a.HouseID) // 0 after any id
		}
		return cmp.Compare(a.HouseID, b.HouseID)
	})
	return out, nil
}

// AcceptsVotes says whether p takes votes at now: open and before its end
// (the timer closes it within a minute of the end, but the end is the end).
func (p Poll) AcceptsVotes(now time.Time) bool { return p.State == PollOpen && now.Before(p.EndsAt) }

// ResultsVisible says whether residents may see p's results now.
func (p Poll) ResultsVisible() bool {
	return p.State == PollClosed || (p.State == PollOpen && p.LiveResults)
}

// Results returns what residents may see of p's results: the frozen result
// of a closed poll, the live tally of an open poll that shows it, else nil.
func (s *PollService) Results(ctx context.Context, p Poll) (*PollResult, error) {
	switch {
	case p.State == PollClosed:
		return p.Result, nil
	case p.ResultsVisible():
		r, err := s.Tally(ctx, p)
		return &r, err
	}
	return nil, nil
}

// MaskOptions lists the option indexes of a ballot mask.
func MaskOptions(mask uint16) []int { return maskOptions(mask) }

// EntranceNames are a poll's entrances as people say them, "Будинок 2 · під'їзд 3", in loc.
func (s *PollService) EntranceNames(ctx context.Context, loc string, p Poll) ([]string, error) {
	out := make([]string, 0, len(p.EntranceIDs))
	for _, id := range p.EntranceIDs {
		e, err := s.R.Entrances.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		h, err := s.R.Houses.Get(ctx, e.HouseID)
		if err != nil {
			return nil, err
		}
		out = append(out, h.Name+" · "+EntranceLabel(s.I18n, loc, e.Number, e.Name))
	}
	return out, nil
}
