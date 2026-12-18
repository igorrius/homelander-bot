package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// reqProjEnv has both «Звернення» and Projects on, wired as in main: the project leads its requests (#459).
type reqProjEnv struct {
	*reqEnv
	projects *domain.ProjectService
	admin    domain.User
}

func newReqProjEnv(t *testing.T) *reqProjEnv {
	t.Helper()
	r := newReqEnv(t)
	p := &domain.ProjectService{R: r.r, Now: r.clock.Now, Modules: r.mods, Data: r.data, Catalog: r.catalog, Requests: r.svc}
	r.mods.Defs = append(r.mods.Defs, on(p.Def()))
	r.data.Modules = r.mods
	if err := r.mods.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	adm := r.mkUser("+380500000020", admin)
	return &reqProjEnv{reqEnv: r, projects: p, admin: r.get(adm.ID)}
}

func (e *reqProjEnv) project(title string) domain.Project {
	e.t.Helper()
	p, err := e.projects.Create(ctx, domain.ProjectInput{Title: &title}, e.admin, actor(e.admin))
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *reqProjEnv) status(id int64, st domain.ProjectStatus) {
	e.t.Helper()
	if _, err := e.projects.Update(ctx, id, domain.ProjectInput{Status: &st}, e.admin, actor(e.admin)); err != nil {
		e.t.Fatalf("status %s: %v", st, err)
	}
}

func (e *reqProjEnv) accept(id int64) {
	e.t.Helper()
	if _, err := e.svc.Transition(ctx, e.dispatcher, id, "accept", domain.TransitionInput{Assignees: []int64{e.plumber.ID}},
		actor(e.dispatcher)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *reqProjEnv) req(id int64) domain.Request {
	e.t.Helper()
	return e.view(e.dispatcher, id).Request
}

func TestRequestProjectLinkAndDone(t *testing.T) {
	e := newReqProjEnv(t)
	one := e.file(e.a, domain.NewRequest{Title: "Pothole at the gate"})
	two := e.file(e.b, domain.NewRequest{Title: "Pothole again", Scope: domain.RequestScopeHouse, HouseID: e.house.ID})
	dup := e.file(e.c, domain.NewRequest{Title: "Hole in the road", Scope: domain.RequestScopeCommunity})
	e.accept(one.ID)
	if _, err := e.svc.Merge(ctx, e.dispatcher, dup.ID, two.Number, actor(e.dispatcher)); err != nil {
		t.Fatal(err)
	}
	p := e.project("Yard repair")

	// Only a dispatcher links; a finished project or a stranger's stage is refused.
	if _, err := e.svc.LinkToProject(ctx, e.plumber, []int64{one.ID}, p.ID, nil, actor(e.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("plumber links = %v", err)
	}
	bad := int64(999)
	if _, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{one.ID}, p.ID, &bad, actor(e.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("unknown stage = %v", err)
	}
	// The duplicate counts as its main request.
	got, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{one.ID, dup.ID}, p.ID, nil, actor(e.dispatcher))
	if err != nil || len(got) != 2 {
		t.Fatalf("linked = %d, %v", len(got), err)
	}
	for _, id := range []int64{one.ID, two.ID} {
		if r := e.req(id); r.State != "in_project" || r.ProjectID == nil || *r.ProjectID != p.ID {
			t.Fatalf("request %d = state %s project %v", id, r.State, r.ProjectID)
		}
	}
	// A draft: the resident sees that work is planned, not the project's title; the team sees it.
	if ref := e.view(e.a, one.ID).Project; ref == nil || ref.Published || ref.Title != "" || ref.ID != 0 {
		t.Fatalf("resident's ref of a draft = %+v", ref)
	}
	if ref := e.view(e.dispatcher, one.ID).Project; ref == nil || ref.Title != "Yard repair" {
		t.Fatalf("team's ref = %+v", ref)
	}
	if err := e.projects.Publish(ctx, p.ID, e.admin, actor(e.admin)); err != nil {
		t.Fatal(err)
	}
	if ref := e.view(e.a, one.ID).Project; ref == nil || ref.Title != "Yard repair" || !ref.Published {
		t.Fatalf("resident's ref of a published project = %+v", ref)
	}
	// The project's side: the count for everyone (duplicates too), the list for people who work requests.
	pr, err := e.svc.ProjectRequests(ctx, p.ID, e.a)
	if err != nil || pr.Count != 3 || pr.Items != nil {
		t.Fatalf("resident's side = %+v, %v", pr, err)
	}
	if pr, _ = e.svc.ProjectRequests(ctx, p.ID, e.dispatcher); len(pr.Items) != 2 {
		t.Fatalf("dispatcher's list = %+v", pr.Items)
	}
	// A status change goes on each request's timeline.
	e.status(p.ID, domain.ProjectExecution)
	v := e.view(e.a, one.ID)
	if last := v.Entries[len(v.Entries)-1]; last.Data["project_status"] != "execution" || !last.Public {
		t.Fatalf("status entry = %+v", last)
	}
	// Done closes them all, the duplicate with its main request.
	e.status(p.ID, domain.ProjectDone)
	for _, id := range []int64{one.ID, two.ID, dup.ID} {
		if r := e.req(id); r.State != "closed" || r.ClosedAt == nil {
			t.Fatalf("request %d after Done = %s", id, r.State)
		}
	}
	if e.auditCount(domain.ActRequestLinkedToProject) != 2 {
		t.Fatalf("link audit = %d", e.auditCount(domain.ActRequestLinkedToProject))
	}
}

func TestRequestProjectCancelAndUnlink(t *testing.T) {
	e := newReqProjEnv(t)
	one := e.file(e.a, domain.NewRequest{})
	two := e.file(e.b, domain.NewRequest{Scope: domain.RequestScopePremise, PremiseID: e.apt(e.house, 2)})
	p := e.project("Riser")
	if _, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{one.ID, two.ID}, p.ID, nil, actor(e.dispatcher)); err != nil {
		t.Fatal(err)
	}
	// Taking one out sends it to "Accepted" for the dispatcher.
	r, err := e.svc.UnlinkFromProject(ctx, e.dispatcher, one.ID, actor(e.dispatcher))
	if err != nil || r.State != "accepted" || r.ProjectID != nil {
		t.Fatalf("unlinked = %+v, %v", r, err)
	}
	if _, err := e.svc.UnlinkFromProject(ctx, e.dispatcher, one.ID, actor(e.dispatcher)); err == nil {
		t.Fatal("unlinking twice works")
	}
	// Cancelling the project hands the rest back the same way.
	e.status(p.ID, domain.ProjectCancelled)
	if r := e.req(two.ID); r.State != "accepted" || r.ProjectID != nil {
		t.Fatalf("after Cancelled = %s %v", r.State, r.ProjectID)
	}
	if _, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{two.ID}, p.ID, nil, actor(e.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("linking to a cancelled project = %v", err)
	}
}

