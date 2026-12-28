package domain

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DoorVisitors are what a visitor may say they are.
var DoorVisitors = []string{"guest", "courier", "master", "visitor"}

// AnswerOpened means a resident let the visitor in with a module's action.
const AnswerOpened = "opened"

// DoorCall is one ring of a flat. Its states and answers are those of calls to a car's owner.
type DoorCall struct {
	ID        int64
	PointID   *int64
	PremiseID int64
	// Outsider: the visitor is not a user; OutsiderID is nil once their data was erased. Otherwise CallerID rang.
	Outsider   bool
	OutsiderID *int64
	CallerID   *int64
	Who        string // one of DoorVisitors
	State      string
	Answer     string
	AnsweredBy *int64
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Targets    []DoorTarget
}

// DoorTarget is a resident a ring reached.
type DoorTarget struct {
	UserID int64
	Answer string
}

// DoorMessage is the bot message a resident got about a ring.
type DoorMessage struct {
	CallID    int64
	UserID    int64
	Messenger string
	ChatID    string
	MessageID string
}

// DoorVisitor is who rings: someone from outside or a user.
type DoorVisitor struct {
	Outsider *Outsider
	UserID   int64
}

// DoorStats counts rings.
type DoorStats struct {
	Calls    int `json:"calls"`
	Answered int `json:"answered"`
	Declined int `json:"declined"`
	Missed   int `json:"missed"`
	Spam     int `json:"spam" jsonschema:"rings some resident marked as spam"`
}

// DoorCallRepo stores rings, whom residents barred and how each wants to be rung.
type DoorCallRepo interface {
	// Create stores a ring with its targets.
	Create(ctx context.Context, c *DoorCall) error
	Get(ctx context.Context, id int64) (DoorCall, error)
	// Update saves the ring's state, answer and end.
	Update(ctx context.Context, c DoorCall) error
	SetAnswer(ctx context.Context, callID, userID int64, answer string) error
	// Incoming returns the rings that reached a person since a time, newest first.
	Incoming(ctx context.Context, userID int64, since time.Time) ([]DoorCall, error)
	// Due returns the open rings whose time ran out.
	Due(ctx context.Context, now time.Time) ([]DoorCall, error)
	// CountBy counts a visitor's rings since a time, of one flat when premiseID is set.
	CountBy(ctx context.Context, outsiderID, userID, premiseID int64, since time.Time) (int, error)
	// SpamFlats counts the flats that marked a visitor's rings as spam since a time.
	SpamFlats(ctx context.Context, outsiderID, userID int64, since time.Time) (int, error)
	CountByPoint(ctx context.Context, since time.Time) (map[int64]int, error)
	Stats(ctx context.Context, since time.Time) (DoorStats, error)
	DeleteBefore(ctx context.Context, t time.Time) error
	AddMessage(ctx context.Context, m DoorMessage) error
	Messages(ctx context.Context, callID int64) ([]DoorMessage, error)

	// Block and Blocked take keyed hashes of the account and the phone, never the values.
	Block(ctx context.Context, userID int64, who [][]byte, at time.Time) error
	Blocked(ctx context.Context, userID int64, who [][]byte) (bool, error)

	// Choices are the residents' own choices for a flat, by user.
	Choices(ctx context.Context, premiseID int64) (map[int64]RingChoice, error)
	SaveChoice(ctx context.Context, c RingChoice) error
}

const (
	doorOrigin        = "door:"  // outbox origin of a resident's message (its sends are recorded for edits)
	doorVisitorOrigin = "doorv:" // and of what the visitor is told
)

func (c DoorCall) target(userID int64) (DoorTarget, bool) {
	i := slices.IndexFunc(c.Targets, func(t DoorTarget) bool { return t.UserID == userID })
	if i < 0 {
		return DoorTarget{}, false
	}
	return c.Targets[i], true
}

// answersFor is what a resident may still press.
func (c DoorCall) answersFor(userID int64, now time.Time) []string {
	t, ok := c.target(userID)
	switch {
	case !ok || !now.Before(c.ExpiresAt):
		return []string{}
	case c.State == CallOpen && t.Answer == "":
		return []string{AnswerComing, AnswerPhone, AnswerCant, AnswerSpam}
	case c.State == CallAnswered && t.Answer == AnswerComing:
		return []string{AnswerPhone}
	}
	return []string{}
}

