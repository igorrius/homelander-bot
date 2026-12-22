package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/storage"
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

// msgIDRe is a messenger's message id.
var msgIDRe = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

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

// settingValues are the module's settings by key, checked and with defaults; none when they do not fit its schema.
func (m InstalledModule) settingValues() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if norm, err := m.Manifest.Settings.Normalize(m.Settings); err == nil {
		_ = json.Unmarshal(norm, &out)
	}
	return out
}

// mayPost says whether dest is a place an admin chose in the module's settings: the value of a destination setting, or
// one of a destinations setting, where a chosen chat stands for its topics too. msg.send writes nowhere else.
func (run *moduleRun) mayPost(dest string) bool {
	chat, topic, valid := parseDestination(dest)
	if !valid {
		return false
	}
	s := run.mod.settingValues()
	for _, f := range run.mod.Manifest.Settings.Fields {
		var v string
		if f.Type == SettingDestination && json.Unmarshal(s[f.Key], &v) == nil && v == dest {
			return true
		}
		if f.Type == SettingDestinations && inPlaces(s[f.Key], chat, topic) {
			return true
		}
	}
	return false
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
// settings (a destination setting), or to every accepted chat and topic
// carrying a label an admin chose (a label setting), through the outbox. In
// shadow mode it goes instead to the module's shadow labels, or to every admin
// privately when it has none, saying where it would have gone. It returns a ref msg.delete takes back.
func (run *moduleRun) msgSend(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Send {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module send messages (messages.send)")
	}
	var (
		text string
		opts struct {
			Buttons [][]moduleButton `json:"buttons"`
			Silent  bool             `json:"silent"`
			Pin     bool             `json:"pin"`
			Files   []int64          `json:"files"`
			ReplyTo string           `json:"reply_to"`
		}
	)
	if err := arg(args, 1, &text); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &opts); err != nil {
		return nil, err
	}
	dest, labels, err := run.msgTarget(args)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > moduleMsgMaxText {
		return nil, modrt.Refuse("invalid", "a message has 1 to %d characters", moduleMsgMaxText)
	}
	if opts.ReplyTo != "" && (labels != nil || !msgIDRe.MatchString(opts.ReplyTo)) {
		return nil, modrt.Refuse("invalid", "reply_to is the id of a message in the chat the message goes to, not with labels")
	}
	kb, err := run.buttons(opts.Buttons)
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
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	var (
		title       string
		chat, topic int64
		places      []ChatPlace
	)
	if labels != nil {
		// Every accepted chat and topic carrying the labels, and the people
		// an admin gave them (the module never learns who they are).
		if places, err = n.LabelPlaces(ctx, labels); err != nil {
			return nil, err
		}
		var titles []string
		people := 0
		for _, p := range places {
			if p.User != 0 {
				people++
			} else {
				titles = append(titles, p.Title)
			}
		}
		if people > 0 {
			titles = append(titles, fmt.Sprintf("👤 %d", people))
		}
		title = strings.Join(titles, ", ")
		if len(places) == 0 {
			// Labels that reach nobody: say so, since the module cannot see it otherwise.
			var names []string
			for _, id := range labels {
				name := strconv.FormatInt(id, 10)
				if l, err := run.rt.R.Labels.Get(ctx, id); err == nil {
					name = l.Name
				}
				names = append(names, name)
			}
			title = strings.Join(names, ", ")
			run.log("warn", fmt.Sprintf("label %s reaches no chat, topic or person: the message goes nowhere", title),
				map[string]any{"labels": labels})
		}
	} else {
		chat, topic, _ = parseDestination(dest)
		title, err = n.placeOf(ctx, chat, topic)
		if errors.Is(err, ErrChatNotAccepted) || errors.Is(err, ErrNotFound) {
			return nil, modrt.Refuse("not_accepted", "the chat of %s is not accepted, muted or gone", dest)
		}
		if err != nil {
			return nil, err
		}
	}
	run.sent++
	if run.test != nil {
		queued := 1
		if labels != nil {
			queued = len(places)
		}
		run.test.refs++
		return ok(map[string]any{"queued": queued, "shadow": run.mod.Shadow, "test": true, "ref": fmt.Sprintf("test.%d", run.test.refs)})
	}
	if labels != nil && len(places) == 0 && !run.mod.Shadow {
		return ok(map[string]any{"queued": 0, "shadow": false, "ref": ""})
	}
	if !run.rt.sendRate.take(run.mod.Code, run.rt.Now(), 1) {
		return nil, modrt.Refuse("limit", "at most %d messages an hour", moduleMsgPerHour)
	}
	// Shadow-mode messages go to admins privately: they are not pinned.
	m := OutMessage{Text: text, Keyboard: kb, Silent: opts.Silent, Pin: opts.Pin && !run.mod.Shadow}
	if !run.mod.Shadow {
		m.ReplyTo = opts.ReplyTo
	}
	var ids []int64
	if run.mod.Shadow {
		m.Text += filesNote(files)
		ids, err = run.shadowSend(ctx, title, labels != nil && len(places) == 0, m)
	} else if labels != nil {
		for _, p := range places {
			for _, pm := range withFiles(m, files) {
				if p.User != 0 {
					pm.Pin = false // a person's private chat is not pinned
				}
				id, err := n.QueueAt(ctx, p, pm, ModuleOrigin(run.mod.Code))
				if err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
		}
	} else {
		for _, part := range withFiles(m, files) {
			var id int64
			if id, err = n.SendToPlace(ctx, chat, topic, part, ModuleOrigin(run.mod.Code)); err != nil {
				break
			}
			ids = append(ids, id)
		}
	}
	if err != nil {
		return nil, err
	}
	queued := len(ids)
	if !run.mod.Shadow {
		queued /= len(withFiles(m, files)) // places, not the messages each got
	}
	return ok(map[string]any{"queued": queued, "shadow": run.mod.Shadow, "ref": msgRef(ids)})
}

// msgTarget reads msg.send's first argument: a destination setting's value
// ("chat:<id>…"), a label setting's value (a label id) or a labels setting's
// value (a list of them).
func (run *moduleRun) msgTarget(args []json.RawMessage) (string, []int64, error) {
	var raw json.RawMessage
	if err := arg(args, 0, &raw); err != nil {
		return "", nil, err
	}
	var (
		label  int64
		labels []int64
	)
	if json.Unmarshal(raw, &label) == nil && label > 0 {
		labels = []int64{label}
	} else if json.Unmarshal(raw, &labels) == nil && labels != nil {
		if len(labels) == 0 {
			return "", nil, modrt.Refuse("invalid", "no labels to send to")
		}
	}
	if labels != nil {
		allowed := run.labels()
		for _, l := range labels {
			if !allowed[l] {
				return "", nil, modrt.Refuse("forbidden", "label %d is not a label an admin chose in the module's settings", l)
			}
		}
		return "", labels, nil
	}
	var dest string
	if len(raw) == 0 {
		raw = json.RawMessage(`""`)
	}
	if err := json.Unmarshal(raw, &dest); err != nil {
		return "", nil, modrt.Refuse("invalid", "argument 1 is a destination, label or labels setting's value")
	}
	if !run.mayPost(dest) {
		return "", nil, modrt.Refuse("forbidden", "%q is not a destination an admin chose in the module's settings", dest)
	}
	return dest, nil, nil
}

// labels are the values of the module's label settings: the labels msg.send
// may post to.
func (run *moduleRun) labels() map[int64]bool {
	out := map[int64]bool{}
	s := run.mod.settingValues()
	for _, f := range run.mod.Manifest.Settings.Fields {
		var v int64
		if f.Type == SettingLabel && json.Unmarshal(s[f.Key], &v) == nil && v > 0 {
			out[v] = true
		}
		var vs []int64
		if f.Type == SettingLabels && json.Unmarshal(s[f.Key], &vs) == nil {
			for _, v := range vs {
				out[v] = true
			}
		}
	}
	return out
}

// msgRef names the outbox rows of one msg.send: "o<id>.<id>…".
func msgRef(ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "o" + strings.Join(parts, ".")
}

// parseMsgRef reads a ref of msgRef; false when it is not one.
func parseMsgRef(ref string) ([]int64, bool) {
	rest, found := strings.CutPrefix(ref, "o")
	if !found || rest == "" {
		return nil, false
	}
	parts := strings.Split(rest, ".")
	if len(parts) > 100 {
		return nil, false
	}
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// msgDelete deletes what one msg.send of the module posted, by its ref: a
// message not sent yet is not sent; a sent one is deleted through the outbox
// (Telegram lets a bot delete its messages for 48 hours). A ref of another
// module, or one the outbox no longer knows (after 30 days), does nothing.
func (run *moduleRun) msgDelete(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Send && !run.mod.Manifest.Messages.Private {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module send messages (messages.send or messages.private)")
	}
	var ref string
	if err := arg(args, 0, &ref); err != nil {
		return nil, err
	}
	if run.deleted >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d deletions per event", moduleMsgPerRun)
	}
	if ref == "" {
		return ok(map[string]any{"deleted": 0})
	}
	if run.test != nil {
		if !strings.HasPrefix(ref, "test.") {
			if _, valid := parseMsgRef(ref); !valid {
				return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
			}
		}
		run.deleted++
		return ok(map[string]any{"deleted": 1, "test": true})
	}
	ids, valid := parseMsgRef(ref)
	if !valid {
		return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	run.deleted++
	done := 0
	for _, id := range ids {
		it, err := run.rt.R.Outbox.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if it.Origin != ModuleOrigin(run.mod.Code) || it.Msg.DeleteOf != 0 || it.Msg.Edit != "" || it.Msg.Unpin != "" {
			continue
		}
		switch it.State {
		case OutboxPending:
			it.State, it.LastError = OutboxFailed, "deleted by the module before it was sent"
			if err := run.rt.R.Outbox.Update(ctx, &it); err != nil {
				return nil, err
			}
			done++
		case OutboxSent:
			if it.MessageID == "" {
				continue
			}
			if _, err := n.add(ctx, destination{it.Messenger, it.To, 0}, OutMessage{DeleteOf: it.ID},
				ModuleOrigin(run.mod.Code), nil, nil); err != nil {
				return nil, err
			}
			done++
		}
	}
	return ok(map[string]any{"deleted": done})
}

// msgEdit changes the text (and buttons) of what one msg.send, msg.send_premise
// or msg.reply of the module posted, by its ref, everywhere it went, without a
// new message or a notification: a message not sent yet is sent with the new
// text, a sent one is edited through the outbox. Buttons are replaced: none
// removes the ones it had. A shadow-mode message keeps its heading. A ref of
// another module, or one the outbox no longer knows (after 30 days), does
// nothing.
func (run *moduleRun) msgEdit(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Send && !run.mod.Manifest.Messages.Private {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module send messages (messages.send or messages.private)")
	}
	var (
		ref, text string
		opts      struct {
			Buttons [][]moduleButton `json:"buttons"`
		}
	)
	if err := arg(args, 0, &ref); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &text); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &opts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > moduleMsgMaxText {
		return nil, modrt.Refuse("invalid", "a message has 1 to %d characters", moduleMsgMaxText)
	}
	kb, err := run.buttons(opts.Buttons)
	if err != nil {
		return nil, err
	}
	if run.edited >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d edits per event", moduleMsgPerRun)
	}
	if ref == "" {
		return ok(map[string]any{"edited": 0})
	}
	if run.test != nil {
		if !strings.HasPrefix(ref, "test.") {
			if _, valid := parseMsgRef(ref); !valid {
				return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
			}
		}
		run.edited++
		return ok(map[string]any{"edited": 1, "test": true})
	}
	ids, valid := parseMsgRef(ref)
	if !valid {
		return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	if !run.rt.sendRate.take(run.mod.Code, run.rt.Now(), 1) {
		return nil, modrt.Refuse("limit", "at most %d messages an hour", moduleMsgPerHour)
	}
	run.edited++
	done := 0
	for _, id := range ids {
		it, err := run.rt.R.Outbox.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if it.Origin != ModuleOrigin(run.mod.Code) || it.Msg.DeleteOf != 0 || it.Msg.Edit != "" || it.Msg.Unpin != "" {
			continue
		}
		body := text
		if run.mod.Shadow {
			// A shadow-mode message starts with the heading saying where it would have gone.
			if head, _, found := strings.Cut(it.Msg.Text, "\n\n"); found {
				body = head + "\n\n" + text
				if utf8.RuneCountInString(body) > 4096 {
					body = string([]rune(body)[:4095]) + "…"
				}
			}
		}
		if it.Msg.StoredFileID != 0 {
			if it.Msg.Text == "" && len(it.Msg.Keyboard) == 0 && len(it.Msg.Buttons) == 0 {
				continue // a file sent before its text: the text's own message is edited
			}
			if utf8.RuneCountInString(body) > moduleCaptionMax {
				body = string([]rune(body)[:moduleCaptionMax-1]) + "…"
			}
		}
		switch it.State {
		case OutboxPending:
			m := it.Msg
			m.Text, m.Keyboard, m.Buttons = body, kb, nil
			if err := run.rt.R.Outbox.ReplaceMsg(ctx, it.ID, m); errors.Is(err, ErrNotFound) {
				continue // sent meanwhile: too late for this edit
			} else if err != nil {
				return nil, err
			}
			done++
		case OutboxSent:
			if it.MessageID == "" {
				continue
			}
			// A message carrying a file is edited as a whole (the file again, the new caption and buttons).
			if _, err := n.add(ctx, destination{it.Messenger, it.To, 0}, OutMessage{Text: body, Keyboard: kb, HTML: it.Msg.HTML,
				Edit: it.MessageID, StoredFileID: it.Msg.StoredFileID}, ModuleOrigin(run.mod.Code), nil, nil); err != nil {
				return nil, err
			}
			done++
		}
	}
	return ok(map[string]any{"edited": done})
}

// msgPin pins (pin true) or unpins what one msg.send of the module posted,
// by its ref, in every chat it went to, through the outbox: silently, as all
// the bot's pins. A message not sent yet is pinned (or not) once it is. Unpin
// takes off every pin the module left in those chats. The bot needs the right
// to pin messages there. In shadow mode nothing is pinned or unpinned.
func (run *moduleRun) msgPin(ctx context.Context, args []json.RawMessage, pin bool) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Send {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module send messages (messages.send)")
	}
	var ref string
	if err := arg(args, 0, &ref); err != nil {
		return nil, err
	}
	if run.pinned >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d pins and unpins per event", moduleMsgPerRun)
	}
	if ref == "" {
		return ok(map[string]any{"done": 0})
	}
	if run.test != nil {
		if !strings.HasPrefix(ref, "test.") {
			if _, valid := parseMsgRef(ref); !valid {
				return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
			}
		}
		run.pinned++
		return ok(map[string]any{"done": 1, "shadow": run.mod.Shadow, "test": true})
	}
	ids, valid := parseMsgRef(ref)
	if !valid {
		return nil, modrt.Refuse("invalid", "%q is not a ref msg.send returned", ref)
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	run.pinned++
	if run.mod.Shadow {
		run.log("info", "shadow mode: nothing pinned or unpinned", map[string]any{"pin": pin})
		return ok(map[string]any{"done": 0, "shadow": true})
	}
	origin := ModuleOrigin(run.mod.Code)
	done := 0
	for _, id := range ids {
		it, err := run.rt.R.Outbox.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if it.Origin != origin || it.Msg.DeleteOf != 0 || it.Msg.Edit != "" || it.Msg.Unpin != "" || it.UserID != nil {
			continue // not a message in a chat (a person's private chat is not pinned)
		}
		switch it.State {
		case OutboxPending:
			m := it.Msg
			m.Pin = pin
			if err := run.rt.R.Outbox.ReplaceMsg(ctx, it.ID, m); errors.Is(err, ErrNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
			done++
		case OutboxSent:
			if it.MessageID == "" {
				continue
			}
			m := OutMessage{Edit: it.MessageID, Pin: true}
			if !pin {
				m = OutMessage{Unpin: origin}
			}
			if _, err := n.add(ctx, destination{it.Messenger, it.To, 0}, m, origin, nil, nil); err != nil {
				return nil, err
			}
			done++
		}
	}
	return ok(map[string]any{"done": done, "shadow": false})
}

// msgDeleteGroup deletes a message in an accepted group, by the chat (our id)
// and message (the messenger's id) of a group.message event, through the
// outbox: muted chats too (#299). The bot must be allowed to delete messages
// there; when the chat's recorded rights say it is not, nothing is deleted and
// the log says so. In shadow mode nothing is deleted either.
func (run *moduleRun) msgDeleteGroup(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Messages.Delete {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module delete messages in groups (messages.delete)")
	}
	var (
		chat    int64
		message string
	)
	if err := arg(args, 0, &chat); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &message); err != nil {
		return nil, err
	}
	if chat <= 0 || !groupMessageIDRe.MatchString(message) {
		return nil, modrt.Refuse("invalid", "msg.delete_group takes the chat and message of a group.message event")
	}
	if run.deleted >= moduleMsgPerRun {
		return nil, modrt.Refuse("limit", "at most %d deletions per event", moduleMsgPerRun)
	}
	ch, err := run.rt.R.Chats.Get(ctx, chat)
	if errors.Is(err, ErrNotFound) {
		return nil, modrt.Refuse("not_accepted", "chat %d is not accepted or gone", chat)
	}
	if err != nil {
		return nil, err
	}
	if ch.State != ChatAccepted || ch.Kind == ChatKindChannel {
		return nil, modrt.Refuse("not_accepted", "chat %d is not an accepted group", chat)
	}
	run.deleted++
	if !ch.CanDelete {
		run.log("warn", fmt.Sprintf("the bot may not delete messages in %q: make it an admin there with the right to delete messages", ch.Title),
			map[string]any{"chat": chat})
		return ok(map[string]any{"deleted": 0})
	}
	if run.test != nil {
		return ok(map[string]any{"deleted": 1, "shadow": run.mod.Shadow, "test": true})
	}
	if run.mod.Shadow {
		run.log("info", fmt.Sprintf("shadow mode: message %s in %q would have been deleted", message, ch.Title),
			map[string]any{"chat": chat, "message": message})
		return ok(map[string]any{"deleted": 0, "shadow": true})
	}
	n := run.rt.Notifier
	if n == nil {
		return nil, modrt.Refuse("unavailable", "messages are not available on this server")
	}
	if _, err := n.add(ctx, destination{ch.Messenger, Destination{ChatID: ch.ExternalID}, 0}, OutMessage{DeleteMessage: message},
		ModuleOrigin(run.mod.Code), nil, nil); err != nil {
		return nil, err
	}
	return ok(map[string]any{"deleted": 1, "shadow": false})
}

