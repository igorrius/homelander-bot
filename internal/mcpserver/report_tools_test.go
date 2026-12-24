package mcpserver_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/locales"
)

// Residents carry a distinctive name and phone that no report may show.
const (
	secretFirst = "Zinoviia"
	secretLast  = "Secretenko"
	secretPhone = "+38050999887"
)

// reportEnv is the MCP test server with the report tools over a small community: house "А" with two entrances of
// three floors of two flats (12 flats) and a resident in flats 1–8;
//   - poll "Cameras" (open vote), voted by flats 1–5, closed;
//   - poll "Bikes" (secret), open, voted by flats 1–2;
//   - a draft poll and a cancelled poll (no reports);
//   - project "Battery" with the collection on (target 10 000), flats 1–4 gave 1 000 each, published;
//   - a draft project (no report).
type reportEnv struct {
	*env
	modules             *domain.ModuleService
	render              *fakeRenderer
	polls               *domain.PollService
	projects            *domain.ProjectService
	house               domain.House
	flats               []int64
	cameras, bikes      domain.Poll
	draftPoll, canceled domain.Poll
	battery, draftProj  domain.Project
}

// fakeRenderer is the real renderer unless busy is set: then every drawing fails as a busy renderer does.
type fakeRenderer struct {
	real *report.Renderer
	busy bool
}

func (f *fakeRenderer) draw(fn func() error) error {
	if f.busy {
		return report.ErrBusy
	}
	return fn()
}

func (f *fakeRenderer) PDF(ctx context.Context, w io.Writer, r domain.Report) error {
	return f.draw(func() error { return f.real.PDF(ctx, w, r) })
}

func (f *fakeRenderer) PNG(ctx context.Context, w io.Writer, r domain.Report) error {
	return f.draw(func() error { return f.real.PNG(ctx, w, r) })
}

