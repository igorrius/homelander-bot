package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// ChatAdmitter is a messenger that can let people into a group (#328): a bot
// cannot add a person to a group, it can only approve their request to join
// or give them an invite link.
type ChatAdmitter interface {
	// ApproveJoin and DeclineJoin decide a person's pending request to join.
	ApproveJoin(ctx context.Context, chatID, userID string) error
	DeclineJoin(ctx context.Context, chatID, userID string) error
	// InviteLink makes a link that lets one person in until expires; name
	// tells admins in the chat's settings who made it.
	InviteLink(ctx context.Context, chatID, name string, expires time.Time) (string, error)
}

// ChatMembership is a ChatAdmitter that can tell whether someone is in the chat already, so nobody already there gets
// an invite link (#393).
type ChatMembership interface {
	IsMember(ctx context.Context, chatID, userID string) (bool, error)
}

// ChatRemover is a messenger that can take a person out of a group without keeping them out: they may come back by
// an invite link (#394).
type ChatRemover interface {
	Kick(ctx context.Context, chatID, userID string) error
}

// ActModuleMemberRemoved is a module taking a person out of a group (chat.remove).
const ActModuleMemberRemoved = "module.member_removed"

// UserActivatedTopic is the core event (bus:user.activated) of a person who became an active user the bot can
// reach: approved after sharing their phone, activated in the bot, an active user who linked the messenger, or
// unblocked. Its payload is {user, resident}.
const UserActivatedTopic = "user.activated"

// UserPremisesChangedTopic is the core event (bus:user.premises_changed) of a person whose premises an admin added,
// changed or removed (#336), so a module can follow it, say, with a new member tag. Its payload is {user, resident}.
const UserPremisesChangedTopic = "user.premises_changed"

// userActivatedPayload is what user.activated (and user.premises_changed) says about user id: who (an id) and
// whether a resident now (Resident), nothing else. It reads the person from the store (in the caller's
// transaction), never from a struct a caller holds: that one may predate the residencies or status just written.
func userActivatedPayload(ctx context.Context, users UserRepo, id int64) (map[string]any, error) {
	u, err := users.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"user": u.ID, "resident": u.Resident()}, nil
}

// moduleInviteTTL is how long an invite link chat.invite sends works.
const moduleInviteTTL = 7 * 24 * time.Hour

// moduleAdmitPerRun caps chat.approve, chat.decline and chat.invite calls in one run.
const moduleAdmitPerRun = 10

// JoinRequester is what the messenger says about whoever asked to join, for the admins' list of requests (#391):
// never given to modules.
type JoinRequester struct {
	Name, Username string
	// FormShown: Guard Mode showed them the registration form inside the request.
	FormShown bool
}

// joinRequestTTL is how long a pending join request is kept to be looked at again: one the admins neither approved
// nor declined in a month is left to them.
const joinRequestTTL = 30 * 24 * time.Hour

// OnJoinRequest queues chat.join_request for the modules that admit members: a person asked to join an accepted
// chat. They learn the person's Homelander user id (null when not registered) and whether that user is active and
// a resident, never a name, phone or messenger id. The request is kept until the person joins or a module decides
// it: should they become an active user later, the modules hear it again (#389).
func (r *ModuleRuntime) OnJoinRequest(ctx context.Context, messenger, chatExternalID, userExternalID string, at time.Time, who JoinRequester) {
	chat, err := r.R.Chats.GetByExternal(ctx, messenger, chatExternalID)
	if err != nil || chat.State != ChatAccepted {
		return
	}
	if r.R.JoinRequests != nil {
		now := r.Now()
		if err := r.R.JoinRequests.Prune(ctx, now.Add(-joinRequestTTL)); err != nil {
			r.Log.Warn("forgetting old join requests failed", "err", err)
		}
		jr := JoinRequest{ChatID: chat.ID, UserExternalID: userExternalID, Name: who.Name, Username: who.Username, At: at}
		if who.FormShown {
			jr.FormShownAt = &now
		}
		if err := r.R.JoinRequests.Save(ctx, jr); err != nil {
			r.Log.Warn("keeping a join request failed", "err", err)
		}
	}
	r.deliverJoinRequest(ctx, chat, messenger, userExternalID, at, false)
}

