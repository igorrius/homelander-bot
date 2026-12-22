package domain

import (
	"context"
	"errors"
	"html"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MessageButtonPrefix starts the data of the buttons under "What should I do with this?": "mi:<message>:<choice>", or
// "mi:<message>:x" to leave it.
const MessageButtonPrefix = "mi:"

// Guards of messages waiting for a choice. They are kept in memory only, so nothing of a message is stored before the
// person says what it is for; after a restart they forward it again.
const (
	messageQuiet   = 2 * time.Second
	messageKeep    = time.Hour
	messagePending = 5 // per person
)

// ModuleMessagesBot is the two ways a message gets to a module (see module_message_actions.go): forwarded to the bot
// in private, and the command as a reply in a group. Answers always go to the person in private; what the chat
// should see, the module posts there itself.
type ModuleMessagesBot struct {
	*ModuleActionsBot
	BotUsername string
	// Quiet is how long after the last message the bot asks what to do: an album, or several messages forwarded
	// together, come one by one with nothing to say which is the last. 0: messageQuiet.
	Quiet time.Duration

	mu      sync.Mutex
	last    int64
	open    map[string]*handedMessage // still coming, by messenger and account
	waiting []*handedMessage          // asked about, oldest first
}

// handedMessage is what a person sent together, until they choose what to do with it.
type handedMessage struct {
	id                      int64
	messenger, from, chatID string
	parts                   []IncomingMessage
	more                    bool // parts beyond messageMaxParts were left out
	timer                   *time.Timer
	choices                 []ModuleMessageActionView
	until                   time.Time
}

func (h *handedMessage) owner() string { return h.messenger + ":" + h.from }

// OnMessage takes a message sent to the bot in private that nothing else waited for; false (the bot's help) when the
// person has no module to hand it to.
func (b *ModuleMessagesBot) OnMessage(ctx context.Context, messenger, fromExternalID, chatID string, m IncomingMessage) (bool, error) {
	if b.RT.I18n == nil {
		return false, nil
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if vs, err := b.RT.MessageActionsFor(ctx, u.ID); err != nil || len(vs) == 0 {
		return false, err
	}
	quiet := b.Quiet
	if quiet == 0 {
		quiet = messageQuiet
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	key := messenger + ":" + fromExternalID
	h := b.open[key]
	if h == nil {
		if b.open == nil {
			b.open = map[string]*handedMessage{}
		}
		h = &handedMessage{messenger: messenger, from: fromExternalID, chatID: chatID}
		b.open[key] = h
	} else if !h.timer.Stop() {
		// It is being asked about right now: this message starts another one.
		h = &handedMessage{messenger: messenger, from: fromExternalID, chatID: chatID}
		b.open[key] = h
	}
	if len(h.parts) < messageMaxParts {
		h.parts = append(h.parts, m)
	} else {
		h.more = true
	}
	ctx = context.WithoutCancel(ctx)
	h.timer = time.AfterFunc(quiet, func() {
		b.mu.Lock()
		if b.open[key] == h {
			delete(b.open, key)
		}
		b.mu.Unlock()
		if err := b.ask(ctx, u, h, ""); err != nil {
			b.RT.Log.Warn("asking what to do with a message failed", "err", err)
		}
	})
	return true, nil
}

// ask sends "What should I do with this?" with a button per action that takes something of the message, under line
// (already HTML) when there is one.
func (b *ModuleMessagesBot) ask(ctx context.Context, u User, h *handedMessage, line string) error {
	vs, err := b.RT.MessageActionsFor(ctx, u.ID)
	if err != nil {
		return err
	}
	loc := b.loc(ctx, u)
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.messages."+key, data, nil) }
	h.choices = slices.DeleteFunc(vs, func(v ModuleMessageActionView) bool {
		text, files, _ := v.takes(h.parts)
		return text == "" && len(files) == 0
	})
	if len(h.choices) == 0 {
		return b.tell(ctx, h.messenger, h.chatID, OutMessage{Text: t("nothing", nil)})
	}
	b.mu.Lock()
	if h.id == 0 {
		b.last = max(b.last+1, b.RT.Now().UnixMilli()) // never an id from before a restart
		h.id = b.last
	}
	h.until = b.RT.Now().Add(messageKeep)
	b.waiting = append(b.waiting, h)
	b.prune(h.owner())
	b.mu.Unlock()

	lines := []string{}
	if line != "" {
		lines = append(lines, line, "")
	}
	if h.more {
		lines = append(lines, html.EscapeString(t("more", map[string]any{"Max": messageMaxParts})), "")
	}
	lines = append(lines, html.EscapeString(t("ask", nil)))
	several := slices.ContainsFunc(h.choices, func(v ModuleMessageActionView) bool { return v.Module != h.choices[0].Module })
	data := MessageButtonPrefix + strconv.FormatInt(h.id, 10) + ":"
	var kb [][]LinkButton
	for i, v := range h.choices {
		label := moduleName(v.Title, loc, v.Name)
		if several {
			label += " · " + moduleName(v.ModuleName, loc, v.Module)
		}
		kb = append(kb, []LinkButton{{Text: label, Data: data + strconv.Itoa(i)}})
	}
	kb = append(kb, []LinkButton{{Text: b.RT.I18n.T(loc, "bot.actions.no", nil, nil), Data: data + "x"}})
	return b.tell(ctx, h.messenger, h.chatID, OutMessage{Text: strings.Join(lines, "\n"), HTML: true, Keyboard: kb})
}

// prune drops the messages whose time is over, and the oldest of owner's beyond messagePending. b.mu is held.
func (b *ModuleMessagesBot) prune(owner string) {
	now, mine := b.RT.Now(), 0
	for i := len(b.waiting) - 1; i >= 0; i-- {
		h := b.waiting[i]
		if h.owner() == owner {
			mine++
		}
		if now.After(h.until) || (h.owner() == owner && mine > messagePending) {
			b.waiting = slices.Delete(b.waiting, i, i+1)
		}
	}
}

// take hands out a person's waiting message, once.
func (b *ModuleMessagesBot) take(owner string, id int64) *handedMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(owner)
	i := slices.IndexFunc(b.waiting, func(h *handedMessage) bool { return h.id == id && h.owner() == owner })
	if i < 0 {
		return nil
	}
	h := b.waiting[i]
	b.waiting = slices.Delete(b.waiting, i, i+1)
	return h
}

// OnButton answers the choice. The module runs in the background and its answer comes as a message of its own: reading
// the files may take a while, and the bot goes on serving everyone else meanwhile.
func (b *ModuleMessagesBot) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	rest, ok := strings.CutPrefix(data, MessageButtonPrefix)
	rawID, choice, ok2 := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if !ok || !ok2 || err != nil || b.RT.I18n == nil {
		return ButtonReply{}, ErrNotFound
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	loc := b.loc(ctx, u)
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.messages."+key, data, nil) }
	h := b.take(messenger+":"+fromExternalID, id)
	if h == nil {
		return ButtonReply{Text: t("expired", nil)}, nil
	}
	i, err := strconv.Atoi(choice)
	if err != nil || i < 0 || i >= len(h.choices) {
		return ButtonReply{Text: t("cancelled", nil)}, nil
	}
	v := h.choices[i]
	go b.run(context.WithoutCancel(ctx), u, loc, h, v)
	return ButtonReply{Text: t("taken", map[string]any{"Action": moduleName(v.Title, loc, v.Name)})}, nil
}

// run hands a forwarded message to the module chosen; when that failed for a reason that passes, it asks again.
func (b *ModuleMessagesBot) run(ctx context.Context, u User, loc string, h *handedMessage, v ModuleMessageActionView) {
	res, err := b.RT.RunMessageAction(ctx, v.Module, v.Name, u.ID, MessageCall{Via: MessageViaForward, Messenger: h.messenger,
		Messages: h.parts, Locale: loc, Fetch: b.fetch(h.messenger)})
	m, err := b.answer(ctx, u, loc, v.Module, v.ModuleMessageAction, res, err)
	if err == nil {
		switch res.Error {
		case "limited", "failed", "timeout":
			err = b.ask(ctx, u, h, m.Text)
		default:
			err = b.tell(ctx, h.messenger, h.chatID, m)
		}
	}
	if err != nil {
		b.RT.Log.Warn("a forwarded message was not handed over", "module", v.Module, "action", v.Name, "err", err)
	}
}

// OnGroupEvent runs a message action's command given in a group as a reply to the message it is about (or with the
// text and files in the command's own message). Only commands of the chats an admin chose are looked at, and nothing
// is ever answered in the group: someone the bot does not know, or who hides behind the chat, gets nothing.
func (b *ModuleMessagesBot) OnGroupEvent(ctx context.Context, e GroupEvent) {
	if err := b.command(ctx, e); err != nil {
		b.RT.Log.Error("module message command", "chat", e.ChatID, "message", e.MessageID, "err", err)
	}
}

func (b *ModuleMessagesBot) command(ctx context.Context, e GroupEvent) error {
	name, args, ok := groupCommand(e.Text, b.BotUsername)
	if !ok || e.FromBot || e.AnonymousAdmin || e.FromExternalID == "" || b.RT.I18n == nil {
		return nil
	}
	r := b.RT.R
	chat, err := r.Chats.GetByExternal(ctx, e.Messenger, e.ChatID)
	if errors.Is(err, ErrNotFound) || (err == nil && chat.State != ChatAccepted) {
		return nil
	} else if err != nil {
		return err
	}
	var topic int64
	if e.ThreadID != "" {
		tp, err := r.Topics.GetByExternal(ctx, chat.ID, e.ThreadID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		topic = tp.ID
	}
	m, a, found, err := b.RT.messageCommand(ctx, name, chat.ID, topic)
	if err != nil || !found {
		return err
	}
	u, err := b.user(ctx, e.Messenger, e.FromExternalID)
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
		return nil
	} else if err != nil {
		return err
	}
	to, err := b.privateChat(ctx, e.Messenger, e.FromExternalID)
	if err != nil {
		return err
	}
	loc := b.loc(ctx, u)
	about := IncomingMessage{Text: args, Files: e.Files, FromExternalID: e.FromExternalID, At: e.At}
	call := MessageCall{Via: MessageViaCommand, Messenger: e.Messenger, MessageID: e.MessageID, Locale: loc, Fetch: b.fetch(e.Messenger)}
	if o := e.Reply; o != nil {
		about = IncomingMessage{Text: o.Text, Files: o.Files, At: o.At}
		if !o.FromBot && !o.AnonymousAdmin {
			about.FromExternalID = o.FromExternalID
		}
		call.MessageID, call.Args = o.MessageID, args
	}
	call.Messages = []IncomingMessage{about}
	if !chat.Muted {
		call.Place = formatDestination(chat.ID, topic)
	}
	res, err := b.RT.RunMessageAction(ctx, m.Code, a.Name, u.ID, call)
	out, err := b.answer(ctx, u, loc, m.Code, a, res, err)
	if err != nil {
		return err
	}
	return b.tell(ctx, e.Messenger, to, out)
}

// groupCommand reads "/name[@bot] arguments"; false for any other text and a command for another bot.
func groupCommand(text, botUsername string) (name, args string, ok bool) {
	word := text
	if i := strings.IndexAny(text, " \n\t"); i >= 0 {
		word, args = text[:i], strings.TrimSpace(text[i:])
	}
	rest, ok := strings.CutPrefix(word, "/")
	name, at, addressed := strings.Cut(rest, "@")
	if !ok || name == "" || (addressed && !strings.EqualFold(at, botUsername)) {
		return "", "", false
	}
	return strings.ToLower(name), args, true
}

// answer is what the person reads of a handed message's outcome, with the buttons the module gave.
func (b *ModuleMessagesBot) answer(ctx context.Context, u User, loc, code string, a ModuleMessageAction, res MessageResult, err error) (OutMessage, error) {
	act := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.actions."+key, data, nil) }
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.messages."+key, data, nil) }
	line := ""
	switch {
	case errors.Is(err, ErrActionForbidden):
		line = act("noAccess", nil)
	case errors.Is(err, ErrActionUnavailable):
		line = act("gone", nil)
	case err != nil:
		return OutMessage{}, err
	case res.Error == "empty" && a.Command != "" && len(res.Left) == 0:
		line = t("needsReply", map[string]any{"Command": "/" + a.Command})
	case res.Error == "empty":
		line = t("nothing", nil)
	default:
		line = actionLine(act, moduleName(a.Title, loc, a.Name), res.ModuleActionResult)
	}
	if len(res.Left) > 0 {
		line += "\n\n" + t("left", map[string]any{"Files": strings.Join(res.Left, ", ")})
	}
	m := OutMessage{Text: html.EscapeString(line), HTML: true}
	r := botPage{b: b.ModuleActionsBot, ctx: ctx, u: u, code: code}
	for _, btn := range res.Buttons {
		if lb, ok := r.button(btn, ""); ok {
			m.Keyboard = append(m.Keyboard, []LinkButton{lb})
		}
	}
	return m, r.err
}

func (b *ModuleMessagesBot) tell(ctx context.Context, messenger, chatID string, m OutMessage) error {
	ms, err := b.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	return err
}

func (b *ModuleMessagesBot) privateChat(ctx context.Context, messenger, externalID string) (string, error) {
	ch, err := b.RT.R.Channels.GetByExternal(ctx, messenger, externalID)
	return ch.ChatID, err
}

func (b *ModuleMessagesBot) fetch(messenger string) func(context.Context, string, int64) ([]byte, error) {
	return func(ctx context.Context, id string, limit int64) ([]byte, error) {
		ms, err := b.Messengers.Get(messenger)
		if err != nil {
			return nil, err
		}
		f, ok := ms.(FileFetcher)
		if !ok {
			return nil, errors.New("the messenger cannot read files")
		}
		return f.FetchFile(ctx, id, limit)
	}
}
