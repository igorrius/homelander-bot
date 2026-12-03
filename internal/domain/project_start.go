package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// OnStart answers the deep link "project_<id>" of a status message's buttons (§9, before step 5's bot card): in
// private, a one-time login link to the project's cabinet page. A person the bot does not know gets the bot's usual
// /start (false). A project that does not exist, is a draft, or that the person may not see in the cabinet gets one
// polite answer, so the link tells nothing about it.
func (s *ProjectService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	raw, ok := strings.CutPrefix(payload, "project_")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || id <= 0 {
		return false, nil
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if u.Status != StatusActive {
		return false, nil
	}
	if s.I18n == nil {
		return false, nil
	}
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return false, nil
	}
	loc := s.userLoc(ctx, u)
	// Sent at once, not through the outbox: the login link is a secret, and the outbox keeps its rows for 30 days.
	say := func(m OutMessage) (bool, error) {
		_, err := ms.Send(ctx, Destination{ChatID: chatID}, m)
		return err == nil, err
	}
	notice := func(key string) (bool, error) { return say(OutMessage{Text: s.t(loc, key, nil)}) }
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil {
		return false, err
	} else if !on {
		return notice("notify.projects.bot.off")
	}
	// The cabinet's view of the person: an admin sees what residents see there (§8).
	p, _, err := s.authorize(ctx, id, CabinetUser(u), OpProjectView)
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrResidentsOnly), errors.Is(err, ErrForbidden):
		return notice("notify.projects.start.unavailable")
	case err != nil:
		return false, err
	}
	if s.LoginLink == nil {
		return notice("notify.projects.start.unavailable")
	}
	link, err := s.LoginLink(ctx, u.ID, "/my/projects/"+strconv.FormatInt(p.ID, 10))
	if errors.Is(err, ErrRateLimited) {
		return notice("notify.projects.start.tooMany")
	} else if err != nil {
		return false, err
	}
	text := s.t(loc, "notify.projects.start.open", map[string]any{"Project": p.Title})
	return say(linkMessage(text, s.t(loc, "notify.projects.result.button", nil), link))
}
