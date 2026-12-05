package domain

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

// InviteStartPayload is the bot deep link of an invitation (t.me/<bot>?start=join). The bot has no handler for it:
// it answers as to a plain /start, asking for the phone number, and goes on from there (an account an admin added
// is activated, an unknown number gets the application form with the number already in it).
const InviteStartPayload = "join"

// InviteOrigin is the outbox origin of invitations.
const InviteOrigin = "invite"

// maxInviteText keeps an invitation a short chat message (Telegram allows 4096).
const maxInviteText = 2000

// InviteService posts the invitation to join the community to its chats (admin panel, Invite residents): a text the
// admin can edit and a button that opens the bot. It goes to the chats and topics of the labels picked, never to
// people privately: whoever a label reaches in private is already registered.
type InviteService struct {
	R             Repos
	Now           Clock
	I18n          Translator
	Notifier      *Notifier
	DefaultLocale func(ctx context.Context) string
	BotURL        func() string
}

// InvitePreview is what the send dialog shows: the default text, in the community's language, and the chats the
// labels picked reach.
type InvitePreview struct {
	Text   string
	Places []ChatPlace
}

func (s *InviteService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "en"
}

// DefaultText is the invitation in the community's language, headed by the community's name when it has one.
func (s *InviteService) DefaultText(ctx context.Context) (string, error) {
	loc := s.locale(ctx)
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	text := s.I18n.T(loc, "invite.text", nil, nil)
	if name := reportCommunity(site, loc); name != "" {
		text = name + "\n\n" + text
	}
	return text, nil
}

// chats returns the accepted chats and topics carrying any of the labels; the people they reach are left out.
func (s *InviteService) chats(ctx context.Context, labelIDs []int64) ([]ChatPlace, error) {
	all, err := s.Notifier.LabelPlaces(ctx, labelIDs)
	if err != nil {
		return nil, err
	}
	out := []ChatPlace{}
	for _, p := range all {
		if p.User == 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// Preview returns the default text and the chats the labels reach.
func (s *InviteService) Preview(ctx context.Context, labelIDs []int64) (InvitePreview, error) {
	text, err := s.DefaultText(ctx)
	if err != nil {
		return InvitePreview{}, err
	}
	places, err := s.chats(ctx, labelIDs)
	if err != nil {
		return InvitePreview{}, err
	}
	return InvitePreview{Text: text, Places: places}, nil
}

// joinURL is the bot's deep link of an invitation; "" when the bot is not known yet.
func (s *InviteService) joinURL() string {
	if s.BotURL == nil {
		return ""
	}
	u := strings.TrimRight(s.BotURL(), "/")
	if u == "" || strings.HasSuffix(u, "t.me") {
		return ""
	}
	return u + "?start=" + InviteStartPayload
}

// Post queues the invitation for every chat and topic of the labels, pinned without sound when pin is set, and
// returns how many chats get it.
func (s *InviteService) Post(ctx context.Context, labelIDs []int64, text string, pin bool, a Actor) (int, error) {
	text = strings.TrimSpace(text)
	fields := map[string]string{}
	switch {
	case text == "":
		fields["text"] = "required"
	case utf8.RuneCountInString(text) > maxInviteText:
		fields["text"] = "too_long"
	}
	if len(labelIDs) == 0 {
		fields["labelIds"] = "required"
	}
	if len(fields) > 0 {
		return 0, &ValidationError{Fields: fields}
	}
	join := s.joinURL()
	if join == "" {
		return 0, ErrTryLater
	}
	places, err := s.chats(ctx, labelIDs)
	if err != nil {
		return 0, err
	}
	if len(places) == 0 {
		return 0, &ValidationError{Fields: map[string]string{"labelIds": "no_chats"}}
	}
	msg := OutMessage{Text: text, Pin: pin,
		Buttons: []LinkButton{{Text: s.I18n.T(s.locale(ctx), "invite.button", nil, nil), URL: join}}}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		for _, p := range places {
			if _, err := s.Notifier.QueueAt(ctx, p, msg, InviteOrigin); err != nil {
				return err
			}
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: ActInvitePosted,
			Target: "invite", IP: a.IP, Details: a.AuditDetails(map[string]any{"chats": len(places), "pin": pin, "labelIds": labelIDs})})
	})
	if err != nil {
		return 0, err
	}
	return len(places), nil
}
