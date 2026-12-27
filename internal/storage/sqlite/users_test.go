package sqlite_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func mkUser(t *testing.T, users sqlite.Users, phone, first, last string, mod ...func(*domain.User)) domain.User {
	t.Helper()
	u := domain.User{Phone: phone, FirstName: first, LastName: last, Status: domain.StatusActive, Source: domain.SourceAdmin}
	for _, m := range mod {
		m(&u)
	}
	if err := users.Create(ctx, &u); err != nil {
		t.Fatalf("Create %s: %v", phone, err)
	}
	return u
}

func TestUserCreateGet(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	approved := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	u := mkUser(t, users, "+380500000001", "Іван", "Петренко", func(u *domain.User) {
		u.Roles = []domain.RoleRef{{Key: domain.RoleKeyAdmin}}
		u.Locale = "uk"
		u.ApprovedAt = &approved
	})
	if u.ID == 0 || u.CreatedAt.IsZero() || u.UpdatedAt.IsZero() {
		t.Fatalf("Create did not set ID/timestamps: %+v", u)
	}
	got, err := users.Get(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != u.Phone || got.FirstName != "Іван" || !got.IsAdministrator() || got.HasResidency ||
		got.Status != domain.StatusActive || got.Locale != "uk" || got.ApprovedAt == nil || !got.ApprovedAt.Equal(approved) {
		t.Errorf("Get = %+v", got)
	}
	byPhone, err := users.GetByPhone(ctx, "+380500000001")
	if err != nil || byPhone.ID != u.ID {
		t.Errorf("GetByPhone = %+v, %v", byPhone, err)
	}
	got.LastName = "Петренко-Нові"
	got.Status = domain.StatusDisabled
	if err := users.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	again, _ := users.Get(ctx, u.ID)
	if again.LastName != "Петренко-Нові" || again.Status != domain.StatusDisabled {
		t.Errorf("after Update = %+v", again)
	}
}

func TestUserPhoneUnique(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	mkUser(t, users, "+380500000001", "A", "B")
	u := domain.User{Phone: "+380500000001", Status: domain.StatusActive, Source: domain.SourceAdmin}
	if err := users.Create(ctx, &u); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate phone err = %v, want ErrConflict", err)
	}
}

func TestUserGetMissing(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	if _, err := users.Get(ctx, 42); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get err = %v", err)
	}
	if _, err := users.GetByPhone(ctx, "+380500000099"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByPhone err = %v", err)
	}
}

func names(us []domain.User) []string {
	out := make([]string, len(us))
	for i, u := range us {
		out[i] = u.FirstName + " " + u.LastName
	}
	return out
}

func TestUserListSearch(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	mkUser(t, users, "+380500000001", "Іван", "Петренко")
	mkUser(t, users, "+380500000002", "Olena", "Shevchenko")
	mkUser(t, users, "+380500000003", "Петро", "Іваненко")
	cases := map[string]int{"петренко": 1, "іван": 2, "0500000002": 1, "Петренко Іван": 1, "Іван Петренко": 1, "OLENA": 1, "": 3, "nobody": 0}
	for q, want := range cases {
		got, total, err := users.List(ctx, domain.UserFilter{Query: q})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want || total != want {
			t.Errorf("query %q: %v (total %d), want %d", q, names(got), total, want)
		}
	}
	page, total, _ := users.List(ctx, domain.UserFilter{Limit: 2})
	if len(page) != 2 || total != 3 {
		t.Errorf("paged: %d items, total %d", len(page), total)
	}
	// Ordered by last name.
	all, _, _ := users.List(ctx, domain.UserFilter{})
	if all[0].LastName != "Shevchenko" || all[1].LastName != "Іваненко" {
		t.Errorf("order = %v", names(all))
	}
}

