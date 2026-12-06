package domain_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// statusLabel returns the label the system keeps for a status.
func (e *env) statusLabel(statusID int64) (domain.Label, bool) {
	e.t.Helper()
	ls, err := e.r.Labels.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, l := range ls {
		if l.StatusID != nil && *l.StatusID == statusID {
			return l, true
		}
	}
	return domain.Label{}, false
}

func (e *env) labelUsers(labelID int64) []int64 {
	e.t.Helper()
	ts, err := e.r.Labels.Targets(ctx, labelID)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []int64
	for _, t := range ts {
		if t.Type == domain.TargetUser {
			out = append(out, t.ID)
		}
	}
	return out
}

func (e *env) sync() {
	e.t.Helper()
	if err := e.r.Tx.InTx(ctx, func(ctx context.Context) error {
		return domain.SyncStatusLabels(ctx, e.r, e.clock.Now, "uk", domain.Actor{})
	}); err != nil {
		e.t.Fatal(err)
	}
}

func TestStatusLabelsCreatedForEveryStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.sync()
	sts, _ := e.r.Statuses.List(ctx, true)
	if len(sts) < 2 {
		t.Fatalf("statuses = %v", sts)
	}
	for _, st := range sts {
		l, ok := e.statusLabel(st.ID)
		if !ok || l.Name != st.Names["uk"] {
			t.Errorf("status %s: label %+v %v", st.Code, l, ok)
		}
	}
	n := e.auditCount(domain.ActLabelCreated)
	e.sync() // nothing more to do
	if e.auditCount(domain.ActLabelCreated) != n {
		t.Error("labels created twice")
	}
}

func TestStatusLabelFollowsResidencies(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	sts, _ := e.r.Statuses.List(ctx, false)
	tenant := sts[1]
	if err := e.users.Apply(ctx, e.application("+380500000001"), public); err != nil {
		t.Fatal(err)
	}
	u, _ := e.r.Users.GetByPhone(ctx, "+380500000001")
	owners, _ := e.statusLabel(e.owner.ID)
	tenants, _ := e.statusLabel(tenant.ID)
	if got := e.labelUsers(owners.ID); !slices.Equal(got, []int64{u.ID}) {
		t.Fatalf("owners after applying = %v", got)
	}
	if got := e.labelUsers(tenants.ID); len(got) != 0 {
		t.Fatalf("tenants after applying = %v", got)
	}
	// A second premise as a tenant: both labels.
	r, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(e.house, 7), StatusID: tenant.ID}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.labelUsers(owners.ID), []int64{u.ID}) || !slices.Equal(e.labelUsers(tenants.ID), []int64{u.ID}) {
		t.Fatal("both labels expected")
	}
	// The tenancy becomes ownership: still an owner, no longer a tenant.
	r.StatusID = e.owner.ID
	if err := e.users.UpdateResidency(ctx, r, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if len(e.labelUsers(tenants.ID)) != 0 || !slices.Equal(e.labelUsers(owners.ID), []int64{u.ID}) {
		t.Fatalf("after the change: owners %v tenants %v", e.labelUsers(owners.ID), e.labelUsers(tenants.ID))
	}
	// Every residency gone: no label.
	rs, _ := e.r.Residencies.ListByUser(ctx, u.ID)
	for _, x := range rs {
		if err := e.users.RemoveResidency(ctx, x.ID, actor(adm)); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.labelUsers(owners.ID); len(got) != 0 {
		t.Fatalf("owners after removing = %v", got)
	}
}

func TestStatusLabelProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	_ = e.users.Apply(ctx, e.application("+380500000001"), public)
	u, _ := e.r.Users.GetByPhone(ctx, "+380500000001")
	owners, _ := e.statusLabel(e.owner.ID)
	if _, err := ls.Update(ctx, owners.ID, "Something else", "", actor(adm)); err == nil {
		t.Error("renamed a label kept by the system")
	}
	if _, err := ls.Update(ctx, owners.ID, owners.Name, "Everyone who owns a home", actor(adm)); err != nil {
		t.Errorf("description: %v", err)
	}
	if err := ls.Delete(ctx, owners.ID, actor(adm)); !errors.Is(err, domain.ErrManagedLabel) {
		t.Errorf("delete = %v", err)
	}
	// Setting a person's labels by hand neither takes it off nor gives it.
	other, _ := ls.Create(ctx, "helpers", "", actor(adm))
	tg := domain.LabelTarget{Type: domain.TargetUser, ID: u.ID}
	if err := ls.SetLabels(ctx, tg, []int64{other.ID}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.r.Labels.LabelsOf(ctx, tg); !slices.Contains(got, owners.ID) || !slices.Contains(got, other.ID) {
		t.Errorf("labels = %v", got)
	}
	stranger := e.mkUser("+380500000002")
	st := domain.LabelTarget{Type: domain.TargetUser, ID: stranger.ID}
	if err := ls.SetLabels(ctx, st, []int64{owners.ID}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.r.Labels.LabelsOf(ctx, st); len(got) != 0 {
		t.Errorf("given by hand: %v", got)
	}
	// Chats carry it freely: checked by the chat label tests through SetLabels on chats.
}

func TestStatusLabelOffAndRename(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	_ = e.users.Apply(ctx, e.application("+380500000001"), public)
	u, _ := e.r.Users.GetByPhone(ctx, "+380500000001")
	owners, _ := e.statusLabel(e.owner.ID)

	// A renamed status renames its label; a name taken by an admin's label gets a number.
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	if _, err := ls.Create(ctx, "Співвласник", "", actor(adm)); err != nil {
		t.Fatal(err)
	}
	st := e.owner
	st.Names = domain.LocalizedText{"uk": "Співвласник", "en": "Co-owner"}
	st.AutoLabel = true
	if _, err := e.catalog.UpdateStatus(ctx, st, actor(adm)); err != nil {
		t.Fatal(err)
	}
	if l, _ := e.r.Labels.Get(ctx, owners.ID); l.Name != "Співвласник (2)" {
		t.Errorf("renamed to %q", l.Name)
	}

	// Off: the label stays as an ordinary one with its people.
	st.AutoLabel = false
	if _, err := e.catalog.UpdateStatus(ctx, st, actor(adm)); err != nil {
		t.Fatal(err)
	}
	l, err := e.r.Labels.Get(ctx, owners.ID)
	if err != nil || l.Managed() || !slices.Equal(e.labelUsers(l.ID), []int64{u.ID}) {
		t.Fatalf("after off: %+v %v %v", l, err, e.labelUsers(l.ID))
	}
	// On again: a new label.
	st.AutoLabel = true
	if _, err := e.catalog.UpdateStatus(ctx, st, actor(adm)); err != nil {
		t.Fatal(err)
	}
	nl, ok := e.statusLabel(e.owner.ID)
	if !ok || nl.ID == owners.ID || !slices.Equal(e.labelUsers(nl.ID), []int64{u.ID}) {
		t.Fatalf("on again: %+v %v", nl, ok)
	}
}

func TestNewStatusGetsLabel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	st, err := e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "family", Names: domain.LocalizedText{"uk": "Член родини"}, AutoLabel: true}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := e.statusLabel(st.ID); !ok || l.Name != "Член родини" {
		t.Fatalf("label = %+v %v", l, ok)
	}
	off, err := e.catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "guest", Names: domain.LocalizedText{"uk": "Гість"}}, actor(adm))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.statusLabel(off.ID); ok {
		t.Fatal("label for a status with auto label off")
	}
}
