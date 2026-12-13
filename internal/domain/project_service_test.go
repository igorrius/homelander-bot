package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type projEnv struct {
	*env
	modules *domain.ModuleService
	svc     *domain.ProjectService
	admin   domain.User
}

func newProjEnv(t *testing.T) *projEnv {
	t.Helper()
	e := newEnv(t)
	p := &projEnv{env: e}
	p.modules = &domain.ModuleService{R: e.r, Now: e.clock.Now}
	p.svc = &domain.ProjectService{R: e.r, Now: e.clock.Now, Modules: p.modules, Data: e.data, Catalog: e.catalog}
	p.modules.Defs = []domain.ModuleDef{on(p.svc.Def())}
	e.data.Modules = p.modules
	if err := p.modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	p.admin = e.mkUser("+380500000001", func(u *domain.User) { admin(u); u.FirstName = "Admin" })
	return p
}

func act(u domain.User) domain.Actor { return domain.Actor{UserID: &u.ID} }

func (p *projEnv) create(title string, mod ...func(*domain.ProjectInput)) domain.Project {
	p.t.Helper()
	in := domain.ProjectInput{Title: &title}
	for _, m := range mod {
		m(&in)
	}
	pr, err := p.svc.Create(ctx, in, p.admin, act(p.admin))
	if err != nil {
		p.t.Fatal(err)
	}
	return pr
}

