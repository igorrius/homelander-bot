package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (c *chatEnv) invites(botURL string) *domain.InviteService {
	n := c.notifier()
	return &domain.InviteService{R: c.r, Now: c.clock.Now, I18n: n.I18n, Notifier: n,
		DefaultLocale: func(_ ctxT) string { return "en" }, BotURL: func() string { return botURL }}
}

func TestInviteGoesToChatsNotPeople(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	s := c.invites("https://t.me/house_bot")
	ch, topic := c.acceptedForum(superGroup, "9")
	l := c.mkLabel("residents")
	c.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, domain.LabelTarget{Type: domain.TargetTopic, ID: topic.ID},
		domain.LabelTarget{Type: domain.TargetUser, ID: c.admin.ID})

	pv, err := s.Preview(ctx, []int64{l.ID})
	if err != nil || len(pv.Places) != 2 || !strings.Contains(pv.Text, "share your phone number") {
		t.Fatalf("preview = %+v, %v; want the chat and its topic and the English text", pv, err)
	}
	for _, p := range pv.Places {
		if p.User != 0 {
			t.Fatalf("preview has a person: %+v", p)
		}
	}

	n, err := s.Post(ctx, []int64{l.ID}, "  Join us  ", true, actor(c.admin))
	if err != nil || n != 2 {
		t.Fatalf("post = %d, %v; want 2 chats", n, err)
	}
	rows := c.pending()
	if len(rows) != 2 {
		t.Fatalf("queued %d rows, want 2", len(rows))
	}
	for _, r := range rows {
		m := r.Msg
		if r.UserID != nil || r.Origin != domain.InviteOrigin || m.Text != "Join us" || !m.Pin || len(m.Buttons) != 1 ||
			m.Buttons[0].URL != "https://t.me/house_bot?start=join" || m.Buttons[0].Text == "" {
			t.Fatalf("row = %+v / %+v", r, m)
		}
	}
	entries, _, err := c.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActInvitePosted}})
	if err != nil || len(entries) != 1 {
		t.Fatalf("audit = %+v, %v", entries, err)
	}
}

func TestInviteRefusals(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	s := c.invites("https://t.me/house_bot")
	people := c.mkLabel("people")
	c.bind(people, domain.LabelTarget{Type: domain.TargetUser, ID: c.admin.ID})

	_, err := s.Post(ctx, nil, " ", false, actor(c.admin))
	wantFields(t, err, map[string]string{"text": "required", "labelIds": "required"})
	_, err = s.Post(ctx, []int64{people.ID}, strings.Repeat("a", 2001), false, actor(c.admin))
	wantFields(t, err, map[string]string{"text": "too_long"})
	_, err = s.Post(ctx, []int64{people.ID}, "Join us", false, actor(c.admin))
	wantFields(t, err, map[string]string{"labelIds": "no_chats"})
	if _, err := c.invites("https://t.me/").Post(ctx, []int64{people.ID}, "Join us", false, actor(c.admin)); !errors.Is(err, domain.ErrTryLater) {
		t.Fatalf("no bot name: err = %v, want try_later", err)
	}
	if len(c.pending()) != 0 {
		t.Fatal("a refused invitation queued something")
	}
}
