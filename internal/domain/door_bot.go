package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The doorbell's dialog in the bot: the phone (people from outside, once), the house at a community's gate, the flat's
// number, who the visitor is, and the ring. Nothing about a visitor is stored before they ring.

type doorDialog struct {
	code      string
	chatID    string
	loc       string
	userID    int64  // a resident; 0: someone from outside
	name      string // of someone from outside, as in their messenger account
	phone     string // "" until they shared it
	known     bool   // the phone is a guest's account's: they are told who will see it
	houseID   int64  // the house chosen at a community's gate
	premiseID int64
	menu      bool // the point's actions are shown: a text is not a flat's number yet
	expires   time.Time
}

type doorDialogs struct {
	mu sync.Mutex
	m  map[string]doorDialog
}

func (d *doorDialogs) get(key string, now time.Time) (doorDialog, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[key]
	return v, ok && now.Before(v.expires)
}

// set keeps a dialog and drops the expired ones: anyone may start these, so they must not pile up.
func (d *doorDialogs) set(key string, v doorDialog, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]doorDialog{}
	}
	for k, x := range d.m {
		if !now.Before(x.expires) {
			delete(d.m, k)
		}
	}
	v.expires = now.Add(DialogWait)
	d.m[key] = v
}

func (d *doorDialogs) drop(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.m, key)
}

// Forget ends an account's dialog: it started something else.
func (s *DoorService) Forget(messenger, externalID string) {
	s.dialogs.drop(dialogKey(messenger, externalID))
}

func (s *DoorService) say(ctx context.Context, messenger, chatID string, m OutMessage) error {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err
}

// OnStart takes the deep link of a door's code ("door_<code>").
func (s *DoorService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	code, ok := strings.CutPrefix(payload, DoorStartPrefix)
	if !ok {
		return false, nil
	}
	loc := s.locale(ctx)
	say := func(m OutMessage) (bool, error) { return true, s.say(ctx, messenger, chatID, m) }
	key := dialogKey(messenger, fromExternalID)
	if s.Limits != nil && !s.Limits.Allow("door-scan:"+key, ScansPerHour, time.Hour) {
		return say(OutMessage{Text: s.t(loc, "bot.limited", nil)})
	}
	var u User
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, fromExternalID)
	if err == nil {
		if u, err = s.R.Users.Get(ctx, ch.UserID); err != nil {
			return true, err
		}
		loc = s.userLoc(ctx, u)
	} else if !errors.Is(err, ErrNotFound) {
		return true, err
	}
	p, err := s.pointByCode(ctx, code)
	if errors.Is(err, ErrNotFound) || u.Status == StatusDisabled {
		return say(OutMessage{Text: s.t(loc, "bot.invalid", nil)})
	} else if err != nil {
		return true, err
	}
	// The link opened last is the one meant.
	s.dialogs.drop(key)
	if s.OnScan != nil {
		s.OnScan(messenger, fromExternalID)
	}
	if err := dropClaims(ctx, s.R, messenger, fromExternalID); err != nil {
		return true, err
	}
	d := doorDialog{code: code, chatID: chatID, loc: loc}
	if u.Resident() {
		d.userID, d.phone = u.ID, u.Phone
	} else {
		o, err := s.R.Outsiders.ByAccount(ctx, messenger, fromExternalID)
		if err == nil { // they rang or called before: the phone is known
			d.name, d.phone = o.Name, o.Phone
		} else if !errors.Is(err, ErrNotFound) {
			return true, err
		}
		if d.phone == "" && u.Status == StatusActive { // a guest
			d.name, d.phone = strings.TrimSpace(u.FirstName+" "+u.LastName), u.Phone
			d.known = true
		}
	}
	if d.phone == "" {
		place, err := s.pointTitle(ctx, loc, p, false)
		if err != nil {
			return true, err
		}
		s.dialogs.set(key, d, s.Now())
		ask := "bot.askPhone"
		if !p.Rings {
			ask = "bot.askPhoneActions"
		}
		return say(OutMessage{Text: s.t(loc, ask, map[string]any{"Place": place, "Days": int(OutsiderKeep / (24 * time.Hour))}),
			AskPhone: s.I18n.T(loc, "bot.start.button", nil, nil)})
	}
	var passes []GuestPass
	who := u.ID
	if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		g, taken, err := s.expected(ctx, p, account{typ: messenger, externalID: fromExternalID, chatID: chatID}, d.name, d.phone)
		if g != nil {
			who, passes = g.ID, taken
		}
		return err
	}); err != nil {
		return true, err
	}
	m, err := s.arrive(ctx, key, d, p, who, passes)
	if err != nil {
		return true, err
	}
	return say(m)
}

