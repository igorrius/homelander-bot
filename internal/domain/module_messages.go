package domain

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Message guards: technical, not a quota of what a module may say.
const (
	moduleMsgMaxText    = 4000
	moduleMsgPerRun     = 10
	moduleMsgPerHour    = 120
	moduleMsgMaxRows    = 8
	moduleMsgMaxPerRow  = 4
	moduleMsgButtonText = 64
	// ModuleButtonPrefix starts the data of every button a module sends:
	// "mod:<code>:<its data>", at most 64 bytes in all (Telegram's limit).
	ModuleButtonPrefix = "mod:"
)

// ModuleOrigin is the outbox origin of what a module sends.
func ModuleOrigin(code string) string { return "module:" + code }

// moduleButton is a button a module asks for: a link or its own data.
type moduleButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
	Data string `json:"data"`
}

// moduleSendRate counts each module's messages in the current hour.
type moduleSendRate struct {
	mu    sync.Mutex
	hour  int64
	count map[string]int
}

func (s *moduleSendRate) take(code string, now time.Time, n int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := now.Unix() / 3600; h != s.hour || s.count == nil {
		s.hour, s.count = h, map[string]int{}
	}
	if s.count[code]+n > moduleMsgPerHour {
		return false
	}
	s.count[code] += n
	return true
}

// parseDestination reads "chat:<id>" or "chat:<id>:<topic>".
func parseDestination(d string) (chat, topic int64, ok bool) {
	if !settingDestRe.MatchString(d) {
		return 0, 0, false
	}
	parts := strings.Split(d, ":")
	chat, _ = strconv.ParseInt(parts[1], 10, 64)
	if len(parts) == 3 {
		topic, _ = strconv.ParseInt(parts[2], 10, 64)
	}
	return chat, topic, true
}

// destinations are the values of the module's destination settings: the
// only places msg.send may write to.
func (run *moduleRun) destinations() map[string]bool {
	norm, err := run.mod.Manifest.Settings.Normalize(run.mod.Settings)
	out := map[string]bool{}
	if err != nil {
		return out
	}
	var s map[string]json.RawMessage
	_ = json.Unmarshal(norm, &s)
	for _, f := range run.mod.Manifest.Settings.Fields {
		var v string
		if f.Type == SettingDestination && json.Unmarshal(s[f.Key], &v) == nil && v != "" {
			out[v] = true
		}
	}
	return out
}

func (run *moduleRun) buttons(raw [][]moduleButton) ([][]LinkButton, error) {
	if len(raw) > moduleMsgMaxRows {
		return nil, modrt.Refuse("invalid", "at most %d rows of buttons", moduleMsgMaxRows)
	}
	var out [][]LinkButton
	for _, row := range raw {
		if len(row) == 0 || len(row) > moduleMsgMaxPerRow {
			return nil, modrt.Refuse("invalid", "a row has 1 to %d buttons", moduleMsgMaxPerRow)
		}
		var r []LinkButton
		for _, b := range row {
			if t := strings.TrimSpace(b.Text); t == "" || utf8.RuneCountInString(t) > moduleMsgButtonText {
				return nil, modrt.Refuse("invalid", "a button needs a text of up to %d characters", moduleMsgButtonText)
			}
			switch {
			case b.URL != "" && b.Data == "":
				u, err := url.Parse(b.URL)
				if err != nil || u.Scheme != "https" || u.Host == "" {
					return nil, modrt.Refuse("invalid", "a button's url must be https://")
				}
				r = append(r, LinkButton{Text: b.Text, URL: b.URL})
			case b.Data != "" && b.URL == "":
				data := ModuleButtonPrefix + run.mod.Code + ":" + b.Data
				if len(data) > 64 {
					return nil, modrt.Refuse("invalid", "a button's data is at most %d bytes", 64-len(ModuleButtonPrefix)-len(run.mod.Code)-1)
				}
				if !run.mod.Manifest.Listens(ModuleEventButton) {
					return nil, modrt.Refuse("forbidden", "a button with data needs the %q event in the manifest", ModuleEventButton)
				}
				r = append(r, LinkButton{Text: b.Text, Data: data})
			default:
				return nil, modrt.Refuse("invalid", "a button has either url or data")
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// msgSend posts to a chat or forum topic an admin chose in the module's
// settings, through the outbox. In shadow mode it goes to every admin
// privately instead, saying where it would have gone.
func (run *moduleRun) msgSend(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Send {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module send messages (messages.send)")
	}
	var (
		dest, text string
		opts       struct {
			Buttons [][]moduleButton `json:"buttons"`
		}
	)
	if err := arg(args, 0, &dest); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &text); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &opts); err != nil {
		return nil, err
	}
	if !run.destinations()[dest] {
		return nil, modrt.Refuse("forbidden", "%q is not a destination an admin chose in the module's settings", dest)
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > moduleMsgMaxText {
		return nil, modrt.Refuse("invalid", "a message has 1 to %d characters", moduleMsgMaxText)
	}
	kb, err := run.buttons(opts.Buttons)
	if err != nil {
		return nil, err
	}
	if run.sent >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d messages per event", moduleMsgPerRun)
	}
	chat, topic, _ := parseDestination(dest)
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	title, err := n.placeOf(ctx, chat, topic)
	if errors.Is(err, ErrChatNotAccepted) || errors.Is(err, ErrNotFound) {
		return nil, modrt.Refuse("not_accepted", "the chat of %s is not accepted, muted or gone", dest)
	}
	if err != nil {
		return nil, err
	}
	run.sent++
	if run.test != nil {
		return ok(map[string]any{"queued": 1, "shadow": run.mod.Shadow, "test": true})
	}
	if !run.rt.sendRate.take(run.mod.Code, run.rt.Now(), 1) {
		return nil, modrt.Refuse("limit", "at most %d messages an hour", moduleMsgPerHour)
	}
	m := OutMessage{Text: text, Keyboard: kb}
	if !run.mod.Shadow {
		if _, err := n.SendToPlace(ctx, chat, topic, m, ModuleOrigin(run.mod.Code)); err != nil {
			return nil, err
		}
		return ok(map[string]any{"queued": 1, "shadow": false})
	}
	sent, err := run.rt.shadowSend(ctx, run.mod, title, m)
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"queued": sent, "shadow": true})
}

