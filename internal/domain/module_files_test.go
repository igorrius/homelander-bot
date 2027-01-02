package domain_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

var (
	samplePDF = []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n")
	samplePNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")
)

// filesSource keeps a question's files, shows them on its page and sends them to a board member.
const filesSource = `
export function on_event(e) {
  if (e.type === "form:question") {
    homelander.kv.set("q", e.data.values);
    return "Added";
  }
  if (e.type === "view:journal") {
    const q = homelander.kv.get("q") || {docs: []};
    const blocks = [{type: "files", title: "Invoice", items: q.docs.map((id) => ({file: id}))}];
    if (q.docs.length) blocks.push({type: "image", image: {file: q.docs[0]}});
    return {title: "Journal", blocks};
  }
  if (e.type === "bus:board.remind") {
    const q = homelander.kv.get("q");
    const one = (k, f) => { try { homelander.kv.set(k, f()); } catch (err) { homelander.kv.set(k, err.code); } };
    one("dm", () => homelander.msg.dm(e.data.payload.member, "Vote on the invoice", {files: q.docs, buttons: [[{text: "Yes", data: "y"}]]}));
    one("info", () => homelander.files.get(q.docs[0]));
    one("list", () => homelander.files.list());
    one("foreign", () => homelander.msg.dm(e.data.payload.member, "x", {files: [999999]}));
  }
  if (e.type === "bus:board.drop") {
    homelander.kv.set("dropped", homelander.files.delete(e.data.payload.file));
  }
}`

func filesManifest() domain.ModuleManifest {
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m := manifest("board", []string{"bus:board.remind", "bus:board.drop", "button"}, []string{"board.*"}, nil)
	m.Permissions = []domain.ModuleRolePermission{{Key: "vote", Name: label("Vote")}}
	m.People = domain.ModulePeople{Read: true}
	m.Messages.Private = true
	two := 2.0
	m.Pages = []domain.ModulePage{{Name: "journal", Title: label("Journal"), Permission: "vote", Surfaces: []string{"cabinet", "bot"}}}
	m.Forms = []domain.ModuleForm{{Name: "question", Title: label("Question"), Permission: "vote", Fields: []domain.ModuleSettingField{
		{Key: "title", Type: domain.SettingText, Label: label("Title"), Required: true},
		{Key: "docs", Type: domain.SettingFiles, Label: label("Invoice"), Max: &two, Accept: []string{domain.FileKindPDF, domain.FileKindImage}},
		{Key: "scan", Type: domain.SettingFiles, Label: label("Scan"), Accept: []string{domain.FileKindPDF}},
	}}}
	return m
}