// takePhone takes the phone an account proved (normalized) after it opened a door's code; ok false: it opened none, or
// the phone is a resident's whose account is not connected yet, and the ordinary activation goes on.
func (s *DoorService) takePhone(ctx context.Context, acct account, name, phone string) (Activation, bool, error) {
	key := dialogKey(acct.typ, acct.externalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok {
		return Activation{}, false, nil
	}
	refused := func() (Activation, bool, error) {
		s.dialogs.drop(key)
		return Activation{Result: DoorRefused}, true, nil
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Activation{}, false, err
	}
	if err == nil {
		if u.Status == StatusAwaitingActivation || u.Resident() {
			s.dialogs.drop(key)
			return Activation{}, false, nil
		}
		if u.Status == StatusDisabled {
			return refused()
		}
	}
	p, err := s.pointByCode(ctx, d.code)
	if errors.Is(err, ErrNotFound) {
		return refused()
	} else if err != nil {
		return Activation{}, false, err
	}
	d.name, d.phone = truncateRunes(strings.Join(strings.Fields(name), " "), maxOutsiderName), phone
	out := Activation{Result: DoorPhoneTaken}
	g, passes, err := s.expected(ctx, p, acct, name, phone)
	if err != nil {
		return Activation{}, false, err
	}
	if g != nil {
		out.Result, out.User = GuestPassGranted, *g
	}
	m, err := s.arrive(ctx, key, d, p, out.User.ID, passes)
	if err != nil {
		return Activation{}, false, err
	}
	out.Then = &m
	return out, true, nil
}

// next keeps the dialog and asks for what it still lacks.
func (s *DoorService) next(ctx context.Context, key string, d doorDialog, p QRPoint) (OutMessage, error) {
	if p.PremiseID != nil {
		d.premiseID = *p.PremiseID
	}
	cancel := []LinkButton{{Text: s.t(d.loc, "bot.cancel", nil), Data: DoorButtonPrefix + "x"}}
	defer func() { s.dialogs.set(key, d, s.Now()) }()
	if d.premiseID != 0 {
		place, err := s.premiseTitle(ctx, d.loc, d.premiseID)
		if err != nil {
			return OutMessage{}, err
		}
		rows := [][]LinkButton{}
		for i, w := range DoorVisitors {
			b := LinkButton{Text: s.t(d.loc, "who."+w, nil), Data: DoorButtonPrefix + "w:" + w}
			if i%2 == 0 {
				rows = append(rows, []LinkButton{b})
			} else {
				rows[len(rows)-1] = append(rows[len(rows)-1], b)
			}
		}
		return OutMessage{Text: s.t(d.loc, "bot.askWho", map[string]any{"Place": place}), Keyboard: append(rows, cancel)}, nil
	}
	title, err := s.pointTitle(ctx, d.loc, p, false)
	if err != nil {
		return OutMessage{}, err
	}
	if p.Kind == PointCommunity && d.houseID == 0 {
		hs, err := s.R.Houses.List(ctx, false)
		if err != nil {
			return OutMessage{}, err
		}
		if len(hs) == 1 {
			d.houseID = hs[0].ID
		} else {
			rows := [][]LinkButton{}
			for _, h := range hs {
				rows = append(rows, []LinkButton{{Text: h.Name, Data: DoorButtonPrefix + "h:" + strconv.FormatInt(h.ID, 10)}})
			}
			return OutMessage{Text: s.t(d.loc, "bot.askHouse", map[string]any{"Place": title}), Keyboard: append(rows, cancel)}, nil
		}
	}
	return OutMessage{Text: s.t(d.loc, "bot.askFlat", map[string]any{"Place": title}), Keyboard: [][]LinkButton{cancel}}, nil
}

// flats are the premises behind a point that can be rung.
func (s *DoorService) flats(ctx context.Context, p QRPoint, d doorDialog) ([]Premise, error) {
	houseID, err := s.pointHouse(ctx, p)
	if err != nil {
		return nil, err
	}
	if houseID == 0 {
		houseID = d.houseID
	}
	if houseID == 0 {
		return nil, nil
	}
	ps, err := s.R.Premises.ByHouse(ctx, houseID)
	return slices.DeleteFunc(ps, func(x Premise) bool {
		return !hasDoorbell(x.Type) || p.EntranceID != nil && (x.EntranceID == nil || *x.EntranceID != *p.EntranceID)
	}), err
}

// OnText takes the flat's number while the bot waits for one.
func (s *DoorService) OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	key := dialogKey(messenger, fromExternalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok || d.menu || d.premiseID != 0 || d.userID == 0 && d.phone == "" || strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false, nil
	}
	p, err := s.pointByCode(ctx, d.code)
	if errors.Is(err, ErrNotFound) {
		s.dialogs.drop(key)
		return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(d.loc, "bot.invalid", nil)})
	} else if err != nil {
		return true, err
	}
	if p.Kind == PointCommunity && d.houseID == 0 {
		m, err := s.next(ctx, key, d, p) // the house first
		if err != nil {
			return true, err
		}
		// The only house was chosen for them: the text is the number.
		if d, _ = s.dialogs.get(key, s.Now()); d.houseID == 0 {
			return true, s.say(ctx, messenger, d.chatID, m)
		}
	}
	if s.Limits != nil && !s.Limits.Allow("door-flat:"+key, doorTriesPerDay, 24*time.Hour) {
		return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(d.loc, "bot.limited", nil)})
	}
	ps, err := s.flats(ctx, p, d)
	if err != nil {
		return true, err
	}
	ps = slices.DeleteFunc(ps, func(x Premise) bool { return !sameNumber(x.Number, text) })
	switch len(ps) {
	case 0:
		return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(d.loc, "bot.noFlat", nil),
			Keyboard: [][]LinkButton{{{Text: s.t(d.loc, "bot.cancel", nil), Data: DoorButtonPrefix + "x"}}}})
	case 1:
		d.premiseID = ps[0].ID
		m, err := s.next(ctx, key, d, p)
		if err != nil {
			return true, err
		}
		return true, s.say(ctx, messenger, d.chatID, m)
	}
	rows := [][]LinkButton{} // a flat and an office with one number, or one number in two entrances
	for _, x := range ps {
		title, err := s.premiseTitle(ctx, d.loc, x.ID)
		if err != nil {
			return true, err
		}
		rows = append(rows, []LinkButton{{Text: title, Data: DoorButtonPrefix + "p:" + strconv.FormatInt(x.ID, 10)}})
	}
	return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(d.loc, "bot.askWhich", nil), Keyboard: rows})
}

