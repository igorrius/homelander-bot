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

// msgTagMembers sets a member tag for the author of the group message being
// handled or, for a join notice, for the people who joined (#329). The module
// gives a template per residency status code; the core finds the person, picks
// their residency and renders the tag, so the module still never learns who
// anyone is. An existing tag is never changed: a member who has one is
// skipped, and the outbox checks again right before setting it. Nothing is set
// in shadow mode: the shadow recipients are told what would have been.
func (run *moduleRun) msgTagMembers(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Tag {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module tag members (messages.tag)")
	}
	var (
		chat      int64
		message   string
		templates map[string]string
	)
	if err := arg(args, 0, &chat); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &message); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &templates); err != nil {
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
	if len(templates) == 0 {
		return nil, modrt.Refuse("invalid", "msg.tag_members needs templates by residency status code")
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
	ch, err := run.rt.R.Chats.Get(ctx, chat)
	if errors.Is(err, ErrNotFound) {
		return nil, modrt.Refuse("not_accepted", "chat %d is not accepted or gone", chat)
	}
	if err != nil {
		return nil, err
	}
	if ch.State != ChatAccepted || ch.Kind == ChatKindChannel || ch.Messenger != who.Messenger {
		return nil, modrt.Refuse("not_accepted", "chat %d is not an accepted group", chat)
	}
	t, err := run.newTagger(ctx)
	if err != nil {
		return nil, err
	}
	tagged := 0
	for _, m := range who.Members {
		if run.tagged >= moduleMsgPerRun {
			return nil, modrt.Refuse("limit", "at most %d members tagged per event", moduleMsgPerRun)
		}
		if m.TagKnown && m.Tag != "" {
			run.log("debug", "the member already has a tag: left as it is", nil)
			continue
		}
		name, tag, why, err := t.tagFor(ctx, who.Messenger, m.ExternalID, templates)
		if err != nil {
			return nil, err
		}
		if why != "" {
			run.log("info", "no tag set: "+why, nil)
			continue
		}
		run.tagged++
		tagged++
		if run.mod.Shadow {
			if err := run.shadowTag(ctx, ch, name, m, tag); err != nil {
				return nil, err
			}
			continue
		}
		n := run.rt.Notifier
		if n == nil {
			return nil, modrt.Refuse("unavailable", "messages are not available on this server")
		}
		if _, err := n.add(ctx, destination{ch.Messenger, Destination{ChatID: ch.ExternalID}, 0},
			OutMessage{TagMember: m.ExternalID, Tag: tag}, ModuleOrigin(run.mod.Code), nil, nil); err != nil {
			return nil, err
		}
	}
	return ok(map[string]any{"tagged": tagged, "shadow": run.mod.Shadow})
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
	if m.Username != "" {
		name = strings.TrimSpace(name + " @" + m.Username)
	}
	loc := ""
	if r.DefaultLocale != nil {
		loc = r.DefaultLocale(ctx)
	}
	text := fmt.Sprintf("🏷 %q → %s", tag, name)
	if r.I18n != nil {
		text = r.I18n.T(loc, "bot.modules.shadowTag", map[string]any{"Tag": tag, "Name": name}, nil)
	}
	_, err := run.shadowSend(ctx, ch.Title, false, OutMessage{Text: text})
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

// tagFor is the tag for a messenger account: the person's name and their tag,
// or why there is none (in words for the module's log, never who it is).
func (t *tagger) tagFor(ctx context.Context, messenger, externalID string, templates map[string]string) (name, tag, why string, err error) {
	r := t.run.rt.R
	acc, err := r.Channels.GetByExternal(ctx, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return "", "", "the member is not a registered resident", nil
	} else if err != nil {
		return "", "", "", err
	}
	u, err := r.Users.Get(ctx, acc.UserID)
	if errors.Is(err, ErrNotFound) {
		return "", "", "the member is not a registered resident", nil
	} else if err != nil {
		return "", "", "", err
	}
	if u.Status != StatusActive {
		return "", "", "the member's registration is not approved", nil
	}
	res, err := r.Residencies.ListByUser(ctx, u.ID)
	if err != nil {
		return "", "", "", err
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
		return "", "", "the member has no premise", nil
	}
	if len(picks) == 0 {
		return "", "", "no template for the member's residency status (" + strings.Join(slices.Sorted(maps.Keys(statuses)), ", ") + ")", nil
	}
	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(cmp.Compare(a.st.SortOrder, b.st.SortOrder), cmp.Compare(a.st.ID, b.st.ID), cmp.Compare(a.res.ID, b.res.ID))
	})
	p := picks[0]
	house, err := t.house(ctx, p.res.HouseID)
	if err != nil {
		return "", "", "", err
	}
	entrance := ""
	if p.res.EntranceNumber > 0 {
		entrance = strconv.Itoa(p.res.EntranceNumber)
	}
	tag = RenderMemberTag(p.tpl, map[string]string{"entrance": entrance, "premise": p.res.Number,
		"status": localizedPick(p.st.Names, t.locale), "house": house})
	switch {
	case tag == "":
		return "", "", "the template for " + p.st.Code + " gives an empty tag", nil
	case utf8.RuneCountInString(tag) > MemberTagMaxLen:
		return "", "", fmt.Sprintf("the tag from the template for %s is %d characters long, Telegram takes at most %d",
			p.st.Code, utf8.RuneCountInString(tag), MemberTagMaxLen), nil
	case hasEmoji(tag):
		return "", "", "the tag from the template for " + p.st.Code + " has emoji, which Telegram does not take", nil
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName), tag, "", nil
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