// groupMessageIDRe is a messenger's message id as group.message gives it.
var groupMessageIDRe = regexp.MustCompile(`^[0-9]{1,19}$`)

// shadowSend gives a module's message, headed with the module and where it
// would have gone, to the chats, topics and people carrying the module's
// shadow labels, or, when it has none, to every active admin privately.
func (run *moduleRun) shadowSend(ctx context.Context, place string, noChats bool, m OutMessage) ([]int64, error) {
	key := "bot.modules.shadow"
	if noChats {
		key = "bot.modules.shadowNoChats"
	}
	return run.shadowSendKey(ctx, key, place, m)
}

// shadowSendKey is shadowSend with the heading's text key (it gets Module and Place).
func (run *moduleRun) shadowSendKey(ctx context.Context, key, place string, m OutMessage) ([]int64, error) {
	return run.shadowSendFor(ctx, key, place, func(*User) OutMessage { return m })
}

// shadowSendFor is shadowSendKey with a message made for each reader: the person a private message goes to, nil for
// a chat or topic (or a person who cannot be read).
func (run *moduleRun) shadowSendFor(ctx context.Context, key, place string, msgFor func(reader *User) OutMessage) ([]int64, error) {
	r, mod := run.rt, run.mod
	head := func(loc string, reader *User) OutMessage {
		if loc == "" && r.DefaultLocale != nil {
			loc = r.DefaultLocale(ctx)
		}
		h := "[" + mod.Code + " → " + place + "]"
		if r.I18n != nil {
			name := moduleName(mod.Manifest.Name, loc, mod.Code)
			h = r.I18n.T(loc, key, map[string]any{"Module": name, "Place": place}, nil)
		}
		m := msgFor(reader)
		out := m
		out.Text = h + "\n\n" + m.Text
		if utf8.RuneCountInString(out.Text) > 4096 {
			out.Text = string([]rune(out.Text)[:4095]) + "…"
		}
		return out
	}
	var sent []int64
	if len(mod.ShadowLabels) > 0 {
		places, err := r.Notifier.LabelPlaces(ctx, mod.ShadowLabels)
		if err != nil {
			return nil, err
		}
		if len(places) == 0 {
			run.log("warn", "the shadow-mode labels reach no chat, topic or person: the message goes nowhere",
				map[string]any{"shadowLabels": mod.ShadowLabels})
		}
		for _, p := range places {
			loc := ""
			var reader *User
			if p.User != 0 {
				if u, err := r.R.Users.Get(ctx, p.User); err == nil {
					loc, reader = u.Locale, &u
				}
			}
			id, err := r.Notifier.QueueAt(ctx, p, head(loc, reader), ModuleOrigin(mod.Code))
			if err != nil {
				return sent, err
			}
			sent = append(sent, id)
		}
		return sent, nil
	}
	active := StatusActive
	admins, _, err := r.R.Users.List(ctx, UserFilter{RoleKey: RoleKeyAdmin, Status: &active})
	if err != nil {
		return nil, err
	}
	for _, u := range admins {
		id, err := r.Notifier.SendToUserID(ctx, u.ID, head(u.Locale, &u), ModuleOrigin(mod.Code))
		if err != nil {
			return sent, err
		}
		if id != 0 {
			sent = append(sent, id)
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
	id, _ := user.(int64)
	perms, resident, err := r.presserRights(ctx, m, id)
	if err != nil {
		return ButtonReply{}, err
	}
	// What the presser may do in this module (D5): additive, a module that does not read them goes on as before.
	payload := map[string]any{"data": own, "user": user, "permissions": perms, "resident": resident}
	if m.Manifest.Stock.Read {
		// Where the presser lives, as it is at the press (#313); nobody else's premises.
		if payload["premises"], err = r.callerPremises(ctx, id); err != nil {
			return ButtonReply{}, err
		}
	}
	var private json.RawMessage
	if m.Manifest.Messages.Private {
		// Whom msg.reply answers, kept for the core alone (#312).
		if private, err = json.Marshal(buttonEventPrivate{Messenger: messenger, ChatID: fromExternalID}); err != nil {
			return ButtonReply{}, err
		}
	}
	err = r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := r.Now()
		if err := r.R.InstalledModules.Enqueue(ctx, &QueuedModuleEvent{Module: code, Kind: ModuleEventButton, Payload: b,
			Private: private, NextAt: now, CreatedAt: now}); err != nil {
			return err
		}
		storage.AfterCommit(ctx, r.Wake)
		return nil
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
