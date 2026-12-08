package httpapi_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

func communityAudits(t *testing.T, e *apiEnv) []domain.AuditEntry {
	t.Helper()
	got, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.PremisesTarget, Actions: []string{domain.ActReportExported}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCommunityReportsAdmin(t *testing.T) {
	e, tok := adminEnv(t)
	pollUser(t, e, "+380501110001", 2, e.owner)
	for _, kind := range []string{"register", "coverage"} {
		base := "/api/v1/admin/reports/" + kind + "/"
		for _, c := range []struct{ path, ctype, start string }{
			{"svg", "image/svg+xml", "<svg"},
			{"svg?level=closed", "image/svg+xml", "<svg"},
			{"pdf?level=closed", "application/pdf", "%PDF"},
			{"png?level=open", "image/png", "\x89PNG"},
			{"csv?level=closed&lang=en", "text/csv; charset=utf-8", "\ufeff"},
		} {
			r := e.do("GET", base+c.path, nil, tok, "")
			if r.Code != 200 || r.Header().Get("Content-Type") != c.ctype || !strings.HasPrefix(r.Body.String(), c.start) {
				t.Fatalf("%s%s = %d %s %.40q", base, c.path, r.Code, r.Header().Get("Content-Type"), r.Body.String())
			}
		}
		// The open level has no per-flat table: no CSV.
		if r := e.do("GET", base+"csv?level=open", nil, tok, ""); r.Code != 409 || r.json()["error"].(map[string]any)["code"] != "report_no_table" {
			t.Fatalf("%s open csv = %d %s", kind, r.Code, r.Body)
		}
	}
	r := e.do("GET", "/api/v1/admin/reports/coverage/csv?level=closed&lang=en", nil, tok, "")
	if !strings.Contains(r.Header().Get("Content-Disposition"), "coverage-report-closed.csv") || !strings.Contains(r.Body.String(), "Applications waiting") ||
		strings.Contains(r.Body.String(), "+38050") {
		t.Fatalf("coverage csv = %s %s", r.Header().Get("Content-Disposition"), r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/reports/register/csv?level=closed", nil, tok, ""); !strings.Contains(r.Body.String(), "Частки") {
		t.Fatalf("register csv in the community's language = %s", r.Body)
	}
	// Closed downloads are audited (the PDF and the CSV of each kind, and the two CSVs after); the previews and the
	// open level are not.
	audits := communityAudits(t, e)
	if len(audits) != 6 {
		t.Fatalf("audits = %d %+v", len(audits), audits)
	}
	if d := audits[0].Details; d["kind"] != "register" || d["level"] != "closed" || d["format"] != "csv" {
		t.Errorf("last audit = %s", audits[0].Details)
	}
	for _, path := range []string{"/api/v1/admin/reports/poll/pdf", "/api/v1/admin/reports/coverage/doc", "/api/v1/admin/reports/coverage/pdf?level=x"} {
		if r := e.do("GET", path, nil, tok, ""); r.Code != 404 && r.Code != 422 {
			t.Errorf("%s = %d", path, r.Code)
		}
	}
}

func TestCommunityReportsRoles(t *testing.T) {
	e, adm := adminEnv(t)
	_, resident := pollUser(t, e, "+380501110001", 2, e.owner)
	outsider := e.login(e.mkUser("+380501110002", func(u *domain.User) { u.IsResident = false }))
	// Residents: the coverage counts and its open PDF; the ownership register is for admins only.
	r := e.do("GET", "/api/v1/reports", nil, resident, "")
	if r.Code != 200 {
		t.Fatalf("summary = %d %s", r.Code, r.Body)
	}
	cov := r.json()["coverage"].(map[string]any)
	if _, ok := r.json()["register"]; ok || cov["premises"] != 10.0 || cov["covered"] != 1.0 || cov["apartments"] != true {
		t.Fatalf("summary = %s", r.Body)
	}
	if r := e.do("GET", "/api/v1/reports/coverage/pdf", nil, resident, ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "%PDF") ||
		!strings.Contains(r.Header().Get("Content-Disposition"), "coverage-report-open.pdf") {
		t.Fatalf("resident coverage pdf = %d %s", r.Code, r.Header().Get("Content-Disposition"))
	}
	if r := e.do("GET", "/api/v1/reports/register/pdf", nil, resident, ""); r.Code != 404 {
		t.Errorf("resident register pdf = %d", r.Code)
	}
	for _, kind := range []string{"register", "coverage"} {
		for _, path := range []string{"/api/v1/admin/reports/" + kind + "/pdf?level=closed", "/api/v1/admin/reports/" + kind + "/svg"} {
			if r := e.do("GET", path, nil, resident, ""); r.Code != 403 {
				t.Errorf("resident %s = %d", path, r.Code)
			}
		}
		// Only the PDF in the cabinet.
		if r := e.do("GET", "/api/v1/reports/"+kind+"/csv", nil, resident, ""); r.Code != 404 && r.Code != 405 {
			t.Errorf("resident csv = %d", r.Code)
		}
		if r := e.do("GET", "/api/v1/reports/"+kind+"/pdf", nil, outsider, ""); r.Code != 403 {
			t.Errorf("non-resident %s = %d", kind, r.Code)
		}
		if r := e.do("GET", "/api/v1/reports/"+kind+"/pdf", nil, "", ""); r.Code != 401 {
			t.Errorf("anonymous %s = %d", kind, r.Code)
		}
		if r := e.do("GET", "/api/v1/admin/reports/"+kind+"/svg", nil, "", ""); r.Code != 401 {
			t.Errorf("anonymous admin %s = %d", kind, r.Code)
		}
	}
	if r := e.do("GET", "/api/v1/reports", nil, outsider, ""); r.Code != 403 {
		t.Errorf("non-resident summary = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/reports", nil, "", ""); r.Code != 401 {
		t.Errorf("anonymous summary = %d", r.Code)
	}
	// An admin who is no resident still gets the cabinet's counts.
	if r := e.do("GET", "/api/v1/reports", nil, adm, ""); r.Code != 200 {
		t.Errorf("admin summary = %d", r.Code)
	}
	// Nothing on the public site.
	for _, path := range []string{"/api/v1/public/reports/coverage/pdf", "/site/reports/coverage.pdf"} {
		if r := e.do("GET", path, nil, "", ""); r.Code == 200 && strings.HasPrefix(r.Body.String(), "%PDF") {
			t.Errorf("public %s serves a report", path)
		}
	}
	if len(communityAudits(t, e)) != 0 {
		t.Error("open downloads audited")
	}
}

func TestCommunityReportsPropertyOff(t *testing.T) {
	e, adm := adminEnv(t)
	_, resident := pollUser(t, e, "+380501110001", 2, e.owner)
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PropertyCode, false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, tok string }{{"/api/v1/admin/reports/register/svg", adm}, {"/api/v1/admin/reports/register/pdf?level=closed", adm}} {
		if r := e.do("GET", c.path, nil, c.tok, ""); r.Code != 404 || r.json()["error"].(map[string]any)["code"] != "module_disabled" {
			t.Errorf("%s = %d %s", c.path, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/api/v1/admin/reports/coverage/svg", nil, adm, ""); r.Code != 200 {
		t.Errorf("coverage with Property off = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/reports", nil, resident, ""); r.Code != 200 || r.json()["register"] != nil {
		t.Errorf("summary with Property off = %d %s", r.Code, r.Body)
	}
}

func TestCommunityReportsBusy(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{{report.ErrBusy, "report_busy"}, {report.ErrTimeout, "report_timeout"}} {
		e := newAPIEnv(t)
		e.api.Reports = busyRenderer{c.err}
		e.rebuild()
		tok := e.login(e.mkUser("+380500000099", admin))
		_, in := pollUser(t, e, "+380501110001", 2, e.owner)
		for _, p := range []struct{ path, tok string }{{"/api/v1/admin/reports/coverage/pdf?level=closed", tok}, {"/api/v1/reports/coverage/pdf", in}} {
			r := e.do("GET", p.path, nil, p.tok, "")
			if r.Code != 503 || r.json()["error"].(map[string]any)["code"] != c.code {
				t.Fatalf("%s = %d %s", p.path, r.Code, r.Body)
			}
		}
		if len(communityAudits(t, e)) != 0 {
			t.Error("a failed drawing was audited")
		}
	}
}