// deliverJoinRequest queues chat.join_request about one request for the modules that admit members; again marks a
// request heard before, now that the person became an active user.
func (r *ModuleRuntime) deliverJoinRequest(ctx context.Context, chat Chat, messenger, userExternalID string, at time.Time, again bool) {
	n, err := r.listeners(ctx, ModuleEventJoinRequest, "")
	if err != nil {
		r.Log.Warn("listing modules failed", "err", err)
		return
	}
	if n == 0 {
		return
	}
	var (
		user             any
		active, resident bool
	)
	if c, err := r.R.Channels.GetByExternal(ctx, messenger, userExternalID); err == nil {
		user = c.UserID
		if u, err := r.R.Users.Get(ctx, c.UserID); err == nil {
			active, resident = u.Status == StatusActive, u.Resident()
		}
	} else if !errors.Is(err, ErrNotFound) {
		r.Log.Warn("looking up who asked to join failed", "err", err)
		return
	}
	payload := map[string]any{"chat": chat.ID, "chat_title": chat.Title, "user": user, "active": active, "resident": resident,
		"at": at.UTC().Format(time.RFC3339Nano), "again": again}
	if _, err := r.deliver(ctx, ModuleEventJoinRequest, payload, 0, ""); err != nil {
		r.Log.Warn("queueing chat.join_request for modules failed", "err", err)
	}
}

// joinRequestsAgain queues chat.join_request again for the pending requests of a user who just became active: they
// asked to join before an admin approved them (or before they proved their phone in the bot), when the modules could
// only leave the request to the group's admins (#389).
func (r *ModuleRuntime) joinRequestsAgain(ctx context.Context, userID int64) {
	if r.R.JoinRequests == nil || userID <= 0 {
		return
	}
	chans, err := r.R.Channels.ListByUser(ctx, userID)
	if err != nil {
		r.Log.Warn("looking up a user's accounts for their join requests failed", "user", userID, "err", err)
		return
	}
	since := r.Now().Add(-joinRequestTTL)
	for _, c := range chans {
		reqs, err := r.R.JoinRequests.ListByUser(ctx, c.Type, c.ExternalID, since)
		if err != nil {
			r.Log.Warn("listing a user's join requests failed", "user", userID, "err", err)
			continue
		}
		for _, jr := range reqs {
			chat, err := r.R.Chats.Get(ctx, jr.ChatID)
			if err != nil || chat.State != ChatAccepted {
				continue
			}
			r.deliverJoinRequest(ctx, chat, c.Type, c.ExternalID, jr.At, true)
		}
	}
}

// joinedChat forgets the pending requests of people who are in the chat now.
func (r *ModuleRuntime) joinedChat(ctx context.Context, e GroupEvent) {
	if r.R.JoinRequests == nil || e.Kind != "member_joined" || len(e.Joined) == 0 {
		return
	}
	chat, err := r.R.Chats.GetByExternal(ctx, e.Messenger, e.ChatID)
	if err != nil {
		return
	}
	for _, j := range e.Joined {
		if j.ExternalID == "" {
			continue
		}
		if err := r.R.JoinRequests.Delete(ctx, chat.ID, j.ExternalID); err != nil {
			r.Log.Warn("forgetting a join request failed", "err", err)
		}
	}
}

