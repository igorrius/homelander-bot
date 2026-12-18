package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The panel's side of requests done in a project (#459): the picker, moving requests in and out, the project page's
// count and list.
func TestRequestProjectsAPI(t *testing.T) {
	rg := newProjectRig(t)
	e := rg.apiEnv
	reqs := &domain.RequestService{R: e.r, Now: e.api.Projects.Now, Modules: e.api.Modules, Region: "UA"}
	e.api.Requests = reqs
	e.api.Projects.Requests = reqs
	e.api.Modules.Defs = append(e.api.Modules.Defs, on(reqs.Def()))
	if err := e.api.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	e.rebuild()
	urg, err := reqs.SaveUrgency(ctx, domain.RequestUrgency{Name: "Normal", Color: "blue"}, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := reqs.SaveCategory(ctx, domain.RequestCategory{Name: "Roads", ResidentsMayFile: true, DefaultUrgencyID: &urg.ID}, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	author := e.mkResident("+380500000031", e.apt(e.house, 1))
	r, err := reqs.File(ctx, author, domain.NewRequest{CategoryID: cat.ID, Title: "Pothole", Scope: domain.RequestScopeHouse,
		HouseID: e.house.ID}, domain.Actor{UserID: &author.ID})
	if err != nil {
		t.Fatal(err)
	}
	authorTok := e.login(author)

	opts := e.do("GET", "/api/v1/admin/requests/project-options", nil, rg.admin, "")
	if opts.Code != 200 || len(opts.jsonList()) != 2 {
		t.Fatalf("options = %d %s", opts.Code, opts.Body)
	}
	if got := e.do("GET", "/api/v1/admin/requests/project-options", nil, authorTok, ""); got.Code != 403 {
		t.Fatalf("resident's options = %d", got.Code)
	}
	link := e.do("POST", rg.path("/requests"), map[string]any{"stageId": rg.stage, "requestIds": []int64{r.ID}}, rg.admin, "")
	if link.Code != 200 || link.json()["linked"].(float64) != 1 {
		t.Fatalf("link = %d %s", link.Code, link.Body)
	}
	view := e.do("GET", fmt.Sprintf("/api/v1/me/requests/%d", r.ID), nil, rg.admin, "").json()
	p, _ := view["project"].(map[string]any)
	if view["state"] != "in_project" || p == nil || p["title"] != "Cameras in the yard" || p["stageTitle"] != "Poles" || view["canLinkProject"] != true {
		t.Fatalf("request = state %v project %v", view["state"], view["project"])
	}
	// The resident of a draft project sees only that work is planned.
	mine := e.do("GET", fmt.Sprintf("/api/v1/me/requests/%d", r.ID), nil, authorTok, "").json()
	if mp, _ := mine["project"].(map[string]any); mp == nil || mp["title"] != nil || mp["published"] != false {
		t.Fatalf("resident's project = %v", mine["project"])
	}
	page := e.do("GET", rg.path(""), nil, rg.admin, "").json()
	pr, _ := page["requests"].(map[string]any)
	if pr == nil || pr["count"].(float64) != 1 || len(pr["items"].([]any)) != 1 {
		t.Fatalf("project's requests = %v", page["requests"])
	}
	if un := e.do("DELETE", fmt.Sprintf("/api/v1/admin/requests/%d/project", r.ID), nil, rg.admin, ""); un.Code != 200 || un.json()["project"] != nil {
		t.Fatalf("unlink = %d %s", un.Code, un.Body)
	}
	made := e.do("POST", "/api/v1/admin/projects/from-requests", map[string]any{"title": "Road", "requestIds": []int64{r.ID}}, rg.admin, "")
	if made.Code != 201 || made.json()["id"] == nil {
		t.Fatalf("from requests = %d %s", made.Code, made.Body)
	}
}
