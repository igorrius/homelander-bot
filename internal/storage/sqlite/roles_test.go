package sqlite_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestRolesCRUDAndAssign(t *testing.T) {
	db := sqlitetest.New(t)
	users, roles := sqlite.Users{DB: db}, sqlite.Roles{DB: db}
	u := mkUser(t, users, "+380500000001", "U", "U")
	m := domain.Role{Key: "manager", Name: "Manager", Description: "Day-to-day work",
		Permissions: []domain.Permission{domain.PermPollsResultsView, domain.PermFeedPublish}}
	if err := roles.Create(ctx, &m); err != nil || m.ID == 0 || m.CreatedAt.IsZero() || m.UpdatedAt.IsZero() {
		t.Fatalf("Create = %+v, %v", m, err)
	}
	if err := roles.Create(ctx, &domain.Role{Key: "manager", Name: "Again"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate key err = %v", err)
	}
	got, err := roles.Get(ctx, m.ID)
	wantPerms := []domain.Permission{domain.PermFeedPublish, domain.PermPollsResultsView}
	if err != nil || got.Key != "manager" || got.Name != "Manager" || got.Description != "Day-to-day work" || got.System ||
		!slices.Equal(got.Permissions, wantPerms) {
		t.Errorf("Get = %+v, %v", got, err)
	}
	admin, err := roles.GetByKey(ctx, domain.RoleKeyAdmin)
	if err != nil || !admin.System || !slices.Equal(admin.Permissions, []domain.Permission{domain.PermAll}) {
		t.Errorf("GetByKey(admin) = %+v, %v", admin, err)
	}
	if _, err := roles.GetByKey(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByKey(nope) err = %v", err)
	}
	all, err := roles.List(ctx)
	if err != nil || len(all) != 3 || all[0].Key != "admin" || all[1].Key != domain.RoleKeyResident || all[2].Key != "manager" ||
		!slices.Equal(all[2].Permissions, wantPerms) {
		t.Errorf("List = %+v, %v", all, err)
	}

	if err := roles.Assign(ctx, u.ID, m.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := roles.Assign(ctx, u.ID, m.ID, nil, nil); err != nil { // idempotent
		t.Fatalf("second Assign: %v", err)
	}
	loaded, err := users.Get(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Roles) != 1 || loaded.Roles[0] != (domain.RoleRef{ID: m.ID, Key: "manager", Name: "Manager"}) {
		t.Errorf("Roles = %+v", loaded.Roles)
	}
	if !loaded.Perms.Has(domain.PermFeedPublish) || !loaded.Perms.Has(domain.PermPollsResultsView) ||
		loaded.Perms.Has(domain.PermPeopleView) || loaded.IsAdministrator() {
		t.Errorf("Perms = %v, Administrator %v", loaded.Perms, loaded.IsAdministrator())
	}
	if n, err := roles.CountHolders(ctx, m.ID, true); err != nil || n != 1 {
		t.Errorf("CountHolders = %d, %v", n, err)
	}

	// Update renames the role and replaces its permissions; the key stays.
	got.Name, got.Key, got.Permissions = "Editor", "renamed", []domain.Permission{domain.PermPollsManage}
	if err := roles.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	again, _ := roles.Get(ctx, m.ID)
	if again.Name != "Editor" || again.Key != "manager" || !slices.Equal(again.Permissions, []domain.Permission{domain.PermPollsManage}) {
		t.Errorf("after Update = %+v", again)
	}
	if loaded, _ := users.Get(ctx, u.ID); !loaded.Perms.Has(domain.PermPollsResultsView) || loaded.Perms.Has(domain.PermFeedPublish) {
		t.Errorf("Perms after Update = %v", loaded.Perms)
	}
	if err := roles.Update(ctx, &domain.Role{ID: 999, Name: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update missing err = %v", err)
	}

	if err := roles.Delete(ctx, m.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("Delete of a held role err = %v", err)
	}
	if err := roles.Unassign(ctx, u.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	loaded, _ = users.Get(ctx, u.ID)
	if len(loaded.Roles) != 0 || len(loaded.Perms) != 0 {
		t.Errorf("after Unassign: Roles %+v, Perms %v", loaded.Roles, loaded.Perms)
	}
	if err := roles.Delete(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := roles.Get(ctx, m.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after Delete err = %v", err)
	}
}

func TestRoleCountHolders(t *testing.T) {
	db := sqlitetest.New(t)
	users, roles := sqlite.Users{DB: db}, sqlite.Roles{DB: db}
	admin, err := roles.GetByKey(ctx, domain.RoleKeyAdmin)
	if err != nil {
		t.Fatal(err)
	}
	a := mkUser(t, users, "+380500000001", "A", "A")
	b := mkUser(t, users, "+380500000002", "B", "B", func(u *domain.User) { u.Status = domain.StatusDisabled })
	for _, u := range []domain.User{a, b} {
		if err := roles.Assign(ctx, u.ID, admin.ID, &a.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := roles.CountHolders(ctx, admin.ID, true); err != nil || n != 1 {
		t.Errorf("active holders = %d, %v", n, err)
	}
	if n, err := roles.CountHolders(ctx, admin.ID, false); err != nil || n != 2 {
		t.Errorf("all holders = %d, %v", n, err)
	}
	var by int64
	if err := db.QueryRow(`SELECT granted_by FROM user_roles WHERE user_id = ?`, b.ID).Scan(&by); err != nil || by != a.ID {
		t.Errorf("granted_by = %d, %v", by, err)
	}
}

// TestResidentCountsUnchanged pins the per-house and per-premise counts the housing stock shows: with the resident
// flag gone, the residency itself is the fact, and every status condition stays as it was.
func TestResidentCountsUnchanged(t *testing.T) {
	c := newCatalog(t)
	h := domain.House{Name: "H"}
	if err := c.houses.Create(ctx, &h); err != nil {
		t.Fatal(err)
	}
	ent := c.entrance(t, h.ID, 1, "")
	apt := map[int]domain.Premise{}
	for n := 1; n <= 4; n++ {
		p := domain.Premise{HouseID: h.ID, Number: string(rune('0' + n)), Type: domain.PremiseApartment, EntranceID: &ent.ID,
			SortKey: domain.PremiseSortKey(string(rune('0' + n))), Origin: domain.OriginManual}
		if err := c.premises.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		apt[n] = p
	}
	shop := c.premise(t, h.ID, "Н-1", domain.PremiseNonresidential, nil)
	archived := c.house(t, "Old", 10, 10)
	archived.Archived = true
	if err := c.houses.Update(ctx, &archived); err != nil {
		t.Fatal(err)
	}
	owner, tenant := c.status(t, "owner"), c.status(t, "tenant")
	n := 0
	person := func(s domain.UserStatus) domain.User {
		n++
		return mkUser(t, c.users, "+38050000000"+string(rune('0'+n)), string(rune('A'+n-1)), "P",
			func(u *domain.User) { u.Status = s })
	}
	in := func(u domain.User, p domain.Premise, st domain.ResidencyStatus) {
		r := domain.Residency{UserID: u.ID, PremiseID: p.ID, StatusID: st.ID}
		if err := c.res.Create(ctx, &r); err != nil {
			t.Fatal(err)
		}
	}
	in(person(domain.StatusActive), apt[1], owner)              // A
	in(person(domain.StatusAwaitingActivation), apt[1], tenant) // B
	in(person(domain.StatusPendingApproval), apt[2], owner)     // C
	in(person(domain.StatusDisabled), apt[3], owner)            // D
	in(person(domain.StatusRejected), apt[3], owner)            // E
	f := person(domain.StatusActive)                            // F: two premises
	in(f, apt[4], owner)
	in(f, shop, owner)
	in(person(domain.StatusPendingApproval), apt[4], tenant)       // G
	in(person(domain.StatusActive), c.apt(t, archived, 10), owner) // H: an archived house
	person(domain.StatusActive)                                    // I: no residency

	stats, err := c.houses.Stats(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.People != 5 {
		t.Errorf("People = %d, want 5", stats.People)
	}
	wantTypes := map[domain.PremiseType]domain.TypeCount{
		domain.PremiseApartment: {Total: 4, WithResidents: 3}, domain.PremiseNonresidential: {Total: 1, WithResidents: 1}}
	if !maps.Equal(stats.ByType, wantTypes) {
		t.Errorf("ByType = %v, want %v", stats.ByType, wantTypes)
	}
	if want := map[int64]int{owner.ID: 3, tenant.ID: 2}; !maps.Equal(stats.ByResidencyStatus, want) {
		t.Errorf("ByResidencyStatus = %v, want %v", stats.ByResidencyStatus, want)
	}
	wantUsers := map[domain.UserStatus]int{domain.StatusActive: 2, domain.StatusAwaitingActivation: 1, domain.StatusPendingApproval: 2}
	if !maps.Equal(stats.ByUserStatus, wantUsers) {
		t.Errorf("ByUserStatus = %v, want %v", stats.ByUserStatus, wantUsers)
	}
	if len(stats.ByEntrance) != 1 || stats.ByEntrance[0].Apartments != (domain.TypeCount{Total: 4, WithResidents: 3}) ||
		stats.ByEntrance[0].Premises != 4 {
		t.Errorf("ByEntrance = %+v", stats.ByEntrance)
	}

	// Each premise counts its residents like the house does.
	ps, err := c.premises.ByHouse(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, p := range ps {
		counts[p.Number] = p.Residents
	}
	if want := map[string]int{"1": 2, "2": 1, "3": 0, "4": 2, "Н-1": 1}; !maps.Equal(counts, want) {
		t.Errorf("premise residents = %v, want %v", counts, want)
	}
	occupied := func(yes bool) []string {
		list, _, err := c.premises.List(ctx, domain.PremiseFilter{HouseID: &h.ID, Occupied: &yes})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range list {
			out = append(out, p.Number)
		}
		slices.Sort(out)
		return out
	}
	if got := occupied(true); !slices.Equal(got, []string{"1", "2", "4", "Н-1"}) {
		t.Errorf("occupied = %v", got)
	}
	if got := occupied(false); !slices.Equal(got, []string{"3"}) {
		t.Errorf("empty = %v", got)
	}
	pending, err := c.premises.PendingApplications(ctx)
	if want := map[int64]int{apt[2].ID: 1, apt[4].ID: 1}; err != nil || !maps.Equal(pending, want) {
		t.Errorf("PendingApplications = %v, %v; want %v", pending, err, want)
	}
	if people, err := c.premises.CountedPeople(ctx); err != nil || people != 5 {
		t.Errorf("CountedPeople = %d, %v; want 5", people, err)
	}
	// The list of a premise's residents has no status condition.
	rs, err := c.premises.Residents(ctx, apt[3].ID)
	if err != nil || len(rs) != 2 || rs[0].User.FirstName != "D" || rs[1].User.FirstName != "E" || !rs[0].User.HasResidency {
		t.Errorf("Residents = %+v, %v", rs, err)
	}
}
