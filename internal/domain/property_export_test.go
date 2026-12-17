package domain_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// exported is an unpacked export.
type exported struct {
	files    map[string][]byte
	flags    map[string]uint16
	register [][]string
	history  [][]string
}

func readExport(t *testing.T, data []byte, lang string) exported {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	x := exported{files: map[string][]byte{}, flags: map[string]uint16{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		x.files[f.Name], x.flags[f.Name] = b, f.Flags
	}
	parse := func(name string) [][]string {
		b := x.files[name]
		if !bytes.HasPrefix(b, []byte("\ufeff")) {
			t.Fatalf("%s has no BOM", name)
		}
		r := csv.NewReader(bytes.NewReader(b[3:]))
		if lang == "uk" {
			r.Comma = ';'
		}
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return rows
	}
	x.register, x.history = parse("register.csv"), parse("history.csv")
	return x
}

func (x exported) documents() []string {
	var out []string
	for n := range x.files {
		if strings.HasPrefix(n, "documents/") {
			out = append(out, strings.TrimPrefix(n, "documents/"))
		}
	}
	slices.Sort(out)
	return out
}

// rowsWith returns the rows of a CSV table that have value in the named column.
func rowsWith(table [][]string, column, value string) [][]string {
	i := slices.Index(table[0], column)
	var out [][]string
	for _, r := range table[1:] {
		if i >= 0 && r[i] == value {
			out = append(out, r)
		}
	}
	return out
}

func col(table [][]string, row []string, column string) string { return row[slices.Index(table[0], column)] }

func (p *propEnv) export(req domain.ExportRequest) (exported, domain.ExportCounts) {
	p.t.Helper()
	return p.exportAs(req, p.a)
}

func (p *propEnv) exportAs(req domain.ExportRequest, a domain.Actor) (exported, domain.ExportCounts) {
	p.t.Helper()
	var buf bytes.Buffer
	counts, err := p.s.DownloadExport(ctx, req, a, func(string) io.Writer { return &buf })
	p.must(err)
	lang := req.Lang
	if lang != "uk" {
		lang = "en"
	}
	return readExport(p.t, buf.Bytes(), lang), counts
}

func (p *propEnv) uploadKind(premise int64, kind domain.DocumentKind, data []byte, ownerships ...int64) domain.Document {
	p.t.Helper()
	d, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: premise, Kind: kind, FileName: "scan.pdf", Data: data, OwnershipIDs: ownerships}, p.a)
	p.must(err)
	return d
}

func TestExportZipContents(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	p.upload(1, pngBytes, o.ID) // a second extract of the same ownership
	p.uploadKind(p.apt(p.house, 2), domain.DocOther, pdfBytes)
	sec := p.mkHouse("Секція А / 2", 5, 5)
	o2, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(sec, 5), NewOwner: &domain.OwnerInput{Name: ptrOf("ТОВ Приклад"),
		Kind: ptrOf(domain.OwnerOrganisation)}, Share: &domain.Share{Num: 2, Den: 5}, ValidFrom: ptrOf("2021-03-04")}, p.a)
	p.must(err)
	p.uploadKind(p.apt(sec, 5), domain.DocContract, pdfBytes, o2.ID)

	x, counts := p.export(domain.ExportRequest{Lang: "uk"})
	oid, o2id := strconv.FormatInt(o.ID, 10), strconv.FormatInt(o2.ID, 10)
	want := []string{"1-1-ownership" + oid + "-extract-2.png", "1-1-ownership" + oid + "-extract.pdf", "1-2-unlinked-other.pdf",
		"Секція_А_2-5-ownership" + o2id + "-contract.pdf"}
	if got := x.documents(); !slices.Equal(got, want) {
		t.Errorf("documents = %q, want %q", got, want)
	}
	if !bytes.Equal(x.files["documents/1-2-unlinked-other.pdf"], pdfBytes) {
		t.Error("file bytes differ")
	}
	if x.flags["documents/Секція_А_2-5-ownership"+o2id+"-contract.pdf"]&0x800 == 0 {
		t.Error("cyrillic name without the UTF-8 flag")
	}
	if counts.Documents != 4 || counts.Premises != 11 || counts.Ownerships != 2 || counts.MissingFiles != 0 {
		t.Errorf("counts = %+v", counts)
	}
	if x.register[0][0] != "Будинок" || len(x.register) != 12 { // header + 11 premises, one owner each at most
		t.Fatalf("register = %q", x.register)
	}
	r := rowsWith(x.register, "Власник", "Іван Зразковий")
	if len(r) != 1 || col(x.register, r[0], "Частка") != "1/1" || col(x.register, r[0], "Стан") != "перевірено" ||
		col(x.register, r[0], "Перевірив") != "F L" || col(x.register, r[0], "Тип") != "квартира" ||
		col(x.register, r[0], "Документи") != "1-1-ownership"+oid+"-extract.pdf, 1-1-ownership"+oid+"-extract-2.png" {
		t.Errorf("owner row = %q", r)
	}
	r = rowsWith(x.register, "Будинок", "Секція А / 2")
	if len(r) != 1 || col(x.register, r[0], "Вид власника") != "організація" || col(x.register, r[0], "Стан") != "очікує перевірки" {
		t.Errorf("organisation row = %q", r)
	}
	if r := rowsWith(x.register, "Номер", "3"); len(r) != 1 || col(x.register, r[0], "Власник") != "" {
		t.Errorf("premise without owner = %q", r)
	}
	if docs := rowsWith(x.history, "Запис", "документ"); len(docs) != 4 {
		t.Errorf("history documents = %q", docs)
	}
}