func TestUserListSearchApartment(t *testing.T) {
	c := newCatalog(t)
	owner := c.status(t, "owner")
	a := c.house(t, "House A", 1, 200)
	b := c.house(t, "House B", 1, 200)
	ivan := mkUser(t, c.users, "+380500000001", "Іван", "Петренко")
	olena := mkUser(t, c.users, "+380500000002", "Olena", "Shevchenko")
	petro := mkUser(t, c.users, "+380500000003", "Петро", "Іваненко")
	c.live(t, ivan, a, 12, owner)
	c.live(t, olena, a, 120, owner)
	c.live(t, petro, b, 12, owner)
	c.live(t, petro, a, 45, owner)
	check := func(name string, f domain.UserFilter, want ...string) {
		t.Helper()
		got, total, err := c.users.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(names(got), want) || total != len(want) {
			t.Errorf("%s: %v (total %d), want %v", name, names(got), total, want)
		}
	}
	// The number is the whole apartment number, not a part of it: 12 is not 120.
	check("apartment in any house", domain.UserFilter{Query: "12"}, "Петро Іваненко", "Іван Петренко")
	check("apartment 120", domain.UserFilter{Query: "120"}, "Olena Shevchenko")
	// With a house chosen, the apartment is looked up in that house.
	check("apartment in house A", domain.UserFilter{Query: "12", HouseID: &a.ID}, "Іван Петренко")
	check("apartment in house B", domain.UserFilter{Query: "12", HouseID: &b.ID}, "Петро Іваненко")
	check("apartment elsewhere than the house", domain.UserFilter{Query: "45", HouseID: &b.ID})
	// Each word must match: a name and an apartment narrow together.
	check("name and apartment", domain.UserFilter{Query: "петро 12"}, "Петро Іваненко")
	check("name and other apartment", domain.UserFilter{Query: "olena 12"})
	check("no such apartment", domain.UserFilter{Query: "99"})
	// The phone still matches by its digits.
	check("phone digits", domain.UserFilter{Query: "0500000003"}, "Петро Іваненко")
}

