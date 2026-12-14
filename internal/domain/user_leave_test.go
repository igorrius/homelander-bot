package domain_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type coreEvent struct {
	topic   string
	payload map[string]any
}

func TestMoveOut(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	var events []coreEvent
	p.users.Events = func(_ context.Context, topic string, payload map[string]any) {
		events = append(events, coreEvent{topic, payload})
	}
	p.users.CloseOwnerships = p.s.CloseOwnershipsOf
	u := p.mkUser("+380500000201")
	p.session(u)
	if _, err := p.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: p.apt(p.house, 3), StatusID: p.owner.ID}, p.a); err != nil {
		t.Fatal(err)
	}
	o, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 3),
		NewOwner: &domain.OwnerInput{Name: ptrOf("F L"), UserID: &u.ID}, Share: &domain.Share{Num: 1, Den: 1}, ValidFrom: ptrOf("2020-01-01")}, p.a)
	p.must(err)
	// A record that starts after the day stays as it is.
	later, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 5),
		NewOwner: &domain.OwnerInput{Name: ptrOf("F L 2"), UserID: &u.ID}, Share: &domain.Share{Num: 1, Den: 1}, ValidFrom: ptrOf("2027-01-01")}, p.a)
	p.must(err)
	events = nil

	var v *domain.ValidationError
	if err := p.users.MoveOut(ctx, u.ID, domain.MoveOutInput{OwnershipEnd: "soon"}, p.a); !errors.As(err, &v) || v.Fields["ownershipEnd"] == "" {
		t.Fatalf("bad day: %v", err)
	}
	if err := p.users.MoveOut(ctx, u.ID, domain.MoveOutInput{OwnershipEnd: "2026-12-01"}, p.a); err != nil {
		t.Fatal(err)
	}
	got := p.get(u.ID)
	if got.Status != domain.StatusDisabled || got.HasResidency || got.FirstName != "F" || got.Phone != u.Phone {
		t.Errorf("user = %+v", got)
	}
	if rs, _ := p.r.Residencies.ListByUser(ctx, u.ID); len(rs) != 0 {
		t.Errorf("residencies = %v", rs)
	}
	if p.sessions(u) != 0 {
		t.Error("sessions kept")
	}
	if c, _ := p.r.Property.Ownership(ctx, o.ID); c.ValidTo == nil || *c.ValidTo != "2026-12-01" {
		t.Errorf("ownership = %+v", c)
	}
	if c, _ := p.r.Property.Ownership(ctx, later.ID); c.ValidTo != nil {
		t.Errorf("later ownership closed: %+v", c)
	}
	if p.auditCount(domain.ActUserMovedOut) != 1 {
		t.Error("not audited")
	}
	if len(events) != 1 || events[0].topic != domain.UserDeactivatedTopic || events[0].payload["reason"] != domain.DeactivatedMovedOut ||
		events[0].payload["user"] != u.ID || events[0].payload["resident"] != true {
		t.Errorf("events = %+v", events)
	}

	// Disabling tells the modules too.
	other := p.mkUser("+380500000202")
	events = nil
	if err := p.users.Disable(ctx, other.ID, p.a); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].payload["reason"] != domain.DeactivatedDisabled {
		t.Errorf("disable events = %+v", events)
	}
}

