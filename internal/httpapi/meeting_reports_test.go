package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

func (v *cabinetVoting) report(id int64, scope domain.MeetingReportScope, level domain.ReportLevel) domain.Report {
	v.t.Helper()
	r, err := v.api.Meetings.Report(ctx, id, scope, level, "uk")
	if err != nil {
		v.t.Fatal(err)
	}
	return r
}

func (v *cabinetVoting) id() (id int64) {
	_, _ = fmt.Sscanf(v.at, meetingsPath+"/%d", &id)
	return id
}

// voted enters the only owner's paper sheet on the second day of the survey.
func (v *cabinetVoting) voted() {
	v.t.Helper()
	b := sheetOf([]map[string]any{{"ownershipId": v.own}}, answers(v.qs, "", "for", "for"), nil)
	if r := v.do("POST", v.at+"/ballots", b, v.admin, ""); r.Code != 201 {
		v.t.Fatalf("ballot = %d %s", r.Code, r.Body)
	}
}

func TestMeetingReport(t *testing.T) {
	v := cabinetEnv(t, false)
	v.voted()
	id := v.id()
	all := v.report(id, domain.MeetingReportScope{}, domain.ReportOpen)
	k := all.KPIs[0]
	if k.Value.V != 5000 || k.Of.V != 50000 || all.KPIs[1].Value.V != 1 || all.Table == nil || len(all.Table.Rows) != 10 || len(all.Grids) != 1 || len(all.Bars) == 0 {
		t.Fatalf("all = %+v", all)
	}
	if s := fmt.Sprint(all); strings.Contains(s, "Іваненко") || strings.Contains(fmt.Sprint(all.Table), "за") {
		t.Errorf("the report names an owner or a vote: %s", s)
	}
	pub := v.report(id, domain.MeetingReportScope{Part: domain.MeetingReportPublic}, domain.ReportClosed)
	if pub.Table != nil || pub.Grids != nil || pub.Ranking != nil || pub.Facts != nil {
		t.Errorf("public = %+v", pub)
	}
	secs := v.do("GET", v.at+"/sections", nil, v.admin, "").json()["items"].([]any)
	if len(secs) != 1 {
		t.Fatalf("sections = %v", secs)
	}
	key := secs[0].(map[string]any)["key"].(string)
	sec := v.report(id, domain.MeetingReportScope{Part: domain.MeetingReportSection, Section: key}, domain.ReportOpen)
	if sec.Donut.Parts[0].Value != 1 || sec.Donut.Parts[2].Value != 9 || !strings.Contains(fmt.Sprint(sec.Facts), "+50") {
		t.Errorf("section = %+v facts %+v", sec.Donut, sec.Facts)
	}
	for path, code := range map[string]int{"/report/pdf": 200, "/report/png?part=public": 200, "/report/csv?level=closed": 200,
		"/report/svg?part=section&section=" + key: 200, "/report/svg?part=section&section=e999": 404, "/report/svg?part=x": 422, "/report/doc": 404} {
		if r := v.do("GET", v.at+path, nil, v.admin, ""); r.Code != code {
			t.Errorf("%s = %d %s", path, r.Code, r.Body)
		}
	}
	if r := v.do("GET", v.my+"/report", nil, v.tok, ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "%PDF") {
		t.Errorf("resident's = %d", r.Code)
	}
	if r := v.do("GET", v.at+"/report/pdf", nil, v.tok, ""); r.Code != 403 {
		t.Errorf("a resident at the panel's = %d", r.Code)
	}
}

// What the settings keep for the staff is in no open report until the voting closes.
func TestMeetingReportHides(t *testing.T) {
	v := cabinetEnv(t, false)
	at, m := v.again(map[string]any{"results": "staff", "turnout": "staff"})
	if r := v.do("GET", at+"/report/pdf", nil, v.admin, ""); r.Code != 404 {
		t.Errorf("a draft's report = %d %s", r.Code, r.Body)
	}
	if r := v.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, v.admin, ""); r.Code != 200 {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	id := int64(m["id"].(float64))
	open, closed := v.report(id, domain.MeetingReportScope{}, domain.ReportOpen), v.report(id, domain.MeetingReportScope{}, domain.ReportClosed)
	if open.Bars != nil || open.Table != nil || open.Grids != nil || len(open.KPIs) != 2 {
		t.Errorf("open = %+v", open)
	}
	if closed.Bars == nil || closed.Table == nil || closed.Grids == nil {
		t.Errorf("closed = %+v", closed)
	}
	if r := v.do("GET", strings.Replace(at, "/admin/", "/me/", 1)+"/report", nil, v.tok, ""); r.Code != 403 {
		t.Errorf("resident's = %d", r.Code)
	}
	if r := v.do("POST", at+"/close", nil, v.admin, ""); r.Code != 200 {
		t.Fatalf("close = %d %s", r.Code, r.Body)
	}
	if open = v.report(id, domain.MeetingReportScope{}, domain.ReportOpen); open.Bars == nil || open.Table == nil {
		t.Errorf("open after closing = %+v", open)
	}
}

