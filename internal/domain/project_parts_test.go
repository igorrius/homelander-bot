package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// fieldErr returns the code of a validation error's field ("" when err is something else).
func fieldCode(err error, field string) string {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		return ve.Fields[field]
	}
	return ""
}

func TestProjectPartsDefaultOff(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Clean-up day")
	if pr.CollectionOn || pr.ExpensesOn || pr.Progress != nil {
		t.Fatalf("new project parts = %v %v %v", pr.CollectionOn, pr.ExpensesOn, pr.Progress)
	}
	// Without a collection the stages' money settings are refused, the rest of a stage is fine.
	if _, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Paint"), Target: ptr(int64(5000))}, p.admin, act(p.admin)); fieldCode(err, "collection") != "off" {
		t.Errorf("stage target without a collection = %v", err)
	}
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Collection: &domain.StageInput{CollectionOpen: ptr(true)}}, p.admin, act(p.admin)); fieldCode(err, "collection") != "off" {
		t.Errorf("open the project's collection while off = %v", err)
	}
	if _, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Paint")}, p.admin, act(p.admin)); err != nil {
		t.Errorf("a stage without money = %v", err)
	}
}

func TestProjectCollectionSwitch(t *testing.T) {
	m := newMoneyEnv(t)
	// Only the Project tick and admins switch the parts.
	for _, u := range []domain.User{m.money, m.work, m.resident} {
		if _, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: ptr(false)}, u, act(u)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s switches the collection = %v", u.FirstName, err)
		}
	}
	c, err := m.submit(m.resident, 30000)
	m.must(err)
	if _, err := m.record(m.money, domain.ContributionInput{OtherName: "Sponsor", Amount: 50000}); err != nil {
		t.Fatal(err)
	}
	// Not while a contribution waits for confirmation.
	if _, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: ptr(false)}, m.lead, act(m.lead)); fieldCode(err, "collectionOn") != "pending" {
		t.Fatalf("switch off with a pending one = %v", err)
	}
	if _, err := m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money)); err != nil {
		t.Fatal(err)
	}
	d, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: ptr(false)}, m.lead, act(m.lead))
	if err != nil {
		t.Fatal(err)
	}
	// Switching off closes the open collection and keeps its target and the money.
	if h := d.HiddenStage(); h.CollectionOpen || h.Target == nil {
		t.Errorf("hidden stage after switching off = %+v", h)
	}
	if n := m.auditCount(domain.ActProjectUpdated); n == 0 {
		t.Error("the switch is not audited")
	}

	// Nothing about money for anyone while off.
	for _, u := range []domain.User{m.admin, m.lead, m.money, m.resident} {
		mo := m.view(u).Money
		if mo.Totals.Collected != 0 || mo.SeesMoney || mo.CanContribute || mo.Open != nil || len(mo.Premises) != 0 ||
			len(mo.Submissions) != 0 || mo.Contributors != nil || mo.TeamSuggested != nil {
			t.Errorf("%s sees money while off: %+v", u.FirstName, mo)
		}
	}
	if _, err := m.submit(m.resident, 1000); fieldCode(err, "collection") != "off" {
		t.Errorf("I contributed while off = %v", err)
	}
	if _, err := m.record(m.money, domain.ContributionInput{OtherName: "Sponsor", Amount: 100}); !errors.Is(err, domain.ErrCollectionOff) {
		t.Errorf("record while off = %v", err)
	}
	if _, _, err := m.svc.Contributions(ctx, m.pr.ID, domain.ContributionFilter{}, m.admin); !errors.Is(err, domain.ErrCollectionOff) {
		t.Errorf("contributions list while off = %v", err)
	}
	if _, _, err := m.svc.ContributionHistory(ctx, m.pr.ID, c.ID, m.money); !errors.Is(err, domain.ErrCollectionOff) {
		t.Errorf("history while off = %v", err)
	}
	if _, err := m.svc.CancelContribution(ctx, m.pr.ID, c.ID, "typo", m.money, act(m.money)); !errors.Is(err, domain.ErrCollectionOff) {
		t.Errorf("cancel while off = %v", err)
	}
	if ok, err := m.svc.CanConfirm(ctx, m.money); err != nil || ok {
		t.Errorf("the Money member still has a queue: %v, %v", ok, err)
	}
	if q, err := m.svc.Queue(ctx, m.admin); err != nil || len(q) != 0 {
		t.Errorf("admin queue = %v, %v", q, err)
	}
	// The project with its confirmed money is still not deleted.
	if err := m.svc.Delete(ctx, m.pr.ID, "no money", m.admin, act(m.admin)); !errors.Is(err, domain.ErrProjectHasMoney) {
		t.Errorf("delete with hidden money = %v", err)
	}

	// Back on: the money comes back, the collection stays closed until the team opens it.
	_, err = m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: ptr(true)}, m.admin, act(m.admin))
	m.must(err)
	if mo := m.view(m.resident).Money; mo.Totals.Collected != 80000 || mo.CanContribute || mo.Open != nil {
		t.Errorf("money after switching on = %+v", mo)
	}
}