func TestEraseRequestAndErase(t *testing.T) {
	t.Parallel()
	e := newPrivacyEnv(t)
	users := &domain.UserService{R: e.r, Now: e.clock.Now, Privacy: e.svc}
	var events []coreEvent
	users.Events = func(_ context.Context, topic string, payload map[string]any) {
		events = append(events, coreEvent{topic, payload})
	}
	adm := e.mkUser("+380500000301", admin)
	u := e.get(e.user)
	ch := e.link(u, "301")
	e.session(u)
	if _, err := users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(e.house, 3), StatusID: e.owner.ID}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	l := domain.Label{Name: "Board"}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Labels.Bind(ctx, l.ID, domain.LabelTarget{Type: domain.TargetUser, ID: u.ID}); err != nil {
		t.Fatal(err)
	}

	// The person asks; asking again changes nothing; the admins see the request.
	self := actor(u)
	if err := users.RequestErase(ctx, u.ID, self); err != nil {
		t.Fatal(err)
	}
	asked := e.get(u.ID).EraseRequestedAt
	e.clock.Advance(time.Minute)
	if err := users.RequestErase(ctx, u.ID, self); err != nil {
		t.Fatal(err)
	}
	if got := e.get(u.ID).EraseRequestedAt; asked == nil || got == nil || !got.Equal(*asked) {
		t.Errorf("requested at %v, then %v", asked, got)
	}
	if reqs, err := users.EraseRequests(ctx); err != nil || len(reqs) != 1 || reqs[0].ID != u.ID {
		t.Fatalf("requests = %v, %v", reqs, err)
	}

	// An admin or operator is not erased: the role goes first.
	if err := users.Erase(ctx, adm.ID, actor(adm)); err == nil {
		t.Error("an admin was erased")
	}

	events = nil
	if err := users.Erase(ctx, u.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	got := e.get(u.ID)
	if got.FirstName != "" || got.LastName != "" || got.Phone != domain.ErasedPhone(u.ID) || got.ErasedAt == nil ||
		got.EraseRequestedAt != nil || got.Status != domain.StatusDisabled || got.HasResidency {
		t.Errorf("erased user = %+v", got)
	}
	if rs, _ := e.r.Residencies.ListByUser(ctx, u.ID); len(rs) != 0 {
		t.Errorf("residencies = %v", rs)
	}
	if ls, _ := e.r.Labels.LabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: u.ID}); len(ls) != 0 {
		t.Errorf("labels = %v", ls)
	}
	if e.sessions(u) != 0 {
		t.Error("sessions kept")
	}
	who := strconv.FormatInt(u.ID, 10)
	if !slices.Contains(e.withdrawn, "t.money:"+who+":anonymize") || !slices.Contains(e.withdrawn, "t.papers:"+who+":anonymize") {
		t.Errorf("purposes = %v", e.withdrawn)
	}
	if e.auditCount(domain.ActUserErased) != 1 || e.auditCount(domain.ActUserEraseRequested) != 1 {
		t.Error("not audited")
	}
	if len(events) != 1 || events[0].topic != domain.UserDeactivatedTopic || events[0].payload["reason"] != domain.DeactivatedErased {
		t.Errorf("events = %+v", events)
	}
	if reqs, _ := users.EraseRequests(ctx); len(reqs) != 0 {
		t.Errorf("requests after = %v", reqs)
	}
	// Erased once is erased; it is not enabled again.
	if err := users.Erase(ctx, u.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("erase again: %v", err)
	}
	if err := users.Enable(ctx, u.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("enable: %v", err)
	}
	// The messenger account stays a day for the modules, then the sweep deletes it.
	if _, err := e.r.Channels.GetByExternal(ctx, "telegram", ch.ExternalID); err != nil {
		t.Fatalf("account gone at once: %v", err)
	}
	if _, err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.Channels.GetByExternal(ctx, "telegram", ch.ExternalID); err != nil {
		t.Fatalf("account gone before the grace: %v", err)
	}
	e.clock.Advance(domain.ErasedAccountGrace + time.Minute)
	if _, err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.Channels.GetByExternal(ctx, "telegram", ch.ExternalID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("account after the grace: %v", err)
	}
}

func TestEraseRequestCancelAndDecline(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000401", admin)
	u := e.mkUser("+380500000402")
	if err := e.users.RequestErase(ctx, u.ID, actor(u)); err != nil {
		t.Fatal(err)
	}
	if err := e.users.CancelEraseRequest(ctx, u.ID, actor(u)); err != nil {
		t.Fatal(err)
	}
	if e.get(u.ID).EraseRequestedAt != nil {
		t.Error("request kept after cancel")
	}
	if err := e.users.DeclineErase(ctx, u.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("decline without a request: %v", err)
	}
	if err := e.users.RequestErase(ctx, u.ID, actor(u)); err != nil {
		t.Fatal(err)
	}
	if err := e.users.DeclineErase(ctx, u.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	got := e.get(u.ID)
	if got.EraseRequestedAt != nil || got.ErasedAt != nil || got.FirstName != "F" || got.Status != domain.StatusActive {
		t.Errorf("after decline = %+v", got)
	}
	if e.auditCount(domain.ActUserEraseDeclined) != 1 || e.auditCount(domain.ActUserEraseCancelled) != 1 {
		t.Error("not audited")
	}
}