// admitTarget reads (chat, user) of chat.approve, chat.decline and chat.invite and finds the chat and the user's
// account in the chat's messenger. A soft problem (no account there) comes back as reason, with no error.
func (run *moduleRun) admitTarget(ctx context.Context, call string, args []json.RawMessage) (Chat, User, Channel, string, error) {
	if call == "chat.remove" {
		if !run.mod.Manifest.Members.Remove {
			return Chat{}, User{}, Channel{}, "", modrt.Refuse("forbidden", "the manifest does not let the module remove members (members.remove)")
		}
	} else if !run.mod.Manifest.Members.Admit {
		return Chat{}, User{}, Channel{}, "", modrt.Refuse("forbidden", "the manifest does not let the module admit members (members.admit)")
	}
	var chatID, userID int64
	if err := arg(args, 0, &chatID); err != nil {
		return Chat{}, User{}, Channel{}, "", err
	}
	if err := arg(args, 1, &userID); err != nil {
		return Chat{}, User{}, Channel{}, "", err
	}
	if chatID <= 0 || userID <= 0 {
		return Chat{}, User{}, Channel{}, "", modrt.Refuse("invalid", "%s takes a chat id and a Homelander user id", call)
	}
	if run.admits >= moduleAdmitPerRun {
		return Chat{}, User{}, Channel{}, "", modrt.Refuse("limit", "at most %d of chat.approve, chat.decline, chat.invite and chat.remove per event", moduleAdmitPerRun)
	}
	ch, err := run.rt.R.Chats.Get(ctx, chatID)
	if errors.Is(err, ErrNotFound) || (err == nil && ch.State != ChatAccepted) {
		return Chat{}, User{}, Channel{}, "", modrt.Refuse("not_accepted", "chat %d is not accepted or gone", chatID)
	}
	if err != nil {
		return Chat{}, User{}, Channel{}, "", err
	}
	u, err := run.rt.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Chat{}, User{}, Channel{}, "", modrt.Refuse("not_found", "user %d does not exist", userID)
	}
	if err != nil {
		return Chat{}, User{}, Channel{}, "", err
	}
	run.admits++
	chans, err := run.rt.R.Channels.ListByUser(ctx, u.ID)
	if err != nil {
		return Chat{}, User{}, Channel{}, "", err
	}
	for _, c := range chans {
		if c.Type == ch.Messenger {
			return ch, u, c, "", nil
		}
	}
	return ch, u, Channel{}, "no_account", nil
}

// admitter is the chat's messenger as a ChatAdmitter.
func (run *moduleRun) admitter(ch Chat) (ChatAdmitter, error) {
	a := run.rt.Admitters[ch.Messenger]
	if a == nil {
		return nil, modrt.Refuse("unavailable", "this server cannot let people into %s chats", ch.Messenger)
	}
	return a, nil
}

// chatDecide approves or declines a person's pending request to join an accepted chat (#328).
func (run *moduleRun) chatDecide(ctx context.Context, args []json.RawMessage, approve bool) (json.RawMessage, error) {
	call, verb := "chat.decline", "declined"
	if approve {
		call, verb = "chat.approve", "approved"
	}
	ch, u, acct, reason, err := run.admitTarget(ctx, call, args)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return ok(map[string]any{"done": false, "reason": reason})
	}
	if run.test != nil {
		return ok(map[string]any{"done": true, "shadow": run.mod.Shadow, "test": true})
	}
	if run.mod.Shadow {
		run.log("info", fmt.Sprintf("shadow mode: the request of user %d to join %q would have been %s", u.ID, ch.Title, verb),
			map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"done": false, "shadow": true})
	}
	a, err := run.admitter(ch)
	if err != nil {
		return nil, err
	}
	if approve {
		err = a.ApproveJoin(ctx, ch.ExternalID, acct.ExternalID)
	} else {
		err = a.DeclineJoin(ctx, ch.ExternalID, acct.ExternalID)
	}
	if err != nil {
		run.log("warn", fmt.Sprintf("the request of user %d to join %q was not %s: %v (is there a pending request, and is the bot an admin there with the right to invite users?)",
			u.ID, ch.Title, verb, err), map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"done": false, "reason": "refused"})
	}
	if run.rt.R.JoinRequests != nil {
		if err := run.rt.R.JoinRequests.Delete(ctx, ch.ID, acct.ExternalID); err != nil {
			run.rt.Log.Warn("forgetting a decided join request failed", "err", err)
		}
	}
	return ok(map[string]any{"done": true, "shadow": false})
}

