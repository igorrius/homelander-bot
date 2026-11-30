package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func dur(d time.Duration) *time.Duration { return &d }

func TestChangeEndLater(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard, p.yard2))
	p.clock.Advance(10 * time.Minute)
	got, err := p.pen.ChangeEnd(ctx, pen.ID, dur(24*time.Hour), "again", p.a)
	p.must(err)
	want := p.clock.t.Add(24 * time.Hour)
	for _, r := range p.rows(pen.ID) {
		if r.State != domain.PenaltyActive || r.EndsAt == nil || !r.EndsAt.Equal(want) {
			t.Errorf("row = %+v", r)
		}
		if ops := p.ops(r); ops[len(ops)-1] != domain.OpApply {
			t.Errorf("ops = %v (Telegram must get the new end)", ops)
		}
	}
	if !got.EndsAt.Equal(*pen.EndsAt) {
		t.Errorf("penalty end changed to %v; it stays as issued", got.EndsAt)
	}
}

func TestChangeEndShorter(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyNoMedia, 7*24*time.Hour, p.yard))
	_, err := p.pen.ChangeEnd(ctx, pen.ID, dur(time.Hour), "", p.a)
	p.must(err)
	if r := p.rows(pen.ID)[0]; !r.EndsAt.Equal(p.clock.t.Add(time.Hour)) {
		t.Errorf("row = %+v", r)
	}
	_, err = p.pen.ChangeEnd(ctx, pen.ID, dur(4*time.Minute), "", p.a)
	fieldErr(t, err, "duration", "invalid")
}

func TestChangeEndForever(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyBan, time.Hour, p.yard)
	r.Via = domain.ViaPanel
	pen := p.issue(r)
	_, err := p.pen.ChangeEnd(ctx, pen.ID, nil, "", p.a)
	p.must(err)
	if row := p.rows(pen.ID)[0]; row.EndsAt != nil || row.State != domain.PenaltyActive {
		t.Errorf("row = %+v", row)
	}
}

func TestChangeEndSkipsLiftedRows(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard, p.yard2))
	p.must(p.pen.Lift(ctx, pen.ID, &p.yard.ID, domain.ViaPanel, p.a))
	_, err := p.pen.ChangeEnd(ctx, pen.ID, dur(48*time.Hour), "", p.a)
	p.must(err)
	rows := p.rows(pen.ID)
	if rows[0].State != domain.PenaltyLifted || !rows[0].EndsAt.Equal(*pen.EndsAt) || !rows[1].EndsAt.Equal(p.clock.t.Add(48*time.Hour)) {
		t.Errorf("rows = %+v", rows)
	}
	p.must(p.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, p.a))
	if _, err := p.pen.ChangeEnd(ctx, pen.ID, dur(time.Hour), "", p.a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("nothing active = %v", err)
	}
}

func TestChangeEndWarningRefused(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	_, err := p.pen.ChangeEnd(ctx, pen.ID, dur(time.Hour), "", p.a)
	fieldErr(t, err, "kind", "not_lasting")
}

func TestChangeEndAudit(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	_, err := p.pen.ChangeEnd(ctx, pen.ID, dur(2*time.Hour), "kept going", p.a)
	p.must(err)
	es, _, err := p.r.Audit.List(ctx, domain.AuditFilter{Limit: 1})
	p.must(err)
	e := es[0]
	if e.Action != domain.ActPenaltyExtended || e.Details["reason"] != "kept going" || e.Details["via"] != domain.ViaPanel ||
		e.Details["old_ends_at"] == nil || e.Details["new_ends_at"] == nil || *e.ActorUserID != p.admin.ID {
		t.Errorf("audit = %+v", e)
	}
}

func TestWorkerReappliesNewEnd(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	_, err := w.pen.ChangeEnd(ctx, pen.ID, dur(3*time.Hour), "", w.a)
	w.must(err)
	w.run()
	if got := w.calls(); len(got) != 2 || got[1] != "restrict "+yardTG || !w.mod.until[1].Equal(w.clock.t.Add(3*time.Hour)) {
		t.Errorf("calls %v until %v", got, w.mod.until)
	}
	b := w.panelBan(time.Hour)
	w.run()
	_, err = w.pen.ChangeEnd(ctx, b.ID, dur(5*time.Hour), "", w.a)
	w.must(err)
	w.run()
	last := w.mod.until[len(w.mod.until)-1]
	if got := w.calls(); got[len(got)-1] != "ban "+yardTG || last == nil || !last.Equal(w.clock.t.Add(5*time.Hour)) {
		t.Errorf("ban calls %v until %v", got, last)
	}
}
