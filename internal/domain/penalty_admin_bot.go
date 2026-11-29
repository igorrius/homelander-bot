package domain

import (
	"context"
	"strings"
)

// activeListMax is how many active penalties /penalties lists.
const activeListMax = 20

// ActiveToAdmin answers /penalties in an admin's private chat with the
// active penalties in every chat, newest first, each with a "Lift" button.
// ErrForbidden unless the account is linked to an active admin.
func (s *PenaltyService) ActiveToAdmin(ctx context.Context, messenger, fromExternalID string) error {
	u, err := s.Issuer(ctx, messenger, fromExternalID)
	if err != nil {
		return err
	}
	loc := s.adminLocale(ctx, u)
	vs, total, err := s.List(ctx, PenaltyFilter{ActiveOnly: true, Limit: activeListMax})
	if err != nil {
		return err
	}
	if len(vs) == 0 {
		return s.tellAdmin(ctx, u, "bot.penalty.activeNone", nil)
	}
	titles := map[int64]string{}
	lines := []string{s.I18n.T(loc, "bot.penalty.activeList", map[string]any{"Count": total}, nil)}
	m := OutMessage{}
	for _, v := range vs {
		var chats []string
		for _, r := range v.Rows {
			if r.State != PenaltyActive && r.State != PenaltyPending {
				continue
			}
			if _, ok := titles[r.ChatID]; !ok {
				if ch, err := s.R.Chats.Get(ctx, r.ChatID); err == nil {
					titles[r.ChatID] = ch.Title
				}
			}
			chats = append(chats, titles[r.ChatID])
		}
		rule := ""
		if v.RulesAnchor != "" {
			rule = s.I18n.T(loc, "bot.penalty.rule.short", map[string]any{"Number": v.RulesAnchor}, nil)
		}
		lines = append(lines, s.I18n.T(loc, "bot.penalty.activeItem", map[string]any{"Name": v.NameSnapshot,
			"Kind": s.I18n.T(loc, "bot.penalty.kind."+string(v.Kind), nil, nil), "Chats": strings.Join(chats, ", "),
			"Until": s.until(loc, v.Penalty), "Rule": rule}, nil))
		m.Buttons = append(m.Buttons, LinkButton{Data: penaltyButton("lift", v.ID),
			Text: s.I18n.T(loc, "bot.penalty.button.liftName", map[string]any{"Name": v.NameSnapshot}, nil)})
	}
	if total > len(vs) {
		lines = append(lines, s.I18n.T(loc, "bot.penalty.activeMore", map[string]any{"Count": total - len(vs),
			"URL": strings.TrimRight(s.PublicURL, "/") + "/admin/modules/penalties"}, nil))
	}
	m.Text = strings.Join(lines, "\n")
	return s.tellAdminMsg(ctx, u, m)
}
