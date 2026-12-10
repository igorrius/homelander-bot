package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func operator(u *domain.User) { u.IsOperator = true }

func TestOperatorRole(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000201", admin)
	op := e.mkUser("+380500000202", operator)
	other := e.mkUser("+380500000203", admin)
	res := e.mkUser("+380500000204")

	if !op.Staff() || op.IsAdmin || op.Role() != domain.RoleOperator || boss.Role() != domain.RoleAdmin || res.Role() != "" {
		t.Fatalf("roles: op %+v boss %+v", op, boss)
	}
	// An operator works with residents...
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{FirstName: ptr("Ann")}, actor(op)); err != nil {
		t.Errorf("operator edits resident: %v", err)
	}
	if err := e.users.Disable(ctx, res.ID, actor(op)); err != nil {
		t.Errorf("operator disables resident: %v", err)
	}
	if err := e.users.Enable(ctx, res.ID, actor(op)); err != nil {
		t.Errorf("operator enables resident: %v", err)
	}
	// ...but hands out no roles or MCP and leaves staff accounts alone.
	for name, p := range map[string]domain.UserPatch{
		"admin":    {IsAdmin: ptr(true)},
		"operator": {IsOperator: ptr(true)},
		"mcp":      {IsMCP: ptr(true)},
	} {
		if _, err := e.users.Update(ctx, res.ID, p, actor(op)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("operator grants %s: %v", name, err)
		}
	}
	if _, err := e.users.Update(ctx, op.ID, domain.UserPatch{IsAdmin: ptr(true)}, actor(op)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("operator promotes self: %v", err)
	}
	if _, err := e.users.Update(ctx, other.ID, domain.UserPatch{Phone: ptr("+380500000299")}, actor(op)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("operator edits admin: %v", err)
	}
	if err := e.users.Disable(ctx, other.ID, actor(op)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("operator disables admin: %v", err)
	}
	if _, err := e.users.AddUser(ctx, domain.NewUser{Phone: "+380500000205", FirstName: "A", LastName: "B", IsOperator: true},
		actor(op)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("operator adds operator: %v", err)
	}
	// An admin moves people between roles; one role at a time.
	u, err := e.users.Update(ctx, res.ID, domain.UserPatch{IsOperator: ptr(true)}, actor(boss))
	if err != nil || !u.IsOperator || u.IsAdmin {
		t.Fatalf("make operator: %+v %v", u, err)
	}
	u, err = e.users.Update(ctx, res.ID, domain.UserPatch{IsAdmin: ptr(true)}, actor(boss))
	if err != nil || !u.IsAdmin || u.IsOperator {
		t.Fatalf("make admin: %+v %v", u, err)
	}
	e.session(u)
	u, err = e.users.Update(ctx, res.ID, domain.UserPatch{IsOperator: ptr(true)}, actor(boss))
	if err != nil || u.IsAdmin || !u.IsOperator {
		t.Fatalf("admin to operator: %+v %v", u, err)
	}
	if e.sessions(u) != 0 {
		t.Error("demoted admin keeps sessions")
	}
	u, err = e.users.Update(ctx, res.ID, domain.UserPatch{IsOperator: ptr(false)}, actor(boss))
	if err != nil || u.Staff() {
		t.Fatalf("drop operator: %+v %v", u, err)
	}
	if e.auditCount(domain.ActUserOperatorGranted) != 2 || e.auditCount(domain.ActUserOperatorRevoked) != 2 {
		t.Errorf("audit: granted %d revoked %d", e.auditCount(domain.ActUserOperatorGranted), e.auditCount(domain.ActUserOperatorRevoked))
	}
	// The last admin cannot be made an operator.
	if _, err := e.users.Update(ctx, other.ID, domain.UserPatch{IsOperator: ptr(true)}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.users.Update(ctx, boss.ID, domain.UserPatch{IsOperator: ptr(true)}, actor(boss)); !errors.Is(err, domain.ErrLastAdmin) {
		t.Errorf("last admin to operator: %v", err)
	}
	// Operators are staff in listings and notices.
	staff, _, err := e.r.Users.List(ctx, domain.UserFilter{Staff: true})
	if err != nil || len(staff) != 3 {
		t.Errorf("staff = %d %v", len(staff), err)
	}
}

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
	boss := e.mkUser("+380500000211", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "211")
	second := e.mkUser("+380500000212", admin)
	e.link(second, "212")
	op := e.mkUser("+380500000213", operator)
	e.link(op, "213")
	res := e.mkUser("+380500000214", func(u *domain.User) { u.FirstName, u.LastName = "New", "Person" })

	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{IsOperator: ptr(true)}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	texts := e.outboxTexts()
	if len(texts) != 2 { // both admins, not the operator
		t.Fatalf("alerts = %q", texts)
	}
	if !strings.Contains(texts[0], "Boss One") || !strings.Contains(texts[0], "New Person") || !strings.Contains(texts[0], "operator") {
		t.Errorf("alert text = %q", texts[0])
	}
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{FirstName: ptr("Renamed")}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := len(e.outboxTexts()); got != 2 {
		t.Errorf("a plain edit alerted: %d", got)
	}
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{IsAdmin: ptr(true)}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.users.Update(ctx, res.ID, domain.UserPatch{IsMCP: ptr(true)}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	// The new admin has no messenger yet, so still two admins get each: 2 + 2 + 2.
	if got := len(e.outboxTexts()); got != 6 {
		t.Errorf("alerts after admin+mcp = %d", got)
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
