package domain_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

type libEnv struct {
	*env
	svc      *domain.DocumentLibrary
	data     *domain.DataService
	a        domain.Actor
	resident domain.User
}

func newLibEnv(t *testing.T) *libEnv {
	t.Helper()
	e := newEnv(t)
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now}
	data := &domain.DataService{R: e.r, Now: e.clock.Now, Modules: mods}
	l := &libEnv{env: e, data: data}
	l.svc = &domain.DocumentLibrary{R: e.r, Now: e.clock.Now, Modules: mods, Data: data, PublicURL: "https://example.org/",
		Files: &domain.FileService{R: e.r, Now: e.clock.Now, Store: docstore.New(t.TempDir()), Secret: []byte("test-secret")}}
	if l.svc.Def().DefaultEnabled {
		t.Fatal("a built-in module is off by default")
	}
	mods.Defs = []domain.ModuleDef{on(l.svc.Def())}
	e.must(mods.EnsureAll(ctx))
	l.resident = e.mkResident("+380500000001", e.apt(e.house, 1))
	l.a = actor(l.resident)
	return l
}

func (l *libEnv) file(name string) int64 {
	l.t.Helper()
	f, err := l.svc.UploadFile(ctx, domain.UploadFile{Name: name, Data: append(slices.Clone(pdfBytes), name...)}, l.a)
	l.must(err)
	return f.ID
}

func (l *libEnv) save(id int64, in domain.DocumentInput) domain.CommunityDocument {
	l.t.Helper()
	d, err := l.svc.Save(ctx, id, in, l.a)
	l.must(err)
	l.clock.Advance(time.Minute)
	return d
}

func (l *libEnv) titles(key string) string {
	l.t.Helper()
	v, err := l.data.Get(ctx, key)
	l.must(err)
	var out []string
	for _, r := range v.Rows {
		out = append(out, strings.Trim(string(r.Cells["section"]), `"`)+"/"+strings.Trim(string(r.Cells["title"]), `"`))
	}
	return strings.Join(out, " ")
}