func (f *fakeRenderer) SVG(ctx context.Context, w io.Writer, r domain.Report) error {
	return f.draw(func() error { return f.real.SVG(ctx, w, r) })
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func newReportEnv(t *testing.T) *reportEnv {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	re := &reportEnv{}
	e := newEnvWith(t, func(e *env) {
		now := e.deps.Now
		re.modules = &domain.ModuleService{R: e.r, Now: now}
		locale := func(context.Context) string { return "uk" }
		n := &domain.Notifier{R: e.r, Now: now, I18n: tr, DefaultLocale: locale}
		re.polls = &domain.PollService{R: e.r, Now: now, Modules: re.modules, Data: e.deps.Data, I18n: tr, DefaultLocale: locale,
			Notifier: n, PublicURL: pubURL}
		re.projects = &domain.ProjectService{R: e.r, Now: now, Modules: re.modules, Data: e.deps.Data, Catalog: e.deps.Catalog, I18n: tr,
			DefaultLocale: locale, Notifier: n, PublicURL: pubURL}
		re.modules.Defs = []domain.ModuleDef{on(re.polls.Def()), on(re.projects.Def()), {Code: domain.PropertyCode, DefaultEnabled: true}}
		e.deps.Data.Modules = re.modules
		e.must(re.modules.EnsureAll(ctx))
		community := &domain.CommunityReportService{R: e.r, Now: now, Modules: re.modules, I18n: tr, DefaultLocale: locale, Location: time.UTC}
		re.render = &fakeRenderer{real: report.New(tr)}
		e.deps.Reports = &domain.ReportLibrary{R: e.r, Now: now, Polls: re.polls, Projects: re.projects, Community: community, DefaultLocale: locale}
		e.deps.Projects = re.projects
		e.deps.Render = re.render
		e.deps.Meetings = &domain.MeetingService{R: e.r, Now: now, Modules: re.modules, I18n: tr, DefaultLocale: locale}
		e.deps.Health = newTelemetry(t)
		e.deps.Fields.Property = &domain.PropertyService{R: e.r, Now: now, Modules: re.modules, Location: time.UTC,
			Secret: []byte("property-test-secret-0123456789abcdef")}
	})
	re.env = e
	now := e.deps.Now

	// The house.
	re.house = domain.House{Name: "А"}
	e.must(e.r.Houses.Create(ctx, &re.house))
	n := 0
	for k := 1; k <= 2; k++ {
		ent := domain.Entrance{HouseID: re.house.ID, Number: k}
		e.must(e.r.Entrances.Create(ctx, &ent))
		for f := 1; f <= 3; f++ {
			for range 2 {
				n++
				floor := f
				p := domain.Premise{HouseID: re.house.ID, EntranceID: &ent.ID, Floor: &floor, Number: strconv.Itoa(n), Type: domain.PremiseApartment,
					SortKey: domain.PremiseSortKey(strconv.Itoa(n)), Origin: domain.OriginMigrated}
				e.must(e.r.Premises.Create(ctx, &p))
				re.flats = append(re.flats, p.ID)
			}
		}
	}
	sts, err := e.r.Statuses.List(ctx, false)
	e.must(err)
	var statusIDs []int64
	for _, s := range sts {
		statusIDs = append(statusIDs, s.ID)
	}
	people := map[int]domain.User{}
	for i := 1; i <= 8; i++ {
		u := e.mkUser(secretPhone+strconv.Itoa(i), func(u *domain.User) { u.FirstName, u.LastName = secretFirst, secretLast })
		e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: re.flats[i-1], StatusID: sts[0].ID}))
		people[i] = u
	}

	// Polls.
	adminID := e.admin.ID
	a := domain.Actor{UserID: &adminID}
	poll := func(q string, openVote bool) domain.Poll {
		t.Helper()
		end := now().Add(72 * time.Hour)
		p, err := re.polls.Create(ctx, domain.PollInput{Question: &q, StatusIDs: &statusIDs, EndsAt: &end, OpenVote: &openVote}, a)
		e.must(err)
		return p
	}
	vote := func(p domain.Poll, flats ...int) {
		t.Helper()
		for _, f := range flats {
			_, err := re.polls.Cast(ctx, p.ID, people[f].ID, domain.PollUnit{PremiseID: re.flats[f-1]}, 1, 0, "telegram")
			e.must(err)
		}
	}
	get := func(id int64) domain.Poll {
		t.Helper()
		p, err := e.r.Polls.Get(ctx, id)
		e.must(err)
		return p
	}
	re.cameras = poll("Cameras", true)
	e.must(re.polls.Publish(ctx, re.cameras.ID, a))
	vote(re.cameras, 1, 2, 3, 4, 5)
	e.must(re.polls.Close(ctx, re.cameras.ID, a))
	re.cameras = get(re.cameras.ID)
	re.bikes = poll("Bikes", false)
	e.must(re.polls.Publish(ctx, re.bikes.ID, a))
	vote(re.bikes, 1, 2)
	re.bikes = get(re.bikes.ID)
	re.draftPoll = poll("Draft poll", false)
	re.canceled = poll("Cancelled poll", false)
	e.must(re.polls.Publish(ctx, re.canceled.ID, a))
	e.must(re.polls.Cancel(ctx, re.canceled.ID, "Mistake", a))

	// Projects.
	admin, err := e.r.Users.Get(ctx, e.admin.ID)
	e.must(err)
	on := true
	title := "Battery"
	re.battery, err = re.projects.Create(ctx, domain.ProjectInput{Title: &title, CollectionOn: &on}, admin, a)
	e.must(err)
	stage, err := re.projects.AddStage(ctx, re.battery.ID, domain.StageInput{Title: ptr("Battery"), Target: ptr(int64(1000000)), CollectionOpen: &on}, admin, a)
	e.must(err)
	for f := 1; f <= 4; f++ {
		_, err := re.projects.Record(ctx, re.battery.ID, domain.ContributionInput{StageID: stage.ID, PremiseID: &re.flats[f-1], Amount: 100000,
			Way: domain.PayCash}, admin, a)
		e.must(err)
	}
	e.must(re.projects.Publish(ctx, re.battery.ID, admin, a))
	re.battery, err = e.r.Projects.Get(ctx, re.battery.ID)
	e.must(err)
	draft := "Draft project"
	re.draftProj, err = re.projects.Create(ctx, domain.ProjectInput{Title: &draft}, admin, a)
	e.must(err)
	return re
}

