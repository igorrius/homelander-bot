package domain_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// boardSource answers the board module's pages and forms; it keeps each event's data under its type.
const boardSource = `
export function on_event(e) {
  homelander.kv.set(e.type, e.data);
  if (e.type === "view:journal") {
    if (e.data.arg === "broken") throw new Error("journal offline");
    if (e.data.arg === "html") return {blocks: [{type: "html", text: "<b>x</b>"}]};
    if (e.data.arg === "layout") return {title: "Question 12", badge: {text: "open", tone: "success"},
      crumbs: [{label: "Board"}, {label: "Journal", page: "journal"}],
      blocks: [{type: "section", title: "Votes", icon: "users", children: [
        {type: "table", columns: [{key: "who", label: "Who"}, {key: "v", label: "Vote"}], select: {actions: [{label: "Remind", call: "remind"}]},
         rows: [{id: "7", open: {page: "journal", arg: "7"}, cells: {who: "Anna", v: {text: "yes", badge: true, tone: "success"}}}]}]},
        {type: "tabs", items: [{label: "Text", children: [{type: "text", text: "Minutes here"}]}, {label: "Files", count: 0, children: [{type: "empty", text: "No files"}]}]}]};
    const people = homelander.people.with_permission("vote");
    return {title: "Journal", blocks: [
      {type: "stats", items: [{label: "Members", value: people.length}]},
      {type: "table", columns: [{key: "q", label: "Question"}], rows: [{cells: {q: "Roof"}, buttons: [{label: "Close", call: "close", arg: "1", confirm: "Sure?"}]}]},
      {type: "buttons", buttons: [{label: "New", form: "question", values: {title: "Draft"}}, {label: "Layout", page: "journal", arg: "layout"}]},
      {type: "pager", next: "2"}
    ]};
  }
  if (e.type === "call:journal") {
    if (e.data.permissions.indexOf("chair") < 0) return {ok: false, text: "Only the chair closes questions"};
    return {text: "Closed " + e.data.arg, goto: {page: "journal", arg: "2"}};
  }
  if (e.type === "form:question") {
    if (e.data.values.title === "Taken") return {errors: {title: "There is such a question already"}};
    return "Added";
  }
}`

func boardManifest() domain.ModuleManifest {
	m := manifest("board", nil, []string{"board.*"}, nil)
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m.Permissions = []domain.ModuleRolePermission{{Key: "read", Name: label("Read")}, {Key: "vote", Name: label("Vote")},
		{Key: "chair", Name: label("Chair")}}
	m.People = domain.ModulePeople{Read: true}
	m.Pages = []domain.ModulePage{{Name: "journal", Title: label("Journal"), Icon: "gavel", Permission: "read",
		Surfaces: []string{"admin", "cabinet", "bot"}, AdminGroup: "affairs", Card: true}}
	m.Forms = []domain.ModuleForm{{Name: "question", Title: label("New question"), Permission: "vote", Fields: []domain.ModuleSettingField{
		{Key: "title", Type: domain.SettingText, Label: label("Title"), Required: true},
		{Key: "due", Type: domain.SettingDatetime, Label: label("Due")},
		{Key: "reporter", Type: domain.SettingPerson, Label: label("Reporter"), Permission: "vote"},
		{Key: "items", Type: domain.SettingList, Label: label("Items"), Fields: []domain.ModuleSettingField{
			{Key: "text", Type: domain.SettingText, Label: label("Text"), Required: true}}},
	}}}
	return m
}

func TestModulePagesManifest(t *testing.T) {
	t.Parallel()
	m := boardManifest()
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if !m.Listens("view:journal") || !m.Listens("call:journal") || !m.Listens("form:question") || m.Listens("view:other") {
		t.Error("listens to its own pages and forms only")
	}
	bad := boardManifest()
	bad.Pages = append(bad.Pages, domain.ModulePage{Name: "journal", Title: map[string]string{"en": "J"}, Permission: "nobody",
		Surfaces: []string{"bot", "fax"}, Icon: "no-such-icon", AdminGroup: "system", Card: true})
	bad.People.Read = false
	bad.Forms[0].Fields[2].Permission = "nobody"
	var v *domain.ValidationError
	if err := bad.Validate(nil); !errors.As(err, &v) || v.Fields["pages.1.name"] != "duplicate" ||
		v.Fields["pages.1.permission"] != "unknown" || v.Fields["pages.1.surfaces"] != "invalid" ||
		v.Fields["pages.1.icon"] != "invalid" || v.Fields["pages.1.admin_group"] != "invalid" ||
		v.Fields["pages.1.card"] != "invalid" || v.Fields["forms.0.fields"] == "" {
		t.Fatalf("err = %v", err)
	}
}

