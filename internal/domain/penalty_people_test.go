package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (p *penaltyEnv) seen(chat domain.Chat, ext, name, username string) {
	p.t.Helper()
	p.must(p.r.Penalties.SeeMember(ctx, domain.SeenMember{ChatID: chat.ID, Messenger: "telegram", ExternalUserID: ext,
		Name: name, Username: username, LastSeenAt: p.clock.t}))
}

func TestSearchPeople(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	olena := p.mkUser("+380500000020", func(u *domain.User) { u.FirstName, u.LastName = "Олена", "Тестова" })
	p.link(olena, "2000020")
	p.seen(p.yard, "2000020", "Olena T", "olena_t")
	p.seen(p.yard, "2000030", "Іван Бачений", "ivan_seen")
	p.seen(p.yard2, "2000030", "Іван Бачений", "ivan_seen")
	all := viewerWith(domain.PermAll)

	hits, err := p.pen.SearchPeople(ctx, "олена", 20, all)
	p.must(err)
	if len(hits) != 1 || hits[0].UserID == nil || *hits[0].UserID != olena.ID || hits[0].ExternalUserID != "2000020" ||
		hits[0].Name != "Олена Тестова" || len(hits[0].ChatIDs) != 1 {
		t.Fatalf("registered = %+v", hits)
	}
	hits, err = p.pen.SearchPeople(ctx, "ІВАН", 20, all)
	p.must(err)
	if len(hits) != 1 || hits[0].UserID != nil || hits[0].Username != "ivan_seen" || len(hits[0].ChatIDs) != 2 {
		t.Fatalf("seen = %+v", hits)
	}
	hits, err = p.pen.SearchPeople(ctx, "@ivan_s", 20, all)
	p.must(err)
	if len(hits) != 1 || hits[0].ExternalUserID != "2000030" {
		t.Fatalf("by username = %+v", hits)
	}
	hits, err = p.pen.SearchPeople(ctx, "olena_t", 20, all)
	p.must(err)
	if len(hits) != 1 || hits[0].UserID == nil {
		t.Fatalf("seen username of a registered person = %+v (one hit, registered)", hits)
	}
	if hits, _ := p.pen.SearchPeople(ctx, "і", 20, all); len(hits) != 0 {
		t.Errorf("one letter = %+v", hits)
	}

	// The phone and the username are personal contacts (R17): searched only for a viewer with people.contacts.
	hits, err = p.pen.SearchPeople(ctx, "500000020", 20, all)
	p.must(err)
	if len(hits) != 1 || hits[0].UserID == nil || *hits[0].UserID != olena.ID {
		t.Fatalf("by phone with people.contacts = %+v", hits)
	}
	moderator := viewerWith(domain.PermPenaltiesManage)
	for _, q := range []string{"500000020", "+380500000020", "@ivan_s", "olena_t"} {
		if hits, err := p.pen.SearchPeople(ctx, q, 20, moderator); err != nil || len(hits) != 0 {
			t.Errorf("%q without people.contacts = %+v, %v; want nothing", q, hits, err)
		}
	}
	hits, err = p.pen.SearchPeople(ctx, "олена", 20, moderator)
	p.must(err)
	if len(hits) != 1 || hits[0].ExternalUserID != "2000020" {
		t.Errorf("by name without people.contacts = %+v", hits)
	}
	hits, err = p.pen.SearchPeople(ctx, "ІВАН", 20, moderator)
	p.must(err)
	if len(hits) != 1 || hits[0].ExternalUserID != "2000030" {
		t.Errorf("a seen member by name without people.contacts = %+v", hits)
	}
}

func TestPersonChats(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	e.seen(e.yard, targetTG, "Test Person", "")
	e.mod.admins[targetTG] = true
	cs, err := e.pen.PersonChats(ctx, "telegram", targetTG, domain.PenaltyMute)
	e.must(err)
	byID := map[int64]domain.PersonChat{}
	for _, c := range cs {
		byID[c.ChatID] = c
	}
	if len(cs) != 3 || !byID[e.yard.ID].Seen || byID[e.yard2.ID].Seen || byID[e.basic.ID].DisabledReason != "needs_supergroup" ||
		byID[e.yard.ID].DisabledReason != "chat_admin" {
		t.Fatalf("chats = %+v", cs)
	}
	e.mod.admins[targetTG] = false
	cs, err = e.pen.PersonChats(ctx, "telegram", targetTG, domain.PenaltyWarning)
	e.must(err)
	for _, c := range cs {
		if c.DisabledReason != "" {
			t.Errorf("warning: %+v", c)
		}
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule, r.Note = e.cite(e.yardRules, 1, "3.1"), "rude"
	pv, err := e.pen.Preview(ctx, r)
	e.must(err)
	if pv.Notice == nil || !strings.Contains(*pv.Notice, "No insults") || !strings.Contains(*pv.Notice, "rude") ||
		!strings.Contains(*pv.Notice, e.yard.Title) {
		t.Fatalf("preview = %+v", pv)
	}
	e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err = e.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: false, QuickDurations: []string{"1h"}}, e.a)
	e.must(err)
	pv, err = e.pen.Preview(ctx, r)
	e.must(err)
	if pv.Notice != nil || pv.Warnings != 1 {
		t.Fatalf("notices off = %+v", pv)
	}
}

func TestPersonPaging(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	for range 3 {
		p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	}
	_, vs, total, err := p.pen.Person(ctx, "telegram", targetTG, 2, 2)
	p.must(err)
	if total != 3 || len(vs) != 1 {
		t.Fatalf("page 2 = %d of %d", len(vs), total)
	}
	u := p.mkUser("+380500000021")
	p.link(u, targetTG)
	vs, total, err = p.pen.ForUser(ctx, u.ID, 2, 0)
	p.must(err)
	if total != 3 || len(vs) != 2 {
		t.Fatalf("user page 1 = %d of %d", len(vs), total)
	}
}

func TestPersonChatsUnreachableChat(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	e.mod.adminErr = map[string]error{yard2TG: errors.New("Bad Request: chat not found")}
	cs, err := e.pen.PersonChats(ctx, "telegram", targetTG, domain.PenaltyMute)
	e.must(err)
	for _, c := range cs {
		switch c.ChatID {
		case e.yard2.ID:
			if c.DisabledReason != "unreachable" {
				t.Errorf("broken chat = %+v", c)
			}
		case e.yard.ID:
			if c.DisabledReason != "" {
				t.Errorf("working chat = %+v", c)
			}
		}
	}
}
