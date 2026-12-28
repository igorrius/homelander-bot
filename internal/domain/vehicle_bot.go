package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/igorrius/homelander-bot/internal/plate"
)

// "Call the owner" in the bot: /car asks the plate, then the reason (buttons), then, for "other", a short text;
// the call goes out like one from the cabinet. The owners answer with the buttons under their message.

// DialogWait is how long the bot waits for the next step of a /car dialog.
const DialogWait = 10 * time.Minute

type dialogStep int

const (
	stepPlate dialogStep = iota + 1
	stepNote
)

type dialog struct {
	step    dialogStep
	chatID  string
	plate   string
	reason  string
	expires time.Time
}

// dialogs keeps the bot's dialogs in memory: a restart only makes someone type /car again.
type dialogs struct {
	mu sync.Mutex
	m  map[string]dialog
}

func (d *dialogs) get(key string, now time.Time) (dialog, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[key]
	if ok && !now.Before(v.expires) {
		delete(d.m, key)
		return dialog{}, false
	}
	return v, ok
}

func (d *dialogs) set(key string, v dialog) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]dialog{}
	}
	d.m[key] = v
}

func (d *dialogs) drop(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.m, key)
}

func dialogKey(messenger, externalID string) string { return messenger + ":" + externalID }

func (s *VehicleService) botUser(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, ch.UserID)
}

func (s *VehicleService) say(ctx context.Context, messenger, chatID string, m OutMessage) error {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err
}

// OnCommand answers /car: it asks for the plate.
func (s *VehicleService) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil || !on || s.I18n == nil {
		return false, err
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := s.userLoc(ctx, u.ID)
	if !canCall(u) {
		return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.noAccess", nil)})
	}
	s.scans.drop(dialogKey(messenger, fromExternalID))
	if s.OnDialog != nil {
		s.OnDialog(messenger, fromExternalID)
	}
	s.dialogs.set(dialogKey(messenger, fromExternalID), dialog{step: stepPlate, chatID: chatID, expires: s.Now().Add(DialogWait)})
	return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.askPlate", nil), Keyboard: s.cancelKeyboard(loc)})
}

// InMenuFor says whether /car is in the person's menu: while the module is on, for a resident or a holder of
// vehicles.manage.
func (s *VehicleService) InMenuFor(ctx context.Context, u User) bool {
	if !canCall(u) {
		return false
	}
	on, err := s.Modules.Enabled(ctx, VehiclesCode)
	return err == nil && on
}

func (s *VehicleService) cancelKeyboard(loc string) [][]LinkButton {
	return [][]LinkButton{{{Text: s.t(loc, "bot.cancel", nil), Data: callButtonPrefix + "x"}}}
}

// OnText takes the plate or the note of a /car dialog.
func (s *VehicleService) OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false, nil
	}
	key := dialogKey(messenger, fromExternalID)
	if taken, err := s.scanText(ctx, messenger, key, text); taken || err != nil {
		return taken, err
	}
	d, ok := s.dialogs.get(key, s.Now())
	if !ok {
		return false, nil
	}
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil || !on || s.I18n == nil {
		s.dialogs.drop(key)
		return false, err
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		s.dialogs.drop(key)
		return false, nil
	}
	loc := s.userLoc(ctx, u.ID)
	reply := func(key string, data map[string]any, kb [][]LinkButton) error {
		return s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, key, data), Keyboard: kb})
	}
	switch d.step {
	case stepPlate:
		typed := strings.Join(strings.Fields(text), " ")
		norm := plate.Normalize(typed)
		if !plate.Valid(norm) {
			return true, reply("bot.badPlate", nil, s.cancelKeyboard(loc))
		}
		cars, err := s.R.Vehicles.ByPlate(ctx, norm)
		if err != nil {
			return true, err
		}
		switch {
		case len(cars) == 0:
			s.dialogs.drop(key)
			return true, reply("bot.notRegistered", map[string]any{"Plate": typed}, nil)
		case slices.ContainsFunc(cars, func(v Vehicle) bool { return v.UserID == u.ID }):
			s.dialogs.drop(key)
			return true, reply("bot.ownCar", nil, nil)
		}
		d.plate, d.expires = typed, s.Now().Add(DialogWait)
		s.dialogs.set(key, d)
		return true, reply("bot.askReason", map[string]any{"Plate": typed}, s.reasonKeyboard(loc))
	case stepNote:
		s.dialogs.drop(key)
		return true, s.botCall(ctx, messenger, key, d, u, loc, strings.TrimSpace(text))
	}
	return false, nil
}