func TestRequestProjectStageAndDelete(t *testing.T) {
	e := newReqProjEnv(t)
	one := e.file(e.a, domain.NewRequest{})
	two := e.file(e.b, domain.NewRequest{Scope: domain.RequestScopePremise, PremiseID: e.apt(e.house, 2)})
	p := e.project("Roads")
	var stages []domain.ProjectStage
	for _, title := range []string{"Gate", "Back yard"} {
		st, err := e.projects.AddStage(ctx, p.ID, domain.StageInput{Title: &title}, e.admin, actor(e.admin))
		if err != nil {
			t.Fatal(err)
		}
		stages = append(stages, st)
	}
	if _, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{one.ID}, p.ID, &stages[0].ID, actor(e.dispatcher)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.LinkToProject(ctx, e.dispatcher, []int64{two.ID}, p.ID, &stages[1].ID, actor(e.dispatcher)); err != nil {
		t.Fatal(err)
	}
	// The first stage's Done closes only its request, with the stage's closing note.
	note := "Gate patched"
	if _, err := e.projects.CloseStage(ctx, p.ID, stages[0].ID, domain.ClosingInput{Note: &note}, e.admin, actor(e.admin)); err != nil {
		t.Fatal(err)
	}
	if r := e.req(one.ID); r.State != "closed" {
		t.Fatalf("stage request = %s", r.State)
	}
	if v := e.view(e.a, one.ID); v.Entries[len(v.Entries)-1].Text != note {
		t.Fatalf("closing text = %q", v.Entries[len(v.Entries)-1].Text)
	}
	if r := e.req(two.ID); r.State != "in_project" {
		t.Fatalf("other stage's request = %s", r.State)
	}
	// Deleting the project hands the open one back.
	if err := e.projects.Delete(ctx, p.ID, "", e.admin, actor(e.admin)); err != nil {
		t.Fatal(err)
	}
	if r := e.req(two.ID); r.State != "accepted" || r.ProjectID != nil {
		t.Fatalf("after delete = %s %v", r.State, r.ProjectID)
	}
}

func TestRequestProjectFromRequests(t *testing.T) {
	e := newReqProjEnv(t)
	one := e.file(e.a, domain.NewRequest{})
	two := e.file(e.b, domain.NewRequest{Scope: domain.RequestScopePremise, PremiseID: e.apt(e.house, 2)})
	if _, err := e.svc.ProjectFromRequests(ctx, e.projects, e.dispatcher, "Pipes", "", []int64{one.ID}, actor(e.dispatcher)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("dispatcher without Projects rights = %v", err)
	}
	p, err := e.svc.ProjectFromRequests(ctx, e.projects, e.admin, "Pipes", "Replace the riser", []int64{one.ID, two.ID}, actor(e.admin))
	if err != nil {
		t.Fatal(err)
	}
	if p.Published() || p.Scope == domain.ScopeCommunity {
		t.Fatalf("project = %+v", p)
	}
	for _, id := range []int64{one.ID, two.ID} {
		if r := e.req(id); r.ProjectID == nil || *r.ProjectID != p.ID {
			t.Fatalf("request %d not in the new project", id)
		}
	}
}
