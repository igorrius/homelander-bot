package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func wantFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError %v", err, want)
	}
	for f, r := range want {
		if ve.Fields[f] != r {
			t.Errorf("field %s = %q, want %q (all: %v)", f, ve.Fields[f], r, ve.Fields)
		}
	}
}

func TestApplyCreatesPendingResident(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.users.Apply(ctx, e.application("050 000 00 01"), public); err != nil {
		t.Fatal(err)
	}
	u, err := e.r.Users.GetByPhone(ctx, "+380500000001")
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != domain.StatusPendingApproval || !u.HasResidency || len(u.Roles) > 0 || u.Source != domain.SourceApplication || u.Locale != "uk" {
		t.Errorf("user = %+v", u)
	}
	res, _ := e.r.Residencies.ListByUser(ctx, u.ID)
	if len(res) != 1 || res[0].Number != "3" || res[0].HouseID != e.house.ID || res[0].PremiseID != e.apt(e.house, 3) {
		t.Errorf("residencies = %+v", res)
	}
	if e.auditCount(domain.ActUserApplied) != 1 {
		t.Error("no audit entry")
	}
}

func TestApplySeveralPremisesEachWithItsStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	sts, _ := e.r.Statuses.List(ctx, false)
	tenant := sts[1]
	shop := e.mkPremise(e.house.ID, "N-1", domain.PremiseNonresidential, nil)
	parking := e.mkPremise(e.house.ID, "P-7", domain.PremiseParking, nil)
	a := e.application("+380500000001")
	a.PremiseID, a.StatusID = 0, 0
	a.Premises = []domain.ApplicationPremise{
		{PremiseID: e.apt(e.house, 3), StatusID: e.owner.ID},
		{PremiseID: shop.ID, StatusID: tenant.ID},
		{PremiseID: parking.ID, StatusID: e.owner.ID},
	}
	if err := e.users.Apply(ctx, a, public); err != nil {
		t.Fatal(err)
	}
	u, err := e.r.Users.GetByPhone(ctx, "+380500000001")
	if err != nil {
		t.Fatal(err)
	}
	res, _ := e.r.Residencies.ListByUser(ctx, u.ID)
	got := map[int64]int64{}
	for _, r := range res {
		got[r.PremiseID] = r.StatusID
	}
	want := map[int64]int64{e.apt(e.house, 3): e.owner.ID, shop.ID: tenant.ID, parking.ID: e.owner.ID}
	if len(res) != 3 || got[e.apt(e.house, 3)] != want[e.apt(e.house, 3)] || got[shop.ID] != tenant.ID || got[parking.ID] != e.owner.ID {
		t.Errorf("residencies = %+v", res)
	}
	if u.Status != domain.StatusPendingApproval || e.auditCount(domain.ActUserApplied) != 1 {
		t.Errorf("user = %+v", u)
	}
}

func TestApplySeveralPremisesValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tech := e.mkPremise(e.house.ID, "T-1", domain.PremiseTechnical, nil)
	apt := e.apt(e.house, 3)
	ok := domain.ApplicationPremise{PremiseID: apt, StatusID: e.owner.ID}
	many := make([]domain.ApplicationPremise, domain.MaxApplicationPremises+1)
	for i := range many {
		many[i] = domain.ApplicationPremise{PremiseID: e.apt(e.house, 1), StatusID: e.owner.ID}
	}
	cases := []struct {
		list []domain.ApplicationPremise
		want map[string]string
	}{
		{[]domain.ApplicationPremise{ok, ok}, map[string]string{"premises.1.premiseId": "duplicate"}},
		{[]domain.ApplicationPremise{ok, {PremiseID: tech.ID, StatusID: e.owner.ID}}, map[string]string{"premises.1.premiseId": "invalid"}},
		{[]domain.ApplicationPremise{ok, {PremiseID: e.apt(e.house, 4), StatusID: 999}}, map[string]string{"premises.1.statusId": "invalid"}},
		{[]domain.ApplicationPremise{{PremiseID: 999, StatusID: e.owner.ID}}, map[string]string{"premises.0.premiseId": "invalid"}},
		{many, map[string]string{"premises": "invalid"}},
	}
	for i, c := range cases {
		a := e.application("+380500000001")
		a.Premises = c.list
		wantFields(t, e.users.Apply(ctx, a, domain.Actor{IP: "10.2.0." + string(rune('0'+i))}), c.want)
	}
	if _, err := e.r.Users.GetByPhone(ctx, "+380500000001"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an invalid application created a user: %v", err)
	}
}

func TestApplyValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	archived := e.mkHouse("old", 1, 5)
	archived.Archived = true
	_ = e.r.Houses.Update(ctx, &archived)
	tech := e.mkPremise(e.house.ID, "Т-1", domain.PremiseTechnical, ptr(-1))
	cases := []struct {
		mod  func(*domain.Application)
		want map[string]string
	}{
		{func(a *domain.Application) { a.Phone = "12" }, map[string]string{"phone": "invalid"}},
		{func(a *domain.Application) { a.FirstName = " " }, map[string]string{"firstName": "required"}},
		{func(a *domain.Application) { a.LastName = strings.Repeat("я", 101) }, map[string]string{"lastName": "too_long"}},
		{func(a *domain.Application) { a.PremiseID = 999 }, map[string]string{"premiseId": "invalid"}},
		{func(a *domain.Application) { a.PremiseID = e.apt(archived, 1) }, map[string]string{"premiseId": "invalid"}},
		{func(a *domain.Application) { a.PremiseID = tech.ID }, map[string]string{"premiseId": "invalid"}},
		{func(a *domain.Application) { a.StatusID = 999 }, map[string]string{"statusId": "invalid"}},
		{func(a *domain.Application) { a.Consent = false }, map[string]string{"consent": "required"}},
	}
	for i, c := range cases {
		a := e.application("+380500000001")
		c.mod(&a)
		// Invalid submissions count against the rate limit too, so each case gets its own IP.
		wantFields(t, e.users.Apply(ctx, a, domain.Actor{IP: "10.1.0." + string(rune('0'+i))}), c.want)
	}
}

func TestApplyKnownPhoneChangesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.mkUser("+380500000001")
	if err := e.users.Apply(ctx, e.application("+380500000001"), public); err != nil {
		t.Fatalf("Apply = %v, want nil", err)
	}
	got := e.get(u.ID)
	res, _ := e.r.Residencies.ListByUser(ctx, u.ID)
	if got.FirstName != "F" || got.Status != domain.StatusActive || len(res) != 0 || e.auditCount(domain.ActUserApplied) != 0 {
		t.Errorf("known phone changed: %+v, residencies %v", got, res)
	}
}

func TestApplyRejectedReapplies(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusRejected })
	if err := e.users.Apply(ctx, e.application("+380500000001"), public); err != nil {
		t.Fatal(err)
	}
	got := e.get(u.ID)
	if got.Status != domain.StatusPendingApproval || got.FirstName != "Тест" || !got.HasResidency {
		t.Errorf("reapplied = %+v", got)
	}
}

func TestApplyRateLimited(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for i := 1; i <= 5; i++ {
		if err := e.users.Apply(ctx, e.application("+38050000000"+string(rune('0'+i))), public); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := e.users.Apply(ctx, e.application("+380500000009"), public); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("6th err = %v", err)
	}
}

func TestApplyPendingCap(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.users.PendingCap = 2
	_ = e.users.Apply(ctx, e.application("+380500000001"), domain.Actor{IP: "a"})
	_ = e.users.Apply(ctx, e.application("+380500000002"), domain.Actor{IP: "b"})
	if err := e.users.Apply(ctx, e.application("+380500000003"), domain.Actor{IP: "c"}); !errors.Is(err, domain.ErrTryLater) {
		t.Errorf("over cap err = %v", err)
	}
}

func TestApplySecondResidentSameApartment(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.users.Apply(ctx, e.application("+380500000001"), public); err != nil {
		t.Fatal(err)
	}
	if err := e.users.Apply(ctx, e.application("+380500000002"), public); err != nil {
		t.Fatal(err)
	}
	ps, _, _ := e.r.Premises.List(ctx, domain.PremiseFilter{Query: "3", HouseID: &e.house.ID, Limit: 1})
	if len(ps) != 1 || ps[0].Residents != 2 {
		t.Errorf("apartment 3: %+v", ps)
	}
}