func TestModulePageParent(t *testing.T) {
	t.Parallel()
	title := map[string]string{"en": "x"}
	sub := func(name, parent string) domain.ModulePage {
		return domain.ModulePage{Name: name, Title: title, Permission: "read", Surfaces: []string{"admin"}, Parent: parent}
	}
	ok := boardManifest()
	ok.Pages = append(ok.Pages, sub("question", "journal"))
	if err := ok.Validate(nil); err != nil {
		t.Fatalf("a sub-page: %v", err)
	}
	for want, pages := range map[string][]domain.ModulePage{
		"invalid": {sub("a", "a")},
		"unknown": {sub("a", "nope")},
		"nested":  {sub("a", "journal"), sub("b", "a")},
	} {
		m := boardManifest()
		m.Pages = append(m.Pages, pages...)
		var v *domain.ValidationError
		err := m.Validate(nil)
		found := false
		if errors.As(err, &v) {
			for k, code := range v.Fields {
				found = found || strings.HasSuffix(k, ".parent") && code == want
			}
		}
		if !found {
			t.Errorf("%s: err = %v", want, err)
		}
	}
}

func TestModuleSettingsNewTypes(t *testing.T) {
	t.Parallel()
	label := map[string]string{"en": "x"}
	one := 1.0
	s := domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
		{Key: "at", Type: domain.SettingDatetime, Label: label},
		{Key: "who", Type: domain.SettingPerson, Label: label, Permission: "vote"},
		{Key: "rows", Type: domain.SettingList, Label: label, Max: &one, Fields: []domain.ModuleSettingField{
			{Key: "name", Type: domain.SettingText, Label: label, Required: true}}},
	}}
	got, err := s.Normalize(json.RawMessage(`{"at":"2026-12-14T09:30","who":7,"rows":[{"name":"A"}]}`))
	if err != nil || !strings.Contains(string(got), `"rows":[{"name":"A"}]`) || !strings.Contains(string(got), `"who":7`) {
		t.Fatalf("normalized = %s, %v", got, err)
	}
	for in, field := range map[string]string{
		`{"at":"2026-12-14 09:30"}`:            "at",
		`{"who":"seven"}`:                      "who",
		`{"rows":[{"name":"A"},{"name":"B"}]}`: "rows",
		`{"rows":[{}]}`:                        "rows",
	} {
		var v *domain.ValidationError
		if _, err := s.Normalize(json.RawMessage(in)); !errors.As(err, &v) || v.Fields[field] == "" {
			t.Errorf("%s: %v", in, err)
		}
	}
}

// boardEnv installs the board module. Reader holds read; Member holds read and vote; Chair holds all three; Res is a
// resident without a role.
func boardEnv(t *testing.T) (e *env, rt *domain.ModuleRuntime, reader, member, chair, res domain.User) {
	t.Helper()
	e, rt = moduleEnv(t)
	p := func(k string) domain.Permission { return domain.ModulePermission("board", k) }
	install(t, rt, boardManifest(), boardSource)
	e.mkRole("readers", p("read"))
	e.mkRole("members", p("read"), p("vote"))
	e.mkRole("chairs", p("read"), p("vote"), p("chair"))
	reader = e.mkUser("+380500000901", holding("readers"))
	member = e.mkUser("+380500000902", holding("members"))
	chair = e.mkUser("+380500000903", holding("chairs"))
	res = e.mkResident("+380500000904", e.apt(e.house, 1))
	return e, rt, e.get(reader.ID), e.get(member.ID), e.get(chair.ID), e.get(res.ID)
}

