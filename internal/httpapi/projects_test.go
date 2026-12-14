package httpapi_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

type projectRig struct {
	*apiEnv
	admin, money, work, lead, resident, outsider string // session tokens
	leadUser                                     domain.User
	workID, adminID                              int64
	id, stage                                    int64
}

// newProjectRig makes a published project with a stage and a team of three, plus a resident
// outside the team and the lead of another project.
func newProjectRig(t *testing.T) *projectRig {
	e := newAPIEnv(t)
	rg := &projectRig{apiEnv: e}
	adminU := e.mkUser("+380500000001", admin)
	rg.admin, rg.adminID = e.login(adminU), adminU.ID
	// The team, the resident and the outsider live in a parking space: residents, but of no counted home.
	garage := e.mkPremise(e.house, "P-9", domain.PremiseParking)
	moneyU := e.mkResident("+380500000002", garage, func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Moneyova" })
	workU := e.mkResident("+380500000003", garage, func(u *domain.User) { u.FirstName, u.LastName = "Petro", "Workenko" })
	rg.leadUser = e.mkResident("+380500000004", garage, func(u *domain.User) { u.FirstName, u.LastName = "Iryna", "Leadenko" })
	rg.money, rg.work, rg.lead = e.login(moneyU), e.login(workU), e.login(rg.leadUser)
	rg.workID = workU.ID
	rg.resident = e.login(e.mkResident("+380500000005", garage))
	outsiderU := e.mkResident("+380500000006", garage)
	rg.outsider = e.login(outsiderU)

	r := e.do("POST", "/api/v1/admin/projects", map[string]any{"title": "Cameras in the yard", "summary": "Two cameras"}, rg.admin, "")
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	rg.id = int64(r.json()["id"].(float64))
	team := map[string]any{"members": []map[string]any{
		{"userId": moneyU.ID, "money": true},
		{"userId": workU.ID, "work": true},
		{"userId": rg.leadUser.ID, "money": true, "work": true, "manage": true},
	}}
	if r := e.do("PUT", rg.path("/team"), team, rg.admin, ""); r.Code != 200 {
		t.Fatalf("team = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", rg.cab("/stages"), map[string]any{"title": "Poles"}, rg.lead, "")
	if r.Code != 201 {
		t.Fatalf("stage = %d %s", r.Code, r.Body)
	}
	rg.stage = int64(r.json()["stages"].([]any)[0].(map[string]any)["id"].(float64))

	// outsider leads another project.
	r = e.do("POST", "/api/v1/admin/projects", map[string]any{"title": "Barrier"}, rg.admin, "")
	other := int64(r.json()["id"].(float64))
	e.do("PUT", fmt.Sprintf("/api/v1/admin/projects/%d/team", other), map[string]any{"members": []map[string]any{
		{"userId": outsiderU.ID, "money": true, "work": true, "manage": true}}}, rg.admin, "")
	return rg
}

func (rg *projectRig) path(s string) string {
	return fmt.Sprintf("/api/v1/admin/projects/%d%s", rg.id, s)
}
func (rg *projectRig) cab(s string) string { return fmt.Sprintf("/api/v1/projects/%d%s", rg.id, s) }

func (rg *projectRig) publish() {
	rg.t.Helper()
	if r := rg.do("POST", rg.path("/publish"), nil, rg.admin, ""); r.Code != 200 {
		rg.t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
}

func TestProjectsDraftsStayWithTheTeam(t *testing.T) {
	rg := newProjectRig(t)
	for name, tok := range map[string]string{"money": rg.money, "work": rg.work, "lead": rg.lead} {
		if r := rg.do("GET", rg.cab(""), nil, tok, ""); r.Code != 200 {
			t.Errorf("draft by %s = %d", name, r.Code)
		}
	}
	// An admin outside the team sees the draft in the admin panel, not in the cabinet (owner, 2026-12-03).
	if r := rg.do("GET", rg.path(""), nil, rg.admin, ""); r.Code != 200 {
		t.Errorf("draft in the admin panel = %d", r.Code)
	}
	for name, tok := range map[string]string{"resident": rg.resident, "outsider": rg.outsider, "admin in the cabinet": rg.admin} {
		if r := rg.do("GET", rg.cab(""), nil, tok, ""); r.Code != 404 {
			t.Errorf("draft by %s = %d", name, r.Code)
		}
	}
	r := rg.do("GET", "/api/v1/projects?tab=active", nil, rg.resident, "")
	if r.Code != 200 || r.json()["total"].(float64) != 0 || r.json()["managesAny"] != false {
		t.Errorf("resident list = %d %s", r.Code, r.Body)
	}
	r = rg.do("GET", "/api/v1/projects?tab=mine", nil, rg.work, "")
	if r.Code != 200 || r.json()["total"].(float64) != 1 || r.json()["managesAny"] != true {
		t.Errorf("work mine = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", "/api/v1/projects?tab=mine", nil, rg.admin, ""); r.json()["total"].(float64) != 0 || r.json()["managesAny"] != false {
		t.Errorf("admin mine = %s", r.Body)
	}
	rg.publish()
	r = rg.do("GET", "/api/v1/projects?tab=active", nil, rg.resident, "")
	if r.json()["total"].(float64) != 1 {
		t.Errorf("published list = %s", r.Body)
	}
	if r := rg.do("GET", "/api/v1/projects?tab=finished", nil, rg.resident, ""); r.json()["total"].(float64) != 0 {
		t.Errorf("finished = %s", r.Body)
	}
}

// Every management write, by every kind of person (§8, §14): the team in the cabinet, admins in the admin panel.
func TestProjectsPermissionMatrix(t *testing.T) {
	rg := newProjectRig(t)
	rg.publish()
	type call struct {
		name, method, path string
		body               any
		ok                 []string
	}
	stage := fmt.Sprintf("/stages/%d", rg.stage)
	calls := []call{
		{"edit details", "PATCH", "", map[string]any{"summary": "new"}, []string{"lead"}},
		{"set status", "PATCH", "", map[string]any{"status": "preparation"}, []string{"lead"}},
		{"collection", "PATCH", "", map[string]any{"payWays": []map[string]any{{"kind": "cash", "text": "to the committee"}}}, []string{"lead"}},
		{"stage status", "PATCH", stage, map[string]any{"status": "execution"}, []string{"lead", "work"}},
		{"stage title", "PATCH", stage, map[string]any{"title": "Poles and cables"}, []string{"lead"}},
		{"add stage", "POST", "/stages", map[string]any{"title": "Cameras"}, []string{"lead"}},
		{"remove cover", "DELETE", "/cover", nil, []string{"lead"}},
	}
	// In the cabinet an admin outside the team is a resident (owner, 2026-12-03).
	people := map[string]string{"admin": rg.admin, "money": rg.money, "work": rg.work, "lead": rg.lead, "resident": rg.resident, "outsider": rg.outsider}
	for _, c := range calls {
		for who, tok := range people {
			allowed := false
			for _, ok := range c.ok {
				allowed = allowed || ok == who
			}
			r := rg.do(c.method, rg.cab(c.path), c.body, tok, "")
			if allowed && r.Code/100 != 2 {
				t.Errorf("%s by %s = %d %s", c.name, who, r.Code, r.Body)
			}
			if !allowed && (r.Code != 403 || r.errCode() != "forbidden") {
				t.Errorf("%s by %s = %d %s, want 403", c.name, who, r.Code, r.Body)
			}
		}
		// The same call in the admin panel: the admin, nobody else.
		for who, tok := range people {
			r := rg.do(c.method, rg.path(c.path), c.body, tok, "")
			if who == "admin" && r.Code/100 != 2 {
				t.Errorf("%s by admin in the admin panel = %d %s", c.name, r.Code, r.Body)
			}
			if who != "admin" && r.Code != 403 {
				t.Errorf("%s by %s in the admin panel = %d, want 403", c.name, who, r.Code)
			}
		}
	}
	// The admin panel's own routes are for admins only.
	for _, c := range []call{
		{"team", "PUT", "/team", map[string]any{"members": []any{}}, nil},
		{"publish", "POST", "/publish", nil, nil},
		{"reopen", "POST", "/reopen", map[string]any{"status": "idea"}, nil},
		{"delete", "POST", "/delete", map[string]any{"reason": "x"}, nil},
	} {
		if r := rg.do(c.method, rg.path(c.path), c.body, rg.lead, ""); r.Code != 403 {
			t.Errorf("%s by lead = %d", c.name, r.Code)
		}
	}
	// Options of the forms: for people who manage a project; admins in the admin panel.
	if r := rg.do("GET", "/api/v1/projects/options", nil, rg.work, ""); r.Code != 200 || len(r.json()["houses"].([]any)) != 1 {
		t.Errorf("options by work = %d %s", r.Code, r.Body)
	}
	for name, tok := range map[string]string{"resident": rg.resident, "admin": rg.admin} {
		if r := rg.do("GET", "/api/v1/projects/options", nil, tok, ""); r.Code != 403 {
			t.Errorf("options by %s in the cabinet = %d", name, r.Code)
		}
	}
	if r := rg.do("GET", "/api/v1/admin/projects/options", nil, rg.admin, ""); r.Code != 200 || len(r.json()["houses"].([]any)) != 1 {
		t.Errorf("options in the admin panel = %d %s", r.Code, r.Body)
	}
}

// An admin who is not in the team runs a whole project from the admin panel, and sees it in the cabinet as a
// resident does; an admin in the team gets exactly their ticks there (owner, 2026-12-03).
func TestProjectsAdminManagesFromTheAdminPanel(t *testing.T) {
	rg := newProjectRig(t)
	ok := func(name string, r resp, want int) map[string]any {
		t.Helper()
		if r.Code != want {
			t.Fatalf("%s = %d %s", name, r.Code, r.Body)
		}
		if r.Body.Len() == 0 {
			return nil
		}
		return r.json()
	}
	// A draft: everything works from the admin panel.
	p := ok("get", rg.do("GET", rg.path(""), nil, rg.admin, ""), 200)
	if can := p["can"].(map[string]any); can["manage"] != true || can["edit"] != true || can["admin"] != true {
		t.Errorf("admin panel can = %v", can)
	}
	ok("details", rg.do("PATCH", rg.path(""), map[string]any{"title": "Cameras", "description": "Two on the poles", "plannedStart": "2026-12-10"}, rg.admin, ""), 200)
	ok("scope", rg.do("PATCH", rg.path(""), map[string]any{"scope": "houses", "houseIds": []int64{rg.house.ID}}, rg.admin, ""), 200)
	ok("ways and switches", rg.do("PATCH", rg.path(""), map[string]any{"collectionOn": true, "showContributors": true,
		"payWays": []map[string]any{{"kind": "cash", "text": "to the committee"}}}, rg.admin, ""), 200)
	p = ok("add stage", rg.do("POST", rg.path("/stages"), map[string]any{"title": "Cameras"}, rg.admin, ""), 201)
	second := int64(p["stages"].([]any)[1].(map[string]any)["id"].(float64))
	ok("open collection", rg.do("PATCH", rg.path(fmt.Sprintf("/stages/%d", rg.stage)), map[string]any{"collectionOpen": true, "target": 50000}, rg.admin, ""), 200)
	ok("delete stage", rg.do("DELETE", rg.path(fmt.Sprintf("/stages/%d", second)), nil, rg.admin, ""), 200)
	c := ok("record", rg.do("POST", rg.path("/contributions"), map[string]any{"otherName": "Sponsor", "amount": 1000, "way": "other"}, rg.admin, ""), 201)
	cid := int64(c["id"].(float64))
	ok("edit", rg.do("PATCH", rg.path(fmt.Sprintf("/contributions/%d", cid)), map[string]any{"otherName": "Sponsor", "amount": 1100, "way": "other", "reason": "typo"}, rg.admin, ""), 200)
	ok("history", rg.do("GET", rg.path(fmt.Sprintf("/contributions/%d", cid)), nil, rg.admin, ""), 200)
	ok("list", rg.do("GET", rg.path("/contributions"), nil, rg.admin, ""), 200)
	ok("cancel", rg.do("POST", rg.path(fmt.Sprintf("/contributions/%d/cancel", cid)), map[string]any{"reason": "returned"}, rg.admin, ""), 200)
	ok("status", rg.do("PATCH", rg.path(""), map[string]any{"status": "execution"}, rg.admin, ""), 200)

	// In the cabinet the same admin has no rights in a draft…
	ok("draft in the cabinet", rg.do("GET", rg.cab(""), nil, rg.admin, ""), 404)
	rg.publish()
	// …and, once it is published, sees it as a resident: no management, no money details, no user ids.
	r := rg.do("GET", rg.cab(""), nil, rg.admin, "")
	p = ok("cabinet view", r, 200)
	if can := p["can"].(map[string]any); can["manage"] != false || can["edit"] != false || can["admin"] != false || can["seeMoney"] != false {
		t.Errorf("cabinet can = %v", can)
	}
	if strings.Contains(r.Body.String(), `"userId"`) || p["teamSuggest"] != nil {
		t.Errorf("cabinet view has team details: %s", r.Body)
	}
	ok("cabinet write", rg.do("PATCH", rg.cab(""), map[string]any{"summary": "x"}, rg.admin, ""), 403)

	// An admin in the team: their ticks in the cabinet, and the project under My projects.
	ok("team", rg.do("PUT", rg.path("/team"), map[string]any{"members": []map[string]any{{"userId": rg.adminID, "work": true}}}, rg.admin, ""), 200)
	p = ok("cabinet view in the team", rg.do("GET", rg.cab(""), nil, rg.admin, ""), 200)
	if can := p["can"].(map[string]any); can["manage"] != true || can["stageStatus"] != true || can["edit"] != false {
		t.Errorf("cabinet can with the Work tick = %v", can)
	}
	ok("stage status with the tick", rg.do("PATCH", rg.cab(fmt.Sprintf("/stages/%d", rg.stage)), map[string]any{"status": "done"}, rg.admin, ""), 200)
	ok("details without the tick", rg.do("PATCH", rg.cab(""), map[string]any{"summary": "x"}, rg.admin, ""), 403)
	if r := rg.do("GET", "/api/v1/projects?tab=mine", nil, rg.admin, ""); r.json()["total"].(float64) != 1 || r.json()["managesAny"] != true {
		t.Errorf("admin mine in the team = %s", r.Body)
	}
}

func TestProjectsPrivateFields(t *testing.T) {
	rg := newProjectRig(t)
	rg.publish()
	// A resident sees team names and their ticks, never user ids or phones.
	r := rg.do("GET", rg.cab(""), nil, rg.resident, "")
	body := r.Body.String()
	if r.Code != 200 || !strings.Contains(body, "Iryna Leadenko") || strings.Contains(body, `"userId"`) || strings.Contains(body, "+38050") {
		t.Errorf("resident view = %d %s", r.Code, body)
	}
	if can := r.json()["can"].(map[string]any); can["manage"] != false || can["edit"] != false {
		t.Errorf("resident can = %v", can)
	}
	// The admin view has the user ids for the team editor.
	if r := rg.do("GET", rg.path(""), nil, rg.admin, ""); !strings.Contains(r.Body.String(), fmt.Sprintf(`"userId":%d`, rg.leadUser.ID)) {
		t.Errorf("admin view = %s", r.Body)
	}
	// The site's data has no people at all.
	r = rg.do("GET", "/api/v1/public/data/projects.list", nil, "", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), "Cameras in the yard") {
		t.Fatalf("public = %d %s", r.Code, r.Body)
	}
	for _, private := range []string{"Leadenko", "Moneyova", "Workenko", "+38050", "userId"} {
		if strings.Contains(r.Body.String(), private) {
			t.Errorf("projects.list leaks %q", private)
		}
	}
	// Hidden from the site: the row goes.
	rg.do("PATCH", rg.cab(""), map[string]any{"showOnSite": false}, rg.lead, "")
	if r := rg.do("GET", "/api/v1/public/data/projects.list", nil, "", ""); strings.Contains(r.Body.String(), "Cameras in the yard") {
		t.Errorf("hidden project on the site: %s", r.Body)
	}
}

func TestProjectsCover(t *testing.T) {
	rg := newProjectRig(t)
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	upload := func(tok string) resp {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "cover.png")
		_, _ = fw.Write(png)
		_ = mw.Close()
		req := httptest.NewRequest("POST", rg.cab("/cover"), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Requested-With", "homelander")
		req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
		req.RemoteAddr = "10.1.1.1:1"
		rec := httptest.NewRecorder()
		rg.h.ServeHTTP(rec, req)
		return resp{rec, t}
	}
	if r := upload(rg.work); r.Code != 403 {
		t.Errorf("cover by work = %d", r.Code)
	}
	r := upload(rg.lead)
	if r.Code != 200 || r.json()["coverUrl"] == nil {
		t.Fatalf("cover by lead = %d %s", r.Code, r.Body)
	}
	url := r.json()["coverUrl"].(string)
	if r := rg.do("GET", url, nil, rg.work, ""); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" {
		t.Errorf("cover for the team = %d", r.Code)
	}
	if r := rg.do("GET", url, nil, rg.resident, ""); r.Code != 404 {
		t.Errorf("draft cover for a resident = %d", r.Code)
	}
	rg.publish()
	if r := rg.do("GET", url, nil, rg.resident, ""); r.Code != 200 {
		t.Errorf("cover for a resident = %d", r.Code)
	}
}

func TestProjectsAdminFlow(t *testing.T) {
	rg := newProjectRig(t)
	if r := rg.do("GET", "/api/v1/admin/projects?tab=drafts", nil, rg.admin, ""); r.Code != 200 || r.json()["total"].(float64) != 2 {
		t.Fatalf("drafts = %d %s", r.Code, r.Body)
	}
	rg.publish()
	if r := rg.do("POST", rg.path("/publish"), nil, rg.admin, ""); r.Code != 409 {
		t.Errorf("publish twice = %d", r.Code)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"status": "done"}, rg.lead, ""); r.Code != 200 || r.json()["actualEnd"] != "2026-11-27" {
		t.Fatalf("done = %d %s", r.Code, r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"summary": "later"}, rg.lead, ""); r.Code != 409 || r.errCode() != "project_finished" {
		t.Errorf("edit a done project = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", "/api/v1/projects?tab=finished", nil, rg.resident, ""); r.json()["total"].(float64) != 1 {
		t.Errorf("finished = %s", r.Body)
	}
	if r := rg.do("POST", rg.path("/reopen"), map[string]any{"status": "execution"}, rg.admin, ""); r.Code != 200 || r.json()["status"] != "execution" {
		t.Errorf("reopen = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.path("/delete"), map[string]any{"reason": ""}, rg.admin, ""); r.Code != 422 {
		t.Errorf("delete without reason = %d", r.Code)
	}
	if r := rg.do("POST", rg.path("/delete"), map[string]any{"reason": "A duplicate"}, rg.admin, ""); r.Code != 204 {
		t.Errorf("delete = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", rg.cab(""), nil, rg.lead, ""); r.Code != 404 {
		t.Errorf("deleted = %d", r.Code)
	}
	// Settings: the currency.
	if r := rg.do("PUT", "/api/v1/admin/projects/settings", map[string]any{"currency": "eur"}, rg.admin, ""); r.Code != 200 || r.json()["currency"] != "EUR" {
		t.Errorf("settings = %d %s", r.Code, r.Body)
	}
	// Module off: everything answers module_disabled.
	rg.do("PUT", "/api/v1/admin/modules/projects", map[string]any{"enabled": false}, rg.admin, "")
	for _, path := range []string{"/api/v1/projects?tab=mine", "/api/v1/admin/projects", "/api/v1/admin/projects/settings"} {
		if r := rg.do("GET", path, nil, rg.admin, ""); r.Code != 404 || r.errCode() != "module_disabled" {
			t.Errorf("%s while off = %d %s", path, r.Code, r.Body)
		}
	}
	if r := rg.do("GET", "/api/v1/public/data/projects.list", nil, "", ""); r.Code != 404 {
		t.Errorf("projects.list while off = %d", r.Code)
	}
}