func TestApproveReject(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	_ = e.users.Apply(ctx, e.application("+380500000001"), public)
	_ = e.users.Apply(ctx, e.application("+380500000002"), public)
	a, _ := e.r.Users.GetByPhone(ctx, "+380500000001")
	b, _ := e.r.Users.GetByPhone(ctx, "+380500000002")
	if err := e.users.Approve(ctx, a.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if err := e.users.Reject(ctx, b.ID, "", actor(adm)); err != nil {
		t.Fatal(err)
	}
	ga, gb := e.get(a.ID), e.get(b.ID)
	if ga.Status != domain.StatusAwaitingActivation || ga.ApprovedBy == nil || *ga.ApprovedBy != adm.ID || ga.ApprovedAt == nil {
		t.Errorf("approved = %+v", ga)
	}
	if gb.Status != domain.StatusRejected {
		t.Errorf("rejected = %+v", gb)
	}
	if err := e.users.Approve(ctx, a.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("approve twice err = %v", err)
	}
}

func TestAddUserAwaitsActivation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	u, err := e.users.AddUser(ctx, domain.NewUser{Phone: "0500000001", FirstName: "A", LastName: "B",
		RoleIDs: []int64{e.role(domain.RoleKeyAdmin).ID}}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != domain.StatusAwaitingActivation || u.Source != domain.SourceAdmin || len(u.Roles) != 1 || u.Roles[0].Key != domain.RoleKeyAdmin || u.HasResidency || u.Phone != "+380500000001" {
		t.Errorf("added = %+v", u)
	}
	_, err = e.users.AddUser(ctx, domain.NewUser{Phone: "+380500000001", FirstName: "A", LastName: "B"}, actor(adm))
	wantFields(t, err, map[string]string{"phone": "taken"})
}

func TestPhoneEditRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	free := e.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	linked := e.mkUser("+380500000002")
	e.link(linked, "222")
	u, err := e.users.Update(ctx, free.ID, domain.UserPatch{Phone: ptr("050 000 00 03")}, actor(adm))
	if err != nil || u.Phone != "+380500000003" {
		t.Errorf("free phone edit = %+v, %v", u, err)
	}
	_, err = e.users.Update(ctx, linked.ID, domain.UserPatch{Phone: ptr("+380500000004")}, actor(adm))
	wantFields(t, err, map[string]string{"phone": "linked"})
	_, err = e.users.Update(ctx, free.ID, domain.UserPatch{Phone: ptr("+380500000002")}, actor(adm))
	wantFields(t, err, map[string]string{"phone": "taken"})
}

func TestLastAdminProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	ch := e.link(adm, "999")
	if err := e.roles.Unassign(ctx, adm.ID, e.role(domain.RoleKeyAdmin).ID, domain.Actor{}); !errors.Is(err, domain.ErrLastAdmin) {
		t.Errorf("revoke err = %v", err)
	}
	if err := e.users.Disable(ctx, adm.ID, actor(adm)); !errors.Is(err, domain.ErrLastAdmin) {
		t.Errorf("disable err = %v", err)
	}
	if err := e.users.UnlinkChannel(ctx, adm.ID, ch.ID, actor(adm)); !errors.Is(err, domain.ErrLastAdmin) {
		t.Errorf("unlink err = %v", err)
	}
	second := e.mkUser("+380500000098", admin)
	if err := e.roles.Unassign(ctx, adm.ID, e.role(domain.RoleKeyAdmin).ID, actor(second)); err != nil {
		t.Errorf("revoke with a second admin = %v", err)
	}
	if e.auditCount(domain.ActRoleUnassigned) != 1 {
		t.Error("no role.unassigned audit")
	}
}

