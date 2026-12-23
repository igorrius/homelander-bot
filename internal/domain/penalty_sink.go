package domain

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// GroupEvent is a messenger-neutral message seen in an accepted group.
type GroupEvent struct {
	Messenger, ChatID, MessageID, ThreadID string
	FromExternalID, FromName, FromUsername string
	FromBot                                bool
	// AnonymousAdmin: posted on behalf of the chat by an admin who hides who they are.
	AnonymousAdmin bool
	// FromTag is the sender's member tag (or an admin's custom title) in the
	// group, "" when they have none or the messenger does not say.
	FromTag string
	// Joined are the people who joined or were added (Kind member_joined).
	Joined     []GroupMember
	Text, Kind string // Kind: text, photo, video, sticker, voice, document, member_joined, member_left, other
	// Files are the photo or document it carries, to fetch from the messenger.
	Files []IncomingFile
	At    time.Time
	Reply *GroupEvent // the replied message, one level deep
}

// GroupMember is someone in a group, by their messenger account.
type GroupMember struct {
	ExternalID, Name, Username string
	Bot                        bool
}

// PenaltyAdminOrigin is the outbox origin of private texts to an admin about penalties.
func PenaltyAdminOrigin(userID int64) string { return "penalty-admin:" + strconv.FormatInt(userID, 10) }

// PenaltySink reads group messages for the penalties module: it keeps the
// 48-hour id log and the members seen, and turns admins' reply commands into
// penalties. It never writes in the group: it deletes commands and tells
// admins privately.
type PenaltySink struct {
	S           *PenaltyService
	Moderators  map[string]Moderator
	BotUsername string
	Log         *slog.Logger
}

// OnGroupEvent handles one group message.
func (k *PenaltySink) OnGroupEvent(ctx context.Context, e GroupEvent) {
	if err := k.handle(ctx, e); err != nil {
		k.Log.Error("penalty sink", "chat", e.ChatID, "message", e.MessageID, "err", err)
	}
}

func (k *PenaltySink) handle(ctx context.Context, e GroupEvent) error {
	r := k.S.R
	if on, err := k.S.Modules.Enabled(ctx, PenaltiesCode); err != nil || !on {
		return err
	}
	chat, err := r.Chats.GetByExternal(ctx, e.Messenger, e.ChatID)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if chat.State != ChatAccepted {
		return nil
	}
	if !e.AnonymousAdmin && !e.FromBot && e.FromExternalID != "" {
		if err := r.Penalties.LogMessage(ctx, chat.ID, e.MessageID, e.ThreadID, e.FromExternalID, e.At); err != nil {
			return err
		}
		if err := r.Penalties.SeeMember(ctx, SeenMember{ChatID: chat.ID, Messenger: e.Messenger, ExternalUserID: e.FromExternalID,
			Name: e.FromName, Username: e.FromUsername, LastSeenAt: e.At}); err != nil {
			return err
		}
	}
	cmd, ok, cmdErr := ParseCommand(e.Text, k.BotUsername)
	if !ok {
		return nil
	}
	mod := k.Moderators[e.Messenger]
	if mod == nil {
		return errors.New("no moderator for " + e.Messenger)
	}
	if e.AnonymousAdmin {
		return k.drop(ctx, mod, e)
	}
	admin, err := k.S.Issuer(ctx, e.Messenger, e.FromExternalID)
	if errors.Is(err, ErrForbidden) {
		return k.drop(ctx, mod, e)
	} else if err != nil {
		return err
	}
	if err := k.drop(ctx, mod, e); err != nil {
		return err
	}
	switch {
	case cmdErr != nil:
		return k.S.tellAdmin(ctx, admin, "bot.penalty.error.command", nil)
	case e.Reply == nil || e.Reply.FromExternalID == "":
		return k.S.tellAdmin(ctx, admin, "bot.penalty.needsReply", nil)
	}
	target := *e.Reply
	if target.FromBot || target.AnonymousAdmin {
		return k.S.tellAdmin(ctx, admin, "bot.penalty.targetAdmin", nil)
	}
	if isAdmin, err := mod.IsChatAdmin(ctx, e.ChatID, target.FromExternalID); err != nil {
		return err
	} else if isAdmin {
		return k.S.tellAdmin(ctx, admin, "bot.penalty.targetAdmin", nil)
	}
	a := Actor{UserID: &admin.ID}
	if cmd.Name == "lift" {
		return k.lift(ctx, chat, target, admin, a)
	}
	req := IssueRequest{Kind: cmd.Kind(), Messenger: e.Messenger, ExternalUserID: target.FromExternalID, Name: target.FromName,
		Username: target.FromUsername, ChatIDs: []int64{chat.ID}, Duration: cmd.Duration, Note: cmd.Note,
		Evidence:     &Evidence{Kind: target.Kind, Text: target.Text, At: target.At, ChatID: chat.ID, MessageID: target.MessageID},
		SourceChatID: &chat.ID, SourceMessageID: target.MessageID, Via: ViaTelegram, DeleteMessageIDs: []string{target.MessageID}}
	if cmd.Rule != "" {
		ref, key, err := k.rule(ctx, chat, e.ThreadID, cmd.Rule)
		if err != nil {
			return err
		}
		if key != "" {
			return k.S.tellAdmin(ctx, admin, key, map[string]any{"Rule": cmd.Rule})
		}
		req.Rule = &ref
	}
	if cmd.Name == "purge" {
		ids, err := r.Penalties.RecentMessages(ctx, chat.ID, target.FromExternalID, k.S.Now().Add(-time.Duration(cmd.Hours)*time.Hour))
		if err != nil {
			return err
		}
		if !containsString(ids, target.MessageID) {
			ids = append(ids, target.MessageID)
		}
		req.DeleteMessageIDs = ids
	}
	p, err := k.S.Issue(ctx, req, a)
	if err != nil {
		return k.S.tellAdmin(ctx, admin, issueErrorKey(err), nil)
	}
	if p.ConfirmBy != nil {
		return k.S.askBan(ctx, admin, p)
	}
	return k.S.confirmToAdmin(ctx, admin, p, chat)
}

