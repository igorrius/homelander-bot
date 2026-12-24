package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
)

// A trial voting (#109) lets a community see how voting works before a real one: only the people of the chosen labels
// see it, hear of it and vote, each for an invented apartment, so nobody needs a confirmed ownership and the register
// plays no part. In a real voting the same labels only narrow who the bot writes to, never who votes or what counts.

// Whom the bot tells about a voting.
const (
	TellVoters = "voters" // everyone who may vote in the cabinet
	TellLabels = "labels" // of those, the people of the chosen labels
	TellNobody = "nobody"
)

// trialAreas are the areas of the invented apartments, in turn: unlike votes show how the area counts.
var trialAreas = []int64{4500, 6000, 7500}

// labelPeople returns the active people the labels hang on.
func (s *MeetingService) labelPeople(ctx context.Context, labels []int64) ([]User, error) {
	out, seen := []User{}, map[int64]bool{}
	for _, l := range labels {
		ts, err := s.R.Labels.Targets(ctx, l)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			if t.Type != TargetUser || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			u, err := s.R.Users.Get(ctx, t.ID)
			if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b User) int { return int(a.ID - b.ID) })
	return out, nil
}

// trialVoters gives everyone who takes part an apartment of their own. A trial's ownership, owner and premise ids are
// all the person's account id: they name nothing in the register.
func (s *MeetingService) trialVoters(ctx context.Context, m Meeting) ([]MeetingVoter, error) {
	people, err := s.labelPeople(ctx, m.Settings.LabelIDs)
	if err != nil {
		return nil, err
	}
	defs, err := s.sheetFields(ctx)
	if err != nil {
		return nil, err
	}
	loc := s.lang(ctx, "")
	fields := []MeetingField{}
	for _, id := range m.Settings.FieldIDs {
		if d, ok := defs[id]; ok {
			fields = append(fields, MeetingField{Name: d.Name(loc)})
		}
	}
	vs := make([]MeetingVoter, 0, len(people))
	for i, u := range people {
		n := strconv.Itoa(i + 1)
		vs = append(vs, MeetingVoter{OwnershipID: u.ID, OwnerID: u.ID, PremiseID: u.ID, OwnerName: personName(u),
			Number: n, Type: PremiseApartment, SortKey: PremiseSortKey(n), Area: trialAreas[i%len(trialAreas)], Share: Share{1, 1},
			Fields: slices.Clone(fields)})
	}
	return vs, nil
}

func trialRoll(vs []MeetingVoter) MeetingRoll {
	r := MeetingRoll{Premises: len(vs)}
	for _, v := range vs {
		r.Area += v.Area
	}
	sumVoters(&r, vs)
	return r
}

func trialPremises(vs []MeetingVoter) []MeetingPremise {
	out := make([]MeetingPremise, 0, len(vs))
	for _, v := range vs {
		out = append(out, MeetingPremise{ID: v.PremiseID, Number: v.Number, Type: v.Type, SortKey: v.SortKey, Area: v.Area})
	}
	return out
}

// told narrows the people who may still vote to those the bot may write to.
func (s *MeetingService) told(ctx context.Context, set MeetingSettings, ids []int64) ([]int64, error) {
	if set.Trial {
		return ids, nil // everyone in it was chosen
	}
	switch set.Tell {
	case TellNobody:
		return nil, nil
	case TellLabels:
		people, err := s.labelPeople(ctx, set.LabelIDs)
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(ids, func(id int64) bool {
			return !slices.ContainsFunc(people, func(u User) bool { return u.ID == id })
		}), nil
	}
	return ids, nil
}

// willTell is how many people the bot would write to if a draft started now with these voters.
func (s *MeetingService) willTell(ctx context.Context, m Meeting, vs []MeetingVoter) (int, error) {
	today := s.today()
	m.State, m.SurveyFrom, m.SurveyTo = MeetingOpen, today, today
	ids, err := s.waiting(ctx, voting{m: m, voters: vs})
	if err != nil {
		return 0, err
	}
	ids, err = s.told(ctx, m.Settings, ids)
	return len(ids), err
}