func (p *projEnv) team(id int64, members ...domain.TeamMember) {
	p.t.Helper()
	if _, err := p.svc.SetTeam(ctx, id, members, p.admin, act(p.admin)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *projEnv) publish(id int64) {
	p.t.Helper()
	if err := p.svc.Publish(ctx, id, p.admin, act(p.admin)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *projEnv) listRows() []map[string]json.RawMessage {
	p.t.Helper()
	v, err := p.data.Get(ctx, domain.ProjectsListKey)
	if err != nil {
		p.t.Fatal(err)
	}
	out := []map[string]json.RawMessage{}
	for _, r := range v.Rows {
		out = append(out, r.Cells)
	}
	return out
}

func TestProjectPermissionMatrix(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Cameras")
	money := p.mkResident("+380500000011", p.apt(p.house, 1))
	work := p.mkResident("+380500000012", p.apt(p.house, 2))
	lead := p.mkResident("+380500000013", p.apt(p.house, 3))
	outsider := p.mkResident("+380500000014", p.apt(p.house, 4))
	helper := p.mkUser("+380500000015")
	members := []domain.TeamMember{
		{UserID: money.ID, Perms: domain.ProjectPerms{Money: true}},
		{UserID: work.ID, Perms: domain.ProjectPerms{Work: true}},
		{UserID: lead.ID, Perms: domain.ProjectPerms{Money: true, Work: true, Manage: true}},
		{UserID: helper.ID, Perms: domain.ProjectPerms{Manage: true}},
	}
	p.team(pr.ID, members...)
	st, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Wiring")}, lead, act(lead))
	if err != nil {
		t.Fatal(err)
	}

	// A draft: the team and admins see it, other residents do not.
	for _, tc := range []struct {
		who  domain.User
		want error
	}{{p.admin, nil}, {money, nil}, {work, nil}, {lead, nil}, {helper, nil}, {outsider, domain.ErrNotFound}} {
		if _, err := p.svc.Get(ctx, pr.ID, tc.who); (tc.want == nil && err != nil) || !errors.Is(err, tc.want) {
			t.Errorf("draft Get by %d = %v, want %v", tc.who.ID, err, tc.want)
		}
	}
	p.publish(pr.ID)
	if _, err := p.svc.Get(ctx, pr.ID, outsider); err != nil {
		t.Errorf("published Get by a resident = %v", err)
	}

	edit := func(u domain.User) error {
		_, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Summary: ptr("by " + u.Phone)}, u, act(u))
		return err
	}
	stageStatus := func(u domain.User) error {
		_, err := p.svc.UpdateStage(ctx, pr.ID, st.ID, domain.StageInput{Status: ptr(domain.ProjectExecution)}, u, act(u))
		return err
	}
	stageTitle := func(u domain.User) error {
		_, err := p.svc.UpdateStage(ctx, pr.ID, st.ID, domain.StageInput{Title: ptr("Wiring " + u.Phone)}, u, act(u))
		return err
	}
	addStage := func(u domain.User) error {
		_, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("More " + u.Phone)}, u, act(u))
		return err
	}
	setTeam := func(u domain.User) error {
		// The same team: an admin's call changes nothing, so the matrix goes on with everyone.
		_, err := p.svc.SetTeam(ctx, pr.ID, members, u, act(u))
		return err
	}
	type row struct {
		name string
		op   func(domain.User) error
		ok   []domain.User
	}
	everyone := []domain.User{p.admin, money, work, lead, helper, outsider}
	for _, r := range []row{
		{"edit", edit, []domain.User{p.admin, lead, helper}},
		{"stage status", stageStatus, []domain.User{p.admin, work, lead, helper}},
		{"stage title", stageTitle, []domain.User{p.admin, lead, helper}},
		{"add stage", addStage, []domain.User{p.admin, lead, helper}},
		{"set team", setTeam, []domain.User{p.admin}},
	} {
		for _, u := range everyone {
			allowed := false
			for _, ok := range r.ok {
				allowed = allowed || ok.ID == u.ID
			}
			err := r.op(u)
			if allowed && err != nil {
				t.Errorf("%s by %s: %v", r.name, u.Phone, err)
			}
			if !allowed && !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("%s by %s = %v, want forbidden", r.name, u.Phone, err)
			}
		}
	}
	// Only admins publish, delete and reopen; a blocked team member has no rights.
	if err := p.svc.Delete(ctx, pr.ID, "no", lead, act(lead)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("delete by lead = %v", err)
	}
	blocked := lead
	blocked.Status = domain.StatusDisabled
	if err := edit(blocked); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("edit by a blocked lead = %v", err)
	}
	// A resident of another project is nobody here.
	other := p.create("Barrier")
	p.publish(other.ID)
	p.team(other.ID, domain.TeamMember{UserID: outsider.ID, Perms: domain.ProjectPerms{Money: true, Work: true, Manage: true}})
	if err := edit(outsider); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("lead of another project = %v", err)
	}
	if n := p.auditCount(domain.ActProjectTeamChanged); n != 2 {
		t.Errorf("team_changed audits = %d", n)
	}
}

func TestProjectFinishedIsReadOnlyForTheTeam(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Radiators")
	lead := p.mkUser("+380500000021")
	p.team(pr.ID, domain.TeamMember{UserID: lead.ID, Perms: domain.ProjectPerms{Work: true, Manage: true}})
	p.publish(pr.ID)
	d, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Status: ptr(domain.ProjectDone)}, lead, act(lead))
	if err != nil || d.Status != domain.ProjectDone || d.ActualEnd != "2026-11-27" {
		t.Fatalf("done = %+v, %v", d.Project, err)
	}
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Title: ptr("x")}, lead, act(lead)); !errors.Is(err, domain.ErrProjectFinished) {
		t.Errorf("edit a done project = %v", err)
	}
	// An admin may still edit it, and reopens it.
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Summary: ptr("final")}, p.admin, act(p.admin)); err != nil {
		t.Errorf("admin edit = %v", err)
	}
	if err := p.svc.Reopen(ctx, pr.ID, domain.ProjectDone, p.admin, act(p.admin)); err == nil {
		t.Error("reopened to a finished status")
	}
	if err := p.svc.Reopen(ctx, pr.ID, domain.ProjectExecution, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if err := p.svc.Reopen(ctx, pr.ID, domain.ProjectExecution, p.admin, act(p.admin)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("reopen an open project = %v", err)
	}
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Title: ptr("Radiators, part 2")}, lead, act(lead)); err != nil {
		t.Errorf("edit after reopen = %v", err)
	}
	if n := p.auditCount(domain.ActProjectStatusChanged); n != 2 {
		t.Errorf("status_changed audits = %d", n)
	}
}

