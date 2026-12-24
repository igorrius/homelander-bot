package httpapi_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The panel's side of deadlines: the rules and hours in the setup, "due" on the board and the page for the team only.
func TestRequestDeadlinesAPI(t *testing.T) {
	rg := newProjectRig(t)
	e := rg.apiEnv
	now := time.Now()
	reqs := &domain.RequestService{R: e.r, Now: func() time.Time { return now }, Modules: e.api.Modules, Region: "UA"}
	e.api.Requests = reqs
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
	const setup = "/api/v1/admin/request-setup"
	rule := map[string]any{"process": "basic", "state": "new", "limit": 60, "enabled": true, "steps": []any{map[string]any{"after": 0, "do": "dispatchers"}}}
	saved := e.do("POST", setup+"/deadlines", rule, rg.admin, "")
	if saved.Code != 200 {
		t.Fatalf("save = %d %s", saved.Code, saved.Body)
	}
	id := int64(saved.json()["id"].(float64))
	if again := e.do("POST", setup+"/deadlines", rule, rg.admin, ""); again.Code != 422 {
		t.Fatalf("the same step twice = %d", again.Code)
	}
	list := func(q string) map[string]any { return e.do("GET", "/api/v1/admin/requests?open=true"+q, nil, rg.admin, "").json() }
	if m := list("&overdue=true"); m["total"] != float64(0) {
		t.Fatalf("overdue at once = %v", m)
	}
	now = now.Add(2 * time.Hour)
	m := list("&overdue=true")
	if m["total"] != float64(1) || m["items"].([]any)[0].(map[string]any)["due"].(map[string]any)["overdue"] != true {
		t.Fatalf("overdue = %v", m)
	}
	view := e.do("GET", fmt.Sprintf("/api/v1/me/requests/%d", r.ID), nil, rg.admin, "").json()
	mine := e.do("GET", fmt.Sprintf("/api/v1/me/requests/%d", r.ID), nil, e.login(author), "").json()
	if len(view["dues"].([]any)) != 1 || len(mine["dues"].([]any)) != 0 || mine["due"] != nil {
		t.Fatalf("dues: team %v, author %v", view["dues"], mine["dues"])
	}
	hours := map[string]any{"days": []any{map[string]any{"from": "10:00", "to": "09:00"}, nil, nil, nil, nil, nil, nil}, "daysOff": []any{}}
	if bad := e.do("PUT", setup+"/work-hours", hours, rg.admin, ""); bad.Code != 422 {
		t.Fatalf("backwards hours = %d", bad.Code)
	}
	if del := e.do("DELETE", fmt.Sprintf("%s/deadlines/%d", setup, id), nil, rg.admin, ""); del.Code != 204 {
		t.Fatalf("delete = %d", del.Code)
	}
	s := e.do("GET", setup, nil, rg.admin, "").json()
	if len(s["deadlines"].([]any)) != 0 || len(s["workHours"].(map[string]any)["days"].([]any)) != 7 {
		t.Fatalf("setup = %v", s)
	}
}