func TestModulePageByPermission(t *testing.T) {
	t.Parallel()
	e, rt, reader, member, chair, res := boardEnv(t)

	views, err := rt.PagesFor(ctx, reader.ID)
	if err != nil || len(views) != 1 || views[0].Name != "journal" || views[0].AdminGroup != "affairs" || !views[0].Card {
		t.Fatalf("reader's pages = %+v, %v", views, err)
	}
	if views, _ := rt.PagesFor(ctx, res.ID); len(views) != 0 {
		t.Errorf("a resident without the role sees %+v", views)
	}
	if _, err := rt.OpenPage(ctx, "board", "journal", "", res.ID, domain.PageSurfaceCabinet, "en"); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("resident opens: %v", err)
	}
	if _, err := rt.OpenPage(ctx, "board", "nope", "", reader.ID, domain.PageSurfaceCabinet, "en"); !errors.Is(err, domain.ErrActionUnavailable) {
		t.Errorf("no such page: %v", err)
	}

	c, err := rt.OpenPage(ctx, "board", "journal", "1", reader.ID, domain.PageSurfaceCabinet, "en")
	if err != nil || c.Title != "Journal" || len(c.Blocks) != 4 || c.Blocks[1].Rows[0].Buttons[0].Call != "close" {
		t.Fatalf("page = %+v, %v\n%s", c, err, logs(t, rt, "board"))
	}
	// people.with_permission lists the holders of vote: member and chair, not the reader nor Administrators.
	if got := string(c.Blocks[0].Items[0].Value); got != "2" {
		t.Errorf("members on the page = %s", got)
	}
	if f := eventFields(t, e, "board", "view:journal"); f["permissions"] != `["read"]` || f["surface"] != `"cabinet"` ||
		f["arg"] != `"1"` || f["page"] != `"journal"` {
		t.Errorf("view event = %v", f)
	}

	// A module failing or answering outside the catalog is a failure, not a broken page.
	var failed *domain.PageFailedError
	if _, err := rt.OpenPage(ctx, "board", "journal", "broken", reader.ID, domain.PageSurfaceCabinet, "en"); !errors.As(err, &failed) || failed.Code != "failed" {
		t.Errorf("broken = %v", err)
	}
	if _, err := rt.OpenPage(ctx, "board", "journal", "html", reader.ID, domain.PageSurfaceCabinet, "en"); !errors.As(err, &failed) {
		t.Errorf("an unknown block = %v", err)
	}
	if l := logs(t, rt, "board"); !strings.Contains(l, "journal offline") || !strings.Contains(l, "unknown block") {
		t.Errorf("log:\n%s", l)
	}

	// A call: the core checks the page's permission, the module checks the finer one from permissions.
	rep, err := rt.CallPage(ctx, "board", "journal", "close", "1", member.ID, domain.PageSurfaceCabinet, "en")
	if err != nil || rep.OK || rep.Text != "Only the chair closes questions" {
		t.Errorf("member closes = %+v, %v", rep, err)
	}
	rep, err = rt.CallPage(ctx, "board", "journal", "close", "1", chair.ID, domain.PageSurfaceBot, "en")
	if err != nil || !rep.OK || rep.Text != "Closed 1" || rep.Goto == nil || rep.Goto.Arg != "2" {
		t.Errorf("chair closes = %+v, %v", rep, err)
	}
	if _, err := rt.CallPage(ctx, "board", "journal", "close", "1", res.ID, domain.PageSurfaceCabinet, "en"); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("resident calls: %v", err)
	}
	calls, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleCall}, Limit: 10})
	if len(calls) < 2 {
		t.Errorf("call audit = %+v", calls)
	}
}