func (v *cabinetVoting) sendDue() int {
	v.t.Helper()
	before := len(v.msgr.sent)
	if err := v.api.Meetings.SendDue(ctx); err != nil {
		v.t.Fatal(err)
	}
	v.deliver()
	return len(v.msgr.sent) - before
}

func TestMeetingSends(t *testing.T) {
	v := cabinetEnv(t, false)
	v.api.Meetings.Cards = v.api.Reports.(*report.Renderer)
	v.told()
	l := v.label("Правління", v.owner)
	rule := func(more map[string]any) map[string]any {
		x := map[string]any{"report": "all", "at": "12:00", "active": true, "labelIds": []int64{l}, "sections": []any{}}
		for k, y := range more {
			x[k] = y
		}
		return x
	}
	put := func(rules ...map[string]any) resp {
		return v.do("PUT", v.at+"/sends", map[string]any{"items": rules}, v.admin, "")
	}
	for field, bad := range map[string]map[string]any{"sends.0.at": {"at": "25:00"}, "sends.0.labelIds": {"labelIds": []int64{}},
		"sends.0.report": {"report": "x"}, "sends.0.sections": {"report": "section"}} {
		if r := put(rule(bad)); r.Code != 422 || fieldOf(r, field) == "" {
			t.Errorf("%s = %d %s", field, r.Code, r.Body)
		}
	}
	if r := put(rule(map[string]any{"at": ""})); fieldOf(r, "sends.0.at") != "required" {
		t.Errorf("a rule without a time = %d %s", r.Code, r.Body)
	}
	r := put(rule(nil), rule(map[string]any{"at": "09:00", "onClose": true}))
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	items := r.json()["items"].([]any)
	first := items[0].(map[string]any)["id"]
	if n := v.sendDue(); n != 0 { // it is 10:00: 9:00 has passed, 12:00 has not come
		t.Errorf("sent %d on saving", n)
	}
	p := v.do("GET", fmt.Sprintf("%s/sends/%v/preview", v.at, first), nil, v.admin, "")
	if m := p.json()["items"].([]any)[0].(map[string]any); p.Code != 200 || m["people"] != 1.0 || !strings.Contains(m["text"].(string), "Проголосувало") {
		t.Errorf("preview = %s", p.Body)
	}
	if r := v.do("GET", fmt.Sprintf("%s/sends/%v/picture?n=0", v.at, first), nil, v.admin, ""); r.Code != 200 {
		t.Errorf("picture = %d", r.Code)
	}
	v.now = v.now.Add(2*time.Hour + time.Minute)
	if n := v.sendDue(); n != 1 {
		t.Errorf("sent %d at noon", n)
	}
	if n := v.sendDue(); n != 0 {
		t.Errorf("sent again: %d", n)
	}
	v.now = time.Date(2026, 12, 3, 9, 1, 0, 0, time.UTC)
	if n := v.sendDue(); n != 1 {
		t.Errorf("sent %d the next morning", n)
	}
	v.now = time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	if n := v.sendDue(); n != 0 {
		t.Errorf("sent %d six hours late", n)
	}
	if r := v.do("POST", fmt.Sprintf("%s/sends/%v/send", v.at, first), nil, v.admin, ""); r.Code != 200 || r.json()["chats"] != 1.0 {
		t.Errorf("send now = %d %s", r.Code, r.Body)
	}
	v.deliver()
	if r := v.do("POST", v.at+"/close", nil, v.admin, ""); r.Code != 200 {
		t.Fatalf("close = %d %s", r.Code, r.Body)
	}
	if n := v.sendDue(); n != 1 {
		t.Errorf("sent %d final reports", n)
	}
	if n := v.sendDue(); n != 0 {
		t.Errorf("sent the final report again: %d", n)
	}
	// A final rule made after the closing sends nothing by itself.
	if r := put(rule(map[string]any{"at": "", "onClose": true})); r.Code != 200 || len(r.json()["items"].([]any)) != 1 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	if n := v.sendDue(); n != 0 {
		t.Errorf("a late rule sent %d", n)
	}
}

// A trial's reports go only to those who try it out, whatever labels its rules name.
func TestMeetingTrialSends(t *testing.T) {
	v := cabinetEnv(t, false)
	v.api.Meetings.Cards = v.api.Reports.(*report.Renderer)
	v.told()
	at, m := v.again(map[string]any{"trial": true, "labelIds": []int64{v.label("Перевірка", v.owner)}})
	if r := v.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, v.admin, ""); r.Code != 200 {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	others := v.label("Усі", v.mkResident("+380500000079", v.apt(v.house, 4)))
	r := v.do("PUT", at+"/sends", map[string]any{"items": []any{map[string]any{"report": "all", "at": "20:00", "active": true, "labelIds": []int64{others}}}}, v.admin, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	id := r.json()["items"].([]any)[0].(map[string]any)["id"]
	p := v.do("GET", fmt.Sprintf("%s/sends/%v/preview", at, id), nil, v.admin, "").json()["items"].([]any)[0].(map[string]any)
	if p["people"] != 1.0 || len(p["places"].([]any)) != 0 {
		t.Errorf("preview = %v", p)
	}
}
