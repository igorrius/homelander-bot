package domain

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// BanConfirmWindow is how long a /ban from a chat waits for the admin's answer.
const BanConfirmWindow = 10 * time.Minute

// IssueRequest is a penalty to give.
type IssueRequest struct {
	Kind                      PenaltyKind
	Messenger, ExternalUserID string
	Name, Username            string
	ChatIDs                   []int64        // our chat ids
	Duration                  *time.Duration // nil = forever (mute, no_media, ban) or not timed
	Note                      string
	Evidence                  *Evidence
	DeleteMessageIDs          []string // the replied message, or the purged ones
	SourceChatID              *int64
	SourceMessageID           string
	Via                       string   // ViaTelegram | ViaPanel
	Rule                      *PageRef // the cited rules; Anchor holds one or more item numbers, comma-separated; nil = none
	// PurgeHours deletes the person's logged messages of the last hours in
	// every chat (panel; 1–48). A ban always deletes the last MaxPurgeHours.
	PurgeHours int
	// CheckChatAdmin asks the messenger whether the person is a chat admin
	// in each chat (panel; a chat command checks it itself).
	CheckChatAdmin bool
}

// PenaltyService gives, confirms and lifts penalties; the PenaltyWorker
// carries out what it queues.
type PenaltyService struct {
	R             Repos
	Now           Clock
	Modules       *ModuleService
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	Wake          func()               // tells the worker there is work; may be nil
	Pages         *SimplePageService   // rules lookup; nil = no citations
	Moderators    map[string]Moderator // chat admin checks for panel issues
	Data          *DataService         // keeps penalties.stats; nil = no stats
}

// Def is the penalties module's registry entry.
func (s *PenaltyService) Def() ModuleDef {
	return ModuleDef{Code: PenaltiesCode, NameKey: "modules.penalties.name", DescriptionKey: "modules.penalties.description", DefaultEnabled: true,
		Ensure: s.ensureStats,
		Purposes: []Purpose{{Code: PurposeModeration, Category: privacy.CategoryModeration, TitleKey: "privacy.purpose.moderation.title",
			DescriptionKey: "privacy.purpose.moderation.about",
			DataKeys:       []string{"privacy.data.messengerAccount", "privacy.data.chatActivity", "privacy.data.evidence"}}}}
}

// PurposeModeration is keeping order in the community's chats.
const PurposeModeration = "penalties.moderation"

func (s *PenaltyService) wake() {
	if s.Wake != nil {
		s.Wake()
	}
}

// Issuer returns the Homelander user behind a messenger account; ErrForbidden
// unless the account is linked to an active holder of penalties.manage.
func (s *PenaltyService) Issuer(ctx context.Context, messenger, externalUserID string) (User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalUserID)
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrForbidden
	} else if err != nil {
		return User{}, err
	}
	return s.admin(ctx, &ch.UserID)
}

// admin returns user id if they may manage penalties (penalties.manage); ErrForbidden otherwise.
func (s *PenaltyService) admin(ctx context.Context, id *int64) (User, error) {
	if id == nil {
		return User{}, ErrForbidden
	}
	u, err := s.R.Users.Get(ctx, *id)
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrForbidden
	} else if err != nil {
		return User{}, err
	}
	if !u.Can(PermPenaltiesManage) {
		return User{}, ErrForbidden
	}
	return u, nil
}

func (s *PenaltyService) audit(ctx context.Context, a Actor, action string, p Penalty, details map[string]any) error {
	return penaltyAudit(ctx, s.R, s.Now(), a, action, p, details)
}

func (s *PenaltyService) queue(ctx context.Context, rowID int64, op string, messageIDs []string) error {
	now := s.Now()
	return s.R.Penalties.AddAction(ctx, &PenaltyAction{PenaltyChatID: rowID, Op: op, MessageIDs: messageIDs,
		State: OutboxPending, NextAttemptAt: now, CreatedAt: now})
}