func TestModuleFormFiles(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	store := docstore.New(t.TempDir())
	rt.Files = &domain.FileService{R: e.r, Now: e.clock.Now, Store: store, Secret: []byte("test-secret")}
	install(t, rt, filesManifest(), filesSource)
	if _, err := rt.SetShadow(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.mkRole("members", domain.ModulePermission("board", "vote"))
	member := e.get(e.mkUser("+380500000951", holding("members")).ID)
	e.link(member, "951")
	other := e.get(e.mkUser("+380500000952", holding("members")).ID)
	res := e.get(e.mkResident("+380500000953", e.apt(e.house, 2)).ID)

	up := func(u domain.User, field, name string, data []byte) (domain.FileRef, error) {
		t.Helper()
		return rt.UploadFormFile(ctx, "board", "question", field, u.ID, domain.UploadFile{Name: name, Data: data})
	}
	// Who may not open the form may not upload; a field that is not a files field, or a kind it does not take, is refused.
	if _, err := up(res, "docs", "a.pdf", samplePDF); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("a resident uploads: %v", err)
	}
	var verr *domain.ValidationError
	if _, err := up(member, "title", "a.pdf", samplePDF); !errors.As(err, &verr) || verr.Fields["field"] != "invalid" {
		t.Errorf("into a text field: %v", err)
	}
	if _, err := up(member, "scan", "a.png", samplePNG); !errors.As(err, &verr) || verr.Fields["file"] != "type" {
		t.Errorf("a photo into a PDF field: %v", err)
	}
	inv, err := up(member, "docs", "invoice.pdf", samplePDF)
	if err != nil || inv.Kind != domain.FileKindPDF || inv.Name != "invoice.pdf" || !strings.HasPrefix(inv.URL, "/api/v1/files/") {
		t.Fatalf("upload = %+v, %v", inv, err)
	}
	photo, err := up(member, "docs", "roof.png", samplePNG)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(xs ...int64) string {
		b, _ := json.Marshal(xs)
		return string(b)
	}

	// Someone else's upload, a file that is not the module's, too many files: errors, the module does not run.
	for _, c := range []struct {
		by     domain.User
		values string
		want   string
	}{
		{other, `{"title":"Roof","docs":` + ids(inv.ID) + `}`, "file_not_found"},
		{member, `{"title":"Roof","docs":[999999]}`, "file_not_found"},
		{member, `{"title":"Roof","docs":` + ids(inv.ID, photo.ID, 77) + `}`, "too_many"},
		{member, `{"title":"Roof","scan":` + ids(photo.ID) + `}`, "type"},
	} {
		rep, err := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(c.values), c.by.ID, domain.PageSurfaceCabinet, "en")
		key := "docs"
		if strings.Contains(c.values, "scan") {
			key = "scan"
		}
		if err != nil || rep.OK || rep.Errors[key] != c.want {
			t.Errorf("%s = %+v, %v", c.values, rep, err)
		}
	}
	if _, err := e.r.InstalledModules.KVGet(ctx, "board", "q", e.clock.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the module ran on refused files: %v", err)
	}

	rep, err := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Roof","docs":`+ids(inv.ID, photo.ID)+`}`),
		member.ID, domain.PageSurfaceBot, "en")
	if err != nil || !rep.OK {
		t.Fatalf("submit = %+v, %v\n%s", rep, err, logs(t, rt, "board"))
	}
	if got := kv(t, e, "board", "q"); !strings.Contains(got, `"docs":`+ids(inv.ID, photo.ID)) {
		t.Errorf("the module got %s", got)
	}
	for _, id := range []int64{inv.ID, photo.ID} {
		if f, err := e.r.Files.File(ctx, id); err != nil || f.AttachedAt == nil || f.Owner != "module:board" {
			t.Errorf("file %d = %+v, %v", id, f, err)
		}
	}

	// A form prefilled with the module's files shows them; another member may send them again (they are the module's).
	view, prefill, err := rt.FormFor(ctx, "board", "question", other.ID, json.RawMessage(`{"docs":`+ids(inv.ID)+`}`))
	if err != nil || view.Files[strconv.FormatInt(inv.ID, 10)].Name != "invoice.pdf" || !strings.Contains(string(prefill), ids(inv.ID)) {
		t.Errorf("prefilled form = %+v, %s, %v", view.Files, prefill, err)
	}
	if rep, _ := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Again","docs":`+ids(inv.ID)+`}`),
		other.ID, domain.PageSurfaceCabinet, "en"); !rep.OK {
		t.Errorf("the module's own file again = %+v", rep)
	}
	if _, err := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Roof","docs":`+ids(inv.ID, photo.ID)+`}`),
		member.ID, domain.PageSurfaceCabinet, "en"); err != nil {
		t.Fatal(err)
	}

	// The page shows the files with links signed for the viewer; a photo as a picture.
	c, err := rt.OpenPage(ctx, "board", "journal", "", other.ID, domain.PageSurfaceCabinet, "en")
	if err != nil || len(c.Blocks) != 2 || len(c.Blocks[0].Items) != 2 {
		t.Fatalf("page = %+v, %v\n%s", c, err, logs(t, rt, "board"))
	}
	fi := c.Blocks[0].Items[0].FileInfo
	if fi == nil || fi.Name != "invoice.pdf" || fi.URL == "" {
		t.Fatalf("files block = %+v", c.Blocks[0].Items[0])
	}
	if c.Blocks[1].Image == nil || c.Blocks[1].Image.Src != "" {
		t.Errorf("a PDF is no picture: %+v", c.Blocks[1].Image)
	}
	u, _ := url.Parse(fi.URL)
	q := u.Query()
	if q.Get("v") != strconv.FormatInt(other.ID, 10) {
		t.Errorf("link not signed for the viewer: %s", fi.URL)
	}
	f, body, err := rt.Files.OpenSigned(ctx, inv.ID, q.Get("v"), q.Get("exp"), q.Get("sig"), false)
	if err != nil {
		t.Fatalf("open = %v", err)
	}
	data, _ := io.ReadAll(body)
	_ = body.Close()
	if f.FileName != "invoice.pdf" || string(data) != string(samplePDF) {
		t.Errorf("opened %+v: %q", f, data)
	}
	if n := e.auditCount(domain.ActFileViewed); n != 1 {
		t.Errorf("views journaled = %d", n)
	}
	if _, _, err := rt.Files.OpenSigned(ctx, inv.ID, strconv.FormatInt(member.ID, 10), q.Get("exp"), q.Get("sig"), false); err == nil {
		t.Error("a link opened for another viewer")
	}
	if _, _, err := rt.Files.OpenSigned(ctx, photo.ID, q.Get("v"), q.Get("exp"), q.Get("sig"), false); err == nil {
		t.Error("a link opened another file")
	}

	// A message with files: two files go first, the text with the buttons after them.
	rt.OnCoreEvent(ctx, "board.remind", map[string]any{"member": member.ID})
	drain(t, rt)
	if got := kv(t, e, "board", "dm"); !strings.Contains(got, `"queued":true`) {
		t.Fatalf("dm = %s\n%s", got, logs(t, rt, "board"))
	}
	if got := kv(t, e, "board", "info"); !strings.Contains(got, `"name":"invoice.pdf"`) || !strings.Contains(got, `"kind":"pdf"`) {
		t.Errorf("files.get = %s", got)
	}
	if got := kv(t, e, "board", "list"); !strings.Contains(got, `"total":2`) {
		t.Errorf("files.list = %s", got)
	}
	if got := kv(t, e, "board", "foreign"); got != `"not_found"` {
		t.Errorf("a file of no one = %s", got)
	}
	items := outbox(t, e, domain.ModuleOrigin("board"))
	if len(items) != 3 || items[0].Msg.StoredFileID != inv.ID || items[1].Msg.StoredFileID != photo.ID ||
		items[2].Msg.StoredFileID != 0 || items[2].Msg.Text != "Vote on the invoice" || len(items[2].Msg.Keyboard) != 1 {
		t.Errorf("outbox = %+v", items)
	}

	// Deleting a file: it is gone from the page and the store, the journal keeps it.
	rt.OnCoreEvent(ctx, "board.drop", map[string]any{"file": photo.ID})
	drain(t, rt)
	if got := kv(t, e, "board", "dropped"); got != `{"deleted":true}` {
		t.Errorf("files.delete = %s", got)
	}
	if gone, _ := e.r.Files.File(ctx, photo.ID); gone.DeletedAt == nil || store.Exists(gone.StoredName) {
		t.Errorf("deleted file = %+v", gone)
	}
	if n := e.auditCount(domain.ActFileDeleted); n != 1 {
		t.Errorf("deletes journaled = %d", n)
	}

	// An upload no form took is deleted after a day.
	stray, err := up(member, "docs", "stray.pdf", samplePDF)
	if err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(25 * time.Hour)
	if n, err := rt.Files.CleanUploads(ctx); err != nil || n != 1 {
		t.Errorf("cleaned = %d, %v", n, err)
	}
	if f, _ := e.r.Files.File(ctx, stray.ID); f.DeletedAt == nil {
		t.Errorf("stray upload = %+v", f)
	}
	if f, _ := e.r.Files.File(ctx, inv.ID); f.DeletedAt != nil {
		t.Errorf("an attached file was cleaned: %+v", f)
	}
}