func TestExportEnglishComma(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.verified(1, "Owner Sample", domain.Share{Num: 1, Den: 2}, "2020-01-01")
	x, _ := p.export(domain.ExportRequest{Lang: "en"})
	if x.register[0][0] != "House" || len(rowsWith(x.register, "Owner", "Owner Sample")) != 1 {
		t.Errorf("register = %q", x.register[:2])
	}
	if !strings.Contains(string(x.files["register.csv"]), "House,Entrance,") || !strings.Contains(string(x.files["register.csv"]), "\r\n") {
		t.Error("english CSV is not comma separated with CRLF")
	}
}

func TestExportDateCutoff(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	old := p.verified(1, "Old Owner", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.s.UpdateOwnership(ctx, old.ID, domain.OwnershipInput{ValidTo: ptrOf("2025-06-01")}, p.a)
	p.must(err)
	p.verified(1, "New Owner", domain.Share{Num: 1, Den: 1}, "2025-06-01")

	before, _ := p.export(domain.ExportRequest{Day: "2025-05-31", Lang: "en"})
	if len(rowsWith(before.register, "Owner", "Old Owner")) != 1 || len(rowsWith(before.register, "Owner", "New Owner")) != 0 {
		t.Errorf("before the sale: %q", before.register[:3])
	}
	after, _ := p.export(domain.ExportRequest{Day: "2025-06-01", Lang: "en"})
	if len(rowsWith(after.register, "Owner", "Old Owner")) != 0 || len(rowsWith(after.register, "Owner", "New Owner")) != 1 {
		t.Errorf("on the day of the sale: %q", after.register[:3])
	}
	for _, x := range []exported{before, after} {
		old := rowsWith(x.history, "Owner", "Old Owner")
		if len(old) != 1 || col(x.history, old[0], "Valid to") != "2025-06-01" || len(rowsWith(x.history, "Owner", "New Owner")) != 1 {
			t.Errorf("history = %q", x.history)
		}
	}
	if _, err := p.s.EstimateExport(ctx, domain.ExportRequest{Day: "2025-13-01"}); !field(err, "date", "invalid") {
		t.Errorf("bad date: %v", err)
	}
}

func TestExportDeletedAndRejected(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Pending Owner", domain.Share{Num: 1, Den: 1}, "2024-01-01")
	d := p.upload(1, pdfBytes, o.ID)
	p.must(p.s.DeleteDocument(ctx, d.ID, "a passport by mistake", p.a))
	mistake := p.own(2, "Typo Owner", domain.Share{Num: 1, Den: 3}, "2024-01-01")
	p.must(p.s.DeleteOwnership(ctx, mistake.ID, "entered twice", p.a))
	rej := p.own(3, "Rejected Owner", domain.Share{Num: 1, Den: 1}, "2024-01-01")
	_, err := p.s.RejectOwnership(ctx, rej.ID, "the extract is for another flat", p.a)
	p.must(err)

	x, counts := p.export(domain.ExportRequest{Lang: "en"})
	if len(x.documents()) != 0 || counts.DeletedDocuments != 1 || counts.Documents != 0 || counts.DeletedRecords != 1 {
		t.Errorf("documents = %q, counts = %+v", x.documents(), counts)
	}
	doc := rowsWith(x.history, "Record", "document")
	if len(doc) != 1 || col(x.history, doc[0], "State") != "deleted" || col(x.history, doc[0], "Delete reason") != "a passport by mistake" ||
		col(x.history, doc[0], "Deleted by") != "F L" || col(x.history, doc[0], "Deleted at") != "2026-11-27 12:00" ||
		col(x.history, doc[0], "File in documents/") != "" || col(x.history, doc[0], "Uploaded file name") != "extract.pdf" {
		t.Errorf("deleted document = %q", doc)
	}
	if r := rowsWith(x.history, "Owner", "Pending Owner"); len(r) != 1 || col(x.history, r[0], "Documents") != "extract.pdf (deleted)" {
		t.Errorf("record of a deleted document = %q", r)
	}
	gone := rowsWith(x.history, "Owner", "Typo Owner")
	if len(gone) != 1 || col(x.history, gone[0], "State") != "deleted" || col(x.history, gone[0], "Delete reason") != "entered twice" ||
		col(x.history, gone[0], "Share") != "1/3" || col(x.history, gone[0], "Number") != "2" {
		t.Errorf("deleted record = %q", gone)
	}
	r := rowsWith(x.history, "Owner", "Rejected Owner")
	if len(r) != 1 || col(x.history, r[0], "State") != "rejected" || col(x.history, r[0], "Checked by") != "F L" ||
		col(x.history, r[0], "Reject reason") != "the extract is for another flat" {
		t.Errorf("rejected = %q", r)
	}
	if len(rowsWith(x.register, "Owner", "Rejected Owner")) != 0 {
		t.Error("a rejected record is in the register")
	}
}

func TestExportMissingFile(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Owner Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	ds, err := p.r.Property.DocumentsByPremise(ctx, o.PremiseID)
	p.must(err)
	p.must(os.Remove(filepath.Join(p.dir, ds[0].StoredName)))
	x, counts := p.export(domain.ExportRequest{Lang: "en"})
	if counts.MissingFiles != 1 || len(x.documents()) != 0 {
		t.Errorf("counts = %+v", counts)
	}
	doc := rowsWith(x.history, "Record", "document")
	if len(doc) != 1 || col(x.history, doc[0], "File in documents/") != "file missing" {
		t.Errorf("document = %q", doc)
	}
	if r := rowsWith(x.register, "Owner", "Owner Sample"); col(x.register, r[0], "Documents") != "extract.pdf (file missing)" {
		t.Errorf("register = %q", r)
	}
}

func TestExportScope(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.verified(1, "House One Owner", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	other := p.mkHouse("2", 1, 2)
	o, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(other, 1), NewOwner: &domain.OwnerInput{Name: ptrOf("House Two Owner")},
		Share: &domain.Share{Num: 1, Den: 1}, ValidFrom: ptrOf("2020-01-01")}, p.a)
	p.must(err)
	p.uploadKind(o.PremiseID, domain.DocExtract, pdfBytes, o.ID)
	boiler := p.mkPremise(0, "Т-1", domain.PremiseTechnical, nil)
	p.uploadKind(boiler.ID, domain.DocOther, pdfBytes)

	x, counts := p.export(domain.ExportRequest{HouseID: &other.ID, Lang: "en"})
	if counts.Premises != 2 || len(rowsWith(x.register, "Owner", "House One Owner")) != 0 || len(rowsWith(x.register, "Owner", "House Two Owner")) != 1 ||
		len(x.documents()) != 1 || len(x.history) != 3 {
		t.Errorf("house 2: counts %+v, docs %q, history %q", counts, x.documents(), x.history)
	}
	x, counts = p.export(domain.ExportRequest{HouseID: ptrOf(int64(0)), Lang: "en"})
	if counts.Premises != 1 || x.documents()[0] != "common-Т_1-unlinked-other.pdf" || x.register[1][0] != "Common" {
		t.Errorf("common: %+v %q %q", counts, x.documents(), x.register)
	}
	x, counts = p.export(domain.ExportRequest{Lang: "en"})
	if counts.Premises != 13 || len(x.documents()) != 3 {
		t.Errorf("all: %+v %q", counts, x.documents())
	}
	if _, err := p.s.EstimateExport(ctx, domain.ExportRequest{HouseID: ptrOf(int64(999))}); !field(err, "house", "not_found") {
		t.Errorf("unknown house: %v", err)
	}
}

