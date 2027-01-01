// Package telegram connects Homelander to Telegram: it implements
// domain.Messenger and turns updates into domain calls. Private chats handle
// activation; chats and topics the bot is in are reported to domain.ChatEvents;
// messages from accepted groups go to a GroupSink and are never answered (how
// the bot reacts to them is configured later as flows).
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/obs"
)

// API is the subset of *gotgbot.Bot this package uses.
type API interface {
	GetMe(opts *gotgbot.GetMeOpts) (*gotgbot.User, error)
	GetUpdates(opts *gotgbot.GetUpdatesOpts) ([]gotgbot.Update, error)
	SendMessage(chatID int64, text string, opts *gotgbot.SendMessageOpts) (*gotgbot.Message, error)
	SendPhoto(chatID int64, photo gotgbot.InputFileOrString, opts *gotgbot.SendPhotoOpts) (*gotgbot.Message, error)
	SendDocument(chatID int64, document gotgbot.InputFileOrString, opts *gotgbot.SendDocumentOpts) (*gotgbot.Message, error)
	SetWebhook(url string, opts *gotgbot.SetWebhookOpts) (bool, error)
	DeleteWebhook(opts *gotgbot.DeleteWebhookOpts) (bool, error)
	SetMyCommands(commands []gotgbot.BotCommand, opts *gotgbot.SetMyCommandsOpts) (bool, error)
	DeleteMyCommands(opts *gotgbot.DeleteMyCommandsOpts) (bool, error)
	LeaveChat(chatId int64, opts *gotgbot.LeaveChatOpts) (bool, error)
	GetChatMember(chatId int64, userId int64, opts *gotgbot.GetChatMemberOpts) (gotgbot.ChatMember, error)
	RestrictChatMember(chatId int64, userId int64, permissions gotgbot.ChatPermissions, opts *gotgbot.RestrictChatMemberOpts) (bool, error)
	BanChatMember(chatId int64, userId int64, opts *gotgbot.BanChatMemberOpts) (bool, error)
	UnbanChatMember(chatId int64, userId int64, opts *gotgbot.UnbanChatMemberOpts) (bool, error)
	DeleteMessages(chatId int64, messageIds []int64, opts *gotgbot.DeleteMessagesOpts) (bool, error)
	AnswerCallbackQuery(callbackQueryId string, opts *gotgbot.AnswerCallbackQueryOpts) (bool, error)
	EditMessageText(opts *gotgbot.EditMessageTextOpts) (*gotgbot.Message, bool, error)
	EditMessageMedia(media gotgbot.InputMedia, opts *gotgbot.EditMessageMediaOpts) (*gotgbot.Message, bool, error)
	PinChatMessage(chatId int64, messageId int64, opts *gotgbot.PinChatMessageOpts) (bool, error)
	UnpinChatMessage(chatId int64, opts *gotgbot.UnpinChatMessageOpts) (bool, error)
	ApproveChatJoinRequest(chatId int64, userId int64, opts *gotgbot.ApproveChatJoinRequestOpts) (bool, error)
	DeclineChatJoinRequest(chatId int64, userId int64, opts *gotgbot.DeclineChatJoinRequestOpts) (bool, error)
	CreateChatInviteLink(chatId int64, opts *gotgbot.CreateChatInviteLinkOpts) (*gotgbot.ChatInviteLink, error)
	SetChatMemberTag(chatId int64, userId int64, opts *gotgbot.SetChatMemberTagOpts) (bool, error)
	SendChatJoinRequestWebApp(chatJoinRequestQueryId string, webAppUrl string, opts *gotgbot.SendChatJoinRequestWebAppOpts) (bool, error)
	AnswerChatJoinRequestQuery(chatJoinRequestQueryId string, result string, opts *gotgbot.AnswerChatJoinRequestQueryOpts) (bool, error)
}

// Activator links a Telegram account to the user with the verified phone and
// hands a linked, active user a one-time login link to the cabinet.
type Activator interface {
	ActivateChannel(ctx context.Context, typ, externalID, chatID, username, name, verifiedPhone string) (domain.Activation, error)
	// CabinetLink gives domain.ErrNotFound when the account is not linked to an active user.
	CabinetLink(ctx context.Context, typ, externalID string) (domain.User, string, error)
}

