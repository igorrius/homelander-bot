package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The bot after someone scanned a pet's code: a resident says where the animal is; anyone else shares their phone first.
// Nothing about them is stored before they call.

// PetQRStartPrefix starts the bot deep-link payload of a pet's code: t.me/<bot>?start=pet_<code>.
const PetQRStartPrefix = "pet_"

type petDialog struct {
	code    string
	chatID  string
	userID  int64 // a resident; 0: someone from outside
	name    string
	phone   string    // of someone from outside; "" until they shared it
	found   *petFound // of /pet; nil: a code was scanned
	expires time.Time
}

type petDialogs struct {
	mu sync.Mutex
	m  map[string]petDialog
}

func (d *petDialogs) get(key string, now time.Time) (petDialog, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[key]
	return v, ok && now.Before(v.expires)
}

// set keeps a dialog and drops the expired ones: anyone may start these, so they must not pile up.
func (d *petDialogs) set(key string, v petDialog, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]petDialog{}
	}
	for k, x := range d.m {
		if !now.Before(x.expires) {
			delete(d.m, k)
		}
	}
	v.expires = now.Add(DialogWait)
	d.m[key] = v
}

// take removes a dialog and returns it, so that one scan makes one call.
func (d *petDialogs) take(key string, now time.Time) (petDialog, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[key]
	delete(d.m, key)
	return v, ok && now.Before(v.expires)
}

func (d *petDialogs) drop(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.m, key)
}

// Forget ends an account's dialog: it started something else.
func (s *PetService) Forget(messenger, externalID string) {
	s.dialogs.drop(dialogKey(messenger, externalID))
}

func (s *PetService) say(ctx context.Context, messenger, chatID string, m OutMessage) error {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err
}

// botUser is the person an account belongs to; ok false: nobody's.
func (s *PetService) botUser(ctx context.Context, messenger, externalID string) (u User, ok bool, err error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return User{}, false, nil
	} else if err != nil {
		return User{}, false, err
	}
	u, err = s.R.Users.Get(ctx, ch.UserID)
	return u, err == nil, err
}

// dialogLoc is the language of a dialog: a resident's own, or the community's.
func (s *PetService) dialogLoc(ctx context.Context, userID int64) string {
	if userID != 0 {
		return s.people().userLoc(ctx, userID)
	}
	return s.I18n.Pick(s.people().locale(ctx))
}

// OnStart takes the deep link of a pet's code ("pet_<code>").
func (s *PetService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	code, ok := strings.CutPrefix(payload, PetQRStartPrefix)
	if !ok || s.I18n == nil {
		return false, nil
	}
	say := func(m OutMessage) (bool, error) { return true, s.say(ctx, messenger, chatID, m) }
	key := dialogKey(messenger, fromExternalID)
	loc := s.dialogLoc(ctx, 0)
	if s.Limits != nil && !s.Limits.Allow("pet-scan:"+key, ScansPerHour, time.Hour) {
		return say(OutMessage{Text: s.t(loc, "bot.limited", nil)})
	}
	u, known, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return true, err
	}
	if known {
		loc = s.dialogLoc(ctx, u.ID)
	}
	p, _, err := s.byCode(ctx, code)
	if errors.Is(err, ErrNotFound) || known && u.Status == StatusDisabled {
		return say(OutMessage{Text: s.t(loc, "bot.invalid", nil)})
	} else if err != nil {
		return true, err
	}
	// The link opened last is the one meant.
	s.dialogs.drop(key)
	if s.OnDialog != nil {
		s.OnDialog(messenger, fromExternalID)
	}
	if err := dropClaims(ctx, s.R, messenger, fromExternalID); err != nil {
		return true, err
	}
	d := petDialog{code: code, chatID: chatID}
	if known {
		if _, err := s.shared(ctx, u.ID, p.ID); err == nil {
			return say(OutMessage{Text: s.t(loc, "bot.ownPet", nil)})
		} else if !errors.Is(err, ErrNotFound) {
			return true, err
		}
	}
	if known && petPerson(u) {
		d.userID = u.ID
		s.dialogs.set(key, d, s.Now())
		return say(s.askPlace(loc))
	}
	o, err := s.R.Outsiders.ByAccount(ctx, messenger, fromExternalID)
	if err == nil { // they called before: the phone is known
		d.name, d.phone = o.Name, o.Phone
		s.dialogs.set(key, d, s.Now())
		return say(s.askPlace(loc))
	} else if !errors.Is(err, ErrNotFound) {
		return true, err
	}
	s.dialogs.set(key, d, s.Now())
	return say(OutMessage{Text: s.t(loc, "bot.askPhone", map[string]any{"Days": int(OutsiderKeep / (24 * time.Hour))}),
		AskPhone: s.I18n.T(loc, "bot.start.button", nil, nil)})
}

func (s *PetService) askPlace(loc string) OutMessage {
	return OutMessage{Text: s.t(loc, "bot.askPlace", nil), Keyboard: [][]LinkButton{
		{{Text: s.t(loc, "bot.skip", nil), Data: PetButtonPrefix + "go"}},
		{{Text: s.t(loc, "bot.cancel", nil), Data: PetButtonPrefix + "x"}}}}
}