// rule finds a rule number in the rules of the chat or topic a command came
// from; key names the private explanation when it is not there.
func (k *PenaltySink) rule(ctx context.Context, chat Chat, threadID, number string) (PageRef, string, error) {
	var topic *int64
	if threadID != "" {
		t, err := k.S.R.Topics.GetByExternal(ctx, chat.ID, threadID)
		switch {
		case err == nil:
			topic = &t.ID
		case !errors.Is(err, ErrNotFound):
			return PageRef{}, "", err
		}
	}
	ref, err := k.S.RuleIn(ctx, chat.ID, topic, number)
	var ve *ValidationError
	switch {
	case errors.Is(err, ErrNotFound):
		return PageRef{}, "bot.penalty.error.no_rules", nil
	case errors.As(err, &ve):
		return PageRef{}, "bot.penalty.error.rule_unknown", nil
	}
	return ref, "", err
}

// drop deletes a command message at once: the chat shows nothing of it.
func (k *PenaltySink) drop(ctx context.Context, mod Moderator, e GroupEvent) error {
	if err := mod.Delete(ctx, e.ChatID, []string{e.MessageID}); err != nil {
		k.Log.Warn("penalty command not deleted", "chat", e.ChatID, "message", e.MessageID, "err", err)
	}
	return nil
}

func (k *PenaltySink) lift(ctx context.Context, chat Chat, target GroupEvent, admin User, a Actor) error {
	_, ps, err := k.S.R.Penalties.ActiveIn(ctx, chat.ID, target.Messenger, target.FromExternalID)
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		return k.S.tellAdmin(ctx, admin, "bot.penalty.nothingToLift", nil)
	}
	done := map[int64]bool{}
	for _, p := range ps {
		if done[p.ID] {
			continue
		}
		done[p.ID] = true
		if err := k.S.Lift(ctx, p.ID, &chat.ID, ViaTelegram, a); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return k.S.tellAdmin(ctx, admin, "bot.penalty.lifted", map[string]any{"Name": target.FromName, "Chat": chat.Title})
}