// GroupMessage is a messenger-neutral copy of a message seen in a group.
type GroupMessage struct {
	ChatID, ChatTitle, MessageID, ThreadID               string // ThreadID: forum topic, "" outside topics
	FromExternalID, FromUsername, FromName, LanguageCode string
	FromBot                                              bool
	AnonymousAdmin                                       bool                  // posted on behalf of the chat
	FromTag                                              string                // the sender's member tag or custom title in the group, "" = none
	Joined                                               []domain.GroupMember  // who joined or was added (member_joined)
	Text                                                 string                // the text, or a media caption
	Kind                                                 string                // text, photo, video, sticker, voice, document, member_joined, member_left, other
	Files                                                []domain.IncomingFile // the photo or document it carries
	At                                                   time.Time
	Reply                                                *GroupMessage // the replied message, one level deep
}

// Event is the message as the domain sees it.
func (g GroupMessage) Event() domain.GroupEvent {
	e := domain.GroupEvent{Messenger: Type, ChatID: g.ChatID, MessageID: g.MessageID, ThreadID: g.ThreadID,
		FromExternalID: g.FromExternalID, FromName: g.FromName, FromUsername: g.FromUsername, FromBot: g.FromBot,
		AnonymousAdmin: g.AnonymousAdmin, FromTag: g.FromTag, Joined: g.Joined, Text: g.Text, Kind: g.Kind, Files: g.Files, At: g.At}
	if g.Reply != nil {
		r := g.Reply.Event()
		e.Reply = &r
	}
	return e
}

// EventSink passes group messages to a domain sink.
type EventSink struct {
	Sink interface {
		OnGroupEvent(ctx context.Context, e domain.GroupEvent)
	}
}

// OnGroupMessage hands m over as a domain event.
func (s EventSink) OnGroupMessage(ctx context.Context, m GroupMessage) {
	s.Sink.OnGroupEvent(ctx, m.Event())
}

// GroupSink receives group messages.
type GroupSink interface {
	OnGroupMessage(ctx context.Context, m GroupMessage)
}

// NopSink drops group messages; it is what M1 wires.
type NopSink struct{}

// OnGroupMessage does nothing.
func (NopSink) OnGroupMessage(context.Context, GroupMessage) {}

// Type is the channel type stored for Telegram accounts.
const Type = "telegram"

// Bot is the Telegram adapter.
type Bot struct {
	api       API
	act       Activator
	chats     domain.ChatEvents
	sink      GroupSink
	callbacks Callbacks
	buttons   []buttonRoute
	starts    []startRoute
	commands  []commandRoute
	dynamic   []domain.DynamicCommandHandler
	texts     []domain.TextHandler
	locations []domain.LocationHandler
	noCabinet func(ctx context.Context, u domain.User) bool
	// fileHandlers take private photos and documents; files reads them.
	fileHandlers []domain.FileHandler
	files        Files
	messages     domain.MessageHandler
	members      Members
	joins        JoinRequests
	guard        JoinGuard
	tr           *i18n.Bundle
	locales      []string
	publicURL    string
	username     string
	botID        int64
	log          *slog.Logger
	updates      metric.Float64Histogram // nil until Instrument
	// How long Send waits for Telegram: a photo upload of a few MB needs
	// far more than gotgbot's default 5 s on a slow uplink.
	sendTimeout, photoTimeout time.Duration
	// /rules: the rules pages, when it was last answered per chat/topic, and the clock.
	// notice is said before the phone is asked for (the personal data notice); nil says nothing.
	notice  func(ctx context.Context, lang string) string
	rulesMu sync.Mutex
	rules   RulesProvider
	rulesAt map[string]time.Time
	now     func() time.Time
}

// Send timeouts.
const (
	SendTimeout  = 20 * time.Second
	PhotoTimeout = 60 * time.Second
	// FileTimeout is for documents up to Telegram's 50 MB on a slow uplink.
	FileTimeout = 5 * time.Minute
	// AmbiguousRetry is how long the outbox waits before resending after a
	// send timed out: Telegram may have posted it already, so a quick resend
	// would likely duplicate it in the chat.
	AmbiguousRetry = 15 * time.Minute
)

