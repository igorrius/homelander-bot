package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// PersonHit is someone an admin can pick in the panel: a registered user with
// a linked messenger account, or a member seen in a chat.
type PersonHit struct {
	Messenger, ExternalUserID string
	Name, Username            string
	UserID                    *int64
	House                     string // the house of the user's first premise, when registered
	Premise                   string // its number
	PremiseType               PremiseType
	ChatIDs                   []int64 // chats the account was seen in
}

// SearchPeople finds people by name, phone or @username: registered users
// first, then members only seen in chats. Queries shorter than two letters
// find nothing. The phone and the username are personal contacts (spec §5.4):
// they are searched only for a viewer with people.contacts, so a search
// cannot tell who has a number; everyone else finds people by name (and what
// else the people list searches that is no contact).
func (s *PenaltyService) SearchPeople(ctx context.Context, q string, limit int, viewer User) ([]PersonHit, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, err
	}
	q = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q), "@"))
	if utf8.RuneCountInString(q) < 2 {
		return []PersonHit{}, nil
	}
	seen, err := s.R.Penalties.AllSeen(ctx)
	if err != nil {
		return nil, err
	}
	chatsOf := map[string][]int64{}
	for _, m := range seen {
		k := m.Messenger + ":" + m.ExternalUserID
		if !slices.Contains(chatsOf[k], m.ChatID) {
			chatsOf[k] = append(chatsOf[k], m.ChatID)
		}
	}
	out, have := []PersonHit{}, map[string]bool{}
	add := func(h PersonHit) {
		k := h.Messenger + ":" + h.ExternalUserID
		if have[k] || len(out) >= limit {
			return
		}
		have[k], h.ChatIDs = true, chatsOf[k]
		if h.ChatIDs == nil {
			h.ChatIDs = []int64{}
		}
		out = append(out, h)
	}
	contacts := viewer.Can(PermPeopleContacts)
	active := StatusActive
	users, _, err := s.R.Users.List(ctx, UserFilter{Query: q, NoContacts: !contacts, Status: &active, Limit: limit})
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(q)
	matches := func(m SeenMember) bool {
		return strings.Contains(strings.ToLower(m.Name), low) || (contacts && strings.Contains(strings.ToLower(m.Username), low))
	}
	for _, m := range seen { // a registered person found by the name or username seen in a chat
		if matches(m) {
			if ch, err := s.R.Channels.GetByExternal(ctx, m.Messenger, m.ExternalUserID); err == nil {
				if u, err := s.R.Users.Get(ctx, ch.UserID); err == nil && u.Status == StatusActive &&
					!slices.ContainsFunc(users, func(x User) bool { return x.ID == u.ID }) {
					users = append(users, u)
				}
			} else if !errors.Is(err, ErrNotFound) {
				return nil, err
			}
		}
	}
	for _, u := range users {
		chans, err := s.R.Channels.ListByUser(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		h := PersonHit{Name: strings.TrimSpace(u.FirstName + " " + u.LastName), UserID: &u.ID}
		if rs, err := s.R.Residencies.ListByUser(ctx, u.ID); err == nil && len(rs) > 0 {
			if house, err := s.R.Houses.Get(ctx, rs[0].HouseID); err == nil || rs[0].HouseID == 0 {
				h.House, h.Premise, h.PremiseType = house.Name, rs[0].Number, rs[0].PremiseType
			}
		}
		for _, c := range chans {
			h.Messenger, h.ExternalUserID, h.Username = c.Type, c.ExternalID, c.Username
			add(h)
		}
	}
	for _, m := range seen {
		if matches(m) {
			add(PersonHit{Messenger: m.Messenger, ExternalUserID: m.ExternalUserID, Name: m.Name, Username: m.Username})
		}
	}
	return out, nil
}

// PersonChat is a chat offered when issuing a penalty to someone.
type PersonChat struct {
	ChatID      int64
	Title, Kind string
	Seen        bool // the person was seen writing there
	// DisabledReason says why the chat cannot take the penalty:
	// needs_supergroup, no_restrict, chat_admin, unreachable (the messenger
	// did not answer about it); "" when it can.
	DisabledReason string
}

// PersonChats lists the accepted chats of a messenger for issuing kind to a
// person; it asks the messenger whether they are a chat admin in each.
func (s *PenaltyService) PersonChats(ctx context.Context, messenger, externalUserID string, kind PenaltyKind) ([]PersonChat, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, err
	}
	all, err := s.R.Chats.List(ctx)
	if err != nil {
		return nil, err
	}
	seen, err := s.R.Penalties.SeenMembers(ctx, messenger, externalUserID)
	if err != nil {
		return nil, err
	}
	out := []PersonChat{}
	for _, ch := range all {
		if ch.State != ChatAccepted || ch.Messenger != messenger || ch.Kind == ChatKindChannel {
			continue
		}
		c := PersonChat{ChatID: ch.ID, Title: ch.Title, Kind: string(ch.Kind),
			Seen: slices.ContainsFunc(seen, func(m SeenMember) bool { return m.ChatID == ch.ID })}
		switch {
		case kind.needsSupergroup() && ch.Kind == ChatKindGroup:
			c.DisabledReason = "needs_supergroup"
		case kind.needsSupergroup() && !ch.CanRestrict:
			c.DisabledReason = "no_restrict"
		}
		if m := s.Moderators[messenger]; m != nil && c.DisabledReason == "" {
			admin, err := m.IsChatAdmin(ctx, ch.ExternalID, externalUserID)
			switch {
			case err != nil:
				c.DisabledReason = "unreachable" // one broken chat must not hide the others
			case admin:
				c.DisabledReason = "chat_admin"
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// Preview is what issuing a penalty would send the person, and their history.
type Preview struct {
	Notice          *string // nil when notices are off
	Warnings, Mutes int     // in the last 30 days
}

// Preview renders the notice an issue request would send, without issuing it.
func (s *PenaltyService) Preview(ctx context.Context, req IssueRequest) (Preview, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return Preview{}, err
	}
	var out Preview
	var err error
	if out.Warnings, out.Mutes, err = s.Recent(ctx, req.Messenger, req.ExternalUserID, 30); err != nil {
		return Preview{}, err
	}
	st, err := s.Settings(ctx)
	if err != nil || !st.NotifyPerson {
		return out, err
	}
	title := ""
	if len(req.ChatIDs) > 0 {
		if ch, err := s.R.Chats.Get(ctx, req.ChatIDs[0]); err == nil {
			title = ch.Title
		}
	}
	now := s.Now()
	p := Penalty{Kind: req.Kind, Note: req.Note, StartsAt: now}
	if req.Kind.lasting() && req.Duration != nil {
		end := now.Add(*req.Duration)
		p.EndsAt = &end
	}
	if req.Rule != nil {
		p.RulesPageID, p.RulesEdition, p.RulesAnchor = &req.Rule.PageID, &req.Rule.Edition, req.Rule.Anchor
	}
	text, err := noticeText(ctx, s.Pages, s.Notifier, p, title)
	if err != nil {
		return Preview{}, err
	}
	out.Notice = &text
	return out, nil
}
