package domain_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

// clock is a settable test clock.
type clock struct{ t time.Time }

func (c *clock) Now() time.Time          { return c.t }
func (c *clock) Advance(d time.Duration) { c.t = c.t.Add(d) }

type env struct {
	t       *testing.T
	db      sqlite.DB
	r       domain.Repos
	clock   *clock
	users   *domain.UserService
	roles   *domain.RoleService
	catalog *domain.CatalogService
	data    *domain.DataService
	pages   *domain.PageService
	owner   domain.ResidencyStatus
	house   domain.House
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	c := &clock{t: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	e := &env{t: t, db: db, r: r, clock: c}
	e.users = &domain.UserService{R: r, Now: c.Now, Limits: ratelimit.New(c.Now), Region: "UA", PendingCap: 200}
	e.roles = &domain.RoleService{R: r, Now: c.Now}
	e.catalog = &domain.CatalogService{R: r, Now: c.Now, Locales: []string{"uk", "en"}}
	e.data = &domain.DataService{R: r, Now: c.Now, Limits: ratelimit.New(c.Now), Locales: []string{"uk", "en"}, Secret: []byte("test-secret")}
	e.pages = &domain.PageService{R: r, Now: c.Now, Secret: []byte("test-secret")}
	sts, _ := r.Statuses.List(ctx, false)
	e.owner = sts[0]
	e.house = e.mkHouse("1", 1, 10)
	return e
}

// mkHouse adds a house with apartments from..to (no floor, as migrated).
func (e *env) mkHouse(name string, from, to int) domain.House {
	e.t.Helper()
	h := domain.House{Name: name}
	if err := e.r.Houses.Create(ctx, &h); err != nil {
		e.t.Fatal(err)
	}
	for n := from; n <= to; n++ {
		e.mkPremise(h.ID, strconv.Itoa(n), domain.PremiseApartment, nil)
	}
	return h
}

// mkPremise stores a premise directly (house 0 = a community premise).
func (e *env) mkPremise(house int64, number string, typ domain.PremiseType, floor *int) domain.Premise {
	e.t.Helper()
	p := domain.Premise{HouseID: house, Number: number, Type: typ, Floor: floor, SortKey: domain.PremiseSortKey(number),
		Origin: domain.OriginMigrated}
	if err := e.r.Premises.Create(ctx, &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// apt is the id of premise n of house h.
func (e *env) apt(h domain.House, n int) int64 {
	e.t.Helper()
	ps, err := e.r.Premises.ByHouse(ctx, h.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, p := range ps {
		if p.Number == strconv.Itoa(n) {
			return p.ID
		}
	}
	e.t.Fatalf("no premise %d in house %s", n, h.Name)
	return 0
}

// unit is the poll unit of premise n of house h.
func (e *env) unit(h domain.House, n int) domain.PollUnit {
	return domain.PollUnit{PremiseID: e.apt(h, n)}
}

func (e *env) application(phone string) domain.Application {
	return domain.Application{Phone: phone, FirstName: "Тест", LastName: "Мешканець", PremiseID: e.apt(e.house, 3),
		StatusID: e.owner.ID, Consent: true, Locale: "uk"}
}

// mkUser stores a user directly.
func (e *env) mkUser(phone string, mod ...func(*domain.User)) domain.User {
	e.t.Helper()
	u := domain.User{Phone: phone, FirstName: "F", LastName: "L", Status: domain.StatusActive, Source: domain.SourceAdmin}
	for _, m := range mod {
		m(&u)
	}
	if err := e.r.Users.Create(ctx, &u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

// withResidency gives u a residency (the owner status) in premise and returns u loaded again. A resident is an
// active person with a residency: Resident is derived at load, and services read it from the user they get.
func (e *env) withResidency(u domain.User, premise int64) domain.User {
	e.t.Helper()
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: premise, StatusID: e.owner.ID}); err != nil {
		e.t.Fatal(err)
	}
	return e.get(u.ID)
}

// mkResident stores a user (as mkUser) who lives in premise.
func (e *env) mkResident(phone string, premise int64, mod ...func(*domain.User)) domain.User {
	e.t.Helper()
	return e.withResidency(e.mkUser(phone, mod...), premise)
}

func (e *env) link(u domain.User, external string) domain.Channel {
	e.t.Helper()
	c := domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: external, ChatID: external}
	if err := e.r.Channels.Create(ctx, &c); err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) session(u domain.User) {
	e.t.Helper()
	s := domain.Session{UserID: u.ID, TokenHash: []byte(u.Phone), CreatedAt: e.clock.t, LastSeenAt: e.clock.t, ExpiresAt: e.clock.t.Add(time.Hour)}
	if err := e.r.Sessions.Create(ctx, &s); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) sessions(u domain.User) int {
	var n int
	_ = e.db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id = ?`, u.ID).Scan(&n)
	return n
}

func (e *env) get(id int64) domain.User {
	e.t.Helper()
	u, err := e.r.Users.Get(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return u
}

func (e *env) auditCount(action string) int {
	var n int
	_ = e.db.QueryRow(`SELECT count(*) FROM audit_log WHERE action = ?`, action).Scan(&n)
	return n
}

// admin gives a user made by mkUser the Administrator role.
func admin(u *domain.User) { u.Roles = append(u.Roles, domain.RoleRef{Key: domain.RoleKeyAdmin}) }

var public = domain.Actor{IP: "10.0.0.1"}

func actor(u domain.User) domain.Actor { return domain.Actor{UserID: &u.ID, IP: "10.0.0.2"} }

// on returns d turned on by default: most built-in modules start off (only Pages,
// Penalties and Feed are on), and a test of a module wants it on.
func on(d domain.ModuleDef) domain.ModuleDef {
	d.DefaultEnabled = true
	return d
}