// takePhone takes the phone an account proved (normalized) after it opened a pet's code; ok false: it opened none, or
// the phone is a resident's whose account is not connected yet, and the ordinary activation goes on.
func (s *PetService) takePhone(ctx context.Context, acct account, name, phone string) (Activation, bool, error) {
	key := dialogKey(acct.typ, acct.externalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok || s.I18n == nil {
		return Activation{}, false, nil
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Activation{}, false, err
	}
	if err == nil && (u.Status == StatusAwaitingActivation || petPerson(u)) {
		s.dialogs.drop(key)
		return Activation{}, false, nil
	}
	refused := err == nil && u.Status == StatusDisabled
	if !refused {
		_, _, err = s.byCode(ctx, d.code)
		if refused = errors.Is(err, ErrNotFound); err != nil && !refused {
			return Activation{}, false, err
		}
	}
	if refused {
		s.dialogs.drop(key)
		return Activation{Result: PetRefused}, true, nil
	}
	d.name, d.phone = truncateRunes(strings.Join(strings.Fields(name), " "), maxOutsiderName), phone
	s.dialogs.set(key, d, s.Now())
	m := s.askPlace(s.dialogLoc(ctx, 0))
	return Activation{Result: OutsiderKnown, Then: &m}, true, nil
}

// OnText takes where the animal is, in words.
func (s *PetService) OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "/") || s.I18n == nil {
		return false, nil
	}
	if d, ok, err := s.foundDialog(ctx, messenger, fromExternalID); err != nil {
		return false, err
	} else if ok {
		return s.foundText(ctx, messenger, fromExternalID, d, text)
	}
	return s.finish(ctx, messenger, fromExternalID, petPlace{note: text})
}

// OnLocation takes where the animal is, as a place on the map.
func (s *PetService) OnLocation(ctx context.Context, messenger, fromExternalID string, lat, lon float64) (bool, error) {
	if s.I18n == nil {
		return false, nil
	}
	if d, ok, err := s.foundDialog(ctx, messenger, fromExternalID); err != nil {
		return false, err
	} else if ok && d.found.step != petStepPlace {
		return s.again(ctx, messenger, s.dialogLoc(ctx, d.userID), d, "")
	} else if ok {
		return s.foundPlace(ctx, messenger, fromExternalID, petPlace{lat: &lat, lon: &lon})
	}
	return s.finish(ctx, messenger, fromExternalID, petPlace{lat: &lat, lon: &lon})
}

// finish makes the call of a dialog that waits for the place; false when none does.
func (s *PetService) finish(ctx context.Context, messenger, externalID string, at petPlace) (bool, error) {
	key := dialogKey(messenger, externalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok || d.found != nil || d.userID == 0 && d.phone == "" {
		return false, nil
	}
	loc := s.dialogLoc(ctx, d.userID)
	if utf8.RuneCountInString(at.note) > MaxPetNote {
		m := s.askPlace(loc)
		m.Text = s.t(loc, "bot.noteTooLong", nil)
		return true, s.say(ctx, messenger, d.chatID, m)
	}
	text, err := s.botCall(ctx, messenger, externalID, at)
	if err != nil {
		return true, err
	}
	return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, text, nil)})
}

// botCall makes the call of a finished dialog and returns the text key of the answer.
func (s *PetService) botCall(ctx context.Context, messenger, externalID string, at petPlace) (string, error) {
	d, ok := s.dialogs.take(dialogKey(messenger, externalID), s.Now())
	if !ok || d.found != nil || d.userID == 0 && d.phone == "" {
		return "bot.scanAgain", nil
	}
	var o *Outsider
	if d.userID == 0 {
		o = &Outsider{Messenger: messenger, ExternalID: externalID, ChatID: d.chatID, Name: d.name, Phone: d.phone}
	}
	err := s.callByCode(ctx, d.code, d.userID, o, at)
	switch {
	case errors.Is(err, ErrRateLimited):
		return "bot.limited", nil
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden):
		return "bot.invalid", nil
	case err != nil:
		return "", err
	}
	return "bot.sent", nil
}

// OnButton answers the buttons of the dialog and the owners' answers.
func (s *PetService) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	if on, err := s.Modules.Enabled(ctx, PetsCode); err != nil || !on || s.I18n == nil {
		return ButtonReply{Keep: true}, err
	}
	u, known, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	loc := s.dialogLoc(ctx, u.ID)
	step := strings.TrimPrefix(data, PetButtonPrefix)
	switch step {
	case "x":
		s.Forget(messenger, fromExternalID)
		return ButtonReply{Text: s.t(loc, "bot.cancelled", nil), Keyboard: [][]LinkButton{}}, nil
	case "go":
		text, err := s.botCall(ctx, messenger, fromExternalID, petPlace{})
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		return ButtonReply{Text: s.t(loc, text, nil), Keyboard: [][]LinkButton{}}, nil
	}
	if r, ok, err := s.foundButton(ctx, messenger, fromExternalID, step); ok {
		return r, err
	}
	parts := strings.Split(step, ":")
	if len(parts) != 3 || parts[0] != "a" {
		return ButtonReply{}, ErrNotFound
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	answer := answerByLetter[parts[2]]
	if err != nil || answer == "" {
		return ButtonReply{}, ErrNotFound
	}
	if !known {
		return ButtonReply{Keep: true}, nil
	}
	// The answer edits every message about the call, this one too: a photo's caption can't be changed by the reply.
	c, err := s.Answer(ctx, u.ID, id, answer, Actor{UserID: &u.ID})
	if errors.Is(err, ErrCallClosed) || errors.Is(err, ErrNotFound) {
		return ButtonReply{Toast: s.t(loc, "bot.closed", nil), Keep: true}, nil
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return ButtonReply{Toast: s.t(loc, "owner.state."+c.answerKey(answer), nil), Keep: true}, nil
}
