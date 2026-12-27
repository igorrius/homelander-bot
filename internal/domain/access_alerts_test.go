package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestAccessAlerts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	e.users.Alerts = &domain.AccessAlerts{R: e.r, Notifier: n, I18n: tr, DefaultLocale: en}
	e.roles.Alerts = e.users.Alerts
	boss := e.mkUser("+380500000211", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "211")
	second := e.mkUser("+380500000212", admin)
	e.link(second, "212")
	manager, adminRole := e.mkRole("manager", domain.PermPeopleManage), e.role(domain.RoleKeyAdmin)
	staff := e.mkUser("+380500000213", holding("manager"))
	e.link(staff, "213")
	res := e.mkUser("+380500000214", func(u *domain.User) { u.FirstName, u.LastName = "New", "Person" })

	// Another role is quiet: an audit entry only.
	if err := e.roles.Assign(ctx, res.ID, manager.ID, nil, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{LastName: ptr("Person")}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if texts := e.outboxTexts(); len(texts) != 0 {
		t.Fatalf("a role or a plain edit alerted: %q", texts)
	}
	if err := e.roles.Assign(ctx, res.ID, adminRole.ID, nil, actor(boss)); err != nil {
		t.Fatal(err)
	}
	texts := e.outboxTexts()
	if len(texts) != 2 { // both administrators, not the manager
		t.Fatalf("alerts = %q", texts)
	}
	if !strings.Contains(texts[0], "Boss One") || !strings.Contains(texts[0], "New Person") || !strings.Contains(texts[0], "admin") {
		t.Errorf("alert text = %q", texts[0])
	}
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{IsMCP: ptr(true)}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	// The new administrator has no messenger yet, so still two administrators get each: 2 + 2.
	if got := len(e.outboxTexts()); got != 4 {
		t.Errorf("alerts after admin+mcp = %d", got)
	}
	if err := e.roles.Unassign(ctx, res.ID, adminRole.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if texts := e.outboxTexts(); len(texts) != 6 || !strings.Contains(texts[5], "no longer") {
		t.Errorf("alerts after admin removed = %q", texts)
	}
	sa := &domain.ServiceAccountService{R: e.r, Now: e.clock.Now, Alerts: e.users.Alerts}
	if _, err := e.data.Create(ctx, textValue("house.notes"), actor(boss)); err != nil {
		t.Fatal(err)
	}
	acc, _, err := sa.Create(ctx, domain.ServiceAccountInput{Name: "Meter feed", Scopes: []string{"read:house.notes"}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sa.Rotate(ctx, acc.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	texts = e.outboxTexts()
	if len(texts) != 10 || !strings.Contains(texts[len(texts)-1], "Meter feed") {
		t.Errorf("service alerts: %d %q", len(texts), texts[len(texts)-1])
	}
}

// outboxTexts are the texts of every queued message, oldest first.
func (e *env) outboxTexts() []string {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT json_extract(payload, '$.text') FROM outbox ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}
