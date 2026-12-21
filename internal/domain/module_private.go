package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Private messages from modules (#312): to the residents of a premise (msg.send_premise), where the core finds the
// people and the module never learns who, how many or whether anyone lives there beyond "someone got it"; and to
// the person who pressed the module's button (msg.reply), whom the core keeps beside the event. Manifest
// "messages": {"private": true}. They are the community's notices to its members, as the messages labels bring to
// people, so they need no consent of their own.

// Guards of private messages: higher than msg.send's, since a personal mailing writes to many flats in one go.
const (
	moduleMsgPremisePerRun  = 200
	moduleMsgPremisePerHour = 1000
	// moduleShadowPerRun is how many private messages of one run shadow mode shows the admins; the rest are logged.
	moduleShadowPerRun = 10
)

// ActModulePremiseMessage is a module writing to the residents of a premise: module → premise, never → person.
const ActModulePremiseMessage = "module.premise_message"

// modulePrivateRate counts each module's private messages in the current hour.
type modulePrivateRate struct {
	mu    sync.Mutex
	hour  int64
	count map[string]int
}

func (s *modulePrivateRate) take(code string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := now.Unix() / 3600; h != s.hour || s.count == nil {
		s.hour, s.count = h, map[string]int{}
	}
	if s.count[code] >= moduleMsgPremisePerHour {
		return false
	}
	s.count[code]++
	return true
}

// buttonEventPrivate is what a queued button event keeps for the core alone: whom msg.reply writes to.
type buttonEventPrivate struct {
	Messenger string `json:"messenger"`
	ChatID    string `json:"chat"`
}

// privateOpts are the options of msg.send_premise and msg.reply.
type privateOpts struct {
	Buttons [][]moduleButton `json:"buttons"`
	// Statuses limits msg.send_premise to people with a residency of these status codes there ("owner").
	Statuses []string `json:"statuses"`
	// Silent sends it without a notification.
	Silent bool `json:"silent"`
	// Files are files of the module the message carries (#499).
	Files []int64 `json:"files"`
}

func (run *moduleRun) privateAllowed() error {
	if !run.mod.Manifest.Messages.Private {
		return modrt.Refuse("forbidden", "the manifest does not let the module write to people privately (messages.private)")
	}
	return nil
}

// privateText reads (text, opts?) at args[i], args[i+1] and checks them.
func (run *moduleRun) privateText(args []json.RawMessage, i int) (string, privateOpts, [][]LinkButton, error) {
	var (
		text string
		opts privateOpts
	)
	if err := arg(args, i, &text); err != nil {
		return "", opts, nil, err
	}
	if err := arg(args, i+1, &opts); err != nil {
		return "", opts, nil, err
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > moduleMsgMaxText {
		return "", opts, nil, modrt.Refuse("invalid", "a message has 1 to %d characters", moduleMsgMaxText)
	}
	kb, err := run.buttons(opts.Buttons)
	return text, opts, kb, err
}

// premiseRecipients are the active residents of a premise, with a status among codes when given, who use the bot.
func (r *ModuleRuntime) premiseRecipients(ctx context.Context, premiseID int64, codes []string) ([]int64, error) {
	res, err := r.R.Premises.Residents(ctx, premiseID)
	if err != nil {
		return nil, err
	}
	rs := make([]Residency, 0, len(res))
	active := map[int64]bool{}
	for _, x := range res {
		if x.User.Status == StatusActive {
			active[x.User.ID] = true
			rs = append(rs, x.Residency)
		}
	}
	if len(codes) > 0 {
		if rs, err = WithProxyRights(ctx, r.R, r.Now(), rs); err != nil {
			return nil, err
		}
	}
	statusCode := map[int64]string{}
	var out []int64
	for _, x := range rs {
		if slices.Contains(out, x.UserID) {
			continue
		}
		if len(codes) > 0 {
			match := false
			for _, id := range []int64{x.StatusID, x.ProxyStatusID} {
				if id == 0 {
					continue
				}
				c, seen := statusCode[id]
				if !seen {
					s, err := r.R.Statuses.Get(ctx, id)
					if err != nil && !errors.Is(err, ErrNotFound) {
						return nil, err
					}
					c, statusCode[id] = s.Code, s.Code
				}
				match = match || slices.Contains(codes, c)
			}
			if !match {
				continue
			}
		}
		chans, err := r.R.Channels.ListByUser(ctx, x.UserID)
		if err != nil {
			return nil, err
		}
		if len(chans) > 0 {
			out = append(out, x.UserID)
		}
	}
	return out, nil
}

// msgSendPremise is msg.send_premise(premise, text, {buttons?, statuses?}): a private message to the active
// residents of a premise who use the bot. Returns {queued, shadow, ref}: queued is whether anyone gets it; never who
// or how many. In shadow mode the admins (or the shadow labels) see the first messages of a run, saying which premise
// they would have gone to; the rest are only logged.
func (run *moduleRun) msgSendPremise(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.privateAllowed(); err != nil {
		return nil, err
	}
	var premiseID int64
	if err := arg(args, 0, &premiseID); err != nil {
		return nil, err
	}
	if premiseID <= 0 {
		return nil, modrt.Refuse("invalid", "msg.send_premise takes a premise id")
	}
	text, opts, kb, err := run.privateText(args, 1)
	if err != nil {
		return nil, err
	}
	files, err := run.messageFiles(ctx, opts.Files)
	if err != nil {
		return nil, err
	}
	for _, c := range opts.Statuses {
		if strings.TrimSpace(c) == "" {
			return nil, modrt.Refuse("invalid", "statuses are residency status codes, such as owner")
		}
	}
	p, err := run.rt.R.Premises.Get(ctx, premiseID)
	if errors.Is(err, ErrNotFound) {
		return nil, modrt.Refuse("not_found", "premise %d does not exist", premiseID)
	}
	if err != nil {
		return nil, err
	}
	if run.private >= moduleMsgPremisePerRun {
		return nil, modrt.Refuse("limit", "at most %d private messages per event", moduleMsgPremisePerRun)
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	users, err := run.rt.premiseRecipients(ctx, premiseID, opts.Statuses)
	if err != nil {
		return nil, err
	}
	loc := ""
	if run.rt.DefaultLocale != nil {
		loc = run.rt.DefaultLocale(ctx)
	}
	place, err := run.premisePlace(ctx, p, loc)
	if err != nil {
		return nil, err
	}
	run.private++
	if len(users) == 0 {
		run.log("info", fmt.Sprintf("nobody in %s gets messages from the bot: nothing sent", place), map[string]any{"premise": premiseID})
	}
	if run.test != nil {
		run.test.refs++
		return ok(map[string]any{"queued": len(users) > 0, "shadow": run.mod.Shadow, "test": true, "ref": fmt.Sprintf("test.%d", run.test.refs)})
	}
	if len(users) > 0 && !run.rt.privateRate.take(run.mod.Code, run.rt.Now()) {
		return nil, modrt.Refuse("limit", "at most %d private messages an hour", moduleMsgPremisePerHour)
	}
	if err := run.rt.R.Audit.Add(ctx, AuditEntry{At: run.rt.Now(), ActorService: run.mod.Code, Action: ActModulePremiseMessage,
		Target:  "premise:" + strconv.FormatInt(premiseID, 10),
		Details: map[string]any{"module": run.mod.Code, "statuses": opts.Statuses, "reached": len(users) > 0, "shadow": run.mod.Shadow}}); err != nil {
		return nil, err
	}
	m := OutMessage{Text: text, Keyboard: kb, Silent: opts.Silent}
	if len(users) == 0 {
		return ok(map[string]any{"queued": false, "shadow": run.mod.Shadow, "ref": ""})
	}
	if run.mod.Shadow {
		m.Text += filesNote(files)
		ids, err := run.shadowPrivate(ctx, "bot.modules.shadowPremise", place, m)
		if err != nil {
			return nil, err
		}
		return ok(map[string]any{"queued": len(users) > 0, "shadow": true, "ref": msgRef(ids)})
	}
	var ids []int64
	for _, u := range users {
		sent, err := run.sendWithFiles(ctx, u, m, files)
		if err != nil {
			return nil, err
		}
		ids = append(ids, sent...)
	}
	return ok(map[string]any{"queued": len(ids) > 0, "shadow": false, "ref": msgRef(ids)})
}

// premisePlace names a premise for logs and admins: "Apt 45, 1".
func (run *moduleRun) premisePlace(ctx context.Context, p Premise, loc string) (string, error) {
	house, err := houseName(ctx, run.rt.R, run.rt.I18n, loc, p.HouseID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	label := PremiseLabel(run.rt.I18n, loc, p.Type, p.Number)
	if house == "" {
		return label, nil
	}
	return label + ", " + house, nil
}

// msgReply is msg.reply(text, {buttons?}): a private message to the person who pressed the module's button, in a
// button event. The core knows who that is; the module does not need to. Returns {queued, shadow, ref}.
func (run *moduleRun) msgReply(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.privateAllowed(); err != nil {
		return nil, err
	}
	if run.ev.Kind != ModuleEventButton {
		return nil, modrt.Refuse("invalid", "msg.reply answers a button event only")
	}
	text, opts, kb, err := run.privateText(args, 0)
	if err != nil {
		return nil, err
	}
	files, err := run.messageFiles(ctx, opts.Files)
	if err != nil {
		return nil, err
	}
	if run.sent >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d messages per event", moduleMsgPerRun)
	}
	var to buttonEventPrivate
	if len(run.ev.Private) > 0 {
		if err := json.Unmarshal(run.ev.Private, &to); err != nil {
			return nil, err
		}
	}
	run.sent++
	if run.test != nil {
		run.test.refs++
		return ok(map[string]any{"queued": true, "shadow": run.mod.Shadow, "test": true, "ref": fmt.Sprintf("test.%d", run.test.refs)})
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	if to.ChatID == "" {
		run.log("warn", "the press this event came from is not known any more: the reply goes nowhere", nil)
		return ok(map[string]any{"queued": false, "shadow": run.mod.Shadow, "ref": ""})
	}
	if !run.rt.sendRate.take(run.mod.Code, run.rt.Now(), 1) {
		return nil, modrt.Refuse("limit", "at most %d messages an hour", moduleMsgPerHour)
	}
	m := OutMessage{Text: text, Keyboard: kb, Silent: opts.Silent}
	if run.mod.Shadow {
		m.Text += filesNote(files)
		ids, err := run.shadowPrivate(ctx, "bot.modules.shadowReply", "", m)
		if err != nil {
			return nil, err
		}
		return ok(map[string]any{"queued": false, "shadow": true, "ref": msgRef(ids)})
	}
	var ids []int64
	for _, part := range withFiles(m, files) {
		id, err := n.SendPrivate(ctx, to.Messenger, to.ChatID, part, ModuleOrigin(run.mod.Code))
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ok(map[string]any{"queued": true, "shadow": false, "ref": msgRef(ids)})
}

// shadowPrivate shows the shadow recipients a private message the module would have sent, for the first ones of a
// run; later ones are only logged, so a mailing to every flat does not flood the admins. The message was meant for
// residents, not staff: each reader sees the phones in it as they may (MaskPhonesInText, spec §5.4).
func (run *moduleRun) shadowPrivate(ctx context.Context, key, place string, m OutMessage) ([]int64, error) {
	run.shadowed++
	if run.shadowed > moduleShadowPerRun {
		run.log("info", "shadow mode: a private message would have gone to "+orText(place, "the person who pressed"),
			map[string]any{"text": MaskPhonesInText(nil, m.Text)})
		return nil, nil
	}
	return run.shadowSendFor(ctx, key, place, func(reader *User) OutMessage {
		out := m
		out.Text = MaskPhonesInText(reader, m.Text)
		return out
	})
}

func orText(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