func office(t *testing.T, contentType string, more ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("[Content_Types].xml")
	_, _ = io.WriteString(w, `<Types><Override PartName="/x.xml" ContentType="`+contentType+`"/></Types>`)
	for _, n := range more {
		_, _ = z.Create(n)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLibraryFileTypes(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	const word, excel = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	big := make([]byte, domain.MaxStoredFile+1)
	copy(big, pdfBytes)
	for _, c := range []struct {
		name       string
		data       []byte
		kind, fail string
	}{
		{"pdf", pdfBytes, "pdf", ""},
		{"over 10 MB", big[:domain.MaxDocumentSize+1], "pdf", ""},
		{"25 MB", big[:domain.MaxStoredFile], "pdf", ""},
		{"over 25 MB", big, "", "size"},
		{"docx", office(t, word), "word", ""},
		{"xlsx", office(t, excel), "excel", ""},
		{"macros inside", office(t, word, "word/vbaProject.bin"), "", "macros"},
		{"docm", office(t, "application/vnd.ms-word.document.macroEnabled.main+xml"), "", "macros"},
		{"xlsm", office(t, "application/vnd.ms-excel.sheet.macroEnabled.main+xml"), "", "macros"},
		{"another zip", office(t, "text/plain"), "", "type"},
		{"old .doc", []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1 old word"), "", "type"},
		{"html", []byte("<html><script>1</script>"), "", "type"},
		{"empty", nil, "", "required"},
	} {
		f, err := l.svc.UploadFile(ctx, domain.UploadFile{Name: "../a/x.bin", Data: c.data}, l.a)
		if c.fail != "" {
			if !field(err, "file", c.fail) {
				t.Errorf("%s: %v, want %s", c.name, err, c.fail)
			}
			continue
		}
		if err != nil || f.Kind() != c.kind || f.FileName != "x.bin" {
			t.Errorf("%s = %q %q, %v", c.name, f.Kind(), f.FileName, err)
			continue
		}
		if _, data, err := l.svc.Files.Read(ctx, f.ID); err != nil || len(data) != len(c.data) {
			t.Errorf("%s read back = %d bytes, %v", c.name, len(data), err)
		}
	}
	// No other feature takes Word files or files over 10 MB.
	if _, err := l.svc.Files.Upload(ctx, "module:x", l.resident.ID, domain.UploadFile{Name: "a.docx", Data: office(t, word)}, nil, domain.FileUsage{}); !field(err, "file", "type") {
		t.Errorf("a module's form took a Word file: %v", err)
	}
}

func TestLibraryVisibility(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	charter := l.save(0, domain.DocumentInput{Title: ptr("Charter"), Section: ptr("Founding"), Date: ptr("2024-03-12"), Visibility: ptr(domain.VisPublic), FileID: l.file("c.pdf")})
	plan := l.save(0, domain.DocumentInput{Title: ptr("Estimate"), Section: ptr("Money"), FileID: l.file("e.pdf")})
	deal := l.save(0, domain.DocumentInput{Title: ptr("Contract"), Section: ptr("money"), Visibility: ptr(domain.VisAdmins), URL: "https://example.com/x"})
	if plan.Visibility != domain.VisResidents {
		t.Fatalf("a new document is for %s, want residents", plan.Visibility)
	}
	if derefTest(plan.SectionID) != derefTest(deal.SectionID) {
		t.Fatal("the same section in another case became a second one")
	}
	if a, b := l.titles(domain.DocumentsListKey), l.titles(domain.DocumentsResidentsKey); a != "Founding/Charter" || b != "Money/Estimate" {
		t.Fatalf("lists = %q, %q", a, b)
	}
	manager := l.resident
	manager.Roles, manager.Perms = []domain.RoleRef{{Key: "x"}}, domain.PermSet{domain.PermDocumentsManage: true}
	stranger := domain.User{ID: 99, Status: domain.StatusActive}
	for _, c := range []struct {
		who   string
		user  *domain.User
		want  [3]error // charter, plan, deal
		shelf int
	}{
		{"guest", nil, [3]error{nil, domain.ErrNeedsLogin, domain.ErrNeedsLogin}, 1},
		{"not a resident", &stranger, [3]error{nil, domain.ErrResidentsOnly, domain.ErrNotFound}, 1},
		{"resident", &l.resident, [3]error{nil, nil, domain.ErrNotFound}, 2},
		{"manager", &manager, [3]error{}, 2},
	} {
		for i, d := range []domain.CommunityDocument{charter, plan, deal} {
			if _, _, err := l.svc.Open(ctx, d.Code, domain.Viewer{User: c.user}); !errors.Is(err, c.want[i]) || (c.want[i] == nil && err != nil) {
				t.Errorf("%s opens %s: %v, want %v", c.who, d.Title, err, c.want[i])
			}
		}
		s, err := l.svc.Shelf(ctx, domain.Viewer{User: c.user})
		l.must(err)
		if len(s.Groups) != c.shelf || s.SignIn != (c.user == nil) {
			t.Errorf("%s's shelf = %+v", c.who, s)
		}
	}
	// Narrowing closes the same link at once.
	l.save(charter.ID, domain.DocumentInput{Visibility: ptr(domain.VisAdmins)})
	if _, _, err := l.svc.Open(ctx, charter.Code, domain.Viewer{}); !errors.Is(err, domain.ErrNeedsLogin) {
		t.Fatalf("a narrowed document opens for a guest: %v", err)
	}
	if got := l.titles(domain.DocumentsListKey); got != "" {
		t.Fatalf("public list = %q", got)
	}
	if _, err := l.svc.Modules.SetEnabled(ctx, domain.DocumentsCode, false, l.a); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.svc.Open(ctx, plan.Code, domain.Viewer{User: &manager}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("while the module is off: %v", err)
	}
}

func derefTest(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func TestLibraryEditions(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	first := l.file("one.pdf")
	d := l.save(0, domain.DocumentInput{Title: ptr("Rules"), FileID: first})
	if _, err := l.svc.Save(ctx, 0, domain.DocumentInput{Title: ptr("Twice"), FileID: first}, l.a); !field(err, "file", "not_found") {
		t.Fatalf("a file taken twice: %v", err)
	}
	n := l.save(d.ID, domain.DocumentInput{FileID: l.file("two.pdf")})
	cur, _ := n.Current()
	if n.Code != d.Code || cur.File.FileName != "two.pdf" || len(n.Editions) != 2 {
		t.Fatalf("replaced = %+v", n)
	}
	if err := l.svc.DeleteEdition(ctx, d.ID, cur.ID, l.a); !field(err, "edition", "current") {
		t.Fatalf("the current edition deleted: %v", err)
	}
	l.must(l.svc.DeleteEdition(ctx, d.ID, n.Editions[1].ID, l.a))
	if _, _, err := l.svc.Files.Read(ctx, first); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the deleted edition's file: %v", err)
	}
	// Unused uploads go after a day; a document's files stay.
	loose := l.file("loose.pdf")
	l.clock.Advance(25 * time.Hour)
	if n, err := l.svc.Files.CleanUploads(ctx); err != nil || n != 1 {
		t.Fatalf("cleaned %d, %v", n, err)
	}
	if _, err := l.svc.Files.Live(ctx, domain.FileOwnerDocuments, loose); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("an unused upload stayed")
	}
	l.must(l.svc.Delete(ctx, d.ID, l.a))
	if _, _, err := l.svc.Open(ctx, d.Code, domain.Viewer{User: &l.resident}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a deleted document opens: %v", err)
	}
	if _, _, err := l.svc.Files.Read(ctx, cur.File.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a deleted document's file: %v", err)
	}
	log, _, err := l.r.Audit.List(ctx, domain.AuditFilter{ActionPrefixes: []string{domain.ActLibraryDeleted}, Limit: 5})
	if err != nil || len(log) != 1 || log[0].Details["title"] != "Rules" || log[0].TargetName[""] != "Rules" {
		t.Fatalf("log = %+v, %v", log, err)
	}
}

func TestLibraryInput(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	for name, c := range map[string]struct {
		in            domain.DocumentInput
		field, reason string
	}{
		"no title":   {domain.DocumentInput{URL: "https://a.b"}, "title", "required"},
		"nothing":    {domain.DocumentInput{Title: ptr("x")}, "file", "required"},
		"both":       {domain.DocumentInput{Title: ptr("x"), URL: "https://a.b", FileID: 1}, "file", "file_or_url"},
		"script":     {domain.DocumentInput{Title: ptr("x"), URL: "javascript:alert(1)"}, "url", "invalid"},
		"credential": {domain.DocumentInput{Title: ptr("x"), URL: "https://bank@evil.example"}, "url", "invalid"},
		"date":       {domain.DocumentInput{Title: ptr("x"), URL: "https://a.b", Date: ptr("2026-02-30")}, "date", "invalid"},
		"visibility": {domain.DocumentInput{Title: ptr("x"), URL: "https://a.b", Visibility: ptr(domain.Visibility("all"))}, "visibility", "invalid"},
	} {
		if _, err := l.svc.Save(ctx, 0, c.in, l.a); !field(err, c.field, c.reason) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLibrarySections(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	for _, s := range []string{"A", "B"} {
		l.save(0, domain.DocumentInput{Title: ptr("in " + s), Section: ptr(s), URL: "https://a.b"})
	}
	secs, _, err := l.svc.All(ctx)
	l.must(err)
	if _, err := l.svc.SaveSections(ctx, []domain.DocumentSection{secs[0], {Name: " a "}}, l.a); !field(err, "sections.1", "taken") {
		t.Fatalf("two sections with one name: %v", err)
	}
	// B goes first under a new name, A is removed: its document stays, last.
	out, err := l.svc.SaveSections(ctx, []domain.DocumentSection{{ID: secs[1].ID, Name: "Bee"}, {Name: "C"}}, l.a)
	if err != nil || len(out) != 2 || out[1].ID == 0 {
		t.Fatalf("saved = %+v, %v", out, err)
	}
	if got := l.titles(domain.DocumentsResidentsKey); got != "Bee/in B /in A" {
		t.Fatalf("list = %q", got)
	}
}

// An agent never shows everyone something new by itself: neither a document nor another file of a public one.
func TestLibraryByAgent(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	kinds := domain.DocumentProposalKinds(l.svc, nil)
	apply := func(p *domain.DocumentPublishPayload) error {
		t.Helper()
		raw := json.RawMessage(mustJSON(t, p))
		if _, _, err := kinds[domain.ProposalDocumentPublish].Check(ctx, raw, "en"); err != nil {
			return err
		}
		_, err := kinds[domain.ProposalDocumentPublish].Apply(ctx, raw, l.a)
		l.clock.Advance(time.Minute)
		return err
	}
	guest := func(d domain.CommunityDocument) string {
		_, e, err := l.svc.Open(ctx, d.Code, domain.Viewer{})
		if err != nil {
			return ""
		}
		return e.File.FileName
	}
	d, ask, err := l.svc.SaveByAgent(ctx, 0, domain.DocumentInput{Title: ptr("Plan"), FileID: l.file("a.pdf")}, l.a)
	if err != nil || ask != nil || d.Visibility != domain.VisResidents {
		t.Fatalf("for residents = %+v, %v, %v", d, ask, err)
	}
	if _, ask, err = l.svc.SaveByAgent(ctx, d.ID, domain.DocumentInput{Visibility: ptr(domain.VisPublic), Title: ptr("The plan")}, l.a); err != nil || ask == nil || guest(d) != "" {
		t.Fatalf("opening to everyone = %v, %v, guest gets %q", ask, err, guest(d))
	}
	l.must(apply(ask))
	if guest(d) != "a.pdf" {
		t.Fatal("applied, but a guest cannot open it")
	}
	// Another file of a public document waits; the present one stays.
	n, ask, err := l.svc.SaveByAgent(ctx, d.ID, domain.DocumentInput{FileID: l.file("b.pdf")}, l.a)
	if err != nil || ask == nil || guest(d) != "a.pdf" || len(n.Editions) != 2 || n.Editions[0].PublishedAt != nil {
		t.Fatalf("replaced = %+v, %v, %v", n, ask, err)
	}
	l.must(apply(ask))
	if guest(d) != "b.pdf" {
		t.Fatalf("after applying a guest gets %q", guest(d))
	}
	// A new document for everyone is the admins' until then; a file put in since makes the proposal stale.
	d, ask, err = l.svc.SaveByAgent(ctx, 0, domain.DocumentInput{Title: ptr("New"), Visibility: ptr(domain.VisPublic), FileID: l.file("c.pdf")}, l.a)
	if err != nil || ask == nil || d.Visibility != domain.VisAdmins {
		t.Fatalf("new for everyone = %+v, %v, %v", d, ask, err)
	}
	l.clock.Advance(time.Minute)
	l.save(d.ID, domain.DocumentInput{FileID: l.file("d.pdf")})
	if err := apply(ask); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a stale proposal: %v", err)
	}
}

func TestLibraryUploadLink(t *testing.T) {
	t.Parallel()
	l := newLibEnv(t)
	send := func(token string, data []byte) error {
		_, err := l.svc.UploadByLink(ctx, token, domain.UploadFile{Name: "x.pdf", Data: data}, "")
		return err
	}
	token, _, err := l.svc.UploadLink(ctx, l.a)
	l.must(err)
	if err := send(token, pdfBytes); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a link of someone who may not manage documents: %v", err)
	}
	admin := l.mkUser("+380500000009", admin)
	l.a = actor(admin)
	token, _, err = l.svc.UploadLink(ctx, l.a)
	l.must(err)
	if err := send(token, []byte("text")); !field(err, "file", "type") {
		t.Fatalf("a text file: %v", err)
	}
	l.must(send(token, pdfBytes))
	if err := send(token, pdfBytes); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a link used twice: %v", err)
	}
	token, _, err = l.svc.UploadLink(ctx, l.a)
	l.must(err)
	l.clock.Advance(domain.DocumentUploadTTL)
	if l.svc.UploadLinkOpen(token) || !errors.Is(send(token, pdfBytes), domain.ErrNotFound) {
		t.Fatal("an old link works")
	}
}
