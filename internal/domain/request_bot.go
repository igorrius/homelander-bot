package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// Requests in the bot: /request sends a one-time link to the cabinet's form (photos come from the phone there), and
// the resident answers a public message about their request with "Reply": the next text they send is a comment.

// RequestButtonPrefix starts the data of the requests module's buttons.
const RequestButtonPrefix = "req:"

func (s *RequestService) botUser(ctx context.Context, messenger, externalID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, ch.UserID)
}

func (s *RequestService) say(ctx context.Context, messenger, chatID string, m OutMessage) error {
	if s.Messengers == nil {
		return nil
	}
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err
}

// mayFile reports whether the person may file at all: a resident, or staff filing for others.
func mayFile(u User) bool {
	return u.Status == StatusActive && (u.HasResidency || u.Can(PermRequestsFileFor))
}

// InMenuFor says whether /request is in the person's menu: while the module is on, for whoever may file.
func (s *RequestService) InMenuFor(ctx context.Context, u User) bool {
	if !mayFile(u) {
		return false
	}
	on, err := s.Modules.Enabled(ctx, RequestsCode)
	return err == nil && on
}

// OnCommand answers /request with a one-time link to the form, sent at once (a login link never waits in the outbox).
func (s *RequestService) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on || s.I18n == nil {
		return false, err
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := s.userLoc(ctx, u)
	if !mayFile(u) {
		return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.noAccess", nil)})
	}
	if s.LoginLink == nil {
		return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.noLink", nil)})
	}
	link, err := s.LoginLink(ctx, u.ID, "/my/requests/new")
	if errors.Is(err, ErrRateLimited) {
		return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.tooMany", nil)})
	} else if err != nil {
		return false, err
	}
	return true, s.say(ctx, messenger, chatID, linkMessage(s.t(loc, "bot.open", nil), s.t(loc, "bot.openButton", nil), link))
}

// replyKeyboard is the "Reply" button under a resident's message about a request.
func (s *RequestService) replyKeyboard(loc string, id int64) [][]LinkButton {
	return [][]LinkButton{{{Text: s.t(loc, "bot.reply", nil), Data: RequestButtonPrefix + "c:" + strconv.FormatInt(id, 10)}}}
}

// OnButton answers "Reply" (req:c:<id>): the bot waits for the person's comment; req:x cancels; req:t:<id> is
// "Take it".
func (s *RequestService) OnButton(ctx context.Context, messenger, fromExternalID, _ string, data string) (ButtonReply, error) {
	rest, ok := strings.CutPrefix(data, RequestButtonPrefix)
	if !ok {
		return ButtonReply{}, ErrNotFound
	}
	if s.I18n == nil {
		return ButtonReply{Keep: true}, nil
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	loc := s.userLoc(ctx, u)
	key := dialogKey(messenger, fromExternalID)
	if rest == "x" {
		s.dialogs.drop(key)
		return ButtonReply{Keep: true, Toast: s.t(loc, "bot.cancelled", nil)}, nil
	}
	if idText, ok := strings.CutPrefix(rest, "t:"); ok {
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil {
			return ButtonReply{}, ErrNotFound
		}
		return s.takeButton(ctx, u, loc, id)
	}
	idText, ok := strings.CutPrefix(rest, "c:")
	id, err := strconv.ParseInt(idText, 10, 64)
	if !ok || err != nil {
		return ButtonReply{}, ErrNotFound
	}
	v, err := s.Get(ctx, u, id)
	if err != nil || !v.CanComment {
		return ButtonReply{Keep: true, Toast: s.t(loc, "bot.unavailable", nil)}, nil
	}
	// In a private chat the chat is the person.
	s.dialogs.set(key, dialog{step: stepNote, chatID: fromExternalID, plate: idText, expires: s.Now().Add(DialogWait)})
	err = s.say(ctx, messenger, fromExternalID, OutMessage{Text: s.t(loc, "bot.askComment", map[string]any{"Number": v.Number}),
		Keyboard: [][]LinkButton{{{Text: s.t(loc, "bot.cancel", nil), Data: RequestButtonPrefix + "x"}}}})
	return ButtonReply{Keep: true}, err
}

// takeButton answers "Take it" (req:t:<id>): the first of the team to press it gets the request; the message then
// says who has it, for everyone who presses after (in a team's group chat too).
func (s *RequestService) takeButton(ctx context.Context, u User, loc string, id int64) (ButtonReply, error) {
	r, err := s.Take(ctx, u, id, Actor{UserID: &u.ID})
	switch {
	case err == nil:
		m := s.message(loc, "bot.taken", r, "", true, "Name", DisplayName(u, u))
		return ButtonReply{Text: m.Text, HTML: true, Toast: s.t(loc, "bot.takenToast", nil)}, nil
	case errors.Is(err, ErrConflict):
		v, gerr := s.Get(ctx, u, id)
		if gerr != nil {
			return ButtonReply{Keep: true, Toast: s.t(loc, "bot.unavailable", nil)}, nil
		}
		if len(v.Assignees) == 0 { // moved on without anyone: nothing to take
			return ButtonReply{Text: s.message(loc, "bot.gone", v.Request, "", true).Text, HTML: true}, nil
		}
		names := []string{}
		for _, a := range v.Assignees {
			names = append(names, v.Names[a])
		}
		m := s.message(loc, "bot.taken", v.Request, "", true, "Name", strings.Join(names, ", "))
		return ButtonReply{Text: m.Text, HTML: true, Toast: s.t(loc, "bot.alreadyTaken", nil)}, nil
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrNotFound), errors.Is(err, ErrModuleOff):
		return ButtonReply{Keep: true, Toast: s.t(loc, "bot.notYours", nil)}, nil
	}
	return ButtonReply{Keep: true}, err
}

// OnText takes the comment the bot waits for after "Reply".
func (s *RequestService) OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false, nil
	}
	key := dialogKey(messenger, fromExternalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok {
		return false, nil
	}
	s.dialogs.drop(key)
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return false, nil
	}
	loc := s.userLoc(ctx, u)
	id, _ := strconv.ParseInt(d.plate, 10, 64)
	// A resident's comment is public; the team's from the bot is too (the bot is the resident-facing side).
	if _, err := s.Comment(ctx, u, id, text, true, nil, Actor{UserID: &u.ID}); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrModuleOff) {
			return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, "bot.notAdded", nil)})
		}
		return true, err
	}
	return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, "bot.added", nil)})
}