var _ domain.Messenger = (*Bot)(nil)

// New asks Telegram for the bot's username and returns the adapter.
func New(api API, act Activator, chats domain.ChatEvents, sink GroupSink, tr *i18n.Bundle, publicURL string, log *slog.Logger) (*Bot, error) {
	return NewWithLocales(api, act, chats, sink, tr, []string{"uk", "en"}, publicURL, log)
}

// NewWithLocales is New with the list of locales the bot's command menu is set for.
func NewWithLocales(api API, act Activator, chats domain.ChatEvents, sink GroupSink, tr *i18n.Bundle, locales []string, publicURL string, log *slog.Logger) (*Bot, error) {
	me, err := api.GetMe(nil)
	if err != nil {
		return nil, fmt.Errorf("telegram getMe: %w", err)
	}
	if sink == nil {
		sink = NopSink{}
	}
	return &Bot{api: api, act: act, chats: chats, sink: sink, tr: tr, locales: locales, publicURL: strings.TrimRight(publicURL, "/"),
		username: me.Username, botID: me.Id, log: log, sendTimeout: SendTimeout, photoTimeout: PhotoTimeout, now: time.Now}, nil
}

// Type returns "telegram".
func (b *Bot) Type() string { return Type }

// Username is the bot's Telegram username.
func (b *Bot) Username() string { return b.username }

// BotURL is the public link to the bot.
func (b *Bot) BotURL() string { return "https://t.me/" + b.username }

func (b *Bot) reply(chatID int64, text string, markup gotgbot.ReplyMarkup) {
	if _, err := b.api.SendMessage(chatID, text, &gotgbot.SendMessageOpts{ReplyMarkup: markup}); err != nil {
		b.log.Warn("telegram send failed", "err", err)
	}
}

// HandleUpdate processes one update.
func (b *Bot) HandleUpdate(ctx context.Context, u gotgbot.Update) {
	if b.updates != nil {
		start := time.Now()
		defer func() {
			b.updates.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("update", updateKind(u))))
		}()
	}
	b.handleUpdate(ctx, u)
}

// Instrument makes the bot's instruments from m: updates by kind and how
// long each takes to handle. Call it before updates arrive.
func (b *Bot) Instrument(m metric.Meter) {
	b.updates = obs.Must(obs.Meter(m).Float64Histogram("homelander.telegram.update.duration", metric.WithUnit("s"),
		metric.WithDescription("Telegram updates by kind (private, group, callback, member) and how long each took."), obs.Seconds))
}

// updateKind names an update for metrics.
func updateKind(u gotgbot.Update) string {
	switch {
	case u.MyChatMember != nil:
		return "my_chat_member"
	case u.ChatMember != nil:
		return "chat_member"
	case u.CallbackQuery != nil:
		return "callback"
	case u.ChatJoinRequest != nil:
		return "join_request"
	case u.Message == nil:
		return "other"
	case u.Message.Chat.Type == "private":
		return "private"
	case u.Message.Chat.Type == "group" || u.Message.Chat.Type == "supergroup":
		return "group"
	}
	return "other"
}

func (b *Bot) handleUpdate(ctx context.Context, u gotgbot.Update) {
	if u.MyChatMember != nil {
		b.handleMyChatMember(ctx, u.MyChatMember)
		return
	}
	if u.ChatMember != nil {
		b.handleChatMember(ctx, u.ChatMember)
		return
	}
	if u.CallbackQuery != nil {
		b.handleCallback(ctx, u.CallbackQuery)
		return
	}
	if u.ChatJoinRequest != nil {
		b.handleJoinRequest(ctx, u.ChatJoinRequest)
		return
	}
	m := u.Message
	if m == nil {
		return
	}
	switch m.Chat.Type {
	case "private":
		if m.From != nil {
			b.handlePrivate(ctx, m)
		}
	case "group", "supergroup":
		b.handleGroup(ctx, m)
	}
}

// anonymousAdminID is GroupAnonymousBot, the sender of messages admins post on behalf of the chat.
const anonymousAdminID = 1087968824

