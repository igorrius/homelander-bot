package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Guest passes in the bot: /guest lists the types a person may issue and their live passes. A type asks for how long
// and gives the link at once; a later start, a note or a phone are typed in the cabinet.

// GuestButtonPrefix starts the data of the /guest buttons: "gst:" (the list), "gst:t:<type>" (how long),
// "gst:n:<type>:<hours>" (issue), "gst:r:<pass>" (revoke?) and "gst:y:<pass>" (revoke).
const GuestButtonPrefix = "gst:"

// guestBotHours are the lengths the bot offers, with the type's own longest one.
var guestBotHours = []int{1, 3, 8, 24, 72, 168}

func (s *GuestPassService) botUser(ctx context.Context, messenger, externalID string) (User, string, error) {
	u, err := s.linkedUser(ctx, messenger, externalID)
	if err == nil && u == nil {
		err = ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	return *u, s.I18n.Pick(u.Locale, s.locale(ctx)), nil
}

// livePassesOf returns the person's passes that live now, newest first.
func (s *GuestPassService) livePassesOf(ctx context.Context, userID int64) ([]GuestPass, error) {
	all, err := s.R.GuestPasses.OfIssuer(ctx, userID)
	return slices.DeleteFunc(all, func(g GuestPass) bool { return !g.LiveAt(s.Now()) }), err
}

// InMenuFor says whether /guest is in the person's menu: while they may issue a pass.
func (s *GuestPassService) InMenuFor(ctx context.Context, u User) bool {
	if u.Status != StatusActive {
		return false
	}
	types, err := s.Issuable(ctx, u.ID)
	return err == nil && len(types) > 0
}

// OnCommand answers /guest.
func (s *GuestPassService) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
		return false, err
	}
	u, loc, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	text, kb, err := s.botList(ctx, u, loc)
	if err != nil {
		return false, err
	}
	err = s.send(ctx, messenger, chatID, OutMessage{Text: text, Keyboard: kb})
	return err == nil, err
}

// guestName is whom a pass is for, as its issuer sees it.
func (s *GuestPassService) guestName(ctx context.Context, issuer User, g GuestPass) (string, error) {
	if g.GuestID != nil {
		u, err := s.R.Users.Get(ctx, *g.GuestID)
		if err != nil {
			return "", err
		}
		return DisplayName(issuer, u), nil
	}
	if g.Note != "" {
		return g.Note, nil
	}
	return g.Phone, nil
}

func (s *GuestPassService) botList(ctx context.Context, u User, loc string) (string, [][]LinkButton, error) {
	types, err := s.Issuable(ctx, u.ID)
	if err != nil {
		return "", nil, err
	}
	live, err := s.livePassesOf(ctx, u.ID)
	if err != nil {
		return "", nil, err
	}
	kb := [][]LinkButton{}
	if len(types) == 0 && len(live) == 0 {
		return s.I18n.T(loc, "bot.guest.none", nil, nil), kb, nil
	}
	lines := []string{}
	if len(types) > 0 {
		lines = append(lines, s.I18n.T(loc, "bot.guest.title", nil, nil))
	}
	for _, t := range types {
		kb = append(kb, []LinkButton{{Text: "➕ " + t.Name, Data: GuestButtonPrefix + "t:" + strconv.FormatInt(t.ID, 10)}})
	}
	if len(live) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, s.I18n.T(loc, "bot.guest.mine", nil, nil))
	}
	const shown = 20 // keeps the message within the messenger's limits; the cabinet has them all
	for i, g := range live[:min(len(live), shown)] {
		name, err := s.guestName(ctx, u, g)
		if err != nil {
			return "", nil, err
		}
		key := "bot.guest.waiting"
		if g.Status == GuestPassAccepted {
			key = "bot.guest.accepted"
		}
		n := strconv.Itoa(i + 1)
		lines = append(lines, n+". "+s.I18n.T(loc, key, map[string]any{"Type": g.TypeName, "Name": name, "Until": localTime(g.EndsAt)}, nil))
		kb = append(kb, []LinkButton{{Text: s.I18n.T(loc, "bot.guest.revoke", map[string]any{"Number": n}, nil),
			Data: GuestButtonPrefix + "r:" + strconv.FormatInt(g.ID, 10)}})
	}
	return strings.Join(lines, "\n"), kb, nil
}

// hoursText is a length in words: whole days as days.
func (s *GuestPassService) hoursText(loc string, h int) string {
	if h%24 == 0 {
		d := h / 24
		return s.I18n.T(loc, "bot.guest.days", map[string]any{"Count": d}, d)
	}
	return s.I18n.T(loc, "bot.guest.hours", map[string]any{"Count": h}, h)
}

