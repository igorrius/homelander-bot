package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

func projectReportAudits(t *testing.T, rg *moneyRig) []domain.AuditEntry {
	t.Helper()
	got, _, err := rg.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ProjectTarget(rg.id), Actions: []string{domain.ActReportExported}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// reportRig is the money rig with flat 1's contribution confirmed and a Project-only member.
type reportRig struct {
	*moneyRig
	manage, stranger string
}

func newReportRig(t *testing.T) *reportRig {
	rg := &reportRig{moneyRig: newMoneyRig(t)}
	flat1 := rg.apt(rg.house, 1)
	if r := rg.do("POST", rg.contrib(""), map[string]any{"stageId": rg.stage, "premiseId": flat1, "amount": 50000, "way": "cash"},
		rg.money, ""); r.Code != 201 {
		t.Fatalf("record = %d %s", r.Code, r.Body)
	}
	manageU := rg.mkUser("+380500000041", func(u *domain.User) { u.IsResident = false })
	rg.manage = rg.login(manageU)
	team := map[string]any{"members": []map[string]any{
		{"userId": rg.moneyID(), "money": true},
		{"userId": rg.workID, "work": true},
		{"userId": rg.leadUser.ID, "money": true, "work": true, "manage": true},
		{"userId": manageU.ID, "manage": true},
	}}
	if r := rg.do("PUT", rg.path("/team"), team, rg.admin, ""); r.Code != 200 {
		t.Fatalf("team = %d %s", r.Code, r.Body)
	}
	rg.stranger = rg.login(rg.mkUser("+380500000042", func(u *domain.User) { u.IsResident = false }))
	return rg
}

func (rg *reportRig) moneyID() int64 {
	rg.t.Helper()
	u, err := rg.r.Users.GetByPhone(ctx, "+380500000002")
	if err != nil {
		rg.t.Fatal(err)
	}
	return u.ID
}

func TestProjectReportAdmin(t *testing.T) {
	rg := newReportRig(t)
	base := rg.path("/report/")
	for _, c := range []struct{ path, ctype, start string }{
		{"svg", "image/svg+xml", "<svg"},
		{"pdf?level=closed", "application/pdf", "%PDF"},
		{"png?level=open", "image/png", "\x89PNG"},
		{"csv?level=closed", "text/csv; charset=utf-8", "\ufeff"},
	} {
		r := rg.do("GET", base+c.path, nil, rg.admin, "")
		if r.Code != 200 || r.Header().Get("Content-Type") != c.ctype || !strings.HasPrefix(r.Body.String(), c.start) {
			t.Fatalf("%s = %d %s %.40q", c.path, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
	}
	r := rg.do("GET", base+"csv?level=closed&lang=en", nil, rg.admin, "")
	if !strings.Contains(r.Header().Get("Content-Disposition"), fmt.Sprintf("project-%d-report-closed.csv", rg.id)) ||
		!strings.Contains(r.Body.String(), "Given") || !strings.Contains(r.Body.String(), "500.00") {
		t.Fatalf("closed csv = %s %s", r.Header().Get("Content-Disposition"), r.Body)
	}
	// The open level has no per-flat table without Open collection: no CSV.
	if r := rg.do("GET", base+"csv?level=open", nil, rg.admin, ""); r.Code != 409 || r.json()["error"].(map[string]any)["code"] != "report_no_table" {
		t.Fatalf("open csv = %d %s", r.Code, r.Body)
	}
	// Closed downloads are audited (PDF, CSV twice); the preview and the open level are not.
	if r := rg.do("GET", base+"svg?level=closed", nil, rg.admin, ""); r.Code != 200 {
		t.Fatalf("closed preview = %d", r.Code)
	}
	audits := projectReportAudits(t, rg.moneyRig)
	if len(audits) != 3 {
		t.Fatalf("audits = %+v", audits)
	}
	for _, a := range audits {
		if a.Details["kind"] != "project" || a.Details["level"] != "closed" {
			t.Fatalf("audit = %+v", a)
		}
	}
	if r := rg.do("GET", base+"pdf?level=secret", nil, rg.admin, ""); r.Code != 422 {
		t.Fatalf("bad level = %d", r.Code)
	}
	if r := rg.do("GET", base+"docx", nil, rg.admin, ""); r.Code != 404 {
		t.Fatalf("bad format = %d", r.Code)
	}
	// The admin page says what the admin may get.
	rep := rg.do("GET", rg.path(""), nil, rg.admin, "").json()["report"].(map[string]any)
	if fmt.Sprint(rep["levels"]) != "[open closed]" || fmt.Sprint(rep["formats"]) != "[svg pdf png csv]" {
		t.Fatalf("admin report = %v", rep)
	}
}

func TestProjectReportRoles(t *testing.T) {
	rg := newReportRig(t)
	cab := func(s string) string { return rg.cab("/report/" + s) }
	for _, c := range []struct {
		who, tok, path string
		code           int
	}{
		// The Money and Project ticks: both levels, PDF and CSV (and the preview) in the cabinet.
		{"money", rg.money, "pdf?level=closed", 200},
		{"money", rg.money, "csv?level=closed", 200},
		{"money", rg.money, "svg?level=closed", 200},
		{"money", rg.money, "png?level=closed", 403},
		{"manage", rg.manage, "csv?level=closed", 200},
		{"lead", rg.lead, "pdf?level=closed", 200},
		// Work only and residents: the open PDF.
		{"work", rg.work, "pdf", 200},
		{"work", rg.work, "pdf?level=closed", 403},
		{"work", rg.work, "csv", 403},
		{"resident", rg.home, "pdf", 200},
		{"resident", rg.home, "pdf?level=closed", 403},
		{"resident", rg.home, "svg", 403},
		// Someone who does not see the project; nobody at all.
		{"stranger", rg.stranger, "pdf", 404},
		{"anonymous", "", "pdf", 401},
		// The admin route is the admins'.
		{"money on the admin route", rg.money, "", 403},
		// An admin in the cabinet is a resident there.
		{"admin in the cabinet", rg.admin, "pdf?level=closed", 403},
		{"admin in the cabinet", rg.admin, "pdf", 200},
	} {
		path := cab(c.path)
		if c.path == "" {
			path = rg.path("/report/pdf?level=closed")
		}
		if r := rg.do("GET", path, nil, c.tok, ""); r.Code != c.code {
			t.Errorf("%s %s = %d %s", c.who, c.path, r.Code, r.Body)
		}
	}
	// The project page says what each may get.
	for _, c := range []struct {
		who, tok, levels, formats string
	}{
		{"money", rg.money, "[open closed]", "[svg pdf csv]"},
		{"work", rg.work, "[open]", "[pdf]"},
		{"resident", rg.home, "[open]", "[pdf]"},
		{"admin in the cabinet", rg.admin, "[open]", "[pdf]"},
	} {
		rep := rg.do("GET", rg.cab(""), nil, c.tok, "").json()["report"].(map[string]any)
		if fmt.Sprint(rep["levels"]) != c.levels || fmt.Sprint(rep["formats"]) != c.formats {
			t.Errorf("%s report = %v", c.who, rep)
		}
	}
	// The cabinet's closed downloads are audited too, with the member as the actor.
	if n := len(projectReportAudits(t, rg.moneyRig)); n != 4 {
		t.Errorf("audits = %d", n)
	}
	// No public route.
	for _, path := range []string{fmt.Sprintf("/api/v1/public/projects/%d/report/pdf", rg.id), fmt.Sprintf("/site/projects/%d/report/pdf", rg.id)} {
		if r := rg.do("GET", path, nil, "", ""); r.Code == 200 && strings.HasPrefix(r.Body.String(), "%PDF") {
			t.Errorf("%s serves a report", path)
		}
	}
}

func TestProjectReportDraft(t *testing.T) {
	rg := newProjectRig(t) // not published
	r := rg.do("GET", rg.path("/report/pdf"), nil, rg.admin, "")
	if r.Code != 409 || r.json()["error"].(map[string]any)["code"] != "project_draft" {
		t.Fatalf("admin draft = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", rg.cab("/report/pdf"), nil, rg.money, ""); r.Code != 409 {
		t.Fatalf("team draft = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", rg.cab("/report/pdf"), nil, rg.resident, ""); r.Code != 404 {
		t.Fatalf("resident draft = %d %s", r.Code, r.Body)
	}
	if rep := rg.do("GET", rg.path(""), nil, rg.admin, "").json()["report"]; rep != nil {
		t.Fatalf("draft report = %v", rep)
	}
}

func TestProjectReportBusy(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{{report.ErrBusy, "report_busy"}, {report.ErrTimeout, "report_timeout"}} {
		rg := newProjectRig(t)
		rg.publish()
		rg.api.Reports = busyRenderer{c.err}
		rg.rebuild()
		for _, path := range []string{rg.path("/report/pdf?level=closed"), rg.cab("/report/pdf")} {
			tok := rg.admin
			if strings.HasPrefix(path, "/api/v1/projects") {
				tok = rg.resident
			}
			if r := rg.do("GET", path, nil, tok, ""); r.Code != 503 || r.json()["error"].(map[string]any)["code"] != c.code {
				t.Fatalf("%s = %d %s", path, r.Code, r.Body)
			}
		}
	}
}