func groupMessage(m *gotgbot.Message) GroupMessage {
	g := GroupMessage{
		ChatID: strconv.FormatInt(m.Chat.Id, 10), ChatTitle: m.Chat.Title, MessageID: strconv.FormatInt(m.MessageId, 10),
		Text: m.Text, Kind: messageKind(m), At: time.Unix(m.Date, 0).UTC(),
	}
	if g.Text == "" {
		g.Text = m.Caption
	}
	if f, ok := incomingFile(m); ok {
		g.Files = []domain.IncomingFile{f}
	}
	if m.From != nil {
		g.FromExternalID, g.FromUsername = strconv.FormatInt(m.From.Id, 10), m.From.Username
		g.FromName = strings.TrimSpace(m.From.FirstName + " " + m.From.LastName)
		g.LanguageCode, g.FromBot = m.From.LanguageCode, m.From.IsBot
		g.AnonymousAdmin = m.From.Id == anonymousAdminID || (m.SenderChat != nil && m.SenderChat.Id == m.Chat.Id)
		g.FromTag = m.SenderTag
	}
	for _, u := range m.NewChatMembers {
		g.Joined = append(g.Joined, domain.GroupMember{ExternalID: strconv.FormatInt(u.Id, 10), Username: u.Username,
			Name: strings.TrimSpace(u.FirstName + " " + u.LastName), Bot: u.IsBot})
	}
	if m.IsTopicMessage && m.MessageThreadId != 0 {
		g.ThreadID = strconv.FormatInt(m.MessageThreadId, 10)
	}
	// In a forum a message that replies to nothing points at its topic's
	// creation; that is not a reply.
	if r := m.ReplyToMessage; r != nil && r.ForumTopicCreated == nil {
		rg := groupMessage(r)
		rg.Reply = nil
		g.Reply = &rg
	}
	return g
}

func messageKind(m *gotgbot.Message) string {
	switch {
	case len(m.NewChatMembers) > 0:
		return "member_joined"
	case m.LeftChatMember != nil:
		return "member_left"
	case m.Text != "":
		return "text"
	case len(m.Photo) > 0:
		return "photo"
	case m.Video != nil || m.Animation != nil || m.VideoNote != nil:
		return "video"
	case m.Sticker != nil:
		return "sticker"
	case m.Voice != nil || m.Audio != nil:
		return "voice"
	case m.Document != nil:
		return "document"
	}
	return "other"
}

func (b *Bot) handlePrivate(ctx context.Context, m *gotgbot.Message) {
	lang := b.tr.Pick(m.From.LanguageCode)
	switch {
	case m.Contact != nil:
		b.handleContact(ctx, m, lang)
	case m.Text == "/start" || strings.HasPrefix(m.Text, "/start "):
		if !b.routeStart(ctx, m) {
			b.askContact(ctx, m.Chat.Id, lang)
		}
	case m.Text == "" && (len(m.Photo) > 0 || m.Document != nil):
		if !b.takePrivateFile(ctx, m) && !b.takePrivateMessage(ctx, m) {
			b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
		}
	case m.Location != nil:
		if !b.takeLocation(ctx, m) {
			b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
		}
	case b.isCommand(m.Text, "cabinet"):
		b.handleCabinet(ctx, m, lang)
	case b.isCommand(m.Text, "penalties") && b.callbacks != nil:
		if err := b.callbacks.OnPenaltiesCommand(ctx, Type, strconv.FormatInt(m.From.Id, 10)); err != nil {
			if !errors.Is(err, domain.ErrForbidden) {
				b.log.Warn("telegram /penalties failed", "err", err)
			}
			b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
		}
	case b.isCommand(m.Text, "rules"):
		if !b.handleRules(ctx, m, "", "") {
			b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
		}
	default:
		if handled, taken := b.routeCommand(ctx, m); handled {
			if !taken {
				b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
			}
			return
		}
		if !b.takePrivateText(ctx, m) && (m.ForwardOrigin == nil || !b.takePrivateMessage(ctx, m)) {
			b.reply(m.Chat.Id, b.tr.T(lang, "bot.help", nil, nil), nil)
		}
	}
}

