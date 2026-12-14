package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// MemberTagMaxLen is the longest member tag Telegram takes.
const MemberTagMaxLen = 16

// tagOpts are the options of msg.tag_members and msg.tag_user (#336).
type tagOpts struct {
	// Update also replaces a tag this module set before when the tag it gives
	// now differs (the person's premise changed). A tag anyone else set is
	// never changed.
	Update bool `json:"update"`
	// Pick chooses the premise of a person with several: "first" (default,
	// the one added first) or "status" (by the order of residency statuses,
	// then the one added first).
	Pick string `json:"pick"`
}

// tagArgs reads (chat, x, templates, opts?) of msg.tag_members and msg.tag_user; x goes to second.
func tagArgs(call string, args []json.RawMessage, second any) (int64, map[string]string, tagOpts, error) {
	var (
		chat      int64
		templates map[string]string
		opts      tagOpts
	)
	if err := arg(args, 0, &chat); err != nil {
		return 0, nil, opts, err
	}
	if err := arg(args, 1, second); err != nil {
		return 0, nil, opts, err
	}
	if err := arg(args, 2, &templates); err != nil {
		return 0, nil, opts, err
	}
	if len(args) > 3 && string(args[3]) != "null" {
		if err := arg(args, 3, &opts); err != nil {
			return 0, nil, opts, err
		}
	}
	if opts.Pick != "" && opts.Pick != "first" && opts.Pick != "status" {
		return 0, nil, opts, modrt.Refuse("invalid", "%s: pick is \"first\" or \"status\"", call)
	}
	if len(templates) == 0 {
		return 0, nil, opts, modrt.Refuse("invalid", "%s needs templates by residency status code", call)
	}
	return chat, templates, opts, nil
}

// tagChat is the accepted group chat a member tag goes to.
func (run *moduleRun) tagChat(ctx context.Context, chat int64) (Chat, error) {
	ch, err := run.rt.R.Chats.Get(ctx, chat)
	if errors.Is(err, ErrNotFound) {
		return Chat{}, modrt.Refuse("not_accepted", "chat %d is not accepted or gone", chat)
	}
	if err != nil {
		return Chat{}, err
	}
	if ch.State != ChatAccepted || ch.Kind == ChatKindChannel {
		return Chat{}, modrt.Refuse("not_accepted", "chat %d is not an accepted group", chat)
	}
	return ch, nil
}