// structured decodes a tool result's structured content.
func structured(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool failed: %s", text(res))
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMCPReportList(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	out := ok(t, s, "report_list", nil)
	if out["lang"] != "uk" {
		t.Errorf("lang = %v", out["lang"])
	}
	type level struct {
		Level   string   `json:"level"`
		Formats []string `json:"formats"`
		Table   bool     `json:"table"`
	}
	type entry struct {
		Kind   string  `json:"kind"`
		ID     int64   `json:"id"`
		Title  string  `json:"title"`
		State  string  `json:"state"`
		Levels []level `json:"levels"`
	}
	var got struct{ Reports []entry }
	raw, _ := json.Marshal(out)
	re.must(json.Unmarshal(raw, &got))
	var list []string
	for _, e := range got.Reports {
		var ls []string
		for _, l := range e.Levels {
			ls = append(ls, fmt.Sprintf("%s:%s:%v", l.Level, strings.Join(l.Formats, ","), l.Table))
		}
		list = append(list, fmt.Sprintf("%s %d %s %s [%s]", e.Kind, e.ID, e.Title, e.State, strings.Join(ls, " ")))
	}
	want := []string{
		fmt.Sprintf("poll %d Bikes open [open:pdf,png,svg:false closed:pdf,png,svg,csv:true]", re.bikes.ID),
		fmt.Sprintf("poll %d Cameras closed [open:pdf,png,svg,csv:true closed:pdf,png,svg,csv:true]", re.cameras.ID),
		fmt.Sprintf("project %d Battery idea [open:pdf,png,svg:false closed:pdf,png,svg,csv:true]", re.battery.ID),
		"register 0 Реєстр власності  [open:pdf,png,svg:false closed:pdf,png,svg,csv:true]",
		"coverage 0 Хто в Homelander  [open:pdf,png,svg:false closed:pdf,png,svg,csv:true]",
	}
	if !slices.Equal(list, want) {
		t.Errorf("report_list =\n%s\nwant\n%s", strings.Join(list, "\n"), strings.Join(want, "\n"))
	}

	// Property off: no register. Polls off: no polls.
	adminID := re.admin.ID
	_, err := re.modules.SetEnabled(ctx, domain.PropertyCode, false, domain.Actor{UserID: &adminID})
	re.must(err)
	_, err = re.modules.SetEnabled(ctx, domain.PollsCode, false, domain.Actor{UserID: &adminID})
	re.must(err)
	out = ok(t, s, "report_list", nil)
	var kinds []string
	for _, r := range out["reports"].([]any) {
		kinds = append(kinds, r.(map[string]any)["kind"].(string))
	}
	if !slices.Equal(kinds, []string{"project", "coverage"}) {
		t.Errorf("with Property and Polls off = %v", kinds)
	}
	res := call(t, s, "report_data", map[string]any{"kind": "register", "level": "open"})
	if !res.IsError || !strings.Contains(text(res), "module_off: the Property module") {
		t.Errorf("register with Property off = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "report_data", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "open"})
	if !res.IsError || !strings.Contains(text(res), "module_off: the Polls module") {
		t.Errorf("poll with Polls off = %v %q", res.IsError, text(res))
	}
}

func TestMCPReportData(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	type key struct {
		kind  string
		id    int64
		level string
	}
	for _, c := range []struct {
		key
		table bool
		check func(t *testing.T, rep map[string]any)
	}{
		{key{"poll", re.cameras.ID, "open"}, true, nil},
		{key{"poll", re.cameras.ID, "closed"}, true, func(t *testing.T, rep map[string]any) {
			// The closed level adds when and the channel.
			if cols := rep["table"].(map[string]any)["columns"].([]any); len(cols) != 5 {
				t.Errorf("closed poll columns = %v", cols)
			}
		}},
		{key{"poll", re.bikes.ID, "open"}, false, func(t *testing.T, rep map[string]any) {
			if rep["grids"] != nil || rep["bars"] != nil {
				t.Errorf("a running secret poll shows grids or results: %v", rep)
			}
		}},
		{key{"poll", re.bikes.ID, "closed"}, true, nil},
		{key{"project", re.battery.ID, "open"}, false, func(t *testing.T, rep map[string]any) {
			kpi := rep["kpis"].([]any)[0].(map[string]any)
			if v := kpi["value"].(map[string]any); v["v"] != float64(400000) || v["unit"] != "money" {
				t.Errorf("collected = %v", kpi)
			}
		}},
		{key{"project", re.battery.ID, "closed"}, true, nil},
		{key{"register", 0, "open"}, false, nil},
		{key{"register", 0, "closed"}, true, nil},
		{key{"coverage", 0, "open"}, false, nil},
		{key{"coverage", 0, "closed"}, true, func(t *testing.T, rep map[string]any) {
			if rows := rep["table"].(map[string]any)["rows"].([]any); len(rows) != 12 {
				t.Errorf("coverage rows = %d", len(rows))
			}
		}},
	} {
		t.Run(fmt.Sprintf("%s-%d-%s", c.kind, c.id, c.level), func(t *testing.T) {
			args := map[string]any{"kind": c.kind, "level": c.level}
			if c.id != 0 {
				args["id"] = c.id
			}
			out := structured(t, call(t, s, "report_data", args))
			rep, _ := out["report"].(map[string]any)
			if out["kind"] != c.kind || out["level"] != c.level || out["lang"] != "uk" || rep["kind"] != c.kind || rep["level"] != c.level || rep["lang"] != "uk" {
				t.Fatalf("report_data = %v", out)
			}
			if _, has := rep["table"]; has != c.table {
				t.Errorf("table = %v, want %v", has, c.table)
			}
			if c.check != nil {
				c.check(t, rep)
			}
		})
	}

	// English on request.
	out := ok(t, s, "report_data", map[string]any{"kind": "coverage", "level": "open", "lang": "en"})
	if rep := out["report"].(map[string]any); rep["lang"] != "en" || rep["title"] != "Who is in Homelander" {
		t.Errorf("en = %v", rep["title"])
	}

	// What has no report, and bad arguments.
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"kind": "poll", "id": re.draftPoll.ID, "level": "open"}, "not found"},
		{map[string]any{"kind": "poll", "id": re.canceled.ID, "level": "open"}, "cancelled poll has no report"},
		{map[string]any{"kind": "project", "id": re.draftProj.ID, "level": "open"}, "project is a draft"},
		{map[string]any{"kind": "poll", "id": 9999, "level": "open"}, "not found"},
		{map[string]any{"kind": "poll", "level": "open"}, "id: give the poll's id"},
		{map[string]any{"kind": "coverage", "id": 3, "level": "open"}, "whole community"},
		{map[string]any{"kind": "penalty", "level": "open"}, "kind: one of poll, project, questionnaire, meeting, register, coverage"},
		{map[string]any{"kind": "coverage", "level": "secret"}, "level: open or closed"},
		{map[string]any{"kind": "coverage", "level": "open", "lang": "de"}, "lang: uk or en"},
	} {
		res := call(t, s, "report_data", c.args)
		if !res.IsError || !strings.Contains(text(res), c.want) {
			t.Errorf("report_data %v = %v %q, want %q", c.args, res.IsError, text(res), c.want)
		}
	}

	// A language the community turned off is not offered.
	ctx := context.Background()
	st, err := re.deps.Catalog.Site(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.Languages = []string{"uk"}
	if _, err := re.deps.Catalog.SaveSite(ctx, st, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if res := call(t, s, "report_data", map[string]any{"kind": "coverage", "level": "open", "lang": "en"}); !res.IsError || !strings.Contains(text(res), "lang: uk") {
		t.Errorf("en turned off = %v %q", res.IsError, text(res))
	}
}

// TestMCPReportDataNoPeople scans every report_data answer, at both levels, for the residents' and the admin's
// names and phones.
func TestMCPReportDataNoPeople(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	for _, c := range []struct {
		kind string
		id   int64
	}{{"poll", re.cameras.ID}, {"poll", re.bikes.ID}, {"project", re.battery.ID}, {"register", 0}, {"coverage", 0}} {
		for _, level := range []string{"open", "closed"} {
			for _, lang := range []string{"uk", "en"} {
				res := call(t, s, "report_data", map[string]any{"kind": c.kind, "id": c.id, "level": level, "lang": lang})
				raw, _ := json.Marshal(res)
				if res.IsError {
					t.Fatalf("%s %s: %s", c.kind, level, text(res))
				}
				for _, secret := range []string{secretFirst, secretLast, secretPhone, "50999887", re.admin.Phone, "500000099"} {
					if bytes.Contains(raw, []byte(secret)) {
						t.Errorf("%s %d %s %s shows %q", c.kind, c.id, level, lang, secret)
					}
				}
			}
		}
	}
}

func TestMCPReportFile(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	res := call(t, s, "report_file", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "open", "format": "png"})
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("png = %v %q", res.IsError, text(res))
	}
	img, isImg := res.Content[1].(*mcp.ImageContent)
	if !isImg || img.MIMEType != "image/png" || !bytes.HasPrefix(img.Data, []byte("\x89PNG")) {
		t.Errorf("png content = %T", res.Content[1])
	}
	name := fmt.Sprintf("poll-%d-report-open.png", re.cameras.ID)
	if !strings.Contains(text(res), name) || !strings.Contains(text(res), "Powered by Homelander") {
		t.Errorf("png text = %q", text(res))
	}

	res = call(t, s, "report_file", map[string]any{"kind": "project", "id": re.battery.ID, "level": "closed", "format": "pdf"})
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("pdf = %v %q", res.IsError, text(res))
	}
	er, isRes := res.Content[1].(*mcp.EmbeddedResource)
	if !isRes || er.Resource.MIMEType != "application/pdf" || !bytes.HasPrefix(er.Resource.Blob, []byte("%PDF")) ||
		er.Resource.URI != fmt.Sprintf("homelander://report/project-%d-report-closed.pdf", re.battery.ID) {
		t.Errorf("pdf content = %+v", res.Content[1])
	}

	res = call(t, s, "report_file", map[string]any{"kind": "coverage", "level": "open", "format": "svg"})
	if er, isRes := res.Content[1].(*mcp.EmbeddedResource); res.IsError || !isRes || er.Resource.MIMEType != "image/svg+xml" ||
		!strings.Contains(er.Resource.Text, "<svg") {
		t.Errorf("svg = %v %q", res.IsError, text(res))
	}

	res = call(t, s, "report_file", map[string]any{"kind": "coverage", "level": "closed", "format": "csv", "lang": "en"})
	er, isRes = res.Content[1].(*mcp.EmbeddedResource)
	if res.IsError || !isRes || er.Resource.MIMEType != "text/csv" || strings.HasPrefix(er.Resource.Text, "\ufeff") ||
		strings.Count(er.Resource.Text, "\r\n") != 13 || !strings.HasPrefix(er.Resource.Text, "Premise,") {
		t.Errorf("csv = %v %q", res.IsError, er.Resource.Text)
	}
	if strings.Contains(er.Resource.Text, secretFirst) || strings.Contains(er.Resource.Text, "50999887") {
		t.Error("csv shows a resident")
	}

	res = call(t, s, "report_file", map[string]any{"kind": "coverage", "level": "open", "format": "csv"})
	if !res.IsError || !strings.Contains(text(res), "no_table") {
		t.Errorf("open csv = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "report_file", map[string]any{"kind": "coverage", "level": "open", "format": "docx"})
	if !res.IsError || !strings.Contains(text(res), "format: png, pdf, svg or csv") {
		t.Errorf("docx = %v %q", res.IsError, text(res))
	}
}

func TestMCPReportBusy(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	re.render.busy = true
	for _, f := range []string{"png", "pdf", "svg"} {
		res := call(t, s, "report_file", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "closed", "format": f})
		if !res.IsError || !strings.Contains(text(res), "report_busy") || !strings.Contains(text(res), "wait a minute") {
			t.Errorf("%s busy = %v %q", f, res.IsError, text(res))
		}
	}
	// Nothing was drawn, so nothing was exported.
	var n int
	re.must(re.db.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'report.%'`).Scan(&n))
	if n != 0 {
		t.Errorf("busy renders audited: %d", n)
	}
	// The data does not need the renderer.
	ok(t, s, "report_data", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "open"})
}

func TestMCPReportAudit(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	ok(t, s, "report_data", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "open"})
	ok(t, s, "report_data", map[string]any{"kind": "project", "id": re.battery.ID, "level": "closed"})
	for _, f := range []string{"png", "csv"} {
		if res := call(t, s, "report_file", map[string]any{"kind": "coverage", "level": "closed", "format": f}); res.IsError {
			t.Fatal(text(res))
		}
	}
	// Open-level files are what residents see anyway: not logged, as downloads in the panel.
	if res := call(t, s, "report_file", map[string]any{"kind": "poll", "id": re.cameras.ID, "level": "open", "format": "png"}); res.IsError {
		t.Fatal(text(res))
	}
	rows, err := re.db.Query(`SELECT action, target, details FROM audit_log WHERE action LIKE 'report.%' ORDER BY id`)
	re.must(err)
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var action, target, details string
		re.must(rows.Scan(&action, &target, &details))
		var d map[string]any
		re.must(json.Unmarshal([]byte(details), &d))
		if d["via"] != "mcp" || d["client"] != "Claude" {
			t.Errorf("details = %s", details)
		}
		got = append(got, fmt.Sprintf("%s %s %s %s %s", action, target, d["kind"], d["level"], d["format"]))
	}
	want := []string{
		fmt.Sprintf("report.read poll:%d poll open json", re.cameras.ID),
		fmt.Sprintf("report.read project:%d project closed json", re.battery.ID),
		"report.exported premises coverage closed png",
		"report.exported premises coverage closed csv",
	}
	if !slices.Equal(got, want) {
		t.Errorf("audit =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestMCPReportAccess: only an active admin with MCP reaches the report tools, as every other tool.
func TestMCPReportAccess(t *testing.T) {
	re := newReportEnv(t)
	// An admin without MCP cannot get a token at all.
	other, err := re.r.Users.GetByPhone(ctx, "+380500000098")
	re.must(err)
	c, err := re.deps.Auth.Register(ctx, "Claude", []string{cb})
	re.must(err)
	sum := sha256.Sum256([]byte(verifier))
	if _, err := re.deps.Auth.Approve(ctx, other, domain.MCPAuthRequest{ClientID: c.ID, RedirectURI: cb,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]), Method: "S256"}, domain.Actor{UserID: &other.ID}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an admin without MCP approves an agent: %v", err)
	}
	// An MCP admin who loses Admin is cut off.
	s := re.session(re.access)
	ok(t, s, "report_list", nil)
	adminRole, err := re.r.Roles.GetByKey(ctx, domain.RoleKeyAdmin)
	re.must(err)
	roles := &domain.RoleService{R: re.r, Now: time.Now}
	if err := roles.Unassign(ctx, re.admin.ID, adminRole.ID, domain.Actor{UserID: &other.ID}); err != nil {
		t.Fatal(err)
	}
	if res := post(re.srv.URL, re.access); res.StatusCode != 401 {
		t.Errorf("non-admin token = %d", res.StatusCode)
	}
	// The library itself refuses non-admins too.
	resident, err := re.r.Users.GetByPhone(ctx, secretPhone+"1")
	re.must(err)
	if _, err := re.deps.Reports.List(ctx, resident); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("List for a resident = %v", err)
	}
	if _, err := re.deps.Reports.Build(ctx, domain.ReportCoverage, 0, domain.ReportClosed, "uk", resident); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Build for a resident = %v", err)
	}
}

func TestMCPReportGuide(t *testing.T) {
	re := newReportEnv(t)
	s := re.session(re.access)
	g := text(call(t, s, "report_guide", nil))
	for _, want := range []string{"Powered by Homelander", `href="https://github.com/igorrius/homelander-bot"`, "requirement, not a suggestion",
		"every slide", "Per-flat data never goes on public site pages", "report_list", "report_data", "report_file", "open", "closed",
		"names or phones", "community's language", "worked example", "minor units", "report_busy"} {
		if !strings.Contains(g, want) {
			t.Errorf("report guide lacks %q", want)
		}
	}
	if strings.Contains(g, "{{repo_url}}") {
		t.Error("report guide has an unfilled {{repo_url}}")
	}
	rr, err := s.ReadResource(ctx, &mcp.ReadResourceParams{URI: "homelander://guide/report"})
	if err != nil || len(rr.Contents) != 1 || rr.Contents[0].Text != g || rr.Contents[0].MIMEType != "text/markdown" {
		t.Errorf("resource differs from report_guide: %v", err)
	}
	// The page guide and the server's instructions point to it.
	if pg := text(call(t, s, "page_guide", nil)); !strings.Contains(pg, "report_guide") {
		t.Error("page guide does not point to report_guide")
	}
	if init := s.InitializeResult(); !strings.Contains(init.Instructions, "report_guide") || !strings.Contains(init.Instructions, "Powered by Homelander") {
		t.Errorf("instructions = %q", init.Instructions)
	}
	tl, err := s.ListTools(ctx, nil)
	re.must(err)
	for _, name := range []string{"report_guide", "report_list", "report_data", "report_file"} {
		i := slices.IndexFunc(tl.Tools, func(x *mcp.Tool) bool { return x.Name == name })
		if i < 0 {
			t.Errorf("tools/list lacks %s", name)
			continue
		}
		if d := tl.Tools[i].Description; len(d) < 150 {
			t.Errorf("%s description is too short for a model that never saw Homelander: %q", name, d)
		}
	}
}