func (s *PenaltyService) validate(ctx context.Context, req IssueRequest, issuer User) ([]Chat, error) {
	v := validation{}
	if req.PurgeHours < 0 || req.PurgeHours > MaxPurgeHours {
		v.add("purgeHours", "invalid")
	}
	if ch, err := s.R.Channels.GetByExternal(ctx, req.Messenger, req.ExternalUserID); err == nil && ch.UserID == issuer.ID {
		v.add("person", "self")
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if !req.Kind.valid() {
		v.add("kind", "invalid")
	}
	if req.ExternalUserID == "" || req.Messenger == "" {
		v.add("person", "required")
	}
	if req.Via != ViaTelegram && req.Via != ViaPanel {
		v.add("via", "invalid")
	}
	if req.Duration != nil && *req.Duration < MinPenaltyDuration {
		v.add("duration", "invalid")
	}
	if len(req.ChatIDs) == 0 {
		v.add("chats", "required")
	}
	chats := make([]Chat, 0, len(req.ChatIDs))
	for _, id := range req.ChatIDs {
		ch, err := s.R.Chats.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			v.add("chats", "invalid")
			continue
		} else if err != nil {
			return nil, err
		}
		switch {
		case ch.State != ChatAccepted || ch.Messenger != req.Messenger || ch.Kind == ChatKindChannel:
			v.add("chats", "invalid")
		case ch.Kind == ChatKindGroup && req.Kind.needsSupergroup():
			v.add("kind", "needs_supergroup")
		case req.Kind.needsSupergroup() && !ch.CanRestrict:
			v.add("rights", "no_restrict")
		case req.Kind == PenaltyDelete && !ch.CanDelete:
			v.add("rights", "no_delete")
		}
		chats = append(chats, ch)
	}
	if req.Rule != nil && len(req.ChatIDs) > 0 {
		norm, ok, err := s.checkRule(ctx, *req.Rule, req.ChatIDs)
		if err != nil {
			return nil, err
		}
		if !ok {
			v.add("rule", "invalid")
		} else {
			req.Rule.Anchor = norm
		}
	}
	return chats, v.err()
}

// checkChatAdmin refuses a person who is an admin of one of the chats.
func (s *PenaltyService) checkChatAdmin(ctx context.Context, req IssueRequest) error {
	for _, id := range req.ChatIDs {
		ch, err := s.R.Chats.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue // validate reports it
		} else if err != nil {
			return err
		}
		m := s.Moderators[ch.Messenger]
		if m == nil || ch.State != ChatAccepted {
			continue
		}
		admin, err := m.IsChatAdmin(ctx, ch.ExternalID, req.ExternalUserID)
		if err != nil {
			return err
		}
		if admin {
			return &ValidationError{Fields: map[string]string{"person": "chat_admin"}}
		}
	}
	return nil
}

