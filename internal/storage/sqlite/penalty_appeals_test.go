package sqlite_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func (g *penaltyRig) appeals() sqlite.PenaltyAppeals { return sqlite.PenaltyAppeals{DB: g.r.DB} }

func (g *penaltyRig) appeal(p domain.Penalty, st domain.AppealState, created time.Time) domain.PenaltyAppeal {
	g.t.Helper()
	a := domain.PenaltyAppeal{PenaltyID: p.ID, Via: domain.ViaCabinet, State: st, Text: "unfair", CreatedAt: created}
	if err := g.appeals().Create(ctx, &a); err != nil {
		g.t.Fatal(err)
	}
	return a
}

func TestPenaltyAnnulledAtRoundTrip(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyWarning, "1000001")
	if p, _ := g.r.Get(ctx, p.ID); p.AnnulledAt != nil {
		t.Fatalf("new penalty annulled: %v", p.AnnulledAt)
	}
	p.AnnulledAt = at(time.Hour)
	if err := g.r.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	got, err := g.r.Get(ctx, p.ID)
	if err != nil || got.AnnulledAt == nil || !got.AnnulledAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("annulled = %v, %v", got.AnnulledAt, err)
	}
}

func TestAppealOneAtATime(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyWarning, "1000001")
	first := g.appeal(p, domain.AppealWaiting, t0)
	second := domain.PenaltyAppeal{PenaltyID: p.ID, Via: domain.ViaTelegram, State: domain.AppealOpen, CreatedAt: t0}
	if err := g.appeals().Create(ctx, &second); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second appeal: %v", err)
	}
	first.State = domain.AppealExpired
	if err := g.appeals().Update(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if err := g.appeals().Create(ctx, &second); err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	got, err := g.appeals().Of(ctx, p.ID)
	if err != nil || got.ID != second.ID || got.Via != domain.ViaTelegram || got.State != domain.AppealOpen {
		t.Fatalf("of = %+v, %v", got, err)
	}
	other := g.penalty(domain.PenaltyWarning, "1000002")
	if _, err := g.appeals().Of(ctx, other.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no appeal: %v", err)
	}
}

func TestAppealRoundTrip(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyMute, "1000001")
	a := domain.PenaltyAppeal{PenaltyID: p.ID, Via: domain.ViaTelegram, State: domain.AppealWaiting,
		WaitingUntil: at(30 * time.Minute), CreatedAt: t0}
	if err := g.appeals().Create(ctx, &a); err != nil || a.ID == 0 {
		t.Fatalf("create: %v", err)
	}
	a.State, a.Text, a.Answer, a.DecidedAt = domain.AppealRejected, "unfair", "rules are rules", at(time.Hour)
	if err := g.appeals().Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	got, err := g.appeals().Get(ctx, a.ID)
	if err != nil || got.State != domain.AppealRejected || got.Text != "unfair" || got.Answer != "rules are rules" ||
		got.DecidedAt == nil || !got.DecidedAt.Equal(t0.Add(time.Hour)) || got.WaitingUntil == nil || got.DecidedBy != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAppealWaitingAndExpire(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyMute, "1000001")
	a := domain.PenaltyAppeal{PenaltyID: p.ID, Via: domain.ViaTelegram, State: domain.AppealWaiting,
		WaitingUntil: at(30 * time.Minute), CreatedAt: t0}
	if err := g.appeals().Create(ctx, &a); err != nil {
		t.Fatal(err)
	}
	got, err := g.appeals().Waiting(ctx, "telegram", "1000001", t0.Add(29*time.Minute))
	if err != nil || got.ID != a.ID {
		t.Fatalf("waiting = %+v, %v", got, err)
	}
	if _, err := g.appeals().Waiting(ctx, "telegram", "1000002", t0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone else: %v", err)
	}
	if _, err := g.appeals().Waiting(ctx, "telegram", "1000001", t0.Add(31*time.Minute)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("past its time: %v", err)
	}
	n, err := g.appeals().ExpireWaiting(ctx, t0.Add(31*time.Minute))
	if err != nil || n != 1 {
		t.Fatalf("expired %d, %v", n, err)
	}
	if got, _ := g.appeals().Get(ctx, a.ID); got.State != domain.AppealExpired {
		t.Fatalf("state = %s", got.State)
	}
}

func TestAppealListOrder(t *testing.T) {
	g := newPenaltyRig(t)
	mk := func(st domain.AppealState, created time.Duration, decided *time.Time) domain.PenaltyAppeal {
		a := g.appeal(g.penalty(domain.PenaltyWarning, "1000001"), st, t0.Add(created))
		if decided != nil {
			a.DecidedAt = decided
			if err := g.appeals().Update(ctx, &a); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	open2 := mk(domain.AppealOpen, 2*time.Hour, nil)
	open1 := mk(domain.AppealOpen, time.Hour, nil)
	d1 := mk(domain.AppealAccepted, 0, at(3*time.Hour))
	d2 := mk(domain.AppealRejected, 0, at(4*time.Hour))
	mk(domain.AppealWaiting, 0, nil)
	mk(domain.AppealExpired, 0, nil)
	items, total, open, err := g.appeals().List(ctx, 0, 0)
	if err != nil || total != 4 || open != 2 {
		t.Fatalf("total %d open %d, %v", total, open, err)
	}
	want := []int64{open1.ID, open2.ID, d2.ID, d1.ID}
	for i, a := range items {
		if a.ID != want[i] {
			t.Fatalf("order at %d: %d, want %v", i, a.ID, want)
		}
	}
	page, _, _, err := g.appeals().List(ctx, 2, 2)
	if err != nil || len(page) != 2 || page[0].ID != d2.ID || page[1].ID != d1.ID {
		t.Fatalf("page 2 = %+v, %v", page, err)
	}
}

func TestAppealGoesWithPenalty(t *testing.T) {
	g := newPenaltyRig(t)
	p := g.penalty(domain.PenaltyWarning, "1000001")
	a := g.appeal(p, domain.AppealOpen, t0)
	if _, err := g.r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM penalties WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.appeals().Get(ctx, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("appeal after delete: %v", err)
	}
}