func TestProjectHiddenStage(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Battery", func(in *domain.ProjectInput) { in.CollectionOn = ptr(true) })
	target := int64(2500000)
	d, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Collection: &domain.StageInput{Target: &target, CollectionOpen: ptr(true)}}, p.admin, act(p.admin))
	if err != nil {
		t.Fatal(err)
	}
	if h := d.HiddenStage(); h == nil || *h.Target != target || !h.CollectionOpen || len(d.VisibleStages()) != 0 {
		t.Fatalf("hidden = %+v", d.Stages)
	}
	// The first stage takes over the hidden stage with its collection.
	first, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Battery and inverter")}, p.admin, act(p.admin))
	if err != nil || first.ID != d.HiddenStage().ID || first.Hidden || !first.CollectionOpen {
		t.Fatalf("first = %+v, %v", first, err)
	}
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Collection: &domain.StageInput{Target: &target}}, p.admin, act(p.admin)); err == nil {
		t.Error("project collection set while it has stages")
	}
	second, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Wiring"), CollectionOpen: ptr(true)}, p.admin, act(p.admin))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["collectionOpen"] != "open_elsewhere" {
		t.Fatalf("second open collection = %v", err)
	}
	if second, err = p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Wiring")}, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if err := p.svc.DeleteStage(ctx, pr.ID, first.ID, p.admin, act(p.admin)); !errors.As(err, &ve) || ve.Fields["stage"] != "collection_open" {
		t.Errorf("delete a collecting stage = %v", err)
	}
	if _, err := p.svc.UpdateStage(ctx, pr.ID, first.ID, domain.StageInput{CollectionOpen: ptr(false)}, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.UpdateStage(ctx, pr.ID, second.ID, domain.StageInput{CollectionOpen: ptr(true)}, p.admin, act(p.admin)); err != nil {
		t.Fatalf("open the next stage = %v", err)
	}
	if _, err := p.svc.UpdateStage(ctx, pr.ID, second.ID, domain.StageInput{CollectionOpen: ptr(false)}, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if err := p.svc.DeleteStage(ctx, pr.ID, first.ID, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	// The last stage goes back to being the hidden one.
	if err := p.svc.DeleteStage(ctx, pr.ID, second.ID, p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	d, _ = p.svc.Get(ctx, pr.ID, p.admin)
	if len(d.Stages) != 1 || !d.Stages[0].Hidden || d.Stages[0].ID != second.ID || d.Stages[0].Title != "" {
		t.Fatalf("after deleting every stage = %+v", d.Stages)
	}
	if _, err := p.svc.UpdateStage(ctx, pr.ID, second.ID, domain.StageInput{Title: ptr("x")}, p.admin, act(p.admin)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the hidden stage edited as a stage: %v", err)
	}
	d, _ = p.svc.Get(ctx, pr.ID, p.admin)
	if d.ReadyToFinish() {
		t.Error("a project without stages is ready to finish")
	}
}

func TestProjectCountedPremises(t *testing.T) {
	p := newProjEnv(t) // house "1" with flats 1–10
	b := p.mkHouse("2", 1, 4)
	p.mkPremise(b.ID, "Н-1", domain.PremiseNonresidential, nil)
	p.mkPremise(0, "К-1", domain.PremiseNonresidential, nil)
	pr := p.create("Yard")
	d, _ := p.svc.Get(ctx, pr.ID, p.admin)
	if d.Counted != 16 {
		t.Errorf("community = %d, want 16", d.Counted)
	}
	d, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{Scope: ptr(domain.ScopeHouses), HouseIDs: &[]int64{b.ID},
		PremiseTypes: &[]domain.PremiseType{domain.PremiseApartment}}, p.admin, act(p.admin))
	if err != nil || d.Counted != 4 {
		t.Fatalf("house 2 flats = %d, %v", d.Counted, err)
	}
	// A house list without houses, or a house that does not exist, is refused.
	var ve *domain.ValidationError
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{HouseIDs: &[]int64{}}, p.admin, act(p.admin)); !errors.As(err, &ve) || ve.Fields["houseIds"] != "required" {
		t.Errorf("no houses = %v", err)
	}
	if _, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{HouseIDs: &[]int64{999}}, p.admin, act(p.admin)); !errors.As(err, &ve) || ve.Fields["houseIds"] != "invalid" {
		t.Errorf("unknown house = %v", err)
	}
	// Switching to the whole community drops the houses.
	d, _ = p.svc.Update(ctx, pr.ID, domain.ProjectInput{Scope: ptr(domain.ScopeCommunity)}, p.admin, act(p.admin))
	if len(d.HouseIDs) != 0 || d.Counted != 14 {
		t.Errorf("community flats = %+v %d", d.HouseIDs, d.Counted)
	}
}