// ring rings a flat. Whether anybody was there to be rung is never told: it only ends unanswered.
func (s *DoorService) ring(ctx context.Context, p QRPoint, premiseID int64, v DoorVisitor, who string) (DoorCall, error) {
	var out DoorCall
	set, err := s.Settings(ctx)
	if err != nil {
		return out, err
	}
	now := s.Now()
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		out = DoorCall{PremiseID: premiseID, PointID: &p.ID, Who: who, State: CallOpen, CreatedAt: now, ExpiresAt: now.Add(DoorCallWait)}
		var outsiderID int64
		if o := v.Outsider; o != nil {
			if u, err := s.R.Users.GetByPhone(ctx, o.Phone); err == nil && u.Status == StatusDisabled {
				return ErrForbidden
			} else if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			o.LastCallAt = now
			if err := s.R.Outsiders.Save(ctx, o); err != nil {
				return err
			}
			outsiderID = o.ID
			out.Outsider, out.OutsiderID = true, &o.ID
		} else {
			out.CallerID = &v.UserID
		}
		// The limits of a refused ring roll the saved visitor back with the transaction.
		if err := s.checkDoorLimits(ctx, outsiderID, v.UserID, premiseID, set); err != nil {
			return err
		}
		ringers, err := s.ringers(ctx, premiseID)
		if err != nil {
			return err
		}
		hashes := s.visitorHashes(v.Outsider, v.UserID)
		var self []DoorTarget
		for _, r := range ringers {
			if !r.Rings {
				continue
			}
			if v.Outsider == nil && r.User.ID == v.UserID {
				self = append(self, DoorTarget{UserID: r.User.ID})
				continue
			}
			blocked, err := s.R.DoorCalls.Blocked(ctx, r.User.ID, hashes)
			if err != nil {
				return err
			}
			if !blocked {
				out.Targets = append(out.Targets, DoorTarget{UserID: r.User.ID})
			}
		}
		if len(ringers) == 1 { // someone who lives alone may try their own bell
			out.Targets = append(out.Targets, self...)
		}
		if err := s.R.DoorCalls.Create(ctx, &out); err != nil {
			return err
		}
		for _, t := range out.Targets {
			m, err := s.residentMessage(ctx, out, t)
			if err != nil {
				return err
			}
			if _, err := s.Notifier.SendToUser(ctx, t.UserID, m, doorOrigin+strconv.FormatInt(out.ID, 10)); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *DoorService) checkDoorLimits(ctx context.Context, outsiderID, userID, premiseID int64, set DoorSettings) error {
	now := s.Now()
	day := now.Add(-24 * time.Hour)
	for _, l := range []struct {
		premise int64
		since   time.Time
		max     int
	}{{premiseID, now.Add(-doorFlatPause), 1}, {premiseID, now.Add(-time.Hour), doorFlatPerHour}, {0, day, set.CallsPerDay}} {
		n, err := s.R.DoorCalls.CountBy(ctx, outsiderID, userID, l.premise, l.since)
		if err != nil {
			return err
		}
		if n >= l.max {
			return ErrRateLimited
		}
	}
	n, err := s.R.DoorCalls.SpamFlats(ctx, outsiderID, userID, day)
	if err != nil {
		return err
	}
	if n >= doorSpamMarks {
		return ErrRateLimited
	}
	return nil
}

// Answer records a resident's answer to a ring, from the bot or the cabinet.
func (s *DoorService) Answer(ctx context.Context, userID, callID int64, answer string) (DoorCall, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return DoorCall{}, err
	}
	if !slices.Contains([]string{AnswerComing, AnswerPhone, AnswerCant, AnswerSpam}, answer) {
		return DoorCall{}, &ValidationError{Fields: map[string]string{"answer": "invalid"}}
	}
	return s.record(ctx, userID, callID, answer)
}

// record saves a resident's answer and tells everyone.
func (s *DoorService) record(ctx context.Context, userID, callID int64, answer string) (DoorCall, error) {
	var c DoorCall
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if c, err = s.R.DoorCalls.Get(ctx, callID); err != nil {
			return err
		}
		if _, ok := c.target(userID); !ok {
			return ErrNotFound
		}
		now := s.Now()
		// Opening goes with any answer that is still possible.
		may := c.answersFor(userID, now)
		if !slices.Contains(may, answer) && (answer != AnswerOpened || len(may) == 0) {
			return ErrCallClosed
		}
		if err := s.R.DoorCalls.SetAnswer(ctx, c.ID, userID, answer); err != nil {
			return err
		}
		left, cant := false, false
		for i := range c.Targets {
			if c.Targets[i].UserID == userID {
				c.Targets[i].Answer = answer
			}
			left = left || c.Targets[i].Answer == ""
			cant = cant || c.Targets[i].Answer == AnswerCant
		}
		switch {
		case answer == AnswerComing:
			c.State, c.Answer, c.AnsweredBy, c.ExpiresAt = CallAnswered, answer, &userID, now.Add(DoorPhoneWait)
		case answer == AnswerPhone || answer == AnswerOpened:
			c.State, c.Answer, c.AnsweredBy = CallAnswered, answer, &userID
		case !left && cant: // spam alone tells the visitor nothing: the ring just ends unanswered
			c.State = CallDeclined
		}
		if err := s.R.DoorCalls.Update(ctx, c); err != nil {
			return err
		}
		if answer == AnswerSpam {
			if err := s.bar(ctx, c, userID); err != nil {
				return err
			}
		}
		if c.State != CallOpen {
			key := answer
			if c.State == CallDeclined {
				key = AnswerCant
			}
			if err := s.tellVisitor(ctx, c, key); err != nil {
				return err
			}
		}
		return s.refreshMessages(ctx, c)
	})
	return c, err
}