func (s *VehicleService) reasonKeyboard(loc string) [][]LinkButton {
	var rows [][]LinkButton
	for _, r := range CallReasons {
		rows = append(rows, []LinkButton{{Text: s.t(loc, reasonKey(r), nil), Data: callButtonPrefix + "r:" + r}})
	}
	return append(rows, s.cancelKeyboard(loc)...)
}

// botCall makes the call of a finished dialog and says how it went.
func (s *VehicleService) botCall(ctx context.Context, messenger, key string, d dialog, u User, loc, note string) error {
	_, err := s.Call(ctx, u.ID, CallInput{Plate: d.plate, Reason: d.reason, Note: note}, Actor{UserID: &u.ID})
	text := "bot.sent"
	var ve *ValidationError
	switch {
	case err == nil:
	case errors.Is(err, ErrRateLimited):
		text = "bot.limited"
	case errors.Is(err, ErrForbidden):
		text = "bot.noAccess"
	case errors.As(err, &ve) && ve.Fields["plate"] == CallNotRegistered:
		text = "bot.notRegistered"
	case errors.As(err, &ve) && ve.Fields["plate"] == CallOwnCar:
		text = "bot.ownCar"
	case errors.As(err, &ve) && ve.Fields["note"] == "too_long":
		d.step, d.expires = stepNote, s.Now().Add(DialogWait)
		s.dialogs.set(key, d)
		text = "bot.noteTooLong"
	case errors.As(err, &ve) && ve.Fields["note"] == "required":
		d.step, d.expires = stepNote, s.Now().Add(DialogWait)
		s.dialogs.set(key, d)
		text = "bot.askNote"
	default:
		return err
	}
	return s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, text, map[string]any{"Plate": d.plate})})
}

// OnButton answers the reason buttons of a /car dialog and the owners' answer buttons.
func (s *VehicleService) OnButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error) {
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil || !on || s.I18n == nil {
		return ButtonReply{Keep: true}, err
	}
	if step, ok := strings.CutPrefix(data, scanButtonPrefix); ok {
		return s.scanButton(ctx, messenger, dialogKey(messenger, fromExternalID), step)
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	loc := s.userLoc(ctx, u.ID)
	key := dialogKey(messenger, fromExternalID)
	switch {
	case data == callButtonPrefix+"x":
		s.dialogs.drop(key)
		return ButtonReply{Text: s.t(loc, "bot.cancelled", nil), Keyboard: [][]LinkButton{}}, nil
	case strings.HasPrefix(data, callButtonPrefix+"r:"):
		reason := strings.TrimPrefix(data, callButtonPrefix+"r:")
		d, ok := s.dialogs.get(key, s.Now())
		if !ok || d.plate == "" || !slices.Contains(CallReasons, reason) {
			return ButtonReply{Text: s.t(loc, "bot.dialogGone", nil), Keyboard: [][]LinkButton{}}, nil
		}
		d.reason = reason
		chosen := s.t(loc, "bot.askReason", map[string]any{"Plate": d.plate}) + "\n" + s.t(loc, reasonKey(reason), nil)
		if reason == "other" {
			d.step, d.expires = stepNote, s.Now().Add(DialogWait)
			s.dialogs.set(key, d)
			return ButtonReply{Text: chosen + "\n\n" + s.t(loc, "bot.askNote", nil), Keyboard: s.cancelKeyboard(loc)}, nil
		}
		s.dialogs.drop(key)
		if err := s.botCall(ctx, messenger, key, d, u, loc, ""); err != nil {
			return ButtonReply{Keep: true}, err
		}
		return ButtonReply{Text: chosen, Keyboard: [][]LinkButton{}}, nil
	}
	id, answer, ok := parseCallButton(data)
	if !ok {
		return ButtonReply{}, ErrNotFound
	}
	c, err := s.Answer(ctx, u.ID, id, answer, Actor{UserID: &u.ID})
	if errors.Is(err, ErrCallClosed) || errors.Is(err, ErrNotFound) {
		if c, gerr := s.R.VehicleCalls.Get(ctx, id); gerr == nil {
			if t, ok := c.Target(u.ID); ok {
				text, terr := s.ownerText(ctx, loc, c, t)
				if terr == nil {
					return ButtonReply{Toast: s.t(loc, "bot.closed", nil), Text: text, HTML: true, Keyboard: s.ownerKeyboard(loc, c, t)}, nil
				}
			}
		}
		return ButtonReply{Toast: s.t(loc, "bot.closed", nil), Keep: true}, nil
	}
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	t, _ := c.Target(u.ID)
	text, err := s.ownerText(ctx, loc, c, t)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return ButtonReply{Toast: s.t(loc, "owner.state."+answer, nil), Text: text, HTML: true, Keyboard: s.ownerKeyboard(loc, c, t)}, nil
}
