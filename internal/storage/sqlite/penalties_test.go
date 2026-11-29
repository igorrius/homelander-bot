package sqlite_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

type penaltyRig struct {
	t      *testing.T
	r      sqlite.Penalties
	chatID int64
	other  int64
}

func newPenaltyRig(t *testing.T) *penaltyRig {
	db := sqlitetest.New(t)
	chats := sqlite.Chats{DB: db}
	mk := func(ext string) int64 {
		c := domain.Chat{Messenger: "telegram", ExternalID: ext, Kind: domain.ChatKindSupergroup, Title: "yard " + ext,
			State: domain.ChatAccepted, BotStatus: domain.BotAdministrator, FirstSeenAt: t0, LastSeenAt: t0}
		if err := chats.Create(ctx, &c); err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	return &penaltyRig{t: t, r: sqlite.Penalties{DB: db}, chatID: mk("-1001"), other: mk("-1002")}
}

func (g *penaltyRig) penalty(kind domain.PenaltyKind, user string) domain.Penalty {
	p := domain.Penalty{Kind: kind, Messenger: "telegram", ExternalUserID: user, NameSnapshot: "Test Person",
		StartsAt: t0, IssuedVia: domain.ViaTelegram, CreatedAt: t0}
	if err := g.r.Create(ctx, &p); err != nil {
		g.t.Fatal(err)
	}
	return p
}

func (g *penaltyRig) row(p domain.Penalty, chatID int64, st domain.PenaltyState, ends *time.Time) domain.PenaltyChat {
	c := domain.PenaltyChat{PenaltyID: p.ID, ChatID: chatID, State: st, EndsAt: ends}
	if err := g.r.AddChat(ctx, &c); err != nil {
		g.t.Fatal(err)
	}
	return c
}

func at(d time.Duration) *time.Time { v := t0.Add(d); return &v }

func TestPenaltyRoundTrip(t *testing.T) {
	g := newPenaltyRig(t)
	src := g.chatID
	p := domain.Penalty{Kind: domain.PenaltyMute, Messenger: "telegram", ExternalUserID: "1000001", NameSnapshot: "Test Person",
		UsernameSnapshot: "tester", StartsAt: t0, EndsAt: at(24 * time.Hour), Note: "rude",
		Evidence:  &domain.Evidence{Kind: "text", Text: "you are all…", At: t0, ChatID: src, MessageID: "77"},
		IssuedVia: domain.ViaTelegram, SourceChatID: &src, SourceMessageID: "77", ConfirmBy: at(10 * time.Minute), CreatedAt: t0}
	if err := g.r.Create(ctx, &p); err != nil || p.ID == 0 {
		t.Fatalf("Create = %v, id %d", err, p.ID)
	}
	got, err := g.r.Get(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Errorf("Get =\n%+v\nwant\n%+v", got, p)
	}
	if got.RulesPageID != nil || got.RulesEdition != nil || got.IssuedBy != nil {
		t.Errorf("citation and issuer must stay nil: %+v", got)
	}
	p.Kind, p.ConfirmBy = domain.PenaltyBan, nil
	if err := g.r.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.r.Get(ctx, p.ID); got.Kind != domain.PenaltyBan || got.ConfirmBy != nil {
		t.Errorf("after update = %+v", got)
	}
}

func TestActiveIn(t *testing.T) {
	g := newPenaltyRig(t)
	mute := g.penalty(domain.PenaltyMute, "1000001")
	g.row(mute, g.chatID, domain.PenaltyActive, at(time.Hour))
	g.row(mute, g.other, domain.PenaltyActive, at(time.Hour))
	old := g.penalty(domain.PenaltyNoMedia, "1000001")
	g.row(old, g.chatID, domain.PenaltyExpired, at(-time.Hour))
	someoneElse := g.penalty(domain.PenaltyMute, "1000002")
	g.row(someoneElse, g.chatID, domain.PenaltyActive, nil)

	rows, ps, err := g.r.ActiveIn(ctx, g.chatID, "telegram", "1000001")
	if err != nil || len(rows) != 1 || len(ps) != 1 {
		t.Fatalf("ActiveIn = %+v %+v, %v", rows, ps, err)
	}
	if rows[0].PenaltyID != mute.ID || ps[0].ID != mute.ID || rows[0].ChatID != g.chatID {
		t.Errorf("ActiveIn = %+v %+v", rows, ps)
	}
}

func TestDueExpiries(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyMute, "1000001")
	due := g.row(p, g.chatID, domain.PenaltyActive, at(-time.Minute))
	g.row(p, g.other, domain.PenaltyActive, at(time.Hour))
	forever := g.penalty(domain.PenaltyBan, "1000002")
	g.row(forever, g.chatID, domain.PenaltyActive, nil)
	lifted := g.penalty(domain.PenaltyMute, "1000003")
	g.row(lifted, g.chatID, domain.PenaltyLifted, at(-time.Hour))

	got, err := g.r.DueExpiries(ctx, t0)
	if err != nil || len(got) != 1 || got[0].ID != due.ID {
		t.Errorf("DueExpiries = %+v, %v", got, err)
	}
}