// OnButton answers a press under /guest.
func (s *GuestPassService) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	rest, ok := strings.CutPrefix(data, GuestButtonPrefix)
	if !ok {
		return ButtonReply{}, ErrNotFound
	}
	if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
		return ButtonReply{Keep: true}, err
	}
	u, loc, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	t := func(key string, data map[string]any) string { return s.I18n.T(loc, "bot.guest."+key, data, nil) }
	list := func(line string) (ButtonReply, error) {
		text, kb, err := s.botList(ctx, u, loc)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if line != "" {
			text = line + "\n\n" + text
		}
		return ButtonReply{Text: text, Keyboard: kb}, nil
	}
	back := []LinkButton{{Text: t("back", nil), Data: GuestButtonPrefix}}
	parts := strings.Split(rest, ":")
	var id int64
	if len(parts) > 1 {
		if id, err = strconv.ParseInt(parts[1], 10, 64); err != nil {
			return ButtonReply{}, ErrNotFound
		}
	}
	a := Actor{UserID: &u.ID}
	switch {
	case rest == "":
		return list("")
	case parts[0] == "t" && len(parts) == 2:
		types, err := s.Issuable(ctx, u.ID)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		i := slices.IndexFunc(types, func(x IssuableType) bool { return x.ID == id })
		if i < 0 {
			return list(t("gone", nil))
		}
		p := types[i]
		if p.Left != nil && *p.Left == 0 {
			return list(t("tooMany", map[string]any{"Max": p.MaxActive}))
		}
		hours := slices.DeleteFunc(slices.Clone(guestBotHours), func(h int) bool { return h >= p.MaxHours })
		hours = append(hours, p.MaxHours)
		kb := [][]LinkButton{}
		for _, h := range hours {
			if len(kb) == 0 || len(kb[len(kb)-1]) == 3 {
				kb = append(kb, nil)
			}
			kb[len(kb)-1] = append(kb[len(kb)-1], LinkButton{Text: s.hoursText(loc, h),
				Data: GuestButtonPrefix + "n:" + parts[1] + ":" + strconv.Itoa(h)})
		}
		text := p.Name
		if p.Description != "" {
			text += "\n" + p.Description
		}
		return ButtonReply{Text: text + "\n\n" + t("howLong", nil), Keyboard: append(kb, back)}, nil
	case parts[0] == "n" && len(parts) == 3:
		h, err := strconv.Atoi(parts[2])
		if err != nil {
			return ButtonReply{}, ErrNotFound
		}
		g, link, err := s.Issue(ctx, NewGuestPass{TypeID: id, Hours: h}, a)
		var v *ValidationError
		switch {
		case errors.Is(err, ErrRateLimited):
			return list(s.I18n.T(loc, "bot.rateLimited", nil, nil))
		case errors.Is(err, ErrForbidden), errors.As(err, &v):
			return list(t("gone", nil))
		case err != nil:
			return ButtonReply{Keep: true}, err
		}
		return ButtonReply{Text: t("link", map[string]any{"Type": g.TypeName, "Until": localTime(g.EndsAt), "Link": link}),
			Keyboard: [][]LinkButton{back}}, nil
	case parts[0] == "r" && len(parts) == 2:
		g, err := s.own(ctx, id, a)
		if errors.Is(err, ErrNotFound) || (err == nil && !g.LiveAt(s.Now())) {
			return list(t("ended", map[string]any{"Type": g.TypeName}))
		} else if err != nil {
			return ButtonReply{Keep: true}, err
		}
		name, err := s.guestName(ctx, u, g)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		return ButtonReply{Text: t("revokeSure", map[string]any{"Type": g.TypeName, "Name": name}), Keyboard: [][]LinkButton{{
			{Text: t("yes", nil), Data: GuestButtonPrefix + "y:" + parts[1]}, {Text: t("no", nil), Data: GuestButtonPrefix}}}}, nil
	case parts[0] == "y" && len(parts) == 2:
		if err := s.Revoke(ctx, id, a); err != nil && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNotFound) {
			return ButtonReply{Keep: true}, err
		}
		return list(t("revoked", nil))
	}
	return ButtonReply{}, ErrNotFound
}

// tellBegun tells a guest who accepted ahead that the pass works now.
func (s *GuestPassService) tellBegun(ctx context.Context, g GuestPass) error {
	u, err := s.R.Users.Get(ctx, *g.GuestID)
	if err != nil || s.Notifier == nil {
		return err
	}
	loc := s.I18n.Pick(u.Locale, s.locale(ctx))
	_, err = s.Notifier.SendToUserID(ctx, u.ID, OutMessage{Text: s.I18n.T(loc, "bot.guest.begun",
		map[string]any{"Type": g.TypeName, "Until": localTime(g.EndsAt)}, nil),
		Keyboard: s.servicesKeyboard(loc)}, GuestPassTarget(g.ID))
	return err
}