func TestModuleFormSubmit(t *testing.T) {
	t.Parallel()
	e, rt, reader, member, chair, _ := boardEnv(t)

	// The form needs vote: the reader may open the page but not the form.
	if _, _, err := rt.FormFor(ctx, "board", "question", reader.ID, nil); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("reader opens the form: %v", err)
	}
	view, prefill, err := rt.FormFor(ctx, "board", "question", member.ID, json.RawMessage(`{"title":"Draft"}`))
	if err != nil || string(prefill) != `{"title":"Draft"}` {
		t.Fatalf("form = %+v, %s, %v", view, prefill, err)
	}
	ids := []int64{}
	for _, p := range view.People["vote"] {
		ids = append(ids, p.ID)
	}
	slices.Sort(ids)
	if want := []int64{member.ID, chair.ID}; !slices.Equal(ids, want) {
		t.Errorf("people = %v, want %v", ids, want)
	}

	// Invalid values come back as errors without running the module.
	rep, err := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"reporter":`+itoa(reader.ID)+`}`), member.ID, domain.PageSurfaceCabinet, "en")
	if err != nil || rep.OK || rep.Errors["title"] != "required" {
		t.Errorf("no title = %+v, %v", rep, err)
	}
	rep, _ = rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Roof","reporter":`+itoa(reader.ID)+`}`), member.ID, domain.PageSurfaceCabinet, "en")
	if rep.OK || rep.Errors["reporter"] != "not_a_holder" {
		t.Errorf("a reporter without vote = %+v", rep)
	}
	if _, err := e.r.InstalledModules.KVGet(ctx, "board", "form:question", e.clock.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the module ran on invalid values: %v", err)
	}

	// The module's own errors and answers.
	rep, _ = rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Taken"}`), member.ID, domain.PageSurfaceCabinet, "en")
	if rep.OK || rep.Errors["title"] != "There is such a question already" {
		t.Errorf("taken = %+v", rep)
	}
	rep, err = rt.SubmitForm(ctx, "board", "question", "7",
		json.RawMessage(`{"title":"Roof","due":"2026-12-20T18:00","reporter":`+itoa(chair.ID)+`,"items":[{"text":"Quotes"}]}`),
		member.ID, domain.PageSurfaceBot, "en")
	if err != nil || !rep.OK || rep.Text != "Added" {
		t.Fatalf("submit = %+v, %v\n%s", rep, err, logs(t, rt, "board"))
	}
	f := eventFields(t, e, "board", "form:question")
	if !strings.Contains(f["values"], `"items":[{"text":"Quotes"}]`) || !strings.Contains(f["values"], `"reporter":`+itoa(chair.ID)) ||
		f["arg"] != `"7"` || f["surface"] != `"bot"` || f["permissions"] != `["read","vote"]` {
		t.Errorf("form event = %v", f)
	}
	forms, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleForm}, Limit: 10})
	if len(forms) != 2 {
		t.Errorf("form audit = %d entries", len(forms))
	}
}

// Turning a module with bot pages or actions on or off, and switching its actions off, refreshes everyone's bot
// menu (#425).
func TestMenusQueuedWhenModuleSwitched(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	p := e.mkUser("+380500000911")
	e.link(p, "911")
	install(t, rt, boardManifest(), boardSource)
	want := map[int64]string{p.ID: "911"}
	if got := e.queued(); !maps.Equal(got, want) {
		t.Errorf("installing bot pages queued %v", got)
	}
	e.clearQueue()
	if _, err := rt.SetEnabled(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); !maps.Equal(got, want) {
		t.Errorf("turning off queued %v", got)
	}
	e.clearQueue()
	if _, err := rt.SetEnabled(ctx, "board", true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); !maps.Equal(got, want) {
		t.Errorf("turning on queued %v", got)
	}

	e.clearQueue()
	install(t, rt, gateManifest(), gateSource)
	e.clearQueue()
	if _, err := rt.SetActionsOff(ctx, "gates", []string{"open"}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); !maps.Equal(got, want) {
		t.Errorf("switching actions off queued %v", got)
	}
}

// An admins-only item with readers reaches, outside the panel, only the holders of that module permission.
func TestDataReaders(t *testing.T) {
	t.Parallel()
	e, _, reader, _, _, res := boardEnv(t)
	vis, readers := domain.VisAdmins, domain.ModulePermission("board", "read")
	if _, err := e.data.Create(ctx, domain.DataInput{Key: "minutes.journal", Kind: domain.DataTable, Visibility: &vis, Readers: &readers}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	has := func(u domain.User) bool {
		t.Helper()
		views, err := e.data.ForUser(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(views, func(v domain.DataView) bool { return v.Item.Key == "minutes.journal" })
	}
	if !has(reader) || has(res) {
		t.Errorf("reader sees %v, resident sees %v", has(reader), has(res))
	}
	wide := domain.VisResidents
	var v *domain.ValidationError
	if _, err := e.data.Patch(ctx, "minutes.journal", domain.DataInput{Visibility: &wide}, domain.Actor{}); !errors.As(err, &v) || v.Fields["readers"] != "readers_need_admins" {
		t.Errorf("readers on a residents item: %v", err)
	}
	bad := domain.Permission("people.view")
	if _, err := e.data.Patch(ctx, "minutes.journal", domain.DataInput{Readers: &bad}, domain.Actor{}); !errors.As(err, &v) || v.Fields["readers"] != "invalid" {
		t.Errorf("a core permission as readers: %v", err)
	}
	none := domain.Permission("")
	if _, err := e.data.Patch(ctx, "minutes.journal", domain.DataInput{Readers: &none}, domain.Actor{}); err != nil || has(reader) {
		t.Errorf("readers removed: %v, reader still sees %v", err, has(reader))
	}
}