// Issue gives a penalty. A ban from a chat waits for the admin's answer
// (ConfirmBan); everything else is queued for the worker at once.
func (s *PenaltyService) Issue(ctx context.Context, req IssueRequest, a Actor) (Penalty, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return Penalty{}, err
	}
	issuer, err := s.admin(ctx, a.UserID)
	if err != nil {
		return Penalty{}, err
	}
	if req.CheckChatAdmin { // asks the messenger: never while holding the database
		if err := s.checkChatAdmin(ctx, req); err != nil {
			return Penalty{}, err
		}
	}
	var p Penalty
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		chats, err := s.validate(ctx, req, issuer)
		if err != nil {
			return err
		}
		if req.Via == ViaPanel {
			if req.Username, err = s.storedUsername(ctx, req.Messenger, req.ExternalUserID, req.Username); err != nil {
				return err
			}
		}
		now := s.Now()
		p = Penalty{Kind: req.Kind, Messenger: req.Messenger, ExternalUserID: req.ExternalUserID, NameSnapshot: req.Name,
			UsernameSnapshot: req.Username, StartsAt: now, Note: req.Note, Evidence: req.Evidence, IssuedBy: &issuer.ID,
			IssuedVia: req.Via, SourceChatID: req.SourceChatID, SourceMessageID: req.SourceMessageID, CreatedAt: now}
		if req.Rule != nil {
			p.RulesPageID, p.RulesEdition, p.RulesAnchor = &req.Rule.PageID, &req.Rule.Edition, req.Rule.Anchor
		}
		if req.Kind.lasting() && req.Duration != nil {
			end := now.Add(*req.Duration)
			p.EndsAt = &end
		}
		pending := req.Kind == PenaltyBan && req.Via == ViaTelegram
		if pending {
			by := now.Add(BanConfirmWindow)
			p.ConfirmBy = &by
		}
		if err := s.R.Penalties.Create(ctx, &p); err != nil {
			return err
		}
		for i, ch := range chats {
			row := PenaltyChat{PenaltyID: p.ID, ChatID: ch.ID, State: PenaltyActive, EndsAt: p.EndsAt}
			if pending {
				row.State = PenaltyPending
			}
			if err := s.R.Penalties.AddChat(ctx, &row); err != nil {
				return err
			}
			if pending {
				continue
			}
			ids := req.DeleteMessageIDs
			if p.Kind == PenaltyWarning {
				ids = nil // a warning leaves the replied message
			}
			hours := req.PurgeHours
			if p.Kind == PenaltyBan {
				hours = MaxPurgeHours
			}
			if hours > 0 {
				var err error
				if ids, err = s.withRecent(ctx, ch.ID, req.ExternalUserID, hours, ids); err != nil {
					return err
				}
			}
			if err := s.start(ctx, p, &row, ids, i == 0); err != nil {
				return err
			}
		}
		if pending {
			return nil
		}
		if err := s.audit(ctx, a, ActPenaltyIssued, p, map[string]any{"chats": req.ChatIDs, "ends_at": p.EndsAt, "via": req.Via}); err != nil {
			return err
		}
		return s.RefreshStats(ctx)
	})
	if err == nil {
		s.wake()
	}
	return p, err
}

