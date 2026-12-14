package sqlite_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestInvitationRepo(t *testing.T) {
	db := sqlitetest.New(t)
	users, roles, invs := sqlite.Users{DB: db}, sqlite.Roles{DB: db}, sqlite.Invitations{DB: db}
	c := catalog{users, sqlite.Houses{DB: db}, sqlite.Statuses{DB: db}, sqlite.Residencies{DB: db}, sqlite.Premises{DB: db}}
	by := mkUser(t, users, "+380500000001", "Admin", "One")
	h := c.house(t, "A", 1, 2)
	apt := c.apt(t, h, 1)
	owner := c.status(t, "owner")
	r1 := domain.Role{Key: "r_one", Name: "One", Permissions: []domain.Permission{domain.PermFeedPublish}}
	r2 := domain.Role{Key: "r_two", Name: "Two", Permissions: []domain.Permission{domain.PermPollsManage}}
	for _, r := range []*domain.Role{&r1, &r2} {
		if err := roles.Create(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	inv := domain.Invitation{CodeHash: []byte("hash-1"), FirstName: "Olena", LastName: "K", Phone: "+380500000002",
		RoleIDs: []int64{r2.ID, r1.ID}, Premises: []domain.InvitationPremise{{PremiseID: apt.ID, StatusID: owner.ID}},
		CreatedBy: by.ID, CreatedAt: at, ExpiresAt: at.Add(7 * 24 * time.Hour), Status: domain.InvitationOpen}
	if err := invs.Create(ctx, &inv); err != nil || inv.ID == 0 {
		t.Fatalf("Create = %+v, %v", inv, err)
	}
	if err := invs.Create(ctx, &domain.Invitation{CodeHash: []byte("hash-1"), FirstName: "X", CreatedBy: by.ID,
		CreatedAt: at, ExpiresAt: at, Status: domain.InvitationOpen}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("same hash again = %v", err)
	}

	got, err := invs.GetByCodeHash(ctx, []byte("hash-1"))
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []int64{r1.ID, r2.ID}
	slices.Sort(wantRoles)
	if got.ID != inv.ID || got.FirstName != "Olena" || got.LastName != "K" || got.Phone != "+380500000002" ||
		!slices.Equal(got.RoleIDs, wantRoles) ||
		!slices.Equal(got.Premises, []domain.InvitationPremise{{PremiseID: apt.ID, StatusID: owner.ID}}) ||
		got.CreatedBy != by.ID || !got.CreatedAt.Equal(at) || !got.ExpiresAt.Equal(inv.ExpiresAt) ||
		got.Status != domain.InvitationOpen || got.ClosedAt != nil || got.AcceptedUserID != nil ||
		!bytes.Equal(got.CodeHash, []byte("hash-1")) {
		t.Errorf("GetByCodeHash = %+v", got)
	}
	if _, err := invs.GetByCodeHash(ctx, []byte("nope")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown hash = %v", err)
	}
	if g, err := invs.Get(ctx, inv.ID); err != nil || g.ID != inv.ID || len(g.RoleIDs) != 2 {
		t.Errorf("Get = %+v, %v", g, err)
	}
	if _, err := invs.Get(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get(999) = %v", err)
	}
	if named, err := invs.OpenNamingRole(ctx, r1.ID); err != nil || len(named) != 1 || named[0].ID != inv.ID {
		t.Errorf("OpenNamingRole = %+v, %v", named, err)
	}
	if due, err := invs.OpenExpired(ctx, at.Add(time.Hour)); err != nil || len(due) != 0 {
		t.Errorf("OpenExpired early = %+v, %v", due, err)
	}
	if due, err := invs.OpenExpired(ctx, at.Add(8*24*time.Hour)); err != nil || len(due) != 1 {
		t.Errorf("OpenExpired late = %+v, %v", due, err)
	}

	// A second, premise-less one: the list is newest first and filters by status.
	later := domain.Invitation{CodeHash: []byte("hash-2"), FirstName: "Petro", RoleIDs: []int64{r1.ID}, CreatedBy: by.ID,
		CreatedAt: at.Add(time.Minute), ExpiresAt: at.Add(time.Hour), Status: domain.InvitationOpen}
	if err := invs.Create(ctx, &later); err != nil {
		t.Fatal(err)
	}
	if all, err := invs.List(ctx, nil); err != nil || len(all) != 2 || all[0].ID != later.ID || all[1].ID != inv.ID ||
		len(all[0].Premises) != 0 {
		t.Errorf("List = %+v, %v", all, err)
	}

	// Close: once only.
	closed := at.Add(2 * time.Hour)
	if err := invs.Close(ctx, inv.ID, domain.InvitationAccepted, closed, &by.ID); err != nil {
		t.Fatal(err)
	}
	if err := invs.Close(ctx, inv.ID, domain.InvitationRevoked, closed, nil); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second Close = %v", err)
	}
	if err := invs.Close(ctx, 999, domain.InvitationRevoked, closed, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Close(999) = %v", err)
	}
	g, _ := invs.Get(ctx, inv.ID)
	if g.Status != domain.InvitationAccepted || g.ClosedAt == nil || !g.ClosedAt.Equal(closed) ||
		g.AcceptedUserID == nil || *g.AcceptedUserID != by.ID {
		t.Errorf("after Close = %+v", g)
	}
	open := domain.InvitationOpen
	if l, err := invs.List(ctx, &open); err != nil || len(l) != 1 || l[0].ID != later.ID {
		t.Errorf("List(open) = %+v, %v", l, err)
	}
	if named, err := invs.OpenNamingRole(ctx, r2.ID); err != nil || len(named) != 0 {
		t.Errorf("OpenNamingRole after close = %+v, %v", named, err)
	}

	// Claims: one per account, taken once.
	if err := invs.SetClaim(ctx, "telegram", "42", inv.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := invs.SetClaim(ctx, "telegram", "42", later.ID, at.Add(time.Minute)); err != nil { // replaces
		t.Fatal(err)
	}
	if id, err := invs.TakeClaim(ctx, "telegram", "42", at); err != nil || id != later.ID {
		t.Errorf("TakeClaim = %d, %v", id, err)
	}
	if _, err := invs.TakeClaim(ctx, "telegram", "42", at); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("TakeClaim again = %v", err)
	}
	if err := invs.SetClaim(ctx, "telegram", "43", later.ID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := invs.TakeClaim(ctx, "telegram", "43", at.Add(time.Second)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("TakeClaim of an old claim = %v", err)
	}
	if err := invs.SetClaim(ctx, "telegram", "44", later.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := invs.SetClaim(ctx, "telegram", "45", later.ID, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := invs.CleanClaims(ctx, at.Add(time.Minute)); err != nil || n != 1 {
		t.Errorf("CleanClaims = %d, %v", n, err)
	}
	if id, err := invs.TakeClaim(ctx, "telegram", "45", at); err != nil || id != later.ID {
		t.Errorf("TakeClaim of a fresh claim after clean = %d, %v", id, err)
	}

	// The housing stock is never blocked: deleting the premise drops it from the invitation, which stays.
	if err := c.premises.Delete(ctx, apt.ID); err != nil {
		t.Fatalf("delete an invited premise = %v", err)
	}
	if g, err := invs.Get(ctx, inv.ID); err != nil || len(g.Premises) != 0 || len(g.RoleIDs) != 2 {
		t.Errorf("after premise delete = %+v, %v", g, err)
	}
}
