package domain

import (
	"context"
	"strconv"
	"strings"
)

// announceOrigin is the outbox origin of a call's public announcement.
func announceOrigin(id int64) string { return "vcalla:" + strconv.FormatInt(id, 10) }

// announce posts a call nobody answered in time to the chats (and people) of the announcement label. The text is
// public: the plate and the reason only, never names, premises, phones or the caller's note. Its messages are
// edited when the call changes (an owner comes, it ends).
func (s *VehicleService) announce(ctx context.Context, c VehicleCall, set VehicleSettings) error {
	if set.AnnounceLabelID == 0 || s.Notifier == nil || s.I18n == nil {
		return nil
	}
	n, err := s.Notifier.SendToLabel(ctx, set.AnnounceLabelID, OutMessage{Text: s.announceText(s.locale(ctx), c), HTML: true},
		announceOrigin(c.ID))
	if err != nil {
		return err
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), Action: ActVehicleAnnounced, Target: VehicleCallTarget(c.ID),
		Details: map[string]any{"label": set.AnnounceLabelID, "places": n}})
}

// announceText is the public text for the call's current state.
func (s *VehicleService) announceText(loc string, c VehicleCall) string {
	data := map[string]any{"Plate": "<b>" + esc(c.Plate) + "</b>"}
	switch {
	case c.State == CallAnswered:
		return s.t(loc, "announce.answered", data)
	case c.State == CallDeclined:
		return s.t(loc, "announce.declined", data)
	case c.State == CallExpired:
		return s.t(loc, "announce.expired", data)
	}
	lines := []string{s.t(loc, "announce.open", data)}
	if c.Reason != "" && c.Reason != "other" {
		lines = append(lines, s.t(loc, "announce.reason."+c.Reason, nil))
	}
	return strings.Join(lines, "\n")
}

// AnnounceSent keeps a sent announcement so it can be edited later.
func (s *VehicleService) AnnounceSent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	raw, ok := strings.CutPrefix(it.Origin, "vcalla:")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || it.Msg.Edit != "" {
		return nil
	}
	// No user: owners' messages always have one, so the call's messages without one are its announcements.
	return s.R.VehicleCalls.AddMessage(ctx, CallMessage{CallID: id, Messenger: it.Messenger, To: it.To,
		MessageID: sent.ID, CreatedAt: s.Now()})
}

// refreshAnnouncements edits a call's announcements to its current state.
func (s *VehicleService) refreshAnnouncements(ctx context.Context, c VehicleCall) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	msgs, err := s.R.VehicleCalls.Messages(ctx, c.ID)
	if err != nil {
		return err
	}
	text := s.announceText(s.locale(ctx), c)
	for _, m := range msgs {
		if m.UserID != nil {
			continue
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, OutMessage{Text: text, HTML: true},
			announceOrigin(c.ID)); err != nil {
			return err
		}
	}
	return nil
}
