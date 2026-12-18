package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestMCPRequestProjects: with the personal scope an agent lists the projects, moves requests (by number) into one,
// reads the project's list, takes one out and makes a draft project of requests (#459).
func TestMCPRequestProjects(t *testing.T) {
	var projects *domain.ProjectService
	e := newEnvWith(t, func(e *env) {
		projects = &domain.ProjectService{R: e.r, Now: e.deps.Now, Modules: e.deps.Modules, Data: e.deps.Data, Catalog: e.deps.Catalog,
			Requests: e.deps.Requests}
		e.deps.Projects = projects
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.ModuleDef{Code: domain.RequestsCode, DefaultEnabled: true},
			domain.ModuleDef{Code: domain.ProjectsCode, DefaultEnabled: true})
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	title := "Yard repair"
	p, err := projects.Create(ctx, domain.ProjectInput{Title: &title}, e.admin, domain.Actor{UserID: &e.admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	urg, err := e.deps.Requests.SaveUrgency(ctx, domain.RequestUrgency{Name: "Normal", Color: "blue"}, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := e.deps.Requests.SaveCategory(ctx, domain.RequestCategory{Name: "Roads", DefaultUrgencyID: &urg.ID}, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	var numbers []any
	for _, tt := range []string{"Pothole", "Another pothole"} {
		r := domain.Request{Title: tt, CategoryID: cat.ID, UrgencyID: urg.ID, Scope: domain.RequestScopeCommunity, Process: "basic", ProcessVersion: 1, State: "new",
			Source: "web", CreatedAt: e.deps.Now(), UpdatedAt: e.deps.Now()}
		if err := e.r.Requests.Create(ctx, &r); err != nil {
			t.Fatal(err)
		}
		numbers = append(numbers, r.Number)
	}
	if res := call(t, e.session(e.tokenWith(e.admin, "read settings", nil)), "requests_project_list", nil); !res.IsError {
		t.Fatal("listing without the personal scope works")
	}
	s := e.session(e.tokenWith(e.admin, "read settings personal", nil))
	list := ok(t, s, "requests_project_list", nil)
	if ps := list["projects"].([]any); len(ps) != 1 || ps[0].(map[string]any)["title"] != title {
		t.Fatalf("projects = %v", list)
	}
	if got := ok(t, s, "requests_project_link", map[string]any{"project_id": p.ID, "numbers": numbers}); got["linked"].(float64) != 2 {
		t.Fatalf("link = %v", got)
	}
	mine := ok(t, s, "requests_project_list", map[string]any{"project_id": p.ID})
	if mine["count"].(float64) != 2 || len(mine["requests"].([]any)) != 2 || mine["requests"].([]any)[0].(map[string]any)["state"] != "in_project" {
		t.Fatalf("project's requests = %v", mine)
	}
	if got := ok(t, s, "requests_project_unlink", map[string]any{"number": numbers[0]}); got["state"] != "accepted" {
		t.Fatalf("unlink = %v", got)
	}
	if res := call(t, s, "requests_project_link", map[string]any{"project_id": p.ID, "numbers": []any{9999}}); !res.IsError ||
		!strings.Contains(text(res), "not_found") {
		t.Fatalf("unknown number = %s", text(res))
	}
	made := ok(t, s, "requests_project_create", map[string]any{"title": "Road", "numbers": numbers})
	if made["project_id"] == nil || made["linked"].(float64) != 2 {
		t.Fatalf("create = %v", made)
	}
}
