package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

func reportAudits(t *testing.T, e *apiEnv, id int64) []domain.AuditEntry {
	t.Helper()
	got, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.PollTarget(id), Actions: []string{domain.ActReportExported}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPollReportAdmin(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501110001", 2, e.owner)
	pollUser(t, e, "+380501110002", 3, e.owner)
	id := newPoll(t, e, tok, map[string]any{"openVote": true})
	base := fmt.Sprintf("/api/v1/admin/polls/%d/report/", id)
	for _, c := range []struct{ path, ctype, start string }{
		{"svg", "image/svg+xml", "<svg"},
		{"pdf?level=closed", "application/pdf", "%PDF"},
		{"png?level=open", "image/png", "\x89PNG"},
		{"csv?level=closed", "text/csv; charset=utf-8", "\ufeff"},
	} {
		r := e.do("GET", base+c.path, nil, tok, "")
		if r.Code != 200 || r.Header().Get("Content-Type") != c.ctype || !strings.HasPrefix(r.Body.String(), c.start) {
			t.Fatalf("%s = %d %s %.20q", c.path, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
	}
	r := e.do("GET", base+"csv?level=closed", nil, tok, "")
	if !strings.Contains(r.Header().Get("Content-Disposition"), fmt.Sprintf(`poll-%d-report-closed.csv`, id)) ||
		!strings.Contains(r.Body.String(), "Канал") {
		t.Fatalf("closed csv = %s %s", r.Header().Get("Content-Disposition"), r.Body)
	}
	if r := e.do("GET", base+"csv?level=open", nil, tok, ""); strings.Contains(r.Body.String(), "Канал") {
		t.Fatalf("open csv has the closed columns: %s", r.Body)
	}
	// The page's language wins; an unknown one falls back to the person's, then the community's (uk).
	if r := e.do("GET", base+"csv?level=closed&lang=en", nil, tok, ""); !strings.Contains(r.Body.String(), "Channel") {
		t.Fatalf("en csv = %s", r.Body)
	}
	if r := e.do("GET", base+"csv?level=closed&lang=xx", nil, tok, ""); !strings.Contains(r.Body.String(), "Канал") {
		t.Fatalf("xx csv = %s", r.Body)
	}
	// Closed downloads are audited (PDF, then CSV four times); the preview and the open level are not.
	audits := reportAudits(t, e, id)
	if len(audits) != 5 {
		t.Fatalf("audits = %+v", audits)
	}
	for _, a := range audits {
		if a.Details["kind"] != "poll" || a.Details["level"] != "closed" {
			t.Fatalf("audit = %+v", a)
		}
	}
	if r := e.do("GET", base+"svg?level=closed", nil, tok, ""); r.Code != 200 || len(reportAudits(t, e, id)) != 5 {
		t.Fatalf("closed preview = %d, audits %d", r.Code, len(reportAudits(t, e, id)))
	}
	// A secret poll's open level has no per-flat table, so no CSV.
	secret := newPoll(t, e, tok, nil)
	if r := e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%d/report/csv?level=open", secret), nil, tok, ""); r.Code != 409 ||
		r.json()["error"].(map[string]any)["code"] != "report_no_table" {
		t.Fatalf("secret open csv = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", base+"pdf?level=secret", nil, tok, ""); r.Code != 422 {
		t.Fatalf("bad level = %d", r.Code)
	}
	if r := e.do("GET", base+"docx", nil, tok, ""); r.Code != 404 {
		t.Fatalf("bad format = %d", r.Code)
	}
	if r := e.do("GET", base+"pdf", nil, res, ""); r.Code != 403 {
		t.Fatalf("resident on the admin report = %d", r.Code)
	}
	// A draft has no report.
	d := e.do("POST", "/api/v1/admin/polls", map[string]any{"question": "Draft?", "statusIds": []int64{e.owner.ID},
		"endsAt": e.now.Add(72 * 3600e9).Format("2006-01-02T15:04:05Z07:00")}, tok, "")
	if r := e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%v/report/pdf", d.json()["id"]), nil, tok, ""); r.Code != 404 {
		t.Fatalf("draft = %d", r.Code)
	}
}

func TestPollReportCabinetRoles(t *testing.T) {
	e, tok := adminEnv(t)
	other := e.mkHouse("2", 1, 5)
	_, in := pollUser(t, e, "+380501110001", 2, e.owner)
	out := e.mkUser("+380501110002")
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: out.ID, PremiseID: e.apt(other, 1), StatusID: e.owner.ID, CreatedAt: e.now}); err != nil {
		t.Fatal(err)
	}
	outTok := e.login(out)
	id := newPoll(t, e, tok, map[string]any{"houseIds": []int64{e.house.ID}})
	page := fmt.Sprintf("/api/v1/polls/%d", id)
	if r := e.do("GET", page, nil, in, ""); r.Code != 200 || r.json()["report"] != true {
		t.Fatalf("in scope page = %d %v", r.Code, r.json()["report"])
	}
	r := e.do("GET", page+"/report/pdf?level=closed", nil, in, "")
	if r.Code != 200 || r.Header().Get("Content-Type") != "application/pdf" || !strings.Contains(r.Header().Get("Content-Disposition"), "report-open.pdf") {
		t.Fatalf("in scope pdf = %d %s", r.Code, r.Header().Get("Content-Disposition"))
	}
	if r := e.do("GET", page, nil, outTok, ""); r.Code != 200 || r.json()["report"] != false {
		t.Fatalf("out of scope page = %d %v", r.Code, r.json()["report"])
	}
	if r := e.do("GET", page+"/report/pdf", nil, outTok, ""); r.Code != 403 {
		t.Fatalf("out of scope pdf = %d", r.Code)
	}
	if r := e.do("GET", page+"/report/pdf", nil, tok, ""); r.Code != 200 {
		t.Fatalf("admin in the cabinet = %d", r.Code)
	}
	if r := e.do("GET", page+"/report/pdf", nil, "", ""); r.Code != 401 {
		t.Fatalf("anonymous = %d", r.Code)
	}
	for _, f := range []string{"png", "svg", "csv"} {
		if r := e.do("GET", page+"/report/"+f, nil, in, ""); r.Code == 200 {
			t.Fatalf("cabinet %s = %d", f, r.Code)
		}
	}
	if r := e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%d/report/pdf", id), nil, in, ""); r.Code != 403 {
		t.Fatalf("resident on the admin route = %d", r.Code)
	}
	// Nothing on the public site.
	for _, p := range []string{fmt.Sprintf("/api/v1/public/polls/%d/report/pdf", id), fmt.Sprintf("/site/polls/%d/report/pdf", id)} {
		if r := e.do("GET", p, nil, "", ""); r.Code == 200 && (strings.HasPrefix(r.Body.String(), "%PDF") || r.Header().Get("Content-Type") == "application/pdf") {
			t.Fatalf("public %s = %d", p, r.Code)
		}
	}
}