func TestExportAuditedAndGuarded(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.verified(1, "=HYPERLINK(\"http://example.com\")", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	name := ""
	var buf bytes.Buffer
	_, err := p.s.DownloadExport(ctx, domain.ExportRequest{HouseID: &p.house.ID, Day: "2026-01-02", Lang: "en"}, p.a,
		func(n string) io.Writer { name = n; return &buf })
	p.must(err)
	if name != "register-1-2026-01-02.zip" {
		t.Errorf("file name = %q", name)
	}
	x := readExport(t, buf.Bytes(), "en")
	if r := rowsWith(x.register, "Owner", "'=HYPERLINK(\"http://example.com\")"); len(r) != 1 {
		t.Errorf("formula not guarded: %q", x.register[1])
	}
	d := p.details(domain.ActRegisterExported)
	if d["scope"] != "house" || d["house"] != float64(p.house.ID) || d["date"] != "2026-01-02" || d["mode"] != "download" ||
		d["ownerships"] != float64(1) || d["documents"] != float64(1) || d["premises"] != float64(10) {
		t.Errorf("audit = %v", d)
	}
}

func TestExportTooLargeForDownload(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.verified(1, "Owner Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	est, err := p.s.EstimateExport(ctx, domain.ExportRequest{})
	p.must(err)
	if est.Background || est.Limit != domain.ExportStreamLimit || est.Documents != 1 || est.DocumentBytes != int64(len(pdfBytes)) ||
		est.Size <= est.DocumentBytes || est.Day != "2026-11-27" {
		t.Errorf("estimate = %+v", est)
	}
	p.s.ExportLimit = 100
	called := false
	_, err = p.s.DownloadExport(ctx, domain.ExportRequest{}, p.a, func(string) io.Writer { called = true; return io.Discard })
	if !field(err, "size", "too_large") || called {
		t.Errorf("err = %v, wrote = %v", err, called)
	}
	if p.lastAuditDetails(domain.ActRegisterExported) != "" {
		t.Error("a refused export was audited")
	}
}

func TestExportModuleOff(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	_, err := p.mods.SetEnabled(ctx, domain.PropertyCode, false, p.a)
	p.must(err)
	if _, err := p.s.EstimateExport(ctx, domain.ExportRequest{}); err == nil {
		t.Error("estimate with the module off")
	}
	if _, err := p.s.StartExport(ctx, domain.ExportRequest{}, p.a); err == nil {
		t.Error("start with the module off")
	}
}

// --- prepared exports

func (p *propEnv) withExports() string {
	p.t.Helper()
	dir := filepath.Join(p.t.TempDir(), "exports")
	p.s.Exports = docstore.NewExports(dir)
	return dir
}

func TestStartExportBuilds(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	dir := p.withExports()
	p.verified(1, "Owner Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	e, err := p.s.StartExport(ctx, domain.ExportRequest{Lang: "uk"}, p.a)
	p.must(err)
	if e.Status != domain.ExportBuilding || len(e.Token) != 64 {
		t.Fatalf("started = %+v", e)
	}
	p.s.WaitExports()
	list, err := p.s.ListExports(ctx)
	p.must(err)
	if len(list) != 1 || list[0].Status != domain.ExportReady || list[0].Size == 0 || list[0].Counts.Documents != 1 ||
		!list[0].ExpiresAt.Equal(p.clock.Now().Add(24*time.Hour)) {
		t.Fatalf("list = %+v", list)
	}
	got, f, err := p.s.OpenExport(ctx, e.Token, &p.a)
	p.must(err)
	data, _ := io.ReadAll(f)
	_ = f.Close()
	x := readExport(t, data, "uk")
	if got.ID != e.ID || len(x.documents()) != 1 || int64(len(data)) != list[0].Size {
		t.Errorf("file: %d bytes, %q", len(data), x.documents())
	}
	if fi, err := os.Stat(filepath.Join(dir, "export-"+strconv.FormatInt(e.ID, 10)+".zip")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode: %v %v", fi, err)
	}
	if d := p.details(domain.ActRegisterExported); d["mode"] != "background" || d["scope"] != "all" {
		t.Errorf("audit = %v", d)
	}
	if d := p.details(domain.ActRegisterDownloaded); d["export"] == nil {
		t.Errorf("download audit = %v", d)
	}
	if name := p.s.ExportFileName(ctx, got); name != "register-2026-11-27.zip" {
		t.Errorf("name = %q", name)
	}

	// A day later the link is dead and the sweep removes the file.
	p.clock.Advance(24*time.Hour + time.Minute)
	if _, _, err := p.s.OpenExport(ctx, e.Token, &p.a); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired open: %v", err)
	}
	if list, _ := p.s.ListExports(ctx); len(list) != 0 {
		t.Errorf("expired listed: %+v", list)
	}
	p.must(p.s.SweepExports(ctx, false))
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left after expiry: %v", entries)
	}
	if all, _ := p.r.Property.ListExports(ctx); len(all) != 0 {
		t.Errorf("rows left: %+v", all)
	}
}

func TestStartExportLimits(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.withExports()
	building := domain.RegisterExport{Token: strings.Repeat("a", 64), Scope: domain.ExportAll, Day: "2026-11-27", Lang: "en",
		Status: domain.ExportBuilding, ExpiresAt: p.clock.Now().Add(time.Hour)}
	p.must(p.r.Property.CreateExport(ctx, &building))
	if _, err := p.s.StartExport(ctx, domain.ExportRequest{}, p.a); !field(err, "export", "busy") {
		t.Errorf("busy: %v", err)
	}
	if err := p.s.DeleteExport(ctx, building.Token); !field(err, "export", "building") {
		t.Errorf("delete building: %v", err)
	}
	building.Status = domain.ExportReady
	p.must(p.r.Property.UpdateExport(ctx, &building))
	for i := range 2 {
		e := domain.RegisterExport{Token: strings.Repeat(strconv.Itoa(i+1), 64), Scope: domain.ExportAll, Day: "2026-11-27", Lang: "en",
			Status: domain.ExportReady, ExpiresAt: p.clock.Now().Add(time.Hour)}
		p.must(p.r.Property.CreateExport(ctx, &e))
	}
	if _, err := p.s.StartExport(ctx, domain.ExportRequest{}, p.a); !field(err, "export", "too_many") {
		t.Errorf("too many: %v", err)
	}
	p.must(p.s.DeleteExport(ctx, building.Token))
	if _, err := p.s.StartExport(ctx, domain.ExportRequest{}, p.a); err != nil {
		t.Errorf("after a delete: %v", err)
	}
	p.s.WaitExports()
	if _, _, err := p.s.OpenExport(ctx, "not-a-token", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bad token: %v", err)
	}
	if err := p.s.DeleteExport(ctx, strings.Repeat("f", 64)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown token: %v", err)
	}
}

func TestSweepExportsOnStartup(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	dir := p.withExports()
	cut := domain.RegisterExport{Token: strings.Repeat("b", 64), Scope: domain.ExportAll, Day: "2026-11-27", Lang: "en",
		Status: domain.ExportBuilding, ExpiresAt: p.clock.Now().Add(time.Hour)}
	p.must(p.r.Property.CreateExport(ctx, &cut))
	p.must(os.MkdirAll(dir, 0o700))
	stray := []string{"export-" + strconv.FormatInt(cut.ID, 10) + ".zip.part", "export-99.zip"}
	for _, n := range append(stray, "notes.txt") {
		p.must(os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600))
	}
	p.must(p.s.SweepExports(ctx, true))
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "notes.txt" {
		t.Errorf("left: %v", entries)
	}
	list, _ := p.s.ListExports(ctx)
	if len(list) != 1 || list[0].Status != domain.ExportFailed || list[0].Error == "" {
		t.Errorf("cut export = %+v", list)
	}
}
