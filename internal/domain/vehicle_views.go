package domain

import (
	"context"
	"time"
)

// What the cabinet and the admin panel show of calls. Nobody is anonymous: an owner sees who calls and
// from which premises; the caller sees who answered, and their phone only when that owner chose to send it.

// CallPerson is a person in a call as someone else sees them.
type CallPerson struct {
	// Outsider: not one of the community's people, so ID is 0. Erased: their data is gone.
	Outsider, Erased bool
	ID               int64
	Name             string
	Premises         string // the premises they live in, in the viewer's language
	Phone            string // only where the person shared it
}

// OutgoingCall is a call a person made, as they see it.
type OutgoingCall struct {
	Call       VehicleCall
	Live       bool
	Escalated  bool
	AnsweredBy *CallPerson // the owner who is coming or sent the phone
	Owners     int         // how many owners the call reached
	Declined   int         // how many of them can't come or marked it spam
}

// IncomingCall is a call that reached a person, as they see it.
type IncomingCall struct {
	Call   VehicleCall
	Target CallTarget
	Caller *CallPerson // nil when a module called or the caller was deleted
	// Module is the name of the module that called, in the person's language ("" for a person).
	Module string
	// Answers are what the person may still press.
	Answers []string
}

// AdminCall is a call in the admins' log.
type AdminCall struct {
	Call    VehicleCall
	Module  string // the name of the module that called, if one did
	Caller  *CallPerson
	Owners  []CallPerson
	Answers map[int64]string // each owner's answer
}

// callPerson builds how viewer sees a person; phone adds their phone.
func (s *VehicleService) callPerson(ctx context.Context, loc string, id int64, phone bool) (*CallPerson, error) {
	p := &CallPerson{ID: id, Name: s.personName(ctx, id)}
	if s.I18n != nil {
		prem, err := s.premisesText(ctx, loc, id)
		if err != nil {
			return nil, err
		}
		p.Premises = prem
	}
	if phone {
		if u, err := s.R.Users.Get(ctx, id); err == nil {
			p.Phone = u.Phone
		}
	}
	return p, nil
}

// answersLeft are the answers an owner may still give, the same as the bot's buttons.
func answersLeft(c VehicleCall, t CallTarget, now time.Time) []string {
	switch {
	case !c.Live(now):
		return []string{}
	case t.Answer == "" && c.State == CallOpen:
		return []string{AnswerComing, AnswerPhone, AnswerCant, AnswerSpam}
	case t.Answer == AnswerComing && c.State == CallAnswered:
		return []string{AnswerPhone}
	}
	return []string{}
}

// MyCallViews returns the calls of the last day a person made and the ones that reached them.
func (s *VehicleService) MyCallViews(ctx context.Context, userID int64) ([]OutgoingCall, []IncomingCall, error) {
	outgoing, incoming, err := s.MyCalls(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	loc := s.userLoc(ctx, userID)
	now := s.Now()
	outs := make([]OutgoingCall, 0, len(outgoing))
	for _, c := range outgoing {
		o := OutgoingCall{Call: c, Live: c.Live(now), Escalated: c.EscalatedAt != nil, Owners: len(c.Targets)}
		for _, t := range c.Targets {
			if t.Answer == AnswerCant || t.Answer == AnswerSpam {
				o.Declined++
			}
		}
		if c.AnsweredBy != nil {
			p, err := s.callPerson(ctx, loc, *c.AnsweredBy, c.Answer == AnswerPhone)
			if err != nil {
				return nil, nil, err
			}
			o.AnsweredBy = p
		}
		outs = append(outs, o)
	}
	ins := make([]IncomingCall, 0, len(incoming))
	for _, c := range incoming {
		t, _ := c.Target(userID)
		in := IncomingCall{Call: c, Target: t, Answers: answersLeft(c, t, now)}
		if c.CallerModule != "" {
			in.Module = s.moduleCaller(ctx, c.CallerModule, loc)
		}
		if c.Outsider {
			p, err := s.outsiderPerson(ctx, c)
			if err != nil {
				return nil, nil, err
			}
			in.Caller = p
		}
		if c.CallerID != nil {
			p, err := s.callPerson(ctx, loc, *c.CallerID, false)
			if err != nil {
				return nil, nil, err
			}
			in.Caller = p
		}
		ins = append(ins, in)
	}
	return outs, ins, nil
}

// AdminCalls returns a page of the call log with the people's names, in the admin's language.
func (s *VehicleService) AdminCalls(ctx context.Context, adminID int64, q CallQuery) ([]AdminCall, int, error) {
	calls, total, err := s.Calls(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	loc := s.userLoc(ctx, adminID)
	out := make([]AdminCall, 0, len(calls))
	for _, c := range calls {
		a := AdminCall{Call: c, Owners: []CallPerson{}, Answers: map[int64]string{}}
		if c.CallerModule != "" {
			a.Module = s.moduleCaller(ctx, c.CallerModule, loc)
		}
		if c.Outsider {
			if a.Caller, err = s.outsiderPerson(ctx, c); err != nil {
				return nil, 0, err
			}
		}
		if c.CallerID != nil {
			if a.Caller, err = s.callPerson(ctx, loc, *c.CallerID, false); err != nil {
				return nil, 0, err
			}
		}
		for _, t := range c.Targets {
			p, err := s.callPerson(ctx, loc, t.UserID, false)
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