// One file and a short text go as one message: the file with the text as its caption and the buttons.
func TestModuleMessageOneFile(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	rt.Files = &domain.FileService{R: e.r, Now: e.clock.Now, Store: docstore.New(t.TempDir()), Secret: []byte("s")}
	install(t, rt, filesManifest(), filesSource)
	if _, err := rt.SetShadow(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.mkRole("members", domain.ModulePermission("board", "vote"))
	member := e.get(e.mkUser("+380500000961", holding("members")).ID)
	e.link(member, "961")
	inv, err := rt.UploadFormFile(ctx, "board", "question", "docs", member.ID, domain.UploadFile{Name: "invoice.pdf", Data: samplePDF})
	if err != nil {
		t.Fatal(err)
	}
	if rep, err := rt.SubmitForm(ctx, "board", "question", "", json.RawMessage(`{"title":"Roof","docs":[`+itoa(inv.ID)+`]}`),
		member.ID, domain.PageSurfaceCabinet, "en"); err != nil || !rep.OK {
		t.Fatalf("submit = %+v, %v", rep, err)
	}
	rt.OnCoreEvent(ctx, "board.remind", map[string]any{"member": member.ID})
	drain(t, rt)
	items := outbox(t, e, domain.ModuleOrigin("board"))
	if len(items) != 1 || items[0].Msg.StoredFileID != inv.ID || items[0].Msg.Text != "Vote on the invoice" || len(items[0].Msg.Keyboard) != 1 {
		t.Fatalf("outbox = %+v", items)
	}

	// The worker carries the PDF as a document.
	w := domain.NewOutboxWorker(e.r, e.clock.Now, nil, nil, nil)
	w.Files = rt.Files
	m := items[0].Msg
	if err := domain.LoadOutboxFile(ctx, w, &m); err != nil || m.Document == nil || m.Document.Name != "invoice.pdf" || m.Image != nil {
		t.Errorf("loaded = %+v, %v", m.Document, err)
	}
}

// A files field belongs to forms: a module's settings, a list's columns and a bad accept or max are refused.
func TestFilesFieldChecks(t *testing.T) {
	t.Parallel()
	label := map[string]string{"en": "Files"}
	bad := func(f domain.ModuleSettingField) domain.ModuleManifest {
		m := filesManifest()
		m.Forms[0].Fields = append(m.Forms[0].Fields, f)
		return m
	}
	eleven, half := 11.0, 1.5
	for name, m := range map[string]domain.ModuleManifest{
		"accept": bad(domain.ModuleSettingField{Key: "x", Type: domain.SettingFiles, Label: label, Accept: []string{"video"}}),
		"max":    bad(domain.ModuleSettingField{Key: "x", Type: domain.SettingFiles, Label: label, Max: &eleven}),
		"half":   bad(domain.ModuleSettingField{Key: "x", Type: domain.SettingFiles, Label: label, Max: &half}),
		"text":   bad(domain.ModuleSettingField{Key: "x", Type: domain.SettingText, Label: label, Accept: []string{"pdf"}}),
		"settings": func() domain.ModuleManifest {
			m := filesManifest()
			m.Settings.Fields = []domain.ModuleSettingField{{Key: "x", Type: domain.SettingFiles, Label: label}}
			return m
		}(),
	} {
		if err := m.Validate(nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	m := filesManifest()
	if err := m.Validate(nil); err != nil {
		t.Errorf("good manifest: %v", err)
	}
}

// sendsAtOnce sends the form's first file to the member from the form's own handler; "keep" in the title takes the
// form, anything else refuses it after sending.
const sendsAtOnce = `
export function on_event(e) {
  if (e.type === "form:question") {
    const v = e.data.values;
    homelander.msg.dm(e.data.user, "Vote on: " + v.title, {files: [v.docs[0]], buttons: [[{text: "Yes", data: "y"}]]});
    if (v.title.includes("keep")) return "Added";
    return {ok: false, errors: {title: "invalid"}};
  }
}`

func TestModuleFormHandlerSendsItsFiles(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	rt.Files = &domain.FileService{R: e.r, Now: e.clock.Now, Store: docstore.New(t.TempDir()), Secret: []byte("test-secret")}
	install(t, rt, filesManifest(), sendsAtOnce)
	if _, err := rt.SetShadow(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.mkRole("members", domain.ModulePermission("board", "vote"))
	member := e.get(e.mkUser("+380500000961", holding("members")).ID)
	e.link(member, "961")
	up := func(name string) int64 {
		t.Helper()
		f, err := rt.UploadFormFile(ctx, "board", "question", "docs", member.ID, domain.UploadFile{Name: name, Data: samplePDF})
		if err != nil {
			t.Fatal(err)
		}
		return f.ID
	}
	attached := func(id int64) bool {
		t.Helper()
		f, err := e.r.Files.File(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return f.AttachedAt != nil
	}
	submit := func(title string, ids ...int64) domain.ModulePageReply {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"title": title, "docs": ids})
		rep, err := rt.SubmitForm(ctx, "board", "question", "", b, member.ID, domain.PageSurfaceBot, "en")
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}

	// The handler sends the form's own upload at once; taking the form, both uploads become the module's files.
	a, b := up("a.pdf"), up("b.pdf")
	if rep := submit("keep roof", a, b); !rep.OK {
		t.Fatalf("submit = %+v\n%s", rep, logs(t, rt, "board"))
	}
	items := outbox(t, e, domain.ModuleOrigin("board"))
	if len(items) != 1 || items[0].Msg.StoredFileID != a || !strings.Contains(items[0].Msg.Text, "keep roof") {
		t.Fatalf("outbox = %+v\n%s", items, logs(t, rt, "board"))
	}
	if !attached(a) || !attached(b) {
		t.Error("the taken form's uploads are not the module's")
	}

	// Refusing the form after sending: the sent upload is the module's (it is in a message), the other still waits.
	c, d := up("c.pdf"), up("d.pdf")
	if rep := submit("roof", c, d); rep.OK || rep.Errors["title"] != "invalid" {
		t.Fatalf("refused submit = %+v", rep)
	}
	if items := outbox(t, e, domain.ModuleOrigin("board")); len(items) != 2 || items[1].Msg.StoredFileID != c {
		t.Fatalf("outbox = %+v", items)
	}
	if !attached(c) || attached(d) {
		t.Errorf("after a refusal: sent %v, unsent %v", attached(c), attached(d))
	}
}