// OnButton answers the dialog's buttons and the residents' answers.
func (s *DoorService) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	if on, err := s.Modules.Enabled(ctx, DoorbellCode); err != nil || !on {
		return ButtonReply{Keep: true}, err
	}
	kind, arg, _ := strings.Cut(strings.TrimPrefix(data, DoorButtonPrefix), ":")
	switch kind {
	case "a":
		return s.answerButton(ctx, messenger, fromExternalID, arg)
	case "m":
		return s.menuButton(ctx, messenger, fromExternalID, arg)
	}
	key := dialogKey(messenger, fromExternalID)
	d, ok := s.dialogs.get(key, s.Now())
	loc := s.locale(ctx)
	if ok {
		loc = d.loc
	}
	done := func(text string, data map[string]any) (ButtonReply, error) {
		return ButtonReply{Text: s.t(loc, text, data), Keyboard: [][]LinkButton{}}, nil
	}
	if kind == "x" {
		s.dialogs.drop(key)
		return done("bot.cancelled", nil)
	}
	if !ok || d.userID == 0 && d.phone == "" {
		return done("bot.scanAgain", nil)
	}
	p, err := s.pointByCode(ctx, d.code)
	if errors.Is(err, ErrNotFound) {
		s.dialogs.drop(key)
		return done("bot.invalid", nil)
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	id, _ := strconv.ParseInt(arg, 10, 64)
	if !p.Rings {
		return done("bot.scanAgain", nil)
	}
	switch kind {
	case "r":
		d.menu = false
	case "h":
		hs, err := s.R.Houses.List(ctx, false)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if p.Kind != PointCommunity || !slices.ContainsFunc(hs, func(h House) bool { return h.ID == id }) {
			return done("bot.scanAgain", nil)
		}
		d.houseID, d.premiseID = id, 0
	case "p":
		ps, err := s.flats(ctx, p, d)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if !slices.ContainsFunc(ps, func(x Premise) bool { return x.ID == id }) {
			return done("bot.scanAgain", nil)
		}
		d.premiseID = id
	case "w":
		if d.premiseID == 0 || !slices.Contains(DoorVisitors, arg) {
			return done("bot.scanAgain", nil)
		}
		s.dialogs.drop(key)
		place, err := s.premiseTitle(ctx, loc, d.premiseID)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		v := DoorVisitor{UserID: d.userID}
		if d.userID == 0 {
			v.Outsider = &Outsider{Messenger: messenger, ExternalID: fromExternalID, ChatID: d.chatID, Name: d.name, Phone: d.phone}
		}
		_, err = s.ring(ctx, p, d.premiseID, v, arg)
		switch {
		case errors.Is(err, ErrRateLimited):
			return done("bot.limited", nil)
		case errors.Is(err, ErrForbidden):
			return done("bot.invalid", nil)
		case err != nil:
			return ButtonReply{Keep: true}, err
		}
		return done("bot.ringing", map[string]any{"Place": place})
	default:
		return ButtonReply{}, ErrNotFound
	}
	m, err := s.next(ctx, key, d, p)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	if kind == "r" && d.known {
		m.Text += "\n\n" + s.t(d.loc, "bot.seen", nil)
	}
	return ButtonReply{Text: m.Text, Keyboard: m.Keyboard}, nil
}

func (s *DoorService) answerButton(ctx context.Context, messenger, fromExternalID, arg string) (ButtonReply, error) {
	raw, answer, _ := strings.Cut(arg, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return ButtonReply{}, ErrNotFound
	}
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	if key, ok := strings.CutPrefix(answer, "o."); ok {
		return s.openButton(ctx, u, id, key)
	}
	c, err := s.Answer(ctx, ch.UserID, id, answer)
	toast := "state." + answer
	if errors.Is(err, ErrCallClosed) {
		toast = "bot.closed"
	} else if errors.Is(err, ErrNotFound) {
		return ButtonReply{Keep: true}, nil
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	t, _ := c.target(ch.UserID)
	m, err := s.residentMessage(ctx, c, t)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return ButtonReply{Toast: s.t(s.userLoc(ctx, u), toast, nil), Text: m.Text, HTML: true, Keyboard: m.Keyboard}, nil
}