// takePrivateText offers a non-command text to the modules waiting for one, then to the callbacks;
// true when one took it.
func (b *Bot) takePrivateText(ctx context.Context, m *gotgbot.Message) bool {
	if m.Text == "" || strings.HasPrefix(m.Text, "/") {
		return false
	}
	for _, h := range b.texts {
		taken, err := h.OnText(ctx, Type, strconv.FormatInt(m.From.Id, 10), m.Text)
		if err != nil {
			b.log.Warn("telegram private text not handled", "err", err)
		}
		if taken {
			return true
		}
	}
	if b.callbacks == nil {
		return false
	}
	taken, err := b.callbacks.OnPrivateText(ctx, Type, strconv.FormatInt(m.From.Id, 10), m.Text)
	if err != nil {
		b.log.Warn("telegram private text not handled", "err", err)
		return false
	}
	return taken
}

// HandleLocation offers h the places on the map people send in private; register before Run.
func (b *Bot) HandleLocation(h domain.LocationHandler) { b.locations = append(b.locations, h) }

func (b *Bot) takeLocation(ctx context.Context, m *gotgbot.Message) bool {
	for _, h := range b.locations {
		taken, err := h.OnLocation(ctx, Type, strconv.FormatInt(m.From.Id, 10), m.Location.Latitude, m.Location.Longitude)
		if err != nil {
			b.log.Warn("telegram location not handled", "err", err)
		}
		if taken {
			return true
		}
	}
	return false
}

// HandleMessages offers h the private messages nothing waited for: forwarded ones, and photos and documents.
func (b *Bot) HandleMessages(h domain.MessageHandler) { b.messages = h }

func (b *Bot) takePrivateMessage(ctx context.Context, m *gotgbot.Message) bool {
	if b.messages == nil {
		return false
	}
	taken, err := b.messages.OnMessage(ctx, Type, strconv.FormatInt(m.From.Id, 10), strconv.FormatInt(m.Chat.Id, 10), incomingMessage(m))
	if err != nil {
		b.log.Warn("telegram private message not handled", "err", err)
	}
	return taken
}

// incomingMessage is a private message as something to hand over: who first wrote a forwarded one (not when they hide
// their account), or the person who sent it.
func incomingMessage(m *gotgbot.Message) domain.IncomingMessage {
	out := domain.IncomingMessage{Text: m.Text, FromExternalID: strconv.FormatInt(m.From.Id, 10), At: time.Unix(m.Date, 0).UTC()}
	if out.Text == "" {
		out.Text = m.Caption
	}
	if f, ok := incomingFile(m); ok {
		out.Files = []domain.IncomingFile{f}
	}
	if m.ForwardOrigin != nil {
		o := m.ForwardOrigin.MergeMessageOrigin()
		out.FromExternalID, out.At = "", time.Unix(o.Date, 0).UTC()
		if o.SenderUser != nil && !o.SenderUser.IsBot {
			out.FromExternalID = strconv.FormatInt(o.SenderUser.Id, 10)
		}
	}
	return out
}

// isCommand reports whether text is /name, /name@<this bot> or either
// followed by arguments.
func (b *Bot) isCommand(text, name string) bool {
	word, _, _ := strings.Cut(text, " ")
	return word == "/"+name || strings.EqualFold(word, "/"+name+"@"+b.username)
}

// SetNoCabinet sets who gets no /cabinet in their menu (guests of the community). Call it before the bot gets updates.
func (b *Bot) SetNoCabinet(f func(ctx context.Context, u domain.User) bool) { b.noCabinet = f }

// SetStartNotice sets what the bot says under its request for a phone number. Call it before the
// bot gets updates.
func (b *Bot) SetStartNotice(f func(ctx context.Context, lang string) string) { b.notice = f }

// askContact asks for the phone number with the contact button (the /start answer).
func (b *Bot) askContact(ctx context.Context, chatID int64, lang string) {
	text := b.tr.T(lang, "bot.start.prompt", nil, nil)
	if b.notice != nil {
		if n := b.notice(ctx, lang); n != "" {
			text += "\n\n" + n
		}
	}
	b.reply(chatID, text, contactKeyboard(b.tr.T(lang, "bot.start.button", nil, nil)))
}

