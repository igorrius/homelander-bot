package domain

import (
	"context"
	"io"
	"slices"
	"time"
)

// What the cabinet and the admin panel show of calls.

// PetCallView is a call as one person sees it: its finder, or an owner it may concern.
type PetCallView struct {
	Call PetCall
	Live bool
	// Of a call the person made: who answered, their phone only if they sent it, and how many owners it reached.
	AnsweredBy *CallPerson
	Owners     int
	// Of a call that reached the person, or a found animal anyone may claim: what they answered and may still answer, and
	// who found it, once they may know.
	Target  PetCallTarget
	Answers []string
	Finder  *CallPerson
}

// MyPetCalls are the calls of the last days a person made, those that reached them, and other animals found lately.
type MyPetCalls struct {
	Made, Received, Found []PetCallView
}

// petCallsShown is how long the cabinet shows a call: the longest it may live.
const petCallsShown = 72 * time.Hour

// MyCalls returns the calls that concern a person.
func (s *PetService) MyCalls(ctx context.Context, userID int64) (MyPetCalls, error) {
	out := MyPetCalls{Made: []PetCallView{}, Received: []PetCallView{}, Found: []PetCallView{}}
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return out, err
	}
	now := s.Now()
	since := now.Add(-petCallsShown)
	loc := s.people().userLoc(ctx, userID)
	made, _, err := s.R.PetCalls.List(ctx, PetCallQuery{CallerID: userID, Since: since, Limit: 20})
	if err != nil {
		return out, err
	}
	for _, c := range made {
		v := PetCallView{Call: c, Live: now.Before(c.ExpiresAt), Owners: len(c.Targets), Answers: []string{}}
		if c.AnsweredBy != nil {
			// Who answered is hidden until they send their number.
			if c.Answer == AnswerPhone {
				if v.AnsweredBy, err = s.people().callPerson(ctx, loc, *c.AnsweredBy, true); err != nil {
					return out, err
				}
			}
		}
		out.Made = append(out.Made, v)
	}
	got, _, err := s.R.PetCalls.List(ctx, PetCallQuery{TargetID: userID, Since: since, Limit: 20})
	if err != nil {
		return out, err
	}
	for _, c := range got {
		t, _ := c.Target(userID)
		v, err := s.received(ctx, loc, c, t)
		if err != nil {
			return out, err
		}
		out.Received = append(out.Received, v)
	}
	found, err := s.R.PetCalls.Found(ctx, now)
	if err != nil {
		return out, err
	}
	for _, c := range found {
		if _, mine := c.Target(userID); mine {
			continue
		}
		if ok, err := s.maySee(ctx, userID, c); err != nil {
			return out, err
		} else if !ok {
			continue
		}
		v, err := s.received(ctx, loc, c, PetCallTarget{})
		if err != nil {
			return out, err
		}
		out.Found = append(out.Found, v)
	}
	return out, nil
}

func (s *PetService) received(ctx context.Context, loc string, c PetCall, t PetCallTarget) (PetCallView, error) {
	v := PetCallView{Call: c, Live: s.Now().Before(c.ExpiresAt), Target: t, Answers: c.answersLeft(t, s.Now())}
	if !c.knowsFinder(t) {
		return v, nil
	}
	var err error
	v.Finder, err = s.finder(ctx, loc, c)
	return v, err
}

// AdminPetCall is a call in the admins' log.
type AdminPetCall struct {
	Call    PetCall
	Finder  *CallPerson
	Owners  []CallPerson // those who answered; of a call by a code, everyone it reached
	Answers map[int64]string
}

// AdminCalls returns a page of the call log with the people's names, in the admin's language.
func (s *PetService) AdminCalls(ctx context.Context, adminID int64, q PetCallQuery) ([]AdminPetCall, int, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return nil, 0, err
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	calls, total, err := s.R.PetCalls.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	loc := s.people().userLoc(ctx, adminID)
	out := make([]AdminPetCall, 0, len(calls))
	for _, c := range calls {
		a := AdminPetCall{Call: c, Owners: []CallPerson{}, Answers: map[int64]string{}}
		if a.Finder, err = s.finder(ctx, loc, c); err != nil {
			return nil, 0, err
		}
		ts := slices.Clone(c.Targets)
		if c.Via == PetViaPhoto {
			ts = slices.DeleteFunc(ts, func(t PetCallTarget) bool { return t.Answer != AnswerComing && t.Answer != AnswerPhone })
		}
		for _, t := range ts {
			p, err := s.people().callPerson(ctx, loc, t.UserID, false)
			if err != nil {
				return nil, 0, err
			}
			a.Owners = append(a.Owners, *p)
			a.Answers[t.UserID] = t.Answer
		}
		out = append(out, a)
	}
	return out, total, nil
}

// ActPetsExported is an admin downloading the register (details: rows, format).
const ActPetsExported = "pets.exported"

// ExportRegister writes the register as CSV in lang (uk: semicolons), without phones. The download is audited.
func (s *PetService) ExportRegister(ctx context.Context, w io.Writer, lang string, a Actor) error {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return err
	}
	var rows []PetRow
	for {
		page, total, err := s.R.Pets.List(ctx, PetQuery{Limit: 200, Offset: len(rows)})
		if err != nil {
			return err
		}
		rows = append(rows, page...)
		if len(page) == 0 || len(rows) >= total {
			break
		}
	}
	lang = csvLang(lang)
	loc := s.I18n.Pick(lang)
	cw, err := NewCSV(w, lang)
	if err != nil {
		return err
	}
	head := []string{"kind", "about", "tag", "owner", "premises", "added"}
	for i, k := range head {
		head[i] = s.t(loc, "export."+k, nil)
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, r := range rows {
		prem, err := s.people().premisesText(ctx, loc, r.UserID)
		if err != nil {
			return err
		}
		if err := cw.Write([]string{s.t(loc, "kind."+kindKey(r.Kind), nil), r.About, r.Tag, s.people().personName(ctx, r.UserID), prem,
			r.CreatedAt.UTC().Format(time.DateOnly)}); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	return s.audit(ctx, a, ActPetsExported, "pets", map[string]any{"rows": len(rows), "format": "csv"})
}