// chatInvite gives an active user a one-time link into an accepted chat: the core makes the link and sends it to
// them privately in its own words, so the module never writes to a person (#328).
func (run *moduleRun) chatInvite(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	ch, u, acct, reason, err := run.admitTarget(ctx, "chat.invite", args)
	if err != nil {
		return nil, err
	}
	if reason == "" && u.Status != StatusActive {
		reason = "not_active"
	}
	if reason != "" {
		return ok(map[string]any{"sent": false, "reason": reason})
	}
	if run.test != nil {
		return ok(map[string]any{"sent": true, "shadow": run.mod.Shadow, "test": true})
	}
	if run.mod.Shadow {
		run.log("info", fmt.Sprintf("shadow mode: user %d would have been invited to %q", u.ID, ch.Title),
			map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"sent": false, "shadow": true})
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	a, err := run.admitter(ch)
	if err != nil {
		return nil, err
	}
	if mc, isMC := a.(ChatMembership); isMC {
		in, err := mc.IsMember(ctx, ch.ExternalID, acct.ExternalID)
		if err != nil {
			run.log("warn", fmt.Sprintf("could not check whether user %d is in %q: %v", u.ID, ch.Title, err),
				map[string]any{"chat": ch.ID, "user": u.ID})
		} else if in {
			return ok(map[string]any{"sent": false, "reason": "already_member"})
		}
	}
	if !run.rt.sendRate.take(run.mod.Code, run.rt.Now(), 1) {
		return nil, modrt.Refuse("limit", "at most %d messages an hour", moduleMsgPerHour)
	}
	name := run.mod.Code
	if len(name) > 32 {
		name = name[:32]
	}
	link, err := a.InviteLink(ctx, ch.ExternalID, name, run.rt.Now().Add(moduleInviteTTL))
	if err != nil {
		run.log("warn", fmt.Sprintf("no invite link to %q: %v (is the bot an admin there with the right to invite users?)", ch.Title, err),
			map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"sent": false, "reason": "refused"})
	}
	loc := u.Locale
	if loc == "" && run.rt.DefaultLocale != nil {
		loc = run.rt.DefaultLocale(ctx)
	}
	text := "You are invited to join «" + ch.Title + "». The button works for one person and for 7 days."
	button := "Join"
	if run.rt.I18n != nil {
		text = run.rt.I18n.T(loc, "bot.modules.invite.text", map[string]any{"Chat": ch.Title}, nil)
		button = run.rt.I18n.T(loc, "bot.modules.invite.button", nil, nil)
	}
	m := OutMessage{Text: text, Buttons: []LinkButton{{Text: button, URL: link}}}
	userID := u.ID
	if _, err := n.add(ctx, destination{acct.Type, Destination{ChatID: acct.ChatID}, userID}, m,
		ModuleOrigin(run.mod.Code), nil, &userID); err != nil {
		return nil, err
	}
	return ok(map[string]any{"sent": true, "shadow": false})
}

// chatRemove takes a person out of an accepted group without keeping them out (#394): they may come back by an
// invite link. Staff (people who hold a role) and the first administrator are never removed. Audited as
// module.member_removed.
func (run *moduleRun) chatRemove(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	ch, u, acct, reason, err := run.admitTarget(ctx, "chat.remove", args)
	if err != nil {
		return nil, err
	}
	if reason == "" && (u.HasRole() || u.Source == SourceBootstrap) {
		reason = "staff"
	}
	if reason != "" {
		return ok(map[string]any{"removed": false, "reason": reason})
	}
	if run.test != nil {
		return ok(map[string]any{"removed": true, "shadow": run.mod.Shadow, "test": true})
	}
	a, err := run.admitter(ch)
	if err != nil {
		return nil, err
	}
	rm, isRM := a.(ChatRemover)
	if !isRM {
		return nil, modrt.Refuse("unavailable", "this server cannot take people out of %s chats", ch.Messenger)
	}
	if mc, isMC := a.(ChatMembership); isMC {
		in, err := mc.IsMember(ctx, ch.ExternalID, acct.ExternalID)
		if err != nil {
			run.log("warn", fmt.Sprintf("could not check whether user %d is in %q: %v", u.ID, ch.Title, err),
				map[string]any{"chat": ch.ID, "user": u.ID})
		} else if !in {
			return ok(map[string]any{"removed": false, "reason": "not_member"})
		}
	}
	if run.mod.Shadow {
		run.log("info", fmt.Sprintf("shadow mode: user %d would have been removed from %q", u.ID, ch.Title),
			map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"removed": false, "shadow": true})
	}
	if err := rm.Kick(ctx, ch.ExternalID, acct.ExternalID); err != nil {
		run.log("warn", fmt.Sprintf("user %d was not removed from %q: %v (is the bot an admin there with the right to ban users?)",
			u.ID, ch.Title, err), map[string]any{"chat": ch.ID, "user": u.ID})
		return ok(map[string]any{"removed": false, "reason": "refused"})
	}
	if err := run.rt.R.Audit.Add(ctx, AuditEntry{At: run.rt.Now(), ActorService: run.mod.Code, Action: ActModuleMemberRemoved,
		Target: UserTarget(u.ID), Details: map[string]any{"module": run.mod.Code, "chat": ch.ID, "chatTitle": ch.Title}}); err != nil {
		return nil, err
	}
	return ok(map[string]any{"removed": true, "shadow": false})
}