func TestUserListFilters(t *testing.T) {
	db := sqlitetest.New(t)
	c := catalog{sqlite.Users{DB: db}, sqlite.Houses{DB: db}, sqlite.Statuses{DB: db}, sqlite.Residencies{DB: db}, sqlite.Premises{DB: db}}
	roles := sqlite.Roles{DB: db}
	h := c.house(t, "1", 1, 10)
	owner := c.status(t, "owner")
	admin := mkUser(t, c.users, "+380500000001", "A", "Admin", func(u *domain.User) { u.Roles = []domain.RoleRef{{Key: domain.RoleKeyAdmin}} })
	pending := mkUser(t, c.users, "+380500000002", "B", "Pending", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	resident := mkUser(t, c.users, "+380500000003", "C", "Resident")
	penal := mkUser(t, c.users, "+380500000004", "D", "Penalties")
	poller := mkUser(t, c.users, "+380500000005", "E", "Polls")
	mkUser(t, c.users, "+380500000006", "F", "Nobody")
	disabled := mkUser(t, c.users, "+380500000007", "G", "Disabled", func(u *domain.User) { u.Status = domain.StatusDisabled })
	c.live(t, pending, h, 1, owner)
	c.live(t, resident, h, 2, owner)
	c.live(t, disabled, h, 3, owner)
	work := domain.Role{Key: "work", Name: "Work", Permissions: []domain.Permission{domain.PermPenaltiesManage}}
	polls := domain.Role{Key: "polls", Name: "Polls", Permissions: []domain.Permission{domain.PermPollsManage}}
	for _, r := range []*domain.Role{&work, &polls} {
		if err := roles.Create(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := roles.Assign(ctx, penal.ID, work.ID, &admin.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := roles.Assign(ctx, poller.ID, polls.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	check := func(name string, f domain.UserFilter, want ...string) {
		t.Helper()
		got, total, err := c.users.List(ctx, f)
		if err != nil || !slices.Equal(names(got), want) || total != len(want) {
			t.Errorf("%s: %v total %d err %v, want %v", name, names(got), total, err, want)
		}
	}
	check("admins", domain.UserFilter{RoleKey: domain.RoleKeyAdmin}, "A Admin")
	check("role holders", domain.UserFilter{HasRole: true}, "A Admin", "D Penalties", "E Polls")
	check("residents", domain.UserFilter{Resident: ptr(true)}, "C Resident")
	check("not residents", domain.UserFilter{Resident: ptr(false)}, "A Admin", "G Disabled", "F Nobody", "D Penalties", "B Pending", "E Polls")
	check("penalties.manage", domain.UserFilter{Permission: domain.PermPenaltiesManage}, "A Admin", "D Penalties")
	// polls.manage implies polls.results.view.
	check("polls.results.view", domain.UserFilter{Permission: domain.PermPollsResultsView}, "A Admin", "E Polls")
	check("module permission", domain.UserFilter{Permission: "module:x.y"}, "A Admin")
	check("pending", domain.UserFilter{Status: ptr(domain.StatusPendingApproval)}, "B Pending")
	// The voters' filter of polls and questionnaires: active people with a residency, as before roles.
	check("active residents", domain.UserFilter{Resident: ptr(true), Status: ptr(domain.StatusActive)}, "C Resident")
}

func TestUserHasResidency(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "1", 1, 10)
	with := mkUser(t, c.users, "+380500000001", "A", "A")
	without := mkUser(t, c.users, "+380500000002", "B", "B")
	c.live(t, with, h, 3, c.status(t, "owner"))
	got, err := c.users.Get(ctx, with.ID)
	if err != nil || !got.HasResidency || !got.Resident() {
		t.Errorf("with a residency: %+v, %v", got, err)
	}
	got, err = c.users.GetByPhone(ctx, without.Phone)
	if err != nil || got.HasResidency || got.Resident() {
		t.Errorf("without a residency: %+v, %v", got, err)
	}
	list, _, _ := c.users.List(ctx, domain.UserFilter{})
	if len(list) != 2 || !list[0].HasResidency || list[1].HasResidency {
		t.Errorf("List = %+v", list)
	}
}

func TestCreateWithAdminRole(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	u := mkUser(t, users, "+380500000001", "A", "A", func(u *domain.User) { u.Roles = []domain.RoleRef{{Key: domain.RoleKeyAdmin}} })
	if len(u.Roles) != 1 || u.Roles[0].ID == 0 || !u.Roles[0].System || !u.Perms.Has(domain.PermAll) {
		t.Errorf("Create filled %+v", u)
	}
	got, err := users.Get(ctx, u.ID)
	if err != nil || !got.Perms.Has(domain.PermAll) || !got.Perms.Has(domain.PermPeopleErase) || !got.IsAdministrator() {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if len(got.Roles) != 1 || got.Roles[0] != (domain.RoleRef{ID: u.Roles[0].ID, Key: "admin", Name: "Administrator", System: true}) {
		t.Errorf("Roles = %+v", got.Roles)
	}
	// Update never touches roles.
	got.Roles, got.Perms = nil, nil
	if err := users.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if again, _ := users.Get(ctx, u.ID); !again.IsAdministrator() || len(again.Roles) != 1 {
		t.Errorf("after Update: %+v", again)
	}
	// An unknown role key is refused.
	bad := domain.User{Phone: "+380500000003", Status: domain.StatusActive, Source: domain.SourceAdmin,
		Roles: []domain.RoleRef{{Key: "nope"}}}
	if err := users.Create(ctx, &bad); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown role err = %v", err)
	}
}

func TestCountActiveAdmins(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	admin := func(u *domain.User) { u.Roles = []domain.RoleRef{{Key: domain.RoleKeyAdmin}} }
	mkUser(t, users, "+380500000001", "A", "A", admin)
	mkUser(t, users, "+380500000002", "B", "B", admin, func(u *domain.User) { u.Status = domain.StatusDisabled })
	mkUser(t, users, "+380500000003", "C", "C", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	if n, err := users.CountActiveAdmins(ctx); err != nil || n != 1 {
		t.Errorf("CountActiveAdmins = %d, %v", n, err)
	}
	if n, err := users.CountByStatus(ctx, domain.StatusPendingApproval); err != nil || n != 1 {
		t.Errorf("CountByStatus = %d, %v", n, err)
	}
}

// The people whose data was erased (#394) are kept out of the admin list on request and out of the status counts.
func TestUserListErased(t *testing.T) {
	users := sqlite.Users{DB: sqlitetest.New(t)}
	at := time.Now().UTC()
	kept := mkUser(t, users, "+380500000001", "A", "A", func(u *domain.User) { u.Status = domain.StatusDisabled })
	gone := mkUser(t, users, "#2", "", "", func(u *domain.User) { u.Status = domain.StatusDisabled; u.ErasedAt = &at })
	merged := mkUser(t, users, "#3", "M", "M", func(u *domain.User) {
		u.Status, u.MergedInto, u.MergedAt = domain.StatusDisabled, &kept.ID, &at
	})
	ids := func(f domain.UserFilter) []int64 {
		t.Helper()
		us, total, err := users.List(ctx, f)
		if err != nil || total != len(us) {
			t.Fatalf("List(%+v) = %d of %d, %v", f, len(us), total, err)
		}
		var out []int64
		for _, u := range us {
			out = append(out, u.ID)
		}
		return out
	}
	no, yes := false, true
	if got := ids(domain.UserFilter{}); len(got) != 3 {
		t.Errorf("no filter = %v, want all three", got)
	}
	if got := ids(domain.UserFilter{Erased: &no}); len(got) != 1 || got[0] != kept.ID {
		t.Errorf("Erased=false = %v, want [%d]", got, kept.ID)
	}
	if got := ids(domain.UserFilter{Erased: &yes}); len(got) != 2 || !slices.Contains(got, gone.ID) || !slices.Contains(got, merged.ID) {
		t.Errorf("Erased=true = %v, want [%d %d]", got, gone.ID, merged.ID)
	}
	// The search hides them too.
	if got := ids(domain.UserFilter{Query: "m", Erased: &no}); len(got) != 0 {
		t.Errorf("search found a merged account: %v", got)
	}
	if n, err := users.CountByStatus(ctx, domain.StatusDisabled); err != nil || n != 1 {
		t.Errorf("CountByStatus(disabled) = %d, %v, want 1", n, err)
	}
}

func TestChannelUniqueness(t *testing.T) {
	db := sqlitetest.New(t)
	users, chans := sqlite.Users{DB: db}, sqlite.Channels{DB: db}
	a := mkUser(t, users, "+380500000001", "A", "A")
	b := mkUser(t, users, "+380500000002", "B", "B")
	c := domain.Channel{UserID: a.ID, Type: "telegram", ExternalID: "111", ChatID: "111", Username: "a"}
	if err := chans.Create(ctx, &c); err != nil || c.ID == 0 || c.LinkedAt.IsZero() {
		t.Fatalf("Create = %+v, %v", c, err)
	}
	dupExt := domain.Channel{UserID: b.ID, Type: "telegram", ExternalID: "111", ChatID: "111"}
	if err := chans.Create(ctx, &dupExt); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("same external id err = %v", err)
	}
	second := domain.Channel{UserID: a.ID, Type: "telegram", ExternalID: "222", ChatID: "222"}
	if err := chans.Create(ctx, &second); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second telegram channel err = %v", err)
	}
	got, err := chans.GetByExternal(ctx, "telegram", "111")
	if err != nil || got.UserID != a.ID {
		t.Errorf("GetByExternal = %+v, %v", got, err)
	}
	list, _ := chans.ListByUser(ctx, a.ID)
	if len(list) != 1 {
		t.Errorf("ListByUser = %v", list)
	}
	if err := chans.Delete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := chans.GetByExternal(ctx, "telegram", "111"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after delete err = %v", err)
	}
}

func TestSeededStatuses(t *testing.T) {
	db := sqlitetest.New(t)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM residency_statuses WHERE code IN ('owner','tenant')`).Scan(&n); err != nil || n != 2 {
		t.Errorf("seeded statuses = %d, %v", n, err)
	}
}