// contactKeyboard is one button that shares the person's own phone.
func contactKeyboard(button string) gotgbot.ReplyKeyboardMarkup {
	return gotgbot.ReplyKeyboardMarkup{
		Keyboard:        [][]gotgbot.KeyboardButton{{{Text: button, RequestContact: true}}},
		ResizeKeyboard:  true,
		OneTimeKeyboard: true,
	}
}

// handleCabinet answers /cabinet with a one-time login link for a linked,
// active user; anyone else is asked to connect their account as on /start.
func (b *Bot) handleCabinet(ctx context.Context, m *gotgbot.Message, lang string) {
	user, url, err := b.act.CabinetLink(ctx, Type, strconv.FormatInt(m.From.Id, 10))
	switch {
	case errors.Is(err, domain.ErrNotFound):
		b.askContact(ctx, m.Chat.Id, lang)
		return
	case errors.Is(err, domain.ErrGuestOnly):
		if user.Locale != "" {
			lang = b.tr.Pick(user.Locale)
		}
		b.reply(m.Chat.Id, b.tr.T(lang, "bot.guest.noCabinet", nil, nil), nil)
		return
	case errors.Is(err, domain.ErrRateLimited):
		b.reply(m.Chat.Id, b.tr.T(lang, "bot.rateLimited", nil, nil), nil)
		return
	case err != nil:
		b.log.Error("telegram cabinet link failed", "err", err)
		b.reply(m.Chat.Id, b.tr.T(lang, "common.error.internal", nil, nil), nil)
		return
	}
	if user.Locale != "" {
		lang = b.tr.Pick(user.Locale)
	}
	b.offerLink(m.Chat.Id, b.tr.T(lang, "bot.cabinet.offer", nil, nil), b.tr.T(lang, "bot.cabinet.button", nil, nil), url, nil)
}

func (b *Bot) handleContact(ctx context.Context, m *gotgbot.Message, lang string) {
	remove := gotgbot.ReplyKeyboardRemove{RemoveKeyboard: true}
	if m.Contact.UserId == 0 || m.Contact.UserId != m.From.Id {
		b.reply(m.Chat.Id, b.tr.T(lang, "bot.contact.notOwn", nil, nil), remove)
		return
	}
	act, err := b.act.ActivateChannel(ctx, Type, strconv.FormatInt(m.From.Id, 10), strconv.FormatInt(m.Chat.Id, 10),
		m.From.Username, strings.TrimSpace(m.From.FirstName+" "+m.From.LastName), m.Contact.PhoneNumber)
	res, user := act.Result, act.User
	if err == nil {
		// Why an activation went the way it did, for the admins' support questions; never the phone itself.
		b.log.Info("telegram contact", "result", string(res), "reason", act.Reason, "user", user.ID,
			"has_username", m.From.Username != "")
	}
	if err == nil && res != domain.NotRegistered && user.Locale != "" {
		lang = b.tr.Pick(user.Locale)
	}
	if err == nil && res == domain.ApplyLink {
		b.offerApplication(m.Chat.Id, lang, act.RegistrationURL)
		return
	}
	if err == nil && res == domain.Activated && b.offerFirstLogin(ctx, m, lang, "bot.activatedLink", user) {
		return
	}
	if err == nil && res == domain.InvitationAccepted && b.offerFirstLogin(ctx, m, lang, "bot.invitation.accepted", user) {
		return
	}
	var key string
	var data map[string]any
	switch {
	case errors.Is(err, domain.ErrRateLimited):
		key = "bot.rateLimited"
	case err != nil:
		b.log.Error("telegram activation failed", "err", err)
		key = "common.error.internal"
	case res == domain.Activated:
		key, data = "bot.activated", map[string]any{"Name": user.FirstName, "URL": b.publicURL}
	case res == domain.BootstrapAdmin:
		key, data = "bot.bootstrap", map[string]any{"URL": b.publicURL + "/admin"}
	case res == domain.AlreadyConnected:
		key = "bot.alreadyConnected"
	case res == domain.PendingApproval:
		key = "bot.pending"
	case res == domain.PendingLinked:
		key = "bot.pendingLinked"
	case res == domain.InvitationAccepted:
		key, data = "bot.invitation.accepted", map[string]any{"Name": user.FirstName}
	case res == domain.InvitationRefused:
		key = "bot.invitation.invalid" // the one neutral answer, never the registration form
	case res == domain.GuestPassGranted:
		key = "bot.guest.granted"
	case res == domain.GuestPassRefused:
		key = "bot.guest.invalid"
	case res == domain.OutsiderKnown:
		key = "notify.vehicles.outsider.thanks"
	case res == domain.DoorPhoneTaken:
		key = "notify.doorbell.bot.thanks"
	case res == domain.DoorRefused:
		key = "notify.doorbell.bot.invalid"
	case res == domain.PetRefused:
		key = "notify.pets.bot.invalid"
	case res == domain.OutsiderRefused:
		key = "notify.vehicles.outsider.invalid"
	default:
		key = "bot.notRegistered"
	}
	b.reply(m.Chat.Id, b.tr.T(lang, key, data, nil), remove)
	if err == nil && act.Then != nil { // apart: one message can't both remove the contact keyboard and carry buttons
		if _, err := b.Send(ctx, domain.Destination{ChatID: strconv.FormatInt(m.Chat.Id, 10)}, *act.Then); err != nil {
			b.log.Warn("telegram message after activation failed", "err", err)
		}
	}
}

