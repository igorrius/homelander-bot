package domain

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// PetSettings are the pets module's settings.
type PetSettings struct {
	// QRCalls lets residents make a code for their pet, by which anyone who shares their phone with the bot may call them.
	QRCalls bool `json:"qrCalls"`
	// PersonPerDay is how many calls one person, from here or outside, may make in a day.
	PersonPerDay int `json:"personPerDay"`
	// WaitMinutes is how long owners have before the finder hears that nobody answered yet, and a photo of an animal
	// without a tag goes to AnnounceLabelID's chats (0: nowhere).
	WaitMinutes     int   `json:"waitMinutes"`
	AnnounceLabelID int64 `json:"announceLabelId"`
	// CallHours is how long a call may be answered.
	CallHours int `json:"callHours"`
}

// DefaultPetSettings apply to whatever an admin never saved.
var DefaultPetSettings = PetSettings{QRCalls: true, PersonPerDay: 5, WaitMinutes: 15, CallHours: 24}

// Settings returns the module's settings, defaults filled in. A deleted label announces nowhere.
func (s *PetService) Settings(ctx context.Context) (PetSettings, error) {
	v, err := s.Modules.Get(ctx, PetsCode)
	if err != nil {
		return PetSettings{}, err
	}
	st := DefaultPetSettings
	_ = json.Unmarshal(v.Settings, &st)
	if st.AnnounceLabelID != 0 {
		if _, err := s.R.Labels.Get(ctx, st.AnnounceLabelID); errors.Is(err, ErrNotFound) {
			st.AnnounceLabelID = 0
		} else if err != nil {
			return PetSettings{}, err
		}
	}
	return st, nil
}

// SaveSettings changes the module's settings.
func (s *PetService) SaveSettings(ctx context.Context, st PetSettings, a Actor) (PetSettings, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return PetSettings{}, err
	}
	v := validation{}
	for name, f := range map[string]struct{ n, lo, hi int }{
		"personPerDay": {st.PersonPerDay, 1, 100}, "waitMinutes": {st.WaitMinutes, 1, 24 * 60}, "callHours": {st.CallHours, 1, 72},
	} {
		if f.n < f.lo || f.n > f.hi {
			v.add(name, "out_of_range")
		}
	}
	if st.AnnounceLabelID != 0 {
		if _, err := s.R.Labels.Get(ctx, st.AnnounceLabelID); errors.Is(err, ErrNotFound) {
			v.add("announceLabelId", "invalid")
		} else if err != nil {
			return PetSettings{}, err
		}
	}
	if err := v.err(); err != nil {
		return PetSettings{}, err
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return PetSettings{}, err
	}
	if err := s.Modules.SaveSettings(ctx, PetsCode, raw, a); err != nil {
		return PetSettings{}, err
	}
	return s.Settings(ctx)
}

// PetCounts are the numbers of the register.
type PetCounts struct {
	Pets   int            `json:"pets"`
	Owners int            `json:"owners"`
	Kinds  map[string]int `json:"kinds"` // by dog, cat, other
	Codes  int            `json:"codes"` // pets with a code made here
	Tags   int            `json:"tags"`  // pets with another service's tag
}

// PetStats are the module's numbers, with no names, phones or descriptions.
type PetStats struct {
	PetCounts
	// Days are the calls of the last days, oldest first; days without calls are left out. Escalated counts the photos
	// shown in the chats.
	Days       []CallDay `json:"days"`
	Calls      int       `json:"calls"`
	Answered   int       `json:"answered"`
	AnswerRate float64   `json:"answerRate"`
}

// Stats counts the register and the calls of the last days (1 to 90).
func (s *PetService) Stats(ctx context.Context, days int) (PetStats, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return PetStats{}, err
	}
	var out PetStats
	var err error
	if out.PetCounts, err = s.R.Pets.Counts(ctx); err != nil {
		return PetStats{}, err
	}
	since := s.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-min(max(days, 1), 90))
	if out.Days, err = s.R.PetCalls.Days(ctx, since); err != nil {
		return PetStats{}, err
	}
	for _, d := range out.Days {
		out.Calls += d.Calls
		out.Answered += d.Answered
	}
	if out.Calls > 0 {
		out.AnswerRate = float64(out.Answered) / float64(out.Calls)
	}
	return out, nil
}