// msgTagMembers sets a member tag for the author of the group message being
// handled or, for a join notice, for the people who joined (#329). The module
// gives a template per residency status code; the core finds the person, picks
// their residency and renders the tag, so the module still never learns who
// anyone is. A tag someone else set is never changed: a member who has one is
// skipped, and the outbox checks again right before setting it; with update,
// a tag this module set before is replaced when it differs (#336). Nothing is
// set in shadow mode: the shadow recipients are told what would have been.
func (run *moduleRun) msgTagMembers(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Tag {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module tag members (messages.tag)")
	}
	var message string
	chat, templates, opts, err := tagArgs("msg.tag_members", args, &message)
	if err != nil {
		return nil, err
	}
	if run.ev.Kind != ModuleEventGroupMessage {
		return nil, modrt.Refuse("invalid", "msg.tag_members works only while handling group.message")
	}
	var ev struct {
		Chat    int64  `json:"chat"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(run.ev.Payload, &ev); err != nil || ev.Chat != chat || ev.Message != message {
		return nil, modrt.Refuse("invalid", "msg.tag_members takes the chat and message of the group.message being handled")
	}
	if run.test != nil {
		run.log("info", "in a test nobody is tagged: a test event has no author", map[string]any{"chat": chat, "message": message})
		return ok(map[string]any{"tagged": 0, "shadow": run.mod.Shadow, "test": true})
	}
	if len(run.ev.Private) == 0 {
		return ok(map[string]any{"tagged": 0, "shadow": run.mod.Shadow})
	}
	var who groupEventPrivate
	if err := json.Unmarshal(run.ev.Private, &who); err != nil {
		return nil, err
	}
	ch, err := run.tagChat(ctx, chat)
	if err != nil {
		return nil, err
	}
	if ch.Messenger != who.Messenger {
		return nil, modrt.Refuse("not_accepted", "chat %d is not an accepted group", chat)
	}
	t, err := run.newTagger(ctx)
	if err != nil {
		return nil, err
	}
	tagged := 0
	for _, m := range who.Members {
		if m.TagKnown && m.Tag != "" && !opts.Update {
			run.log("debug", "the member already has a tag: left as it is", nil)
			continue
		}
		p, why, err := t.tagFor(ctx, who.Messenger, m.ExternalID, templates, opts.Pick)
		if err != nil {
			return nil, err
		}
		if why != "" {
			run.log("info", "no tag set: "+why, nil)
			continue
		}
		var current *string
		if m.TagKnown {
			current = &m.Tag
		}
		done, err := run.giveTag(ctx, ch, p, m, current, opts)
		if err != nil {
			return nil, err
		}
		if done {
			tagged++
		}
	}
	return ok(map[string]any{"tagged": tagged, "shadow": run.mod.Shadow})
}

// msgTagUser sets the member tag of a Homelander user in an accepted group,
// in any event (#336): after bus:user.premises_changed, say, with update, to
// follow the person's new premise. The rules are those of msg.tag_members.
// Returns {tagged, shadow, reason?}; reason is no_account, not_active or
// no_tag (no premise, no template for the person's status, a bad tag: the log
// says which).
func (run *moduleRun) msgTagUser(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Tag {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module tag members (messages.tag)")
	}
	var userID int64
	chat, templates, opts, err := tagArgs("msg.tag_user", args, &userID)
	if err != nil {
		return nil, err
	}
	if chat <= 0 || userID <= 0 {
		return nil, modrt.Refuse("invalid", "msg.tag_user takes a chat id and a Homelander user id")
	}
	ch, err := run.tagChat(ctx, chat)
	if err != nil {
		return nil, err
	}
	u, err := run.rt.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, modrt.Refuse("not_found", "user %d does not exist", userID)
	}
	if err != nil {
		return nil, err
	}
	if u.Status != StatusActive {
		return ok(map[string]any{"tagged": 0, "reason": "not_active"})
	}
	chans, err := run.rt.R.Channels.ListByUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(chans, func(c Channel) bool { return c.Type == ch.Messenger })
	if idx < 0 {
		return ok(map[string]any{"tagged": 0, "reason": "no_account"})
	}
	t, err := run.newTagger(ctx)
	if err != nil {
		return nil, err
	}
	p, why, err := t.tagFor(ctx, ch.Messenger, chans[idx].ExternalID, templates, opts.Pick)
	if err != nil {
		return nil, err
	}
	if why != "" {
		run.log("info", fmt.Sprintf("no tag for user %d: %s", u.ID, why), map[string]any{"user": u.ID})
		return ok(map[string]any{"tagged": 0, "reason": "no_tag"})
	}
	if run.test != nil {
		return ok(map[string]any{"tagged": 1, "shadow": run.mod.Shadow, "test": true})
	}
	done, err := run.giveTag(ctx, ch, p, groupEventWho{ExternalID: chans[idx].ExternalID, Username: chans[idx].Username}, nil, opts)
	if err != nil {
		return nil, err
	}
	tagged := 0
	if done {
		tagged = 1
	}
	return ok(map[string]any{"tagged": tagged, "shadow": run.mod.Shadow})
}

// giveTag queues the tag p for member m of ch, or in shadow mode tells what
// would have been. current is the member's tag when known. Without update a
// member with a tag is left as is; with update, a tag this module set before
// may be replaced. The tag is recorded as this module's. False when nothing
// was needed.
func (run *moduleRun) giveTag(ctx context.Context, ch Chat, p tagPick, m groupEventWho, current *string, opts tagOpts) (bool, error) {
	if run.tagged >= moduleMsgPerRun {
		return false, modrt.Refuse("limit", "at most %d members tagged per event", moduleMsgPerRun)
	}
	repo := run.rt.R.InstalledModules
	prev, err := repo.MemberTag(ctx, run.mod.Code, ch.ID, p.user)
	if errors.Is(err, ErrNotFound) {
		prev = ""
	} else if err != nil {
		return false, err
	}
	replace := ""
	if opts.Update && prev != "" && prev != p.tag {
		replace = prev
	}
	if current != nil {
		switch {
		case *current == p.tag:
			run.log("debug", "the member has this tag already", nil)
			return false, nil
		case *current != "" && (replace == "" || *current != replace):
			run.log("debug", "the member has a tag this module did not set: left as it is", nil)
			return false, nil
		}
	} else if prev == p.tag && opts.Update {
		run.log("debug", "the member's tag has not changed", nil)
		return false, nil
	}
	run.tagged++
	if run.mod.Shadow {
		return true, run.shadowTag(ctx, ch, p.name, m, p.tag)
	}
	n := run.rt.Notifier
	if n == nil {
		return false, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	if _, err := n.add(ctx, destination{ch.Messenger, Destination{ChatID: ch.ExternalID}, 0},
		OutMessage{TagMember: m.ExternalID, Tag: p.tag, TagReplace: replace}, ModuleOrigin(run.mod.Code), nil, nil); err != nil {
		return false, err
	}
	return true, repo.SetMemberTag(ctx, run.mod.Code, ch.ID, p.user, p.tag, run.rt.Now())
}

// shadowTag tells the shadow recipients what tag a member would have got.
func (run *moduleRun) shadowTag(ctx context.Context, ch Chat, name string, m groupEventWho, tag string) error {
	r := run.rt
	if r.Notifier == nil {
		run.log("info", "shadow mode: a member would have been tagged", map[string]any{"chat": ch.ID})
		return nil
	}
	if name == "" {
		name = m.Name
	}
	loc := ""
	if r.DefaultLocale != nil {
		loc = r.DefaultLocale(ctx)
	}
	render := func(who string) OutMessage {
		text := fmt.Sprintf("🏷 %q → %s", tag, who)
		if r.I18n != nil {
			text = r.I18n.T(loc, "bot.modules.shadowTag", map[string]any{"Tag": tag, "Name": who}, nil)
		}
		return OutMessage{Text: text}
	}
	// The member's @username is a personal contact (spec §5.4): only a person with people.contacts reads it; a chat
	// or topic carrying a shadow label never does.
	plain, withUsername := render(name), render(name)
	if m.Username != "" {
		withUsername = render(strings.TrimSpace(name + " @" + m.Username))
	}
	_, err := run.shadowSendFor(ctx, "bot.modules.shadow", ch.Title, func(reader *User) OutMessage {
		if reader != nil && reader.Can(PermPeopleContacts) {
			return withUsername
		}
		return plain
	})
	return err
}

// tagger renders member tags; it reads the statuses and houses once a run.
type tagger struct {
	run      *moduleRun
	statuses map[int64]ResidencyStatus
	houses   map[int64]string
	locale   string
}

func (run *moduleRun) newTagger(ctx context.Context) (*tagger, error) {
	t := &tagger{run: run, statuses: map[int64]ResidencyStatus{}, houses: map[int64]string{}}
	sts, err := run.rt.R.Statuses.List(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, s := range sts {
		t.statuses[s.ID] = s
	}
	if run.rt.DefaultLocale != nil {
		t.locale = run.rt.DefaultLocale(ctx)
	}
	return t, nil
}

// tagPick is a person's tag: who (user id, name) and the tag.
type tagPick struct {
	user      int64
	name, tag string
}

// tagFor is the tag for a messenger account: the person and their tag, or
// why there is none (in words for the module's log, never who it is). pick
// chooses the premise of a person with several (see tagOpts.Pick).
func (t *tagger) tagFor(ctx context.Context, messenger, externalID string, templates map[string]string, pickBy string) (tagPick, string, error) {
	r := t.run.rt.R
	acc, err := r.Channels.GetByExternal(ctx, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return tagPick{}, "the member is not a registered resident", nil
	} else if err != nil {
		return tagPick{}, "", err
	}
	u, err := r.Users.Get(ctx, acc.UserID)
	if errors.Is(err, ErrNotFound) {
		return tagPick{}, "the member is not a registered resident", nil
	} else if err != nil {
		return tagPick{}, "", err
	}
	if u.Status != StatusActive {
		return tagPick{}, "the member's registration is not approved", nil
	}
	res, err := r.Residencies.ListByUser(ctx, u.ID)
	if err != nil {
		return tagPick{}, "", err
	}
	type pick struct {
		res Residency
		st  ResidencyStatus
		tpl string
	}
	var picks []pick
	statuses := map[string]bool{}
	for _, x := range res {
		st, found := t.statuses[x.StatusID]
		if !found {
			continue
		}
		statuses[st.Code] = true
		if tpl := strings.TrimSpace(templates[st.Code]); tpl != "" {
			picks = append(picks, pick{x, st, tpl})
		}
	}
	if len(res) == 0 {
		return tagPick{}, "the member has no premise", nil
	}
	if len(picks) == 0 {
		return tagPick{}, "no template for the member's residency status (" + strings.Join(slices.Sorted(maps.Keys(statuses)), ", ") + ")", nil
	}
	slices.SortFunc(picks, func(a, b pick) int {
		if pickBy == "status" {
			if c := cmp.Or(cmp.Compare(a.st.SortOrder, b.st.SortOrder), cmp.Compare(a.st.ID, b.st.ID)); c != 0 {
				return c
			}
		}
		return cmp.Or(a.res.CreatedAt.Compare(b.res.CreatedAt), cmp.Compare(a.res.ID, b.res.ID))
	})
	p := picks[0]
	house, err := t.house(ctx, p.res.HouseID)
	if err != nil {
		return tagPick{}, "", err
	}
	entrance := ""
	if p.res.EntranceNumber > 0 {
		entrance = strconv.Itoa(p.res.EntranceNumber)
	}
	tag := RenderMemberTag(p.tpl, map[string]string{"entrance": entrance, "premise": p.res.Number,
		"status": localizedPick(p.st.Names, t.locale), "house": house})
	switch {
	case tag == "":
		return tagPick{}, "the template for " + p.st.Code + " gives an empty tag", nil
	case utf8.RuneCountInString(tag) > MemberTagMaxLen:
		return tagPick{}, fmt.Sprintf("the tag from the template for %s is %d characters long, Telegram takes at most %d",
			p.st.Code, utf8.RuneCountInString(tag), MemberTagMaxLen), nil
	case hasEmoji(tag):
		return tagPick{}, "the tag from the template for " + p.st.Code + " has emoji, which Telegram does not take", nil
	}
	return tagPick{user: u.ID, name: strings.TrimSpace(u.FirstName + " " + u.LastName), tag: tag}, "", nil
}

func (t *tagger) house(ctx context.Context, id int64) (string, error) {
	if id == 0 {
		return "", nil
	}
	if n, found := t.houses[id]; found {
		return n, nil
	}
	h, err := t.run.rt.R.Houses.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	t.houses[id] = h.Name
	return h.Name, nil
}

// RenderMemberTag fills {{entrance}}, {{premise}}, {{status}} and {{house}}
// (spaces inside the braces allowed) and squeezes the spaces an empty value
// leaves.
func RenderMemberTag(tpl string, vars map[string]string) string {
	var b strings.Builder
	for {
		i := strings.Index(tpl, "{{")
		if i < 0 {
			b.WriteString(tpl)
			break
		}
		j := strings.Index(tpl[i:], "}}")
		if j < 0 {
			b.WriteString(tpl)
			break
		}
		b.WriteString(tpl[:i])
		key := strings.TrimSpace(tpl[i+2 : i+j])
		if v, found := vars[key]; found {
			b.WriteString(v)
		} else {
			b.WriteString(tpl[i : i+j+2])
		}
		tpl = tpl[i+j+2:]
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// hasEmoji tells whether s has a character Telegram counts as emoji in a tag.
func hasEmoji(s string) bool {
	for _, c := range s {
		if c >= 0x1F000 || (c >= 0x2600 && c <= 0x27BF) || c == 0xFE0F || c == 0x200D || unicode.Is(unicode.So, c) {
			return true
		}
	}
	return false
}

// localizedPick is the text in lang, else English, else any.
func localizedPick(t LocalizedText, lang string) string {
	return moduleName(t, lang, "")
}
