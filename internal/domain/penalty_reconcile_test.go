package domain_test

import (
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestReconcileManualLift(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", domain.AllPermissions, false))
	r := p.rows(pen.ID)[0]
	if r.State != domain.PenaltyLiftedInTelegram || r.LiftReason != "telegram" {
		t.Fatalf("row = %+v", r)
	}
	es, _, _ := p.r.Audit.List(ctx, domain.AuditFilter{Limit: 1})
	if es[0].Action != domain.ActPenaltyLiftedInTelegram || es[0].ActorService != domain.PenaltiesCode || es[0].Details["by_external_id"] != "1000099" {
		t.Errorf("audit = %+v", es[0])
	}
}

func TestReconcilePartial(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	media := p.issue(p.req(domain.PenaltyNoMedia, 24*time.Hour, p.yard))
	mute := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	now := domain.Permissions{Messages: true, Polls: true} // may write text again, still no media
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", now, false))
	if r := p.rows(mute.ID)[0]; r.State != domain.PenaltyLiftedInTelegram {
		t.Errorf("mute = %+v", r)
	}
	if r := p.rows(media.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("no_media = %+v", r)
	}
}

func TestReconcileBan(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyBan, 0, p.yard)
	r.Via = domain.ViaPanel
	pen := p.issue(r)
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", domain.Permissions{}, true))
	if r := p.rows(pen.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("still banned → %+v", r)
	}
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", domain.AllPermissions, false))
	if r := p.rows(pen.ID)[0]; r.State != domain.PenaltyLiftedInTelegram {
		t.Errorf("unbanned by hand → %+v", r)
	}
}

func TestReconcileManualRestrictIgnored(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", domain.Permissions{}, false))
	if ps, _, _ := p.r.Penalties.List(ctx, domain.PenaltyFilter{}); len(ps) != 0 {
		t.Errorf("a manual restriction became a penalty: %+v", ps)
	}
}

func TestReconcileRunsWhileModuleOff(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	_, err := p.modules.SetEnabled(ctx, domain.PenaltiesCode, false, p.a)
	p.must(err)
	p.must(p.pen.MemberChanged(ctx, "telegram", yardTG, targetTG, "1000099", domain.AllPermissions, false))
	if r := p.rows(pen.ID)[0]; r.State != domain.PenaltyLiftedInTelegram {
		t.Errorf("row = %+v", r)
	}
}