// offerFirstLogin greets a just-activated person (or one who accepted an
// invitation) with the text key and a one-time login link to the cabinet, so
// the first visit needs no code: a link opened in Telegram's in-app browser
// hides the chat the code would come to. False when no link could be made;
// the caller then sends the plain greeting.
func (b *Bot) offerFirstLogin(ctx context.Context, m *gotgbot.Message, lang, key string, user domain.User) bool {
	_, url, err := b.act.CabinetLink(ctx, Type, strconv.FormatInt(m.From.Id, 10))
	if err != nil {
		b.log.Warn("telegram first login link failed", "err", err)
		return false
	}
	b.offerLink(m.Chat.Id, b.tr.T(lang, key, map[string]any{"Name": user.FirstName}, nil),
		b.tr.T(lang, "bot.cabinet.button", nil, nil), url, gotgbot.ReplyKeyboardRemove{RemoveKeyboard: true})
	return true
}

// offerApplication sends the registration form as a Mini App button: it opens
// inside Telegram, and the form finds the proven phone by the account that
// opened it, so the link's token stays out of the URL. A link that is not
// https goes in the text (Telegram refuses such buttons). The contact keyboard
// was one-time, so it is already hidden.
func (b *Bot) offerApplication(chatID int64, lang, url string) {
	text, button := b.tr.T(lang, "bot.apply.offer", nil, nil), b.tr.T(lang, "bot.apply.button", nil, nil)
	if !strings.HasPrefix(url, "https://") {
		b.offerLink(chatID, text, button, url, gotgbot.ReplyKeyboardRemove{RemoveKeyboard: true})
		return
	}
	form, _, _ := strings.Cut(url, "#")
	b.reply(chatID, text, gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{
		{Text: button, WebApp: &gotgbot.WebAppInfo{Url: form}}}}})
}

// offerLink sends text with url as an inline button, or url in the text when
// it is not https (Telegram refuses such buttons); plain is the markup of the
// text-only message.
func (b *Bot) offerLink(chatID int64, text, button, url string, plain gotgbot.ReplyMarkup) {
	if !strings.HasPrefix(url, "https://") {
		b.reply(chatID, text+"\n"+url, plain)
		return
	}
	b.reply(chatID, text, gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{{Text: button, Url: url}}}})
}

// legacyMenuLocales are languages an earlier program may have set a default
// menu for; their default-scope menus are removed.
var legacyMenuLocales = []string{"", "uk", "en", "ru"}