func issueErrorKey(err error) string {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve) && ve.Fields["kind"] == "needs_supergroup":
		return "bot.penalty.error.kind_needs_supergroup"
	case errors.As(err, &ve) && ve.Fields["rights"] != "":
		return "bot.penalty.error.no_rights"
	case errors.Is(err, ErrModuleOff):
		return "bot.penalty.error.module_off"
	}
	return "bot.penalty.error.failed"
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// adminLocale is the language an admin reads the bot in.
func (s *PenaltyService) adminLocale(ctx context.Context, u User) string {
	if u.Locale != "" {
		return u.Locale
	}
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// tellAdmin queues a private text to an admin's linked messenger account.
func (s *PenaltyService) tellAdmin(ctx context.Context, u User, key string, data map[string]any) error {
	return s.tellAdminMsg(ctx, u, OutMessage{Text: s.I18n.T(s.adminLocale(ctx, u), key, data, nil)})
}

func (s *PenaltyService) tellAdminMsg(ctx context.Context, u User, m OutMessage) error {
	chans, err := s.R.Channels.ListByUser(ctx, u.ID)
	if err != nil || len(chans) == 0 {
		return err
	}
	_, err = s.Notifier.SendPrivate(ctx, chans[0].Type, chans[0].ChatID, m, PenaltyAdminOrigin(u.ID))
	return err
}

// confirmToAdmin tells the issuing admin what was done, with the person's recent history.
func (s *PenaltyService) confirmToAdmin(ctx context.Context, u User, p Penalty, chat Chat) error {
	warnings, mutes, err := s.Recent(ctx, p.Messenger, p.ExternalUserID, 30)
	if err != nil {
		return err
	}
	loc := s.adminLocale(ctx, u)
	rule, err := s.RuleLine(ctx, loc, p, false)
	if err != nil {
		return err
	}
	data := map[string]any{"Name": p.NameSnapshot, "Kind": s.I18n.T(loc, "bot.penalty.kind."+string(p.Kind), nil, nil),
		"Chat": chat.Title, "Until": s.until(loc, p), "Warnings": warnings, "Mutes": mutes, "Rule": rule}
	m := OutMessage{Text: s.I18n.T(loc, "bot.penalty.confirmed", data, nil)}
	if p.Kind.lasting() {
		m.Buttons = []LinkButton{{Text: s.I18n.T(loc, "bot.penalty.button.lift", nil, nil), Data: penaltyButton("lift", p.ID)}}
	}
	return s.tellAdminMsg(ctx, u, m)
}

// askBan asks the admin whether a /ban should really ban: it also deletes
// the person's messages of the last MaxPurgeHours in the chat.
func (s *PenaltyService) askBan(ctx context.Context, u User, p Penalty) error {
	loc := s.adminLocale(ctx, u)
	return s.tellAdminMsg(ctx, u, OutMessage{Text: s.I18n.T(loc, "bot.penalty.banQuestion", nil, nil), Buttons: []LinkButton{
		{Text: s.I18n.T(loc, "bot.penalty.button.ban", nil, nil), Data: penaltyButton("ban", p.ID)},
		{Text: s.I18n.T(loc, "bot.penalty.button.muteInstead", nil, nil), Data: penaltyButton("mute", p.ID)},
	}})
}

// until is a penalty's end as the bot writes it.
func (s *PenaltyService) until(loc string, p Penalty) string { return untilText(s.I18n, loc, p) }

func untilText(tr Translator, loc string, p Penalty) string {
	switch {
	case !p.Kind.lasting():
		return ""
	case p.EndsAt == nil:
		return tr.T(loc, "bot.penalty.forever", nil, nil)
	}
	return p.EndsAt.UTC().Format("2006-01-02 15:04 UTC")
}

// PenaltyNoticeOrigin is the outbox origin of the private notice to a punished person.
func PenaltyNoticeOrigin(penaltyID int64) string {
	return "penalty-notice:" + strconv.FormatInt(penaltyID, 10)
}

// Callback data of the buttons under the bot's private texts to admins.
func penaltyButton(op string, id int64) string { return "pen:" + op + ":" + strconv.FormatInt(id, 10) }

// OnPenaltiesCommand answers /penalties in a private chat.
func (s *PenaltyService) OnPenaltiesCommand(ctx context.Context, messenger, fromExternalID string) error {
	return s.ActiveToAdmin(ctx, messenger, fromExternalID)
}

// OnCallback answers a button an admin pressed under a private text; it
// returns the short answer to show. ErrNotFound: not one of ours.
func (s *PenaltyService) OnCallback(ctx context.Context, messenger, fromExternalID, data string) (string, error) {
	rest, ok := strings.CutPrefix(data, "pen:")
	if !ok {
		return "", ErrNotFound
	}
	op, raw, _ := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return "", ErrNotFound
	}
	if op == "appeal" { // pressed by the punished person, not an admin
		key, err := s.StartAppeal(ctx, messenger, fromExternalID, id)
		if err != nil || key == "" {
			return "", err
		}
		return s.I18n.T(s.siteLocale(ctx), key, nil, nil), nil
	}
	u, err := s.Issuer(ctx, messenger, fromExternalID)
	if err != nil {
		return "", err
	}
	a, loc := Actor{UserID: &u.ID}, s.adminLocale(ctx, u)
	var key string
	switch op {
	case "ban", "mute":
		_, err = s.ConfirmBan(ctx, id, op == "mute", a)
		key = map[string]string{"ban": "bot.penalty.answer.banned", "mute": "bot.penalty.answer.muted"}[op]
	case "lift":
		err, key = s.Lift(ctx, id, nil, ViaTelegram, a), "bot.penalty.answer.lifted"
	default:
		return "", ErrNotFound
	}
	switch {
	case errors.Is(err, ErrConflict), errors.Is(err, ErrNotFound):
		key = "bot.penalty.answer.stale"
	case err != nil:
		return "", err
	}
	return s.I18n.T(loc, key, nil, nil), nil
}