// shadowSend gives a module's message to every active admin privately,
// headed with the module and where it would have gone.
func (r *ModuleRuntime) shadowSend(ctx context.Context, mod InstalledModule, place string, m OutMessage) (int, error) {
	active, yes := StatusActive, true
	admins, _, err := r.R.Users.List(ctx, UserFilter{IsAdmin: &yes, Status: &active})
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, u := range admins {
		loc := u.Locale
		if loc == "" && r.DefaultLocale != nil {
			loc = r.DefaultLocale(ctx)
		}
		head := "[" + mod.Code + " → " + place + "]"
		if r.I18n != nil {
			name := r.I18n.Pick(mod.Manifest.Name[loc], mod.Manifest.Name["en"], mod.Manifest.Name["uk"], mod.Code)
			head = r.I18n.T(loc, "bot.modules.shadow", map[string]any{"Module": name, "Place": place}, nil)
		}
		out := m
		out.Text = head + "\n\n" + m.Text
		if utf8.RuneCountInString(out.Text) > 4096 {
			out.Text = string([]rune(out.Text)[:4095]) + "…"
		}
		ok, err := r.Notifier.SendToUser(ctx, u.ID, out, ModuleOrigin(mod.Code))
		if err != nil {
			return sent, err
		}
		if ok {
			sent++
		}
	}
	return sent, nil
}

// OnButton turns a press of a module's button into its button event: the
// data the module gave and who pressed (a Homelander user id, or null for
// someone not registered).
func (r *ModuleRuntime) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	rest, ok := strings.CutPrefix(data, ModuleButtonPrefix)
	code, own, found := strings.Cut(rest, ":")
	if !ok || !found {
		return ButtonReply{}, ErrNotFound
	}
	m, err := r.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return ButtonReply{}, err
	}
	if !m.Running() || !m.Manifest.Listens(ModuleEventButton) {
		return ButtonReply{}, ErrNotFound
	}
	var user any
	if c, err := r.R.Channels.GetByExternal(ctx, messenger, fromExternalID); err == nil {
		user = c.UserID
	} else if !errors.Is(err, ErrNotFound) {
		return ButtonReply{}, err
	}
	err = r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		return r.enqueue(ctx, code, ModuleEventButton, map[string]any{"data": own, "user": user}, 0)
	})
	if err != nil {
		return ButtonReply{}, err
	}
	toast := "✓"
	if r.I18n != nil && r.DefaultLocale != nil {
		toast = r.I18n.T(r.DefaultLocale(ctx), "bot.modules.pressed", nil, nil)
	}
	return ButtonReply{Toast: toast, Keep: true}, nil
}
