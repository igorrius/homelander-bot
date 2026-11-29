package domain

import (
	"context"
	"errors"
)

// MemberChanged notes what Telegram (or another messenger) says a member may
// now do in a chat, after a change somebody made there by hand. Our active
// penalties the person is no longer under are marked lifted there. Manual
// restrictions do not become penalties: only what we issued is tracked. It
// runs whether or not the module is on.
func (s *PenaltyService) MemberChanged(ctx context.Context, messenger, chatExternalID, userExternalID, byExternalID string,
	now Permissions, banned bool) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		chat, err := s.R.Chats.GetByExternal(ctx, messenger, chatExternalID)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		rows, ps, err := s.R.Penalties.ActiveIn(ctx, chat.ID, messenger, userExternalID)
		if err != nil {
			return err
		}
		at := s.Now()
		for i, r := range rows {
			var free bool
			switch ps[i].Kind {
			case PenaltyMute:
				free = !banned && now.Messages
			case PenaltyNoMedia:
				free = !banned && now.Media
			case PenaltyBan:
				free = !banned
			}
			if !free {
				continue
			}
			r.State, r.LiftedAt, r.LiftReason = PenaltyLiftedInTelegram, &at, "telegram"
			if err := s.R.Penalties.UpdateChat(ctx, &r); err != nil {
				return err
			}
			if err := penaltyAudit(ctx, s.R, at, penaltiesActor, ActPenaltyLiftedInTelegram, ps[i],
				map[string]any{"chat": chat.ID, "by_external_id": byExternalID}); err != nil {
				return err
			}
		}
		return nil
	})
}