// busyRenderer answers every drawing as the real one does while another runs.
type busyRenderer struct{ err error }

func (b busyRenderer) PDF(context.Context, io.Writer, domain.Report) error       { return b.err }
func (b busyRenderer) PNG(context.Context, io.Writer, domain.Report) error       { return b.err }
func (b busyRenderer) SVG(context.Context, io.Writer, domain.Report) error       { return b.err }
func (b busyRenderer) CarQR(context.Context, io.Writer, domain.CarQRPrint) error { return b.err }

func TestPollReportBusy(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{{report.ErrBusy, "report_busy"}, {report.ErrTimeout, "report_timeout"}} {
		e := newAPIEnv(t)
		e.api.Reports = busyRenderer{c.err}
		e.rebuild()
		tok := e.login(e.mkUser("+380500000099", admin))
		_, in := pollUser(t, e, "+380501110001", 2, e.owner)
		id := newPoll(t, e, tok, nil)
		for _, path := range []string{fmt.Sprintf("/api/v1/admin/polls/%d/report/pdf?level=closed", id), fmt.Sprintf("/api/v1/polls/%d/report/pdf", id)} {
			token := tok
			if strings.HasPrefix(path, "/api/v1/polls") {
				token = in
			}
			r := e.do("GET", path, nil, token, "")
			if r.Code != 503 || r.json()["error"].(map[string]any)["code"] != c.code {
				t.Fatalf("%s = %d %s", path, r.Code, r.Body)
			}
		}
		if len(reportAudits(t, e, id)) != 0 {
			t.Fatal("a failed download was audited")
		}
	}
}