func TestProjectValidation(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Cameras")
	draftPoll := domain.Poll{Question: "?", Count: domain.CountApartment, State: domain.PollDraft, EndsAt: p.clock.t, CreatedAt: p.clock.t, UpdatedAt: p.clock.t}
	if err := p.r.Polls.Create(ctx, &draftPoll); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		in    domain.ProjectInput
		field string
		want  string
	}{
		{"no title", domain.ProjectInput{Title: ptr("  ")}, "title", "required"},
		{"long summary", domain.ProjectInput{Summary: ptr(strings.Repeat("я", 301))}, "summary", "too_long"},
		{"bad day", domain.ProjectInput{PlannedStart: ptr("2026-13-01")}, "plannedStart", "invalid"},
		{"end before start", domain.ProjectInput{PlannedStart: ptr("2026-12-10"), PlannedEnd: ptr("2026-12-01")}, "plannedEnd", "before_start"},
		{"jar without link", domain.ProjectInput{PayWays: &[]domain.PayWay{{Kind: domain.PayJar}}}, "payWays.0.url", "required"},
		{"jar not a web link", domain.ProjectInput{PayWays: &[]domain.PayWay{{Kind: domain.PayJar, URL: "javascript:alert(1)"}}}, "payWays.0.url", "invalid"},
		{"bad iban", domain.ProjectInput{PayWays: &[]domain.PayWay{{Kind: domain.PayCash, Text: "Olena"}, {Kind: domain.PayAccount, Recipient: "ОСББ", IBAN: "12"}}}, "payWays.1.iban", "invalid"},
		{"six ways", domain.ProjectInput{PayWays: &[]domain.PayWay{{Kind: domain.PayOther, Text: "1"}, {Kind: domain.PayOther, Text: "2"}, {Kind: domain.PayOther, Text: "3"}, {Kind: domain.PayOther, Text: "4"}, {Kind: domain.PayOther, Text: "5"}, {Kind: domain.PayOther, Text: "6"}}}, "payWays", "too_many"},
		{"unknown way", domain.ProjectInput{PayWays: &[]domain.PayWay{{Kind: "crypto", Text: "x"}}}, "payWays.0.kind", "invalid"},
		{"site page http", domain.ProjectInput{SitePage: ptr("http://example.com/x")}, "sitePage", "invalid"},
		{"site page dots", domain.ProjectInput{SitePage: ptr("/../admin")}, "sitePage", "invalid"},
		{"draft poll", domain.ProjectInput{PollIDs: &[]int64{draftPoll.ID}}, "pollIds", "invalid"},
		{"no types", domain.ProjectInput{PremiseTypes: &[]domain.PremiseType{}}, "premiseTypes", "required"},
		{"bad status", domain.ProjectInput{Status: ptr(domain.ProjectStatus("paused"))}, "status", "invalid"},
	} {
		_, err := p.svc.Update(ctx, pr.ID, tc.in, p.admin, act(p.admin))
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[tc.field] != tc.want {
			t.Errorf("%s = %v, want %s: %s", tc.name, err, tc.field, tc.want)
		}
	}
	// Good values are normalised: IBAN without spaces, upper case; other fields of a kind dropped.
	d, err := p.svc.Update(ctx, pr.ID, domain.ProjectInput{
		PayWays:  &[]domain.PayWay{{Kind: domain.PayAccount, Recipient: " ОСББ ", IBAN: "ua21 3223 1300 0002 6007 2335 6600 1", Purpose: "Камери", Text: "dropped"}},
		SitePage: ptr("/cameras"), PlannedStart: ptr("2026-12-01")}, p.admin, act(p.admin))
	if err != nil {
		t.Fatal(err)
	}
	if w := d.PayWays[0]; w.IBAN != "UA213223130000026007233566001" || w.Recipient != "ОСББ" || w.Text != "" {
		t.Errorf("pay way = %+v", w)
	}
	// The audit has before and after.
	entries, _, _ := p.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ProjectTarget(pr.ID), Actions: []string{domain.ActProjectUpdated}})
	if len(entries) != 1 || !strings.Contains(mustJSON(t, entries[0].Details), `"sitePage":{"from":"","to":"/cameras"}`) {
		t.Errorf("audit = %+v", entries)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProjectDeletePublishAndLists(t *testing.T) {
	p := newProjEnv(t)
	draft := p.create("Barrier")
	live := p.create("Cameras")
	p.publish(live.ID)
	if err := p.svc.Publish(ctx, live.ID, p.admin, act(p.admin)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("publish twice = %v", err)
	}
	resident := p.mkResident("+380500000031", p.apt(p.house, 1))
	helper := p.mkUser("+380500000032")
	p.team(draft.ID, domain.TeamMember{UserID: helper.ID, Perms: domain.ProjectPerms{Work: true}})
	list, total, err := p.svc.List(ctx, domain.ProjectTabActive, resident, 20, 0)
	if err != nil || total != 1 || list[0].ID != live.ID {
		t.Fatalf("resident list = %v %d %v", list, total, err)
	}
	if _, _, err := p.svc.List(ctx, domain.ProjectTabActive, helper, 20, 0); !errors.Is(err, domain.ErrResidentsOnly) {
		t.Errorf("non-resident list = %v", err)
	}
	mine, err := p.svc.Mine(ctx, helper)
	if err != nil || len(mine) != 1 || mine[0].ID != draft.ID || !mine[0].Access.Perms.Work {
		t.Fatalf("mine = %+v, %v", mine, err)
	}
	// Admins manage every project in the admin panel; My projects holds only their own teams' (owner, 2026-12-03).
	if all, _ := p.svc.Mine(ctx, p.admin); len(all) != 0 {
		t.Errorf("admin mine = %d", len(all))
	}
	p.team(draft.ID, domain.TeamMember{UserID: helper.ID, Perms: domain.ProjectPerms{Work: true}},
		domain.TeamMember{UserID: p.admin.ID, Perms: domain.ProjectPerms{Money: true}})
	if own, _ := p.svc.Mine(ctx, p.admin); len(own) != 1 || own[0].ID != draft.ID {
		t.Errorf("admin in a team: mine = %v", own)
	}
	if any, _ := p.svc.ManagesAny(ctx, resident); any {
		t.Error("a resident manages projects")
	}
	drafts, n, _ := p.svc.AdminList(ctx, domain.ProjectTabDrafts, p.admin, 20, 0)
	if n != 1 || drafts[0].ID != draft.ID {
		t.Errorf("admin drafts = %v", drafts)
	}
	var ve *domain.ValidationError
	if err := p.svc.Delete(ctx, live.ID, " ", p.admin, act(p.admin)); !errors.As(err, &ve) || ve.Fields["reason"] != "required" {
		t.Errorf("delete published without reason = %v", err)
	}
	if err := p.svc.Delete(ctx, live.ID, "Duplicate", p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if err := p.svc.Delete(ctx, draft.ID, "", p.admin, act(p.admin)); err != nil {
		t.Errorf("delete a draft = %v", err)
	}
	if n := p.auditCount(domain.ActProjectDeleted); n != 2 {
		t.Errorf("deleted audits = %d", n)
	}
}

func TestProjectsListData(t *testing.T) {
	p := newProjEnv(t)
	v, err := p.data.Get(ctx, domain.ProjectsListKey)
	if err != nil || v.Item.Visibility != domain.VisPublic || v.Item.Owner != domain.ProjectsOwner {
		t.Fatalf("item = %+v, %v", v.Item, err)
	}
	lead := p.mkUser("+380500000041", func(u *domain.User) { u.FirstName, u.LastName = "Secretname", "Hiddenlast" })
	p.create("Draft only")
	hidden := p.create("Not on site", func(in *domain.ProjectInput) { in.ShowOnSite = ptr(false) })
	p.publish(hidden.ID)
	pr := p.create("Battery", func(in *domain.ProjectInput) {
		in.CollectionOn = ptr(true)
		in.Summary = ptr("For the entrance lights")
		in.PayWays = &[]domain.PayWay{{Kind: domain.PayCash, Text: "to the house committee"}}
	})
	p.team(pr.ID, domain.TeamMember{UserID: lead.ID, Perms: domain.ProjectPerms{Manage: true}})
	if rows := p.listRows(); len(rows) != 0 {
		t.Fatalf("rows before publishing = %v", rows)
	}
	p.publish(pr.ID)
	if _, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Battery"), Target: ptr(int64(1200050))}, lead, act(lead)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.AddStage(ctx, pr.ID, domain.StageInput{Title: ptr("Wiring"), Target: ptr(int64(500000))}, lead, act(lead)); err != nil {
		t.Fatal(err)
	}
	rows := p.listRows()
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	r := rows[0]
	for col, want := range map[string]string{"title": `"Battery"`, "status": `"idea"`, "scope": `"community"`, "currency": `"UAH"`,
		"target": `17000.5`, "collected": `0`, "counted": `10`, "page": `"/projects/` + mustJSON(t, pr.ID) + `"`} {
		if string(r[col]) != want {
			t.Errorf("%s = %s, want %s", col, r[col], want)
		}
	}
	if !strings.Contains(string(r["stages"]), `\"title\":\"Wiring\"`) || !strings.Contains(string(r["pay_ways"]), "house committee") {
		t.Errorf("stages / pay_ways = %s / %s", r["stages"], r["pay_ways"])
	}
	all := mustJSON(t, rows)
	for _, private := range []string{"Secretname", "Hiddenlast", "+38050", `"user`} {
		if strings.Contains(all, private) {
			t.Errorf("projects.list leaks %q: %s", private, all)
		}
	}
	// The currency follows the setting.
	if _, err := p.svc.SaveSettings(ctx, domain.ProjectSettings{Currency: "eur"}, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if c := p.listRows()[0]["currency"]; string(c) != `"EUR"` {
		t.Errorf("currency = %s", c)
	}
	if _, err := p.svc.SaveSettings(ctx, domain.ProjectSettings{Currency: "euro"}, act(p.admin)); err == nil {
		t.Error("currency euro accepted")
	}
}

func TestProjectsModuleOff(t *testing.T) {
	p := newProjEnv(t)
	pr := p.create("Cameras")
	if _, err := p.modules.SetEnabled(ctx, domain.ProjectsCode, false, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.Get(ctx, pr.ID, p.admin); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Get while off = %v", err)
	}
	if _, err := p.svc.Create(ctx, domain.ProjectInput{Title: ptr("x")}, p.admin, act(p.admin)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Create while off = %v", err)
	}
}

func TestModulePageNames(t *testing.T) {
	p := newProjEnv(t)
	page := func(path string) []domain.PageFileInput {
		return []domain.PageFileInput{{Path: "index.html", Data: []byte("<p>home</p>")}, {Path: path, Data: []byte("<p>x</p>")}}
	}
	_, err := p.pages.CreateDraft(ctx, page("projects.html"), "", act(p.admin))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["files"] != "reserved_page_name" || ve.Details["path"] != "projects.html" {
		t.Fatalf("new projects page = %v", err)
	}
	// A folder or another name is fine.
	if _, err := p.pages.CreateDraft(ctx, page("projects/cameras.html"), "", act(p.admin)); err != nil {
		t.Errorf("projects folder = %v", err)
	}
	// A site that already publishes projects.html keeps it.
	if _, err := p.db.Exec(`INSERT INTO page_versions (status, note, created_at, updated_at, published_at) VALUES ('published', '', '2026-01-01', '2026-01-01', '2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec(`INSERT INTO page_files (version_id, path, content_type, data, sha256, size) SELECT id, 'projects.html', 'text/html', X'00', '', 1 FROM page_versions WHERE status = 'published'`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.pages.CreateDraft(ctx, page("projects.html"), "", act(p.admin)); err != nil {
		t.Errorf("kept projects page = %v", err)
	}
	if got := domain.PagesOf([]domain.PageFile{{Path: "projects.html"}}); len(got) != 1 {
		t.Errorf("PagesOf drops projects.html: %v", got)
	}
}

// TestProjectsNeedProjectsManage (roles spec §5.3): projects are managed with projects.manage, not with any role. In
// the cabinet every role holder is a reader, as residents are (owner, Q6): they read published projects and manage
// none through a role.
func TestProjectsNeedProjectsManage(t *testing.T) {
	t.Parallel()
	p := newProjEnv(t)
	pm := p.mkUser("+380500000041", holding(p.mkRole("projects", domain.PermProjectsManage).Key))
	editor := p.mkUser("+380500000042", holding(p.mkRole("editor", domain.PermFeedPublish).Key))
	title := "Cameras"
	if _, err := p.svc.Create(ctx, domain.ProjectInput{Title: &title}, editor, act(editor)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("feed.publish creates a project: %v", err)
	}
	if _, _, err := p.svc.AdminList(ctx, domain.ProjectTabDrafts, editor, 10, 0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("feed.publish lists drafts: %v", err)
	}
	pr, err := p.svc.Create(ctx, domain.ProjectInput{Title: &title}, pm, act(pm))
	p.must(err)
	if list, _, err := p.svc.AdminList(ctx, domain.ProjectTabDrafts, pm, 10, 0); err != nil || len(list) != 1 {
		t.Fatalf("projects.manage drafts = %v, %v", list, err)
	}
	if ok, err := p.svc.ManagesAny(ctx, editor); err != nil || ok {
		t.Errorf("feed.publish manages a project: %v %v", ok, err)
	}
	p.publish(pr.ID)
	for _, u := range []domain.User{pm, editor} {
		cab := domain.CabinetUser(u)
		if len(cab.Roles) != 0 || cab.Can(domain.PermProjectsManage) || !cab.Resident() {
			t.Errorf("cabinet user %+v", cab)
		}
		list, _, err := p.svc.List(ctx, domain.ProjectTabActive, cab, 10, 0)
		if err != nil || len(list) != 1 {
			t.Errorf("cabinet list for %s = %v, %v", u.FirstName, list, err)
		}
		if ok, err := p.svc.ManagesAny(ctx, cab); err != nil || ok {
			t.Errorf("cabinet: %s manages a project: %v %v", u.Phone, ok, err)
		}
	}
}
