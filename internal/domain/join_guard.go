package domain

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Guard Mode (#334, Telegram Bot API 10.1): when the community's bot is a group's guard, each join request comes with a
// query the bot must answer within 10 seconds, by showing the person a Mini App or by approving, declining or queueing
// the request. Homelander never decides on its own who gets in: everyone is queued for the group's admins (and for
// modules that approve join requests), and a stranger to the community, in a chat where an admin turned the form on,
// first gets the registration form inside the join request; the query is queued once they apply, or after JoinFormWait.

// JoinGuardCode is the built-in module that turns the form for newcomers on (off by default). While it is off, or
// while the bot is no group's guard, Homelander leaves join requests to the groups' admins.
const JoinGuardCode = "joinguard"

// JoinGuardDef is the module's registry entry: off by default.
func JoinGuardDef() ModuleDef {
	return ModuleDef{Code: JoinGuardCode, NameKey: "modules.joinguard.name", DescriptionKey: "modules.joinguard.description"}
}

// Answers to a join request query.
const (
	JoinQueue = "queue"
)

// JoinFormWait is how long a stranger has to apply in the form before the request is queued anyway.
const JoinFormWait = 15 * time.Minute

// JoinQueries answers join request queries in a messenger.
type JoinQueries interface {
	// ShowJoinForm opens url as a Mini App for the person behind the query.
	ShowJoinForm(ctx context.Context, queryID, url string) error
	// AnswerJoinQuery settles the query: JoinQueue leaves the request to the chat's admins.
	AnswerJoinQuery(ctx context.Context, queryID, result string) error
}

// JoinGuard answers join request queries.
type JoinGuard struct {
	R         Repos
	Modules   interface{ Enabled(ctx context.Context, code string) (bool, error) }
	Queries   JoinQueries
	PublicURL string
	Log       *slog.Logger
	// Notifier, I18n and DefaultLocale tell the person, in the bot, how long they have to send the form before the
	// request is declined (#391); a nil Notifier sends nothing.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Wait is how long a stranger has to apply (default JoinFormWait); After schedules the fallback (default
	// time.AfterFunc), both for tests.
	Wait  time.Duration
	After func(time.Duration, func()) func() bool

	mu      sync.Mutex
	pending map[string]func() bool // query id → cancels its fallback
}

// OnJoinQuery answers a join request query at once: the registration form for a stranger in a chat with the form on,
// the admins' queue for everyone else. It reports whether the form was shown.
func (g *JoinGuard) OnJoinQuery(ctx context.Context, messenger, chatExternalID, userExternalID, queryID string) bool {
	if chat, ok := g.wantsForm(ctx, messenger, chatExternalID, userExternalID); ok {
		err := g.Queries.ShowJoinForm(ctx, queryID, g.formURL())
		if err == nil {
			g.wait(queryID)
			g.tellDeadline(ctx, chat, userExternalID)
			return true
		}
		g.Log.Warn("showing the registration form to a join request failed; queueing it", "err", err)
	}
	g.answer(ctx, queryID)
	return false
}

// Applied settles the query of a join request whose form was sent: the request now waits for the chat's admins, with
// the application waiting for the community's. A query the guard no longer waits for (settled, or sent before a
// restart) is answered too; Telegram refusing a settled one only costs a log line.
func (g *JoinGuard) Applied(ctx context.Context, queryID string) {
	if queryID == "" {
		return
	}
	g.settle(queryID)
	g.answer(ctx, queryID)
}

func (g *JoinGuard) wantsForm(ctx context.Context, messenger, chatExternalID, userExternalID string) (Chat, bool) {
	if !strings.HasPrefix(g.PublicURL, "https://") {
		return Chat{}, false // Telegram opens https Mini Apps only
	}
	if on, err := g.Modules.Enabled(ctx, JoinGuardCode); err != nil || !on {
		return Chat{}, false // the module is off: every request just waits for the admins
	}
	chat, err := g.R.Chats.GetByExternal(ctx, messenger, chatExternalID)
	if err != nil || chat.State != ChatAccepted || !chat.JoinForm {
		return Chat{}, false
	}
	// Anyone the community knows in this messenger is not a stranger, whatever their state; an erased person is.
	_, err = knownAccount(ctx, g.R, messenger, userExternalID)
	return chat, err != nil
}

// JoinFormOrigin is the outbox origin of the bot's word on how long a stranger has to send the form.
const JoinFormOrigin = "join-form"

// tellDeadline writes to the person who got the form how long they have to send it before their request is
// declined (#391); nothing when requests are never declined. Telegram lets a bot write to whoever asked to join.
func (g *JoinGuard) tellDeadline(ctx context.Context, chat Chat, userExternalID string) {
	if g.Notifier == nil || g.R.ResidentList == nil {
		return
	}
	st, err := g.R.ResidentList.Settings(ctx)
	if err != nil {
		g.Log.Warn("reading the application settings failed", "err", err)
		return
	}
	hours := int(st.JoinFormDeadline() / time.Hour)
	if hours <= 0 {
		return
	}
	loc := ""
	if g.DefaultLocale != nil {
		loc = g.DefaultLocale(ctx)
	}
	text := fmt.Sprintf("To join «%s», fill in and send the form that opened with your request within %d h. "+
		"If you don't, the request is cancelled; then just ask to join again.", chat.Title, hours)
	if g.I18n != nil {
		text = g.I18n.T(loc, "bot.joinForm.deadline", map[string]any{"Chat": chat.Title, "Count": hours}, hours)
	}
	if _, err := g.Notifier.SendPrivate(ctx, chat.Messenger, userExternalID, OutMessage{Text: text}, JoinFormOrigin); err != nil {
		g.Log.Warn("telling the newcomer the form's deadline failed", "err", err)
	}
}

func (g *JoinGuard) formURL() string { return strings.TrimRight(g.PublicURL, "/") + "/register" }

func (g *JoinGuard) answer(ctx context.Context, queryID string) {
	if err := g.Queries.AnswerJoinQuery(ctx, queryID, JoinQueue); err != nil {
		g.Log.Warn("answering a join request query failed", "err", err)
	}
}

// wait remembers a query whose form is open and queues it after Wait unless the person applies first.
func (g *JoinGuard) wait(queryID string) {
	wait, after := g.Wait, g.After
	if wait <= 0 {
		wait = JoinFormWait
	}
	if after == nil {
		after = func(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending == nil {
		g.pending = map[string]func() bool{}
	}
	g.pending[queryID] = after(wait, func() {
		if g.settle(queryID) {
			g.answer(context.Background(), queryID)
		}
	})
}

// settle forgets a waiting query; false when it was not waiting (unknown, or settled already).
func (g *JoinGuard) settle(queryID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	stop, ok := g.pending[queryID]
	if !ok {
		return false
	}
	delete(g.pending, queryID)
	stop()
	return true
}