func TestSessionsEndedOnSensitiveChanges(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	e.link(adm, "999")
	steps := []struct {
		name string
		do   func(u domain.User, ch domain.Channel) error
	}{
		{"admin revoke", func(u domain.User, _ domain.Channel) error {
			return e.roles.Unassign(ctx, u.ID, e.role(domain.RoleKeyAdmin).ID, actor(adm))
		}},
		{"disable", func(u domain.User, _ domain.Channel) error { return e.users.Disable(ctx, u.ID, actor(adm)) }},
		{"unlink", func(u domain.User, ch domain.Channel) error {
			return e.users.UnlinkChannel(ctx, u.ID, ch.ID, actor(adm))
		}},
	}
	for i, s := range steps {
		u := e.mkUser("+38050000001"+string(rune('0'+i)), admin)
		ch := e.link(u, "c"+string(rune('0'+i)))
		e.session(u)
		if err := s.do(u, ch); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if n := e.sessions(u); n != 0 {
			t.Errorf("%s left %d sessions", s.name, n)
		}
	}
	// Phone change (only possible without a channel) also ends sessions.
	u := e.mkUser("+380500000020", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	e.session(u)
	if _, err := e.users.Update(ctx, u.ID, domain.UserPatch{Phone: ptr("+380500000021")}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if e.sessions(u) != 0 {
		t.Error("phone change kept sessions")
	}
}

func TestUnlinkReturnsToAwaitingActivation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	u := e.mkUser("+380500000001")
	ch := e.link(u, "111")
	if err := e.users.UnlinkChannel(ctx, u.ID, ch.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if got := e.get(u.ID); got.Status != domain.StatusAwaitingActivation {
		t.Errorf("status = %s", got.Status)
	}
	if err := e.users.UnlinkChannel(ctx, u.ID, ch.ID, actor(adm)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unlink twice err = %v", err)
	}
}

func TestEnableRestoresStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	withCh := e.mkUser("+380500000001")
	e.link(withCh, "111")
	noCh := e.mkUser("+380500000002", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	for _, u := range []domain.User{withCh, noCh} {
		if err := e.users.Disable(ctx, u.ID, actor(adm)); err != nil {
			t.Fatal(err)
		}
		if err := e.users.Enable(ctx, u.ID, actor(adm)); err != nil {
			t.Fatal(err)
		}
	}
	if e.get(withCh.ID).Status != domain.StatusActive || e.get(noCh.ID).Status != domain.StatusAwaitingActivation {
		t.Errorf("statuses %s / %s", e.get(withCh.ID).Status, e.get(noCh.ID).Status)
	}
}

// Enabling a blocked resident with a linked messenger makes them an active resident again: the modules hear
// resident: true.
func TestEnableTellsModulesResident(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	u := e.mkResident("+380500000001", e.apt(e.house, 3))
	e.link(u, "111")
	if err := e.users.Disable(ctx, u.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	e.users.Events = func(_ context.Context, topic string, p map[string]any) {
		if topic == domain.UserActivatedTopic {
			events = append(events, p)
		}
	}
	if err := e.users.Enable(ctx, u.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if !e.get(u.ID).Resident() {
		t.Fatalf("user = %+v, want an active resident", e.get(u.ID))
	}
	if len(events) != 1 || events[0]["user"] != u.ID || events[0]["resident"] != true {
		t.Errorf("events = %v", events)
	}
}

func TestResidencyRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	u := e.mkUser("+380500000001")
	_, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: 999, StatusID: e.owner.ID}, actor(adm))
	wantFields(t, err, map[string]string{"premiseId": "invalid"})
	r, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(e.house, 4), StatusID: e.owner.ID}, actor(adm))
	if err != nil || r.UserID != u.ID {
		t.Fatalf("AddResidency = %+v, %v", r, err)
	}
	_, err = e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(e.house, 4), StatusID: e.owner.ID}, actor(adm))
	wantFields(t, err, map[string]string{"premiseId": "taken"})
	// An admin may register someone in a technical room; a registration may not.
	tech := e.mkPremise(e.house.ID, "Т-1", domain.PremiseTechnical, nil)
	if _, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: tech.ID, StatusID: e.owner.ID}, actor(adm)); err != nil {
		t.Errorf("technical by admin: %v", err)
	}
	r.PremiseID = e.apt(e.house, 5)
	if err := e.users.UpdateResidency(ctx, r, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if err := e.users.RemoveResidency(ctx, r.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
}

func TestCardHasAuditNewestFirst(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	_ = e.users.Apply(ctx, e.application("+380500000001"), public)
	u, _ := e.r.Users.GetByPhone(ctx, "+380500000001")
	e.clock.Advance(1)
	_ = e.users.Approve(ctx, u.ID, actor(adm))
	card, err := e.users.Card(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	// applied, got the label of their residency status, approved
	if len(card.Audit) != 3 || card.Audit[0].Action != domain.ActUserApproved || card.Audit[1].Action != domain.ActLabelBound ||
		len(card.Residencies) != 1 {
		t.Errorf("card = %+v", card)
	}
}

func TestMCPFlag(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	other := e.mkUser("+380500000098", admin)
	u, err := e.users.Update(ctx, other.ID, domain.UserPatch{IsMCP: ptr(true)}, actor(adm))
	if err != nil || !e.get(other.ID).IsMCP || !u.MCPEnabled() {
		t.Fatalf("grant mcp: %v %+v", err, e.get(other.ID))
	}
	if e.auditCount(domain.ActUserMCPGranted) != 1 {
		t.Error("no mcp_granted audit")
	}
	resident := e.mkUser("+380500000097")
	var ve *domain.ValidationError
	if _, err := e.users.Update(ctx, resident.ID, domain.UserPatch{IsMCP: ptr(true)}, actor(adm)); !errors.As(err, &ve) || ve.Fields["isMcp"] != "invalid" {
		t.Errorf("mcp on non-admin = %v", err)
	}
	if err := e.roles.Unassign(ctx, other.ID, e.role(domain.RoleKeyAdmin).ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if got := e.get(other.ID); !got.IsMCP || got.MCPEnabled() {
		t.Errorf("after admin revoked: IsMCP=%v enabled=%v", got.IsMCP, got.MCPEnabled())
	}
	if err := e.roles.Assign(ctx, other.ID, e.role(domain.RoleKeyAdmin).ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if !e.get(other.ID).MCPEnabled() {
		t.Error("admin back: MCP should be effective again")
	}
	if err := e.users.Disable(ctx, other.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if e.get(other.ID).MCPEnabled() {
		t.Error("disabled admin has MCP enabled")
	}
	if _, err := e.users.Update(ctx, adm.ID, domain.UserPatch{IsMCP: ptr(true)}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.users.Update(ctx, adm.ID, domain.UserPatch{IsMCP: ptr(false)}, actor(adm)); err != nil || e.get(adm.ID).IsMCP {
		t.Fatalf("revoke own mcp: %v", err)
	}
	if e.auditCount(domain.ActUserMCPRevoked) != 1 {
		t.Error("no mcp_revoked audit")
	}
}

func TestActivateManually(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+447911000099", admin)
	u := e.mkUser("+447911000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	if err := e.users.ActivateManually(ctx, u.ID, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if got := e.get(u.ID); got.Status != domain.StatusActive || got.ActivatedAt == nil {
		t.Errorf("user = %+v", got)
	}
	if e.auditCount(domain.ActUserForceActivated) != 1 {
		t.Error("no audit entry")
	}
	if err := e.users.ActivateManually(ctx, u.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("activate twice err = %v", err)
	}
	pending := e.mkUser("+447911000002", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	if err := e.users.ActivateManually(ctx, pending.ID, actor(adm)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("pending err = %v", err)
	}
	newAdmin := e.mkUser("+447911000003", admin, func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	err := e.users.ActivateManually(ctx, newAdmin.ID, actor(adm))
	wantFields(t, err, map[string]string{"isAdmin": "needs_messenger"})
}

// TestResidencySelfGrantRefused: a residency makes a person a resident, with the rights residents have; nobody but
// an Administrator adds, changes or removes their own.
func TestResidencySelfGrantRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkResident("+380500000700", e.apt(e.house, 1), admin)
	mgr := e.mkResident("+380500000701", e.apt(e.house, 2), holding(e.mkRole("mgr", domain.PermPeopleManage).Key))
	rows := func(u domain.User) []domain.Residency {
		rs, err := e.r.Residencies.ListByUser(ctx, u.ID)
		e.must(err)
		return rs
	}
	own := rows(mgr)[0]
	if _, err := e.users.AddResidency(ctx, mgr.ID, domain.Residency{PremiseID: e.apt(e.house, 4), StatusID: e.owner.ID}, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("add own = %v", err)
	}
	if err := e.users.UpdateResidency(ctx, domain.Residency{ID: own.ID, PremiseID: e.apt(e.house, 5), StatusID: e.owner.ID}, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("change own = %v", err)
	}
	if err := e.users.RemoveResidency(ctx, own.ID, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("remove own = %v", err)
	}
	if rs := rows(mgr); len(rs) != 1 || rs[0].PremiseID != own.PremiseID {
		t.Errorf("stored anyway: %+v", rs)
	}
	if n := e.auditCount(domain.ActUserUpdated); n != 0 {
		t.Errorf("audited %d", n)
	}

	r, err := e.users.AddResidency(ctx, boss.ID, domain.Residency{PremiseID: e.apt(e.house, 6), StatusID: e.owner.ID}, actor(boss))
	if err != nil {
		t.Fatalf("an Administrator adds their own = %v", err)
	}
	if err := e.users.UpdateResidency(ctx, domain.Residency{ID: r.ID, PremiseID: e.apt(e.house, 7), StatusID: e.owner.ID}, actor(boss)); err != nil {
		t.Errorf("an Administrator changes their own = %v", err)
	}
	if err := e.users.RemoveResidency(ctx, r.ID, actor(boss)); err != nil {
		t.Errorf("an Administrator removes their own = %v", err)
	}
	// Someone else's, within the manager's rights: as before.
	other := e.mkResident("+380500000702", e.apt(e.house, 8))
	if _, err := e.users.AddResidency(ctx, other.ID, domain.Residency{PremiseID: e.apt(e.house, 9), StatusID: e.owner.ID}, actor(mgr)); err != nil {
		t.Errorf("a manager adds a resident's = %v", err)
	}
}

// TestApproveOwnApplicationRefused: nobody approves or rejects their own application.
func TestApproveOwnApplicationRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.must(e.users.Apply(ctx, e.application("+380500000710"), public))
	u, err := e.r.Users.GetByPhone(ctx, "+380500000710")
	e.must(err)
	if err := e.users.Approve(ctx, u.ID, actor(u)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("approve own = %v", err)
	}
	if err := e.users.Reject(ctx, u.ID, "", actor(u)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("reject own = %v", err)
	}
	if n, failed, err := e.users.ApproveMany(ctx, []int64{u.ID}, actor(u)); err != nil || n != 0 || len(failed) != 1 {
		t.Errorf("approve own in bulk = %d, %v, %v", n, failed, err)
	}
	if got := e.get(u.ID); got.Status != domain.StatusPendingApproval {
		t.Errorf("status = %s", got.Status)
	}
	boss := e.mkUser("+380500000711", admin)
	if err := e.users.Approve(ctx, u.ID, actor(boss)); err != nil {
		t.Errorf("approve by another = %v", err)
	}
}

// TestDisableRoleHolderNeedsRolesAssign (D2): disabling or moving out a person takes their roles, so with a role
// it also needs roles.assign; a person without one needs only what it needed before.
func TestDisableRoleHolderNeedsRolesAssign(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		do   func(e *env, id int64, a domain.Actor) error
	}{
		{"disable", func(e *env, id int64, a domain.Actor) error { return e.users.Disable(ctx, id, a) }},
		{"move out", func(e *env, id int64, a domain.Actor) error {
			return e.users.MoveOut(ctx, id, domain.MoveOutInput{}, a)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.mkUser("+380500000720", admin)
			news := e.mkRole("news", domain.PermFeedPublish)
			mgr := e.mkUser("+380500000721", holding(e.mkRole("mgr", domain.PermPeopleManage, domain.PermFeedPublish).Key))
			assigner := e.mkUser("+380500000722", holding(e.mkRole("assigner", domain.PermPeopleManage, domain.PermFeedPublish,
				domain.PermRolesAssign).Key))
			editor := e.mkResident("+380500000723", e.apt(e.house, 1), holding(news.Key))
			plain := e.mkResident("+380500000724", e.apt(e.house, 2))

			if err := tc.do(e, editor.ID, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("without roles.assign = %v", err)
			}
			if got := e.get(editor.ID); got.Status != domain.StatusActive || !e.holds(editor.ID, news.Key) || !got.Resident() {
				t.Errorf("changed anyway: %+v", got)
			}
			if err := tc.do(e, editor.ID, actor(assigner)); err != nil {
				t.Errorf("with roles.assign = %v", err)
			}
			if got := e.get(editor.ID); got.Status != domain.StatusDisabled || e.holds(editor.ID, news.Key) {
				t.Errorf("after = %+v", got)
			}
			if err := tc.do(e, plain.ID, actor(mgr)); err != nil {
				t.Errorf("a person without a role = %v", err)
			}
		})
	}
}