// bar stops the visitor of a ring from ringing this resident again.
func (s *DoorService) bar(ctx context.Context, c DoorCall, userID int64) error {
	var o *Outsider
	var caller int64
	switch {
	case c.OutsiderID != nil:
		x, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
		if err != nil {
			return err
		}
		o = &x
	case c.CallerID != nil:
		caller = *c.CallerID
	default:
		return nil
	}
	return s.R.DoorCalls.Block(ctx, userID, s.visitorHashes(o, caller), s.Now())
}

// visitorText names who rings, for the flat's residents: "Courier: Oleh, +380…" or a neighbour with their premises.
func (s *DoorService) visitorText(ctx context.Context, loc string, c DoorCall) (string, error) {
	who := s.t(loc, "who."+c.Who, nil)
	if c.Outsider {
		if c.OutsiderID == nil {
			return who, nil
		}
		o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
		if errors.Is(err, ErrNotFound) {
			return who, nil
		} else if err != nil {
			return "", err
		}
		return who + ": " + strings.TrimPrefix(o.Name+", "+o.Phone, ", "), nil
	}
	if c.CallerID == nil {
		return who, nil
	}
	u, err := s.R.Users.Get(ctx, *c.CallerID)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	return who + ": " + name + " (" + s.t(loc, "neighbour", nil) + ")", nil
}

// residentMessage is a resident's message about a ring in its current state.
func (s *DoorService) residentMessage(ctx context.Context, c DoorCall, t DoorTarget) (OutMessage, error) {
	u, err := s.R.Users.Get(ctx, t.UserID)
	if err != nil {
		return OutMessage{}, err
	}
	loc := s.userLoc(ctx, u)
	place, err := s.premiseTitle(ctx, loc, c.PremiseID)
	if err != nil {
		return OutMessage{}, err
	}
	who, err := s.visitorText(ctx, loc, c)
	if err != nil {
		return OutMessage{}, err
	}
	state := ""
	switch {
	case t.Answer != "":
		state = t.Answer
	case c.State == CallAnswered:
		state = "taken"
	case c.State == CallExpired || !s.Now().Before(c.ExpiresAt):
		state = "missed"
	}
	text := "🔔 <b>" + esc(place) + "</b>\n" + esc(who)
	if state != "" {
		text += "\n\n" + s.t(loc, "state."+state, nil)
	}
	m := OutMessage{Text: text, HTML: true, Keyboard: [][]LinkButton{}}
	_, open, err := s.openers(ctx, c, t.UserID)
	if err != nil {
		return OutMessage{}, err
	}
	for _, v := range open {
		m.Keyboard = append(m.Keyboard, []LinkButton{{Text: "🔓 " + moduleName(v.Label, loc, v.Name),
			Data: DoorButtonPrefix + "a:" + strconv.FormatInt(c.ID, 10) + ":o." + PointActionKey(v.Module, v.Name)}})
	}
	for _, a := range c.answersFor(t.UserID, s.Now()) {
		m.Keyboard = append(m.Keyboard, []LinkButton{{Text: s.t(loc, "button."+a, nil),
			Data: DoorButtonPrefix + "a:" + strconv.FormatInt(c.ID, 10) + ":" + a}})
	}
	return m, nil
}

// CallSent records a resident's message the outbox sent, so that an answer elsewhere can edit it.
func (s *DoorService) CallSent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	id, err := strconv.ParseInt(strings.TrimPrefix(it.Origin, doorOrigin), 10, 64)
	if err != nil || it.Msg.Edit != "" || it.UserID == nil {
		return nil
	}
	if err := s.R.DoorCalls.AddMessage(ctx, DoorMessage{CallID: id, UserID: *it.UserID, Messenger: it.Messenger, ChatID: it.To.ChatID,
		MessageID: sent.ID}); err != nil {
		return err
	}
	c, err := s.R.DoorCalls.Get(ctx, id)
	if err != nil || c.State == CallOpen {
		return err
	}
	return s.refreshMessages(ctx, c) // it was answered while the message was on its way
}

