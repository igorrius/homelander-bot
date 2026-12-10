package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// A standing community fund: the balance (collected − spent) reaches residents, the site, the chats and the open
// report only when the module's settings allow it and the project's own switch is on (owner, 2026-12-10).
func TestProjectBalanceToResidents(t *testing.T) {
	e := newExpEnv(t)
	if _, err := e.record(e.money, domain.ContributionInput{OtherName: "Opening balance", Amount: 500000}); err != nil {
		t.Fatal(err)
	}
	e.mustAdd(e.money, "Barrier repair", 120000)
	on := true
	show := func(u domain.User) error {
		_, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{ShowBalance: &on}, u, act(u))
		return err
	}
	balance := func(u domain.User) (int64, bool) { return e.view(u).Balance() }

	// Off by default: the team sees it, residents, the site and the chats do not.
	if b, ok := balance(e.lead); !ok || b != 380000 {
		t.Fatalf("team's balance = %d %v", b, ok)
	}
	if _, ok := balance(e.resident); ok {
		t.Fatal("a resident sees the balance by default")
	}
	var ve *domain.ValidationError
	if err := show(e.lead); !errors.As(err, &ve) || ve.Fields["showBalance"] != "balance_off" {
		t.Fatalf("the switch while the module does not allow it: %v", err)
	}

	// Allowed in the module, but the project's switch is still off.
	set, err := e.svc.Settings(ctx)
	e.must(err)
	set.BalanceAllowed = true
	if _, err := e.svc.SaveSettings(ctx, set, act(e.admin)); err != nil {
		t.Fatal(err)
	}
	if _, ok := balance(e.resident); ok {
		t.Fatal("a resident sees the balance before the project shows it")
	}
	if _, ok := e.listRows()[0]["balance"]; ok {
		t.Fatal("projects.list has the balance before the project shows it")
	}

	// Both on: residents, projects.list, the chats' status message and the open report.
	e.must(show(e.lead))
	if b, ok := balance(e.resident); !ok || b != 380000 {
		t.Fatalf("resident's balance = %d %v", b, ok)
	}
	if got := string(e.listRows()[0]["balance"]); got != "3800" {
		t.Fatalf("projects.list balance = %s", got)
	}
	pr := e.view(e.admin).Project
	m, err := e.svc.StatusMessage(ctx, pr)
	e.must(err)
	if !strings.Contains(m.Text, "Залишок") {
		t.Fatalf("status message has no balance:\n%s", m.Text)
	}
	r, err := e.svc.BuildReport(ctx, pr, domain.ReportOpen, "en")
	e.must(err)
	if !hasKPI(r, "Balance") {
		t.Fatalf("open report has no balance: %+v", r.KPIs)
	}

	// The module stops allowing it: hidden again everywhere, the project's switch stays for later.
	set.BalanceAllowed = false
	if _, err := e.svc.SaveSettings(ctx, set, act(e.admin)); err != nil {
		t.Fatal(err)
	}
	if _, ok := balance(e.resident); ok {
		t.Fatal("a resident sees the balance after the module stopped allowing it")
	}
	if _, ok := e.listRows()[0]["balance"]; ok {
		t.Fatal("projects.list keeps the balance after the module stopped allowing it")
	}
	if !e.view(e.admin).ShowBalance {
		t.Fatal("the project's switch was lost")
	}
	m, err = e.svc.StatusMessage(ctx, pr)
	e.must(err)
	if strings.Contains(m.Text, "Залишок") {
		t.Fatalf("status message keeps the balance:\n%s", m.Text)
	}
	r, err = e.svc.BuildReport(ctx, pr, domain.ReportOpen, "en")
	e.must(err)
	if hasKPI(r, "Balance") {
		t.Fatal("open report keeps the balance")
	}
	r, err = e.svc.BuildReport(ctx, pr, domain.ReportClosed, "en")
	e.must(err)
	if !hasKPI(r, "Balance") {
		t.Fatal("closed report lost the balance")
	}
}

func hasKPI(r domain.Report, label string) bool {
	for _, k := range r.KPIs {
		if k.Label == label {
			return true
		}
	}
	return false
}