// SetCommands sets the default menu of private chats, /start only, in every
// locale (people get their own menus per chat, SetChatMenu), offers /rules in
// groups while there is a default rules page, and removes menus other software
// left in the default scope.
func (b *Bot) SetCommands(ctx context.Context) error {
	for _, lang := range legacyMenuLocales {
		if _, err := b.api.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeDefault{}, LanguageCode: lang}); err != nil {
			return fmt.Errorf("telegram deleteMyCommands %q: %w", lang, err)
		}
	}
	rules, err := b.hasRules(ctx)
	if err != nil {
		return err
	}
	// A stranger's menu: what anyone may use.
	menu := func(lang string) []gotgbot.BotCommand {
		return []gotgbot.BotCommand{{Command: "start", Description: b.tr.T(lang, "bot.commands.start", nil, nil)}}
	}
	if err := b.setGroupMenu(rules); err != nil {
		return err
	}
	if _, err := b.api.SetMyCommands(menu(b.tr.Default()), &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllPrivateChats{}}); err != nil {
		return fmt.Errorf("telegram setMyCommands: %w", err)
	}
	// A language the community turned off gets no menu of its own: its
	// speakers see the default one.
	enabled := b.tr.Enabled()
	for _, lang := range b.tr.Supported() {
		if !slices.Contains(enabled, lang) {
			if _, err := b.api.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllPrivateChats{}, LanguageCode: lang}); err != nil {
				return fmt.Errorf("telegram deleteMyCommands %q: %w", lang, err)
			}
			continue
		}
		if _, err := b.api.SetMyCommands(menu(lang), &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllPrivateChats{}, LanguageCode: lang}); err != nil {
			return fmt.Errorf("telegram setMyCommands %q: %w", lang, err)
		}
	}
	return nil
}

// hasRules reports whether there is a default rules page for /rules.
func (b *Bot) hasRules(ctx context.Context) (bool, error) {
	p := b.rulesProvider()
	if p == nil {
		return false, nil
	}
	ok, err := p.HasDefault(ctx)
	if err != nil {
		return false, fmt.Errorf("rules page: %w", err)
	}
	return ok, nil
}

// SetChatMenu sets u's own menu in their private chat (roles and access §7), in their language: /start, /cabinet,
// /rules while there is a default rules page, and the routed commands u may use. Errors are *domain.SendError.
func (b *Bot) SetChatMenu(ctx context.Context, chatID string, u domain.User) error {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", chatID, err)}
	}
	rules, err := b.hasRules(ctx)
	if err != nil {
		return &domain.SendError{Kind: domain.SendRetry, Err: err}
	}
	lang := b.tr.Pick(u.Locale)
	cmds := []gotgbot.BotCommand{
		{Command: "start", Description: b.tr.T(lang, "bot.commands.start", nil, nil)},
	}
	if b.noCabinet == nil || !b.noCabinet(ctx, u) {
		cmds = append(cmds, gotgbot.BotCommand{Command: "cabinet", Description: b.tr.T(lang, "bot.commands.cabinet", nil, nil)})
	}
	if rules {
		cmds = append(cmds, gotgbot.BotCommand{Command: "rules", Description: b.tr.T(lang, "bot.commands.rules", nil, nil)})
	}
	cmds = append(cmds, b.menuCommandsFor(ctx, lang, u)...)
	if _, err := b.api.SetMyCommands(cmds, &gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeChat{ChatId: id},
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		return classifyMenu(err)
	}
	return nil
}

// DeleteChatMenu removes a person's own menu from their chat: the chat shows the default one again. Errors are
// *domain.SendError.
func (b *Bot) DeleteChatMenu(_ context.Context, chatID string) error {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", chatID, err)}
	}
	if _, err := b.api.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeChat{ChatId: id},
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		return classifyMenu(err)
	}
	return nil
}

// classifyMenu is classify for the idempotent menu calls. The long wait classify gives a timeout (so a message is
// not posted twice) is dropped: setting a menu twice does no harm, and the menu worker would take that wait for
// Telegram asking everyone to pause. Only a real 429 keeps its RetryAfter.
func classifyMenu(err error) *domain.SendError {
	se := classify(err)
	var te *gotgbot.TelegramError
	if se.Kind == domain.SendRetry && (!errors.As(err, &te) || te.Code != 429) {
		se.RetryAfter = 0
	}
	return se
}