// refreshMessages edits every resident's message to the ring's current state.
func (s *DoorService) refreshMessages(ctx context.Context, c DoorCall) error {
	msgs, err := s.R.DoorCalls.Messages(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		t, ok := c.target(m.UserID)
		if !ok {
			continue
		}
		msg, err := s.residentMessage(ctx, c, t)
		if err != nil {
			return err
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, Destination{ChatID: m.ChatID}, m.MessageID, msg, doorOrigin+strconv.FormatInt(c.ID, 10)); err != nil {
			return err
		}
	}
	return nil
}

// tellVisitor tells the visitor how the ring went. A resident who sends their number sends the number alone.
func (s *DoorService) tellVisitor(ctx context.Context, c DoorCall, key string) error {
	data := map[string]any{}
	if key == AnswerPhone && c.AnsweredBy != nil {
		u, err := s.R.Users.Get(ctx, *c.AnsweredBy)
		if err != nil {
			return err
		}
		data["Phone"] = u.Phone
	}
	p, err := s.R.Premises.Get(ctx, c.PremiseID)
	if err != nil {
		return err
	}
	say := func(loc string) OutMessage {
		data["Place"] = PremiseLabel(s.I18n, loc, p.Type, p.Number)
		return OutMessage{Text: s.t(loc, "visitor."+key, data)}
	}
	origin := doorVisitorOrigin + strconv.FormatInt(c.ID, 10)
	switch {
	case c.OutsiderID != nil:
		o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		_, err = s.Notifier.SendPrivate(ctx, o.Messenger, o.ChatID, say(s.locale(ctx)), origin)
		return err
	case c.CallerID != nil:
		u, err := s.R.Users.Get(ctx, *c.CallerID)
		if err != nil {
			return err
		}
		_, err = s.Notifier.SendToUser(ctx, u.ID, say(s.userLoc(ctx, u)), origin)
		return err
	}
	return nil
}

// RunCalls ends the rings nobody answered in time and drops the old ones; it returns how many ended.
func (s *DoorService) RunCalls(ctx context.Context) (int, error) {
	// Old rings go on time even while the module is off, and an open one always ends.
	if err := s.R.DoorCalls.DeleteBefore(ctx, s.Now().Add(-DoorCallKeep)); err != nil {
		return 0, err
	}
	due, err := s.R.DoorCalls.Due(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, c := range due {
		errs = append(errs, s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			c, err := s.R.DoorCalls.Get(ctx, c.ID)
			if err != nil || c.State != CallOpen {
				return err
			}
			c.State = CallExpired
			if err := s.R.DoorCalls.Update(ctx, c); err != nil {
				return err
			}
			if err := s.tellVisitor(ctx, c, "expired"); err != nil {
				return err
			}
			return s.refreshMessages(ctx, c)
		}))
	}
	return len(due), errors.Join(errs...)
}

// MyDoorCall is a ring as a resident it reached sees it.
type MyDoorCall struct {
	Call    DoorCall
	Place   string
	Visitor string
	Answer  string
	Answers []string
	Open    []ModuleActionView // what lets the visitor in
}

// MyCalls returns the rings that reached a person in the last 30 days, newest first.
func (s *DoorService) MyCalls(ctx context.Context, userID int64) ([]MyDoorCall, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return nil, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := s.userLoc(ctx, u)
	cs, err := s.R.DoorCalls.Incoming(ctx, userID, s.Now().Add(-DoorCallKeep))
	if err != nil {
		return nil, err
	}
	out := make([]MyDoorCall, 0, len(cs))
	for _, c := range cs {
		t, _ := c.target(userID)
		v := MyDoorCall{Call: c, Answer: t.Answer, Answers: c.answersFor(userID, s.Now())}
		if _, v.Open, err = s.openers(ctx, c, userID); err != nil {
			return nil, err
		}
		if v.Place, err = s.premiseTitle(ctx, loc, c.PremiseID); err != nil {
			return nil, err
		}
		if v.Visitor, err = s.visitorText(ctx, loc, c); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// DoorOverview is what the panel and agents see of the doorbell: numbers only.
type DoorOverview struct {
	DoorStats
	FlatSigns int `json:"flatSigns" jsonschema:"flats whose residents made a code for their own door"`
}

// Stats counts the rings of the last days.
func (s *DoorService) Stats(ctx context.Context, days int) (DoorOverview, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return DoorOverview{}, err
	}
	st, err := s.R.DoorCalls.Stats(ctx, s.Now().Add(-time.Duration(days)*24*time.Hour))
	if err != nil {
		return DoorOverview{}, err
	}
	n, err := s.R.QRPoints.CountPremise(ctx)
	return DoorOverview{DoorStats: st, FlatSigns: n}, err
}

// RunTimer ends the rings on time until ctx is done.
func (s *DoorService) RunTimer(ctx context.Context, log *slog.Logger) {
	tk := time.NewTicker(10 * time.Second)
	defer tk.Stop()
	for {
		if _, err := s.RunCalls(ctx); err != nil && ctx.Err() == nil {
			log.Warn("doorbell round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