func TestDueConfirmations(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyBan, "1000001")
	p.ConfirmBy = at(-time.Second)
	_ = g.r.Update(ctx, &p)
	g.row(p, g.chatID, domain.PenaltyPending, nil)
	answered := g.penalty(domain.PenaltyBan, "1000002")
	answered.ConfirmBy = at(-time.Second)
	_ = g.r.Update(ctx, &answered)
	g.row(answered, g.chatID, domain.PenaltyActive, nil)

	got, err := g.r.DueConfirmations(ctx, t0)
	if err != nil || len(got) != 1 || got[0].ID != p.ID {
		t.Errorf("DueConfirmations = %+v, %v", got, err)
	}
	if any, _ := g.r.AnyActive(ctx); !any {
		t.Error("AnyActive = false with active rows")
	}
}

func TestDueActionsOrder(t *testing.T) {
	g := newPenaltyRig(t)
	row := g.row(g.penalty(domain.PenaltyMute, "1000001"), g.chatID, domain.PenaltyActive, nil)
	add := func(op string, next time.Time) domain.PenaltyAction {
		a := domain.PenaltyAction{PenaltyChatID: row.ID, Op: op, State: domain.OutboxPending, NextAttemptAt: next, CreatedAt: t0}
		if op == domain.OpDelete {
			a.MessageIDs = []string{"5", "6"}
		}
		if err := g.r.AddAction(ctx, &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := add(domain.OpApply, t0)
	second := add(domain.OpDelete, t0)
	add(domain.OpNotify, t0.Add(time.Hour))
	got, err := g.r.DueActions(ctx, t0, 10)
	if err != nil || len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Fatalf("DueActions = %+v, %v", got, err)
	}
	if !reflect.DeepEqual(got[1].MessageIDs, []string{"5", "6"}) {
		t.Errorf("message ids = %v", got[1].MessageIDs)
	}
	first.State, first.Attempts = domain.OutboxSent, 1
	if err := g.r.UpdateAction(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.r.DueActions(ctx, t0, 10); len(got) != 1 {
		t.Errorf("after sent: %+v", got)
	}
	if all, _ := g.r.Actions(ctx, row.ID); len(all) != 3 {
		t.Errorf("Actions = %+v", all)
	}
}

func TestRecentMessagesSince(t *testing.T) {
	g := newPenaltyRig(t)
	for i, m := range []struct {
		id, from string
		at       time.Duration
	}{{"1", "1000001", -3 * time.Hour}, {"2", "1000001", -time.Hour}, {"3", "1000002", -time.Hour}, {"4", "1000001", 0}} {
		if err := g.r.LogMessage(ctx, g.chatID, m.id, "", m.from, t0.Add(m.at)); err != nil {
			t.Fatal(i, err)
		}
	}
	got, err := g.r.RecentMessages(ctx, g.chatID, "1000001", t0.Add(-2*time.Hour))
	if err != nil || !reflect.DeepEqual(got, []string{"2", "4"}) {
		t.Errorf("RecentMessages = %v, %v", got, err)
	}
}

func TestPruneMessages(t *testing.T) {
	g := newPenaltyRig(t)
	_ = g.r.LogMessage(ctx, g.chatID, "1", "", "1000001", t0.Add(-49*time.Hour))
	_ = g.r.LogMessage(ctx, g.chatID, "2", "", "1000001", t0)
	n, err := g.r.PruneMessages(ctx, t0.Add(-48*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	if got, _ := g.r.RecentMessages(ctx, g.chatID, "1000001", t0.Add(-100*time.Hour)); !reflect.DeepEqual(got, []string{"2"}) {
		t.Errorf("left = %v", got)
	}
}

func TestSeeMemberUpsert(t *testing.T) {
	g := newPenaltyRig(t)
	m := domain.SeenMember{ChatID: g.chatID, Messenger: "telegram", ExternalUserID: "1000001", Name: "Old Name", LastSeenAt: t0}
	if err := g.r.SeeMember(ctx, m); err != nil {
		t.Fatal(err)
	}
	m.Name, m.Username, m.LastSeenAt = "New Name", "tester", t0.Add(time.Hour)
	if err := g.r.SeeMember(ctx, m); err != nil {
		t.Fatal(err)
	}
	got, err := g.r.SeenMembers(ctx, "telegram", "1000001")
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], m) {
		t.Errorf("SeenMembers = %+v, %v", got, err)
	}
}