// withRecent returns ids and the person's logged messages of the last hours in
// a chat, each once. A ban always takes them along (MaxPurgeHours): Telegram
// itself deletes nothing when a bot bans a member of a supergroup.
func (s *PenaltyService) withRecent(ctx context.Context, chatID int64, externalUserID string, hours int, ids []string) ([]string, error) {
	logged, err := s.R.Penalties.RecentMessages(ctx, chatID, externalUserID, s.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		return nil, err
	}
	out := slices.Clone(ids)
	for _, id := range logged {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// start makes a freshly active row take effect: older rows of the same kind
// give way, and the worker is told what to do.
func (s *PenaltyService) start(ctx context.Context, p Penalty, row *PenaltyChat, deleteIDs []string, notify bool) error {
	if p.Kind.lasting() {
		rows, ps, err := s.R.Penalties.ActiveIn(ctx, row.ChatID, p.Messenger, p.ExternalUserID)
		if err != nil {
			return err
		}
		now := s.Now()
		for i, old := range rows {
			if old.ID == row.ID || ps[i].Kind != p.Kind {
				continue
			}
			old.State, old.LiftedAt, old.LiftReason = PenaltyReplaced, &now, "replaced"
			if err := s.R.Penalties.UpdateChat(ctx, &old); err != nil {
				return err
			}
		}
	} else {
		row.State = PenaltyDone
		if err := s.R.Penalties.UpdateChat(ctx, row); err != nil {
			return err
		}
	}
	if len(deleteIDs) > 0 {
		if err := s.queue(ctx, row.ID, OpDelete, deleteIDs); err != nil {
			return err
		}
	}
	if p.Kind != PenaltyWarning && p.Kind != PenaltyDelete {
		if err := s.queue(ctx, row.ID, OpApply, nil); err != nil {
			return err
		}
	}
	if !notify {
		return nil
	}
	if st, err := s.Settings(ctx); err != nil || !st.NotifyPerson {
		return err
	}
	return s.queue(ctx, row.ID, OpNotify, nil)
}

// ConfirmBan answers a /ban waiting in a chat: ban, or mute for the same time instead.
func (s *PenaltyService) ConfirmBan(ctx context.Context, penaltyID int64, asMute bool, a Actor) (Penalty, error) {
	if _, err := s.admin(ctx, a.UserID); err != nil {
		return Penalty{}, err
	}
	var p Penalty
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.R.Penalties.Get(ctx, penaltyID); err != nil {
			return err
		}
		rows, err := s.R.Penalties.Chats(ctx, p.ID)
		if err != nil {
			return err
		}
		if p.ConfirmBy == nil || !slices.ContainsFunc(rows, func(r PenaltyChat) bool { return r.State == PenaltyPending }) {
			return ErrConflict
		}
		p.ConfirmBy = nil
		// The penalty runs from the admin's answer, not from the /ban.
		now := s.Now()
		if p.EndsAt != nil {
			end := now.Add(p.EndsAt.Sub(p.StartsAt))
			p.EndsAt = &end
		}
		p.StartsAt = now
		var replied []string
		if p.SourceMessageID != "" {
			replied = []string{p.SourceMessageID}
		}
		if asMute {
			p.Kind = PenaltyMute
		}
		if err := s.R.Penalties.Update(ctx, &p); err != nil {
			return err
		}
		first := true
		for i := range rows {
			if rows[i].State != PenaltyPending {
				continue
			}
			rows[i].State, rows[i].EndsAt = PenaltyActive, p.EndsAt
			if err := s.R.Penalties.UpdateChat(ctx, &rows[i]); err != nil {
				return err
			}
			deleteIDs := replied
			if !asMute {
				if deleteIDs, err = s.withRecent(ctx, rows[i].ChatID, p.ExternalUserID, MaxPurgeHours, replied); err != nil {
					return err
				}
			}
			if err := s.start(ctx, p, &rows[i], deleteIDs, first); err != nil {
				return err
			}
			first = false
		}
		if err := s.audit(ctx, a, ActPenaltyIssued, p, map[string]any{"ends_at": p.EndsAt, "via": p.IssuedVia, "confirmed": true}); err != nil {
			return err
		}
		return s.RefreshStats(ctx)
	})
	if err == nil {
		s.wake()
	}
	return p, err
}

// Lift ends a penalty early in one chat, or in every chat where it is active
// (chatID nil). via says where the admin did it: ViaTelegram or ViaPanel.
func (s *PenaltyService) Lift(ctx context.Context, penaltyID int64, chatID *int64, via string, a Actor) error {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return err
	}
	u, err := s.admin(ctx, a.UserID)
	if err != nil {
		return err
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Penalties.Get(ctx, penaltyID)
		if err != nil {
			return err
		}
		rows, err := s.R.Penalties.Chats(ctx, p.ID)
		if err != nil {
			return err
		}
		now, lifted := s.Now(), []int64{}
		for _, r := range rows {
			if chatID != nil && r.ChatID != *chatID {
				continue
			}
			switch r.State {
			case PenaltyActive:
				r.State = PenaltyLifted
			case PenaltyPending:
				r.State = PenaltyCancelled
			default:
				continue
			}
			r.LiftedBy, r.LiftedAt, r.LiftReason = &u.ID, &now, "admin"
			if err := s.R.Penalties.UpdateChat(ctx, &r); err != nil {
				return err
			}
			if r.State == PenaltyLifted {
				if err := s.queue(ctx, r.ID, OpLift, nil); err != nil {
					return err
				}
			}
			lifted = append(lifted, r.ChatID)
		}
		if len(lifted) == 0 {
			return ErrConflict
		}
		return s.audit(ctx, a, ActPenaltyLifted, p, map[string]any{"chats": lifted, "via": via})
	})
	if err == nil {
		s.wake()
	}
	return err
}

