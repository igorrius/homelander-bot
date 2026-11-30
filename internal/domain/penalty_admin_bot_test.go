package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (p *penaltyEnv) adminTexts() []domain.OutboxItem {
	p.t.Helper()
	items, err := p.r.Outbox.ListByOrigin(ctx, domain.PenaltyAdminOrigin(p.admin.ID))
	p.must(err)
	return items
}

func (p *penaltyEnv) adminLoc() string {
	if p.admin.Locale != "" {
		return p.admin.Locale
	}
	return "en"
}

func TestActiveToAdminLists(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	var ids []int64
	for _, who := range []string{"2000011", "2000012", "2000013"} {
		r := p.req(domain.PenaltyMute, time.Hour, p.yard)
		r.ExternalUserID, r.Name = who, "Person "+who
		ids = append(ids, p.issue(r).ID)
	}
	p.issue(p.req(domain.PenaltyWarning, 0, p.yard)) // done at once: not active
	p.must(p.pen.ActiveToAdmin(ctx, "telegram", adminTG))
	items := p.adminTexts()
	if len(items) != 1 || items[0].To.ChatID != adminTG {
		t.Fatalf("items = %+v", items)
	}
	m := items[0].Msg
	if len(m.Buttons) != 3 || m.Buttons[0].Data != "pen:lift:"+strconv.FormatInt(ids[2], 10) {
		t.Fatalf("buttons = %+v (newest first)", m.Buttons)
	}
	if !strings.Contains(m.Text, "Person 2000011") || !strings.Contains(m.Text, p.yard.Title) {
		t.Errorf("text = %q", m.Text)
	}
}

func TestActiveToAdminCaps(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.pen.PublicURL = "https://home.example"
	for i := range 25 {
		r := p.req(domain.PenaltyMute, time.Hour, p.yard)
		r.ExternalUserID = strconv.Itoa(3000000 + i)
		p.issue(r)
	}
	p.must(p.pen.ActiveToAdmin(ctx, "telegram", adminTG))
	m := p.adminTexts()[0].Msg
	more := p.pen.I18n.T(p.adminLoc(), "bot.penalty.activeMore", map[string]any{"Count": 5, "URL": "https://home.example/admin/modules/penalties"}, nil)
	if len(m.Buttons) != 20 || !strings.Contains(m.Text, more) {
		t.Errorf("buttons %d text %q, want %q", len(m.Buttons), m.Text, more)
	}
}

func TestActiveToAdminNone(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.must(p.pen.ActiveToAdmin(ctx, "telegram", adminTG))
	if items := p.adminTexts(); len(items) != 1 || items[0].Msg.Text != p.pen.I18n.T(p.adminLoc(), "bot.penalty.activeNone", nil, nil) {
		t.Errorf("items = %+v", items)
	}
}

func TestActiveToAdminNonAdmin(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	if err := p.pen.ActiveToAdmin(ctx, "telegram", targetTG); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-admin = %v", err)
	}
	if len(p.pending()) != 0 {
		t.Error("something was queued")
	}
}

func TestActiveToAdminFitsOneMessage(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.pen.PublicURL = "https://home.example"
	long := strings.Repeat("Дуже довга назва чату ", 6)
	for _, ext := range []string{yardTG, yard2TG} {
		ch := p.chat(ext)
		ch.Title = long
		p.must(p.r.Chats.Update(ctx, &ch))
	}
	for i := range 20 {
		r := p.req(domain.PenaltyMute, time.Hour, p.yard, p.yard2)
		r.ExternalUserID, r.Name = strconv.Itoa(3000000+i), strings.Repeat("Ім'я ", 8)
		p.issue(r)
	}
	p.must(p.pen.ActiveToAdmin(ctx, "telegram", adminTG))
	m := p.adminTexts()[0].Msg
	if n := len([]rune(m.Text)); n > 4000 {
		t.Fatalf("text has %d characters; Telegram takes 4096", n)
	}
	if len(m.Buttons) == 20 || !strings.Contains(m.Text, "https://home.example/admin/modules/penalties") {
		t.Errorf("%d buttons; the rest must point to the panel: %q", len(m.Buttons), m.Text)
	}
}