func TestProjectProgress(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Clean-up day")
	upd := func(in domain.ProjectInput) (domain.ProjectDetail, error) { return p.svc.Update(ctx, pr.ID, in, p.admin, act(p.admin)) }
	d, err := upd(domain.ProjectInput{})
	p.must(err)
	if d.Progress() != nil {
		t.Errorf("progress of a bare project = %+v", d.Progress())
	}
	for _, bad := range []int{-1, 101} {
		if _, err := upd(domain.ProjectInput{Progress: ptr(bad)}); fieldCode(err, "progressPercent") != "out_of_range" {
			t.Errorf("progress %d = %v", bad, err)
		}
	}
	if d, err = upd(domain.ProjectInput{Progress: ptr(60)}); err != nil {
		t.Fatal(err)
	}
	if pg := d.Progress(); pg == nil || pg.FromStages || pg.Percent != 60 {
		t.Errorf("percentage progress = %+v", pg)
	}
	// Work and Money ticks do not set it.
	work := p.mkUser("+380500000051", func(u *domain.User) { u.FirstName = "Work" })
	p.team(pr.ID, domain.TeamMember{UserID: work.ID, Perms: domain.ProjectPerms{Work: true, Money: true}})
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Progress: ptr(70)}, work, act(work)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("work tick sets progress = %v", err)
	}

	// With stages the progress comes from them; the percentage is kept for later and cannot be set.
	var ids []int64
	for _, title := range []string{"Gather", "Clean", "Paint", "Plant", "Celebrate"} {
		st, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr(title)}, p.admin, act(p.admin))
		p.must(err)
		ids = append(ids, st.ID)
	}
	if _, err := upd(domain.ProjectInput{Progress: ptr(10)}); fieldCode(err, "progressPercent") != "from_stages" {
		t.Errorf("percentage with stages = %v", err)
	}
	if _, err := upd(domain.ProjectInput{ClearProgress: true}); err != nil {
		t.Errorf("clearing is always allowed: %v", err)
	}
	status := func(i int, s domain.ProjectStatus) {
		_, err := p.svc.UpdateStage(ctx, pr.ID, ids[i], domain.StageInput{Status: &s}, p.admin, act(p.admin))
		p.must(err)
	}
	status(0, domain.ProjectDone)
	status(1, domain.ProjectDone)
	status(2, domain.ProjectCancelled)
	d, _ = p.svc.Get(ctx, pr.ID, p.admin)
	if pg := d.Progress(); pg == nil || !pg.FromStages || pg.Done != 2 || pg.Total != 4 || pg.Percent != 50 {
		t.Errorf("stage progress = %+v", pg)
	}
	for i := range ids {
		status(i, domain.ProjectCancelled)
	}
	d, _ = p.svc.Get(ctx, pr.ID, p.admin)
	if pg := d.Progress(); pg != nil {
		t.Errorf("every stage cancelled = %+v", pg)
	}
}

func TestProjectsListWithoutMoney(t *testing.T) {
	m := newMoneyEnv(t)
	if _, err := m.record(m.money, domain.ContributionInput{OtherName: "Sponsor", Amount: 50000}); err != nil {
		t.Fatal(err)
	}
	row := func() map[string]string {
		out := map[string]string{}
		for _, r := range m.listRows() {
			if string(r["title"]) == `"Cameras"` {
				for k, v := range r {
					out[k] = string(v)
				}
			}
		}
		return out
	}
	r := row()
	if r["collection"] != "true" || r["collected"] != "500" || r["counted"] != "10" || r["expenses"] != "false" || r["spent"] != "" {
		t.Errorf("row with a collection = %v", r)
	}
	if _, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: ptr(false), Progress: ptr(25),
		PayWays: &[]domain.PayWay{{Kind: domain.PayCash, Text: "to Olena"}}}, m.admin, act(m.admin)); err != nil {
		t.Fatal(err)
	}
	r = row()
	for _, col := range []string{"target", "collected", "other_sources", "contributed", "counted", "pay_ways", "spent", "stages_done"} {
		if r[col] != "" {
			t.Errorf("%s = %s while the collection is off", col, r[col])
		}
	}
	if r["collection"] != "false" || r["progress"] != "25" {
		t.Errorf("row without money = %v", r)
	}
	if strings.Contains(r["stages"], "500") {
		t.Errorf("stages carry money: %s", r["stages"])
	}
	// Expenses on: spent is there (0 until expenses are recorded), the collection stays off.
	if _, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{ExpensesOn: ptr(true)}, m.admin, act(m.admin)); err != nil {
		t.Fatal(err)
	}
	if r = row(); r["spent"] != "0" || r["collected"] != "" {
		t.Errorf("row with expenses only = %v", r)
	}
}