// ChangeEnd gives an active mute, no-media or ban a new end, counted from
// now (d nil = forever), in every chat where it is still active. The
// penalty keeps its end as issued; the person is not told again.
func (s *PenaltyService) ChangeEnd(ctx context.Context, penaltyID int64, d *time.Duration, reason string, a Actor) (Penalty, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return Penalty{}, err
	}
	if _, err := s.admin(ctx, a.UserID); err != nil {
		return Penalty{}, err
	}
	if d != nil && *d < MinPenaltyDuration {
		return Penalty{}, &ValidationError{Fields: map[string]string{"duration": "invalid"}}
	}
	var p Penalty
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.R.Penalties.Get(ctx, penaltyID); err != nil {
			return err
		}
		if !p.Kind.lasting() {
			return &ValidationError{Fields: map[string]string{"kind": "not_lasting"}}
		}
		rows, err := s.R.Penalties.Chats(ctx, p.ID)
		if err != nil {
			return err
		}
		now := s.Now()
		var end *time.Time
		if d != nil {
			e := now.Add(*d)
			end = &e
		}
		var old *time.Time
		changed := []int64{}
		for _, r := range rows {
			if r.State != PenaltyActive {
				continue
			}
			old, r.EndsAt = r.EndsAt, end
			if err := s.R.Penalties.UpdateChat(ctx, &r); err != nil {
				return err
			}
			if err := s.queue(ctx, r.ID, OpApply, nil); err != nil {
				return err
			}
			changed = append(changed, r.ChatID)
		}
		if len(changed) == 0 {
			return ErrConflict
		}
		return s.audit(ctx, a, ActPenaltyExtended, p, map[string]any{"chats": changed, "old_ends_at": old,
			"new_ends_at": end, "reason": reason, "via": ViaPanel})
	})
	if err == nil {
		s.wake()
	}
	return p, err
}

// Recent counts a person's warnings and mutes of the last days that count
// (they took effect and were not annulled).
func (s *PenaltyService) Recent(ctx context.Context, messenger, externalUserID string, days int) (warnings, mutes int, err error) {
	ps, _, err := s.R.Penalties.List(ctx, PenaltyFilter{Messenger: messenger, ExternalUserID: externalUserID})
	if err != nil {
		return 0, 0, err
	}
	since := s.Now().Add(-time.Duration(days) * 24 * time.Hour)
	for _, p := range ps {
		if p.CreatedAt.Before(since) || (p.Kind != PenaltyWarning && p.Kind != PenaltyMute) {
			continue
		}
		rows, err := s.R.Penalties.Chats(ctx, p.ID)
		if err != nil {
			return 0, 0, err
		}
		if !Counted(p, rows) {
			continue
		}
		if p.Kind == PenaltyWarning {
			warnings++
		} else {
			mutes++
		}
	}
	return warnings, mutes, nil
}

// storedUsername is the messenger username the system knows for an account: its linked channel's, else the one it
// was last seen with in a chat; given when neither has one. The panel's search hits carry no username to staff
// without people.contacts (spec §5.4), so the penalty's snapshot does not rely on what the panel sent.
func (s *PenaltyService) storedUsername(ctx context.Context, messenger, externalUserID, given string) (string, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalUserID)
	switch {
	case err == nil && ch.Username != "":
		return ch.Username, nil
	case err != nil && !errors.Is(err, ErrNotFound):
		return "", err
	}
	seen, err := s.R.Penalties.SeenMembers(ctx, messenger, externalUserID)
	if err != nil {
		return "", err
	}
	for _, m := range seen { // most recent first
		if m.Username != "" {
			return m.Username, nil
		}
	}
	return given, nil
}
