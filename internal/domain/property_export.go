package domain

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ActRegisterExported is the audit action of an export of the register for an audit (design §10.5, §14).
const ActRegisterExported = "register.exported"

// ActRegisterDownloaded is an admin downloading an export prepared in the background.
const ActRegisterDownloaded = "register.downloaded"

// RegisterTarget is the audit target of the export.
const RegisterTarget = "register"

// ExportStreamLimit is the largest estimated export downloaded straight away; a larger one is prepared in the
// background (builder's call: 25 MB).
const ExportStreamLimit int64 = 25 << 20

// ExportScope is which premises an export covers.
type ExportScope string

// Export scopes: everything, one house, or the community premises (no house).
const (
	ExportAll    ExportScope = "all"
	ExportHouse  ExportScope = "house"
	ExportCommon ExportScope = "common"
)

// ExportRequest asks for an export. HouseID nil = all, a pointer to 0 = community premises. Day is the date the
// register is taken on ("" = today); Lang is the language of the CSV files ("uk" or anything else = "en").
type ExportRequest struct {
	HouseID *int64
	Day     string
	Lang    string
}

// Scope is the request's scope.
func (r ExportRequest) Scope() ExportScope {
	switch {
	case r.HouseID == nil:
		return ExportAll
	case *r.HouseID == 0:
		return ExportCommon
	default:
		return ExportHouse
	}
}

// ExportCounts says what an export holds.
type ExportCounts struct {
	Premises   int `json:"premises"`
	Ownerships int `json:"ownerships"`
	POAs       int `json:"poas"`
	// DeletedRecords are records an admin deleted or a resident withdrew (known from the audit log).
	DeletedRecords int `json:"deletedRecords"`
	// Documents are the current (not deleted) documents; their files are in documents/.
	Documents        int `json:"documents"`
	DeletedDocuments int `json:"deletedDocuments"`
	// MissingFiles are current documents whose file is not on the volume (not restored); known after writing.
	MissingFiles int `json:"missingFiles"`
	// TaxIDs are the owners' taxpayer numbers the register carried (only for an exporter holding property.sensitive).
	TaxIDs int `json:"taxIds,omitempty"`
	// SensitiveValues are the sensitive fields' values it carried (same rule).
	SensitiveValues int `json:"sensitiveValues,omitempty"`
}

// ExportEstimate is what an export will hold and about how large the ZIP will be.
type ExportEstimate struct {
	ExportCounts
	Day           string
	DocumentBytes int64
	Size          int64
	// Limit is the largest export downloaded straight away; Background is Size > Limit.
	Limit      int64
	Background bool
}

// exportData is everything an export writes, read in one transaction.
type exportData struct {
	req        ExportRequest
	houses     map[int64]House
	premises   []Premise
	premise    map[int64]Premise
	ownerships []Ownership
	poas       []PowerOfAttorney
	docs       []Document
	owners     map[int64]Owner
	// deleted are the audit entries of deleted and withdrawn records of the scope, oldest first.
	deleted []AuditEntry
	// rejected is the latest *.rejected audit entry of each record target.
	rejected map[string]AuditEntry
	users    map[int64]string
	location *time.Location
	limit    int64
	// names are the current documents' names inside documents/.
	names map[int64]string
	// fields are the custom fields of ownership records exported as columns (#382), and values their values by
	// record and field id.
	fields []FieldDef
	values map[int64]map[int64]string
	// taxIDs are the owners' taxpayer numbers by owner card, for an exporter holding property.sensitive who downloads
	// the export themselves; nil: the register has no tax number column (background exports never carry it, since
	// others with property.manage can download those).
	taxIDs map[int64]string
	// opened are the sensitive fields' values by record and field, kept out of values unless addSensitive puts them
	// back.
	opened       map[int64]map[int64]string
	sensitiveOut int
}

// checkExport fills the request's defaults and checks it.
func (s *PropertyService) checkExport(ctx context.Context, req *ExportRequest) error {
	if req.Day == "" {
		req.Day = s.Today()
	}
	req.Lang = csvLang(req.Lang)
	v := validation{}
	if _, err := ParseDay(req.Day); err != nil {
		v.add("date", "invalid")
	}
	if req.HouseID != nil && *req.HouseID != 0 {
		if _, err := s.R.Houses.Get(ctx, *req.HouseID); errors.Is(err, ErrNotFound) {
			v.add("house", "not_found")
		} else if err != nil {
			return err
		}
	}
	return v.err()
}

var deletedActions = []string{ActOwnershipDeleted, ActOwnershipWithdrawn, ActPOADeleted, ActPOAWithdrawn}

// collectExport reads what the export writes, in one transaction so the files agree with each other.
func (s *PropertyService) collectExport(ctx context.Context, req ExportRequest) (*exportData, error) {
	if err := s.checkExport(ctx, &req); err != nil {
		return nil, err
	}
	d := &exportData{req: req, houses: map[int64]House{}, premise: map[int64]Premise{}, rejected: map[string]AuditEntry{},
		users: map[int64]string{}, location: s.Location, limit: s.ExportLimit}
	if d.limit <= 0 {
		d.limit = ExportStreamLimit
	}
	if d.location == nil {
		d.location = time.Local
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		houses, err := s.R.Houses.List(ctx, true)
		if err != nil {
			return err
		}
		for _, h := range houses {
			d.houses[h.ID] = h
		}
		if d.premises, _, err = s.R.Premises.List(ctx, PremiseFilter{HouseID: req.HouseID}); err != nil {
			return err
		}
		for _, p := range d.premises {
			d.premise[p.ID] = p
		}
		if d.ownerships, err = s.R.Property.ExportOwnerships(ctx, req.HouseID); err != nil {
			return err
		}
		if d.poas, err = s.R.Property.ExportPOAs(ctx, req.HouseID); err != nil {
			return err
		}
		if d.docs, err = s.R.Property.ExportDocuments(ctx, req.HouseID); err != nil {
			return err
		}
		ids := []int64{}
		for _, o := range d.ownerships {
			ids = append(ids, o.OwnerID)
		}
		for _, p := range d.poas {
			ids = append(ids, p.OwnerID)
		}
		if d.owners, err = s.R.Property.OwnersByID(ctx, ids); err != nil {
			return err
		}
		if err := s.exportFields(ctx, d); err != nil {
			return err
		}
		entries, _, err := s.R.Audit.List(ctx, AuditFilter{Actions: deletedActions})
		if err != nil {
			return err
		}
		for _, e := range slices.Backward(entries) {
			if _, ok := d.premise[detailID(e.Details, "premise")]; ok {
				d.deleted = append(d.deleted, e)
			}
		}
		rejected, _, err := s.R.Audit.List(ctx, AuditFilter{Actions: []string{ActOwnershipRejected, ActPOARejected}})
		if err != nil {
			return err
		}
		for _, e := range rejected { // newest first: keep the first one seen
			if _, ok := d.rejected[e.Target]; !ok {
				d.rejected[e.Target] = e
			}
		}
		return s.exportUsers(ctx, d)
	})
	if err != nil {
		return nil, err
	}
	d.nameDocuments()
	return d, nil
}

// exportUsers names every user the export mentions: "First Last", or "#id" (never a phone).
func (s *PropertyService) exportUsers(ctx context.Context, d *exportData) error {
	want := func(id *int64) {
		if id != nil {
			d.users[*id] = ""
		}
	}
	for _, o := range d.ownerships {
		want(o.VerifiedBy)
		want(o.CreatedBy)
	}
	for _, p := range d.poas {
		want(p.VerifiedBy)
		want(p.CreatedBy)
		want(p.RepUserID)
	}
	for _, doc := range d.docs {
		want(doc.UploadedBy)
		want(doc.DeletedBy)
	}
	for _, e := range d.deleted {
		want(e.ActorUserID)
		if id := detailID(e.Details, "repUser"); id != 0 {
			want(&id)
		}
	}
	for _, e := range d.rejected {
		want(e.ActorUserID)
	}
	for id := range d.users {
		name := "#" + strconv.FormatInt(id, 10)
		u, err := s.R.Users.Get(ctx, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if n := strings.TrimSpace(u.FirstName + " " + u.LastName); err == nil && n != "" {
			name = n
		}
		d.users[id] = name
	}
	return nil
}

// detailID reads an id from audit details (JSON numbers come back as float64); 0 when absent.
func detailID(details map[string]any, key string) int64 {
	switch v := details[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func detailText(details map[string]any, key string) string {
	if v, ok := details[key].(string); ok {
		return v
	}
	return ""
}

// estimate sums up the export without opening any file.
func (d *exportData) estimate() ExportEstimate {
	e := ExportEstimate{Day: d.req.Day, Limit: d.limit}
	e.Premises, e.Ownerships, e.POAs, e.DeletedRecords = len(d.premises), len(d.ownerships), len(d.poas), len(d.deleted)
	for _, doc := range d.docs {
		if doc.Deleted() {
			e.DeletedDocuments++
			continue
		}
		e.Documents++
		e.DocumentBytes += doc.Size
	}
	// A CSV row is a few hundred bytes; every ZIP entry has two headers with its name.
	rows := int64(e.Premises + 2*e.Ownerships + e.POAs + e.DeletedRecords + e.Documents + e.DeletedDocuments)
	e.Size = e.DocumentBytes + rows*250 + int64(e.Documents+2)*200 + 1024
	e.Background = e.Size > e.Limit
	return e
}

// EstimateExport says what an export will hold and about how large it will be, before it is made.
func (s *PropertyService) EstimateExport(ctx context.Context, req ExportRequest) (ExportEstimate, error) {
	if err := s.require(ctx); err != nil {
		return ExportEstimate{}, err
	}
	d, err := s.collectExport(ctx, req)
	if err != nil {
		return ExportEstimate{}, err
	}
	return d.estimate(), nil
}

// DownloadExport writes a small export straight away and audits it. An export estimated above ExportStreamLimit is
// refused (size: too_large): it is prepared in the background instead. open is called with the ZIP's file name
// once the checks pass and returns where to write it; on an earlier error it is never called.
func (s *PropertyService) DownloadExport(ctx context.Context, req ExportRequest, a Actor, open func(name string) io.Writer) (ExportCounts, error) {
	if err := s.require(ctx); err != nil {
		return ExportCounts{}, err
	}
	d, err := s.collectExport(ctx, req)
	if err != nil {
		return ExportCounts{}, err
	}
	est := d.estimate()
	if est.Background {
		return ExportCounts{}, &ValidationError{Fields: map[string]string{"size": "too_large"}}
	}
	if err := s.addTaxIDs(ctx, d, a); err != nil {
		return ExportCounts{}, err
	}
	est.TaxIDs, est.SensitiveValues = len(d.taxIDs), d.sensitiveOut
	// Audited before the bytes go out: a download cut halfway has still shown its data.
	if err := s.auditExport(ctx, a, d.req, est.ExportCounts, "download", est.Size); err != nil {
		return ExportCounts{}, err
	}
	return s.writeZip(ctx, open(d.fileName()), d)
}

// RegisterCSV is the export's register.csv alone (every premise with its owners, shares, starts and exported fields,
// no scans), for an agent: the same file the import reads back. It is audited like a download (mode "register").
func (s *PropertyService) RegisterCSV(ctx context.Context, req ExportRequest, a Actor) ([]byte, ExportCounts, error) {
	if err := s.require(ctx); err != nil {
		return nil, ExportCounts{}, err
	}
	d, err := s.collectExport(ctx, req)
	if err != nil {
		return nil, ExportCounts{}, err
	}
	c := d.estimate().ExportCounts
	c.Documents, c.DeletedDocuments, c.DeletedRecords, c.POAs = 0, 0, 0, 0
	if err := s.addTaxIDs(ctx, d, a); err != nil {
		return nil, ExportCounts{}, err
	}
	c.TaxIDs, c.SensitiveValues = len(d.taxIDs), d.sensitiveOut
	var buf bytes.Buffer
	if err := d.writeRegister(&buf, map[int64]bool{}); err != nil {
		return nil, ExportCounts{}, err
	}
	if err := s.auditExport(ctx, a, d.req, c, "register", int64(buf.Len())); err != nil {
		return nil, ExportCounts{}, err
	}
	return buf.Bytes(), c, nil
}

// addTaxIDs gives the register a tax number column and the sensitive fields' values when the exporter holds
// property.sensitive (without it those cells say only "•••"). The export's audit says it carried them (taxIds,
// sensitiveValues).
func (s *PropertyService) addTaxIDs(ctx context.Context, d *exportData, a Actor) error {
	if !s.actorCan(ctx, a, PermPropertySensitive) {
		return nil
	}
	for rec, vals := range d.opened {
		for f, v := range vals {
			d.values[rec][f] = v
			d.sensitiveOut++
		}
	}
	ids := make([]int64, 0, len(d.owners))
	for id := range d.owners {
		ids = append(ids, id)
	}
	m, err := s.ownerTaxIDs(ctx, ids)
	if err != nil {
		return err
	}
	d.taxIDs = m
	return nil
}

func (s *PropertyService) auditExport(ctx context.Context, a Actor, req ExportRequest, c ExportCounts, mode string, size int64) error {
	details := map[string]any{"scope": req.Scope(), "date": req.Day, "mode": mode, "size": size, "premises": c.Premises,
		"ownerships": c.Ownerships, "poas": c.POAs, "deletedRecords": c.DeletedRecords, "documents": c.Documents,
		"deletedDocuments": c.DeletedDocuments, "missingFiles": c.MissingFiles}
	if c.TaxIDs > 0 {
		details["taxIds"] = c.TaxIDs
	}
	if c.SensitiveValues > 0 {
		details["sensitiveValues"] = c.SensitiveValues
	}
	if req.HouseID != nil && *req.HouseID != 0 {
		details["house"] = *req.HouseID
	}
	return s.audit(ctx, a, ActRegisterExported, RegisterTarget, details)
}

// --- the ZIP

// writeZip writes the documents first, then the two CSV files, so the CSV names exactly the files that made it.
func (s *PropertyService) writeZip(ctx context.Context, w io.Writer, d *exportData) (ExportCounts, error) {
	c := d.estimate().ExportCounts
	missing := map[int64]bool{}
	zw := zip.NewWriter(w)
	for _, doc := range d.docs {
		if doc.Deleted() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return c, err
		}
		ok, err := s.copyDocument(zw, doc, d.names[doc.ID])
		if err != nil {
			return c, err
		}
		if !ok {
			missing[doc.ID] = true
			c.MissingFiles++
		}
	}
	for _, f := range []struct {
		name  string
		write func(io.Writer, map[int64]bool) error
	}{{"register.csv", d.writeRegister}, {"history.csv", d.writeHistory}} {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: s.Now()})
		if err != nil {
			return c, err
		}
		if err := f.write(fw, missing); err != nil {
			return c, err
		}
	}
	return c, zw.Close()
}

// copyDocument stores one file in the ZIP; false when its file is not on the volume.
func (s *PropertyService) copyDocument(zw *zip.Writer, doc Document, name string) (bool, error) {
	if doc.StoredName == "" || s.Store == nil {
		return false, nil
	}
	f, err := s.Store.Open(doc.StoredName)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: "documents/" + name, Method: zip.Store, Modified: doc.UploadedAt})
	if err != nil {
		return false, err
	}
	_, err = io.Copy(fw, f)
	return true, err
}

// --- file names

const maxNamePart = 40

// namePart keeps letters and digits of any script and folds everything else to one "_".
func namePart(s string) string {
	var b strings.Builder
	n, gap := 0, false
	for _, r := range s {
		if n >= maxNamePart {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
				n++
			}
			b.WriteRune(r)
			n++
			gap = false
			continue
		}
		gap = true
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

// nameDocuments gives each current document its name in documents/: <house>-<number>-<record>-<kind>.<ext>,
// with "-2", "-3"… on a repeat (by document id).
func (d *exportData) nameDocuments() {
	d.names = map[int64]string{}
	seen := map[string]int{}
	for _, doc := range d.docs { // by id
		if doc.Deleted() {
			continue
		}
		p := d.premise[doc.PremiseID]
		house := "common"
		if p.HouseID != 0 {
			house = namePart(d.houses[p.HouseID].Name)
		}
		record := "unlinked"
		if len(doc.OwnershipIDs) > 0 {
			record = "ownership" + strconv.FormatInt(slices.Min(doc.OwnershipIDs), 10)
		} else if len(doc.POAIDs) > 0 {
			record = "poa" + strconv.FormatInt(slices.Min(doc.POAIDs), 10)
		}
		base := house + "-" + namePart(p.Number) + "-" + record + "-" + string(doc.Kind)
		key := strings.ToLower(base)
		seen[key]++
		if n := seen[key]; n > 1 {
			base += "-" + strconv.Itoa(n)
		}
		d.names[doc.ID] = base + "." + doc.Ext()
	}
}

// --- CSV

// exportWords are the export's words by language.
var exportWords = map[string]map[string]string{
	"en": {
		"yes": "yes", "no": "no",
		"house": "House", "entrance": "Entrance", "number": "Number", "type": "Type", "area": "Total area, m²",
		"owner": "Owner", "ownerKind": "Owner kind", "taxId": "Tax number", "share": "Share", "validFrom": "Valid from", "validTo": "Valid to",
		"state": "State", "verifiedBy": "Verified by", "verifiedAt": "Verified at", "documents": "Documents",
		"record": "Record", "id": "ID", "rep": "Representative", "scope": "Scope", "source": "Entered",
		"createdBy": "Entered by", "createdAt": "Entered at", "checkedBy": "Checked by", "checkedAt": "Checked at",
		"rejectReason": "Reject reason", "deletedBy": "Deleted by", "deletedAt": "Deleted at", "deleteReason": "Delete reason",
		"records": "Records", "documentKind": "Document kind", "fileName": "Uploaded file name", "exportFile": "File in documents/",
		"size": "Size, bytes", "sha256": "SHA-256",
		"r.ownership": "ownership", "r.poa": "power of attorney", "r.document": "document",
		"k.person": "person", "k.organisation": "organisation",
		"s.pending": "pending", "s.verified": "verified", "s.rejected": "rejected", "s.deleted": "deleted", "s.withdrawn": "withdrawn",
		"src.admin": "admin panel", "src.cabinet": "resident's cabinet",
		"d.extract": "extract", "d.contract": "contract", "d.inheritance": "inheritance certificate", "d.poa": "power of attorney",
		"d.other": "other",
		"common":  "Common", "missing": "file missing", "deletedDoc": "deleted",
	},
	"uk": {
		"yes": "так", "no": "ні",
		"house": "Будинок", "entrance": "Під'їзд", "number": "Номер", "type": "Тип", "area": "Загальна площа, м²",
		"owner": "Власник", "ownerKind": "Вид власника", "taxId": "ІПН", "share": "Частка", "validFrom": "Діє з", "validTo": "Діє до",
		"state": "Стан", "verifiedBy": "Перевірив", "verifiedAt": "Перевірено", "documents": "Документи",
		"record": "Запис", "id": "ID", "rep": "Представник", "scope": "Повноваження", "source": "Внесено",
		"createdBy": "Вніс", "createdAt": "Внесено о", "checkedBy": "Перевірив", "checkedAt": "Перевірено о",
		"rejectReason": "Причина відхилення", "deletedBy": "Видалив", "deletedAt": "Видалено о", "deleteReason": "Причина видалення",
		"records": "Записи", "documentKind": "Вид документа", "fileName": "Назва завантаженого файлу", "exportFile": "Файл у documents/",
		"size": "Розмір, байт", "sha256": "SHA-256",
		"r.ownership": "власність", "r.poa": "довіреність", "r.document": "документ",
		"k.person": "особа", "k.organisation": "організація",
		"s.pending": "очікує перевірки", "s.verified": "перевірено", "s.rejected": "відхилено", "s.deleted": "видалено",
		"s.withdrawn": "відкликано",
		"src.admin":   "адмінпанель", "src.cabinet": "кабінет мешканця",
		"d.extract": "витяг", "d.contract": "договір", "d.inheritance": "свідоцтво про спадщину", "d.poa": "довіреність",
		"d.other": "інше",
		"common":  "Спільні", "missing": "файлу немає", "deletedDoc": "видалено",
	},
}

func (d *exportData) word(key string) string { return exportWords[d.req.Lang][key] }

// cell keeps a value from being read as a formula by a spreadsheet.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// csvWriter writes UTF-8 with a BOM and CRLF, with ";" in Ukrainian (as the stock CSV), every cell guarded.
type csvWriter struct{ cw *csv.Writer }

func (d *exportData) newCSV(w io.Writer) (csvWriter, error) {
	cw, err := NewCSV(w, d.req.Lang)
	return csvWriter{cw}, err
}

func (c csvWriter) row(cells ...string) error {
	for i := range cells {
		cells[i] = cell(cells[i])
	}
	return c.cw.Write(cells)
}

func (c csvWriter) done() error {
	c.cw.Flush()
	return c.cw.Error()
}

func (d *exportData) header(c csvWriter, keys []string) error { return c.cw.Write(d.headerCells(keys)) }

func (d *exportData) headerCells(keys []string) []string {
	h := make([]string, len(keys))
	for i, k := range keys {
		h[i] = d.word(k)
	}
	return h
}

// exportFields reads the custom fields of ownership records marked for export and their values.
func (s *PropertyService) exportFields(ctx context.Context, d *exportData) error {
	if s.R.Fields == nil {
		return nil
	}
	defs, err := s.R.Fields.Defs(ctx, FieldOnOwnership, false)
	if err != nil {
		return err
	}
	for _, f := range defs {
		if f.Export {
			d.fields = append(d.fields, f)
		}
	}
	if len(d.fields) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(d.ownerships))
	for _, o := range d.ownerships {
		ids = append(ids, o.ID)
	}
	d.values, err = (&FieldService{R: s.R, Property: s}).RawValues(ctx, d.fields, ids)
	if err != nil {
		return err
	}
	// Sensitive values go out only to a holder of property.sensitive downloading the export (addSensitive).
	d.opened = map[int64]map[int64]string{}
	for _, f := range d.fields {
		if !f.Sensitive {
			continue
		}
		for rec, vals := range d.values {
			if v, ok := vals[f.ID]; ok {
				if d.opened[rec] == nil {
					d.opened[rec] = map[int64]string{}
				}
				d.opened[rec][f.ID], vals[f.ID] = v, SensitiveMask
			}
		}
	}
	return nil
}

// fieldHeaders are the custom fields' column names.
func (d *exportData) fieldHeaders() []string {
	out := make([]string, len(d.fields))
	for i, f := range d.fields {
		out[i] = f.Name(d.req.Lang)
	}
	return out
}

// fieldCells are a record's custom field values, in fieldHeaders' order.
func (d *exportData) fieldCells(ownershipID int64) []string {
	out := make([]string, len(d.fields))
	for i, f := range d.fields {
		if v, ok := d.values[ownershipID][f.ID]; ok {
			out[i] = f.Display(v, d.req.Lang, d.word("yes"), d.word("no"))
		}
	}
	return out
}

func (d *exportData) userName(id *int64) string {
	if id == nil {
		return ""
	}
	return d.users[*id]
}

func (d *exportData) at(t *time.Time, loc *time.Location) string {
	if t == nil {
		return ""
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

// place is a premise's house, entrance, number and type.
func (d *exportData) place(id int64) []string {
	p := d.premise[id]
	house := d.word("common")
	if p.HouseID != 0 {
		house = d.houses[p.HouseID].Name
	}
	entrance := p.EntranceName
	if entrance == "" && p.EntranceNumber != 0 {
		entrance = strconv.Itoa(p.EntranceNumber)
	}
	return []string{house, entrance, p.Number, typeNames[d.req.Lang][p.Type]}
}

// docRefs names a record's documents: the file in documents/, or why there is none.
func (d *exportData) docRefs(ids []int64, docs map[int64]Document, missing map[int64]bool) string {
	refs := []string{}
	for _, id := range slices.Sorted(slices.Values(ids)) {
		doc, ok := docs[id]
		switch {
		case !ok:
		case doc.Deleted():
			refs = append(refs, doc.FileName+" ("+d.word("deletedDoc")+")")
		case missing[id]:
			refs = append(refs, doc.FileName+" ("+d.word("missing")+")")
		default:
			refs = append(refs, d.names[id])
		}
	}
	return strings.Join(refs, ", ")
}

func (d *exportData) docMap() map[int64]Document {
	m := make(map[int64]Document, len(d.docs))
	for _, doc := range d.docs {
		m[doc.ID] = doc
	}
	return m
}

func (d *exportData) loc() *time.Location { return d.location }

var registerColumns = []string{"house", "entrance", "number", "type", "area", "owner", "ownerKind", "share", "validFrom", "state",
	"verifiedBy", "verifiedAt", "documents"}

// writeRegister writes register.csv: every premise with the ownerships held on the day that are not rejected;
// a premise without one has a row with empty owner columns.
func (d *exportData) writeRegister(w io.Writer, missing map[int64]bool) error {
	c, err := d.newCSV(w)
	if err != nil {
		return err
	}
	cols := registerColumns
	if d.taxIDs != nil {
		cols = slices.Insert(slices.Clone(cols), slices.Index(cols, "ownerKind")+1, "taxId")
	}
	if err := c.cw.Write(append(d.headerCells(cols), d.fieldHeaders()...)); err != nil {
		return err
	}
	held := map[int64][]Ownership{}
	for _, o := range d.ownerships {
		if o.State != StateRejected && o.HeldOn(d.req.Day) {
			held[o.PremiseID] = append(held[o.PremiseID], o)
		}
	}
	docs := d.docMap()
	for _, p := range d.premises {
		place := append(d.place(p.ID), formatArea(p.AreaTotal, d.req.Lang))
		if len(held[p.ID]) == 0 {
			if err := c.row(append(append(place, make([]string, len(cols)-len(place))...), make([]string, len(d.fields))...)...); err != nil {
				return err
			}
			continue
		}
		for _, o := range held[p.ID] {
			owner := d.owners[o.OwnerID]
			row := append(slices.Clone(place), owner.Name, d.word("k."+string(owner.Kind)))
			if d.taxIDs != nil {
				row = append(row, d.taxIDs[owner.ID])
			}
			row = append(row, o.Share.String(), o.ValidFrom,
				d.word("s."+string(o.State)), d.userName(o.VerifiedBy), d.at(o.VerifiedAt, d.loc()), d.docRefs(o.DocumentIDs, docs, missing))
			if err := c.row(append(row, d.fieldCells(o.ID)...)...); err != nil {
				return err
			}
		}
	}
	return c.done()
}

var historyColumns = []string{"record", "id", "house", "entrance", "number", "type", "owner", "share", "rep", "scope", "validFrom",
	"validTo", "state", "source", "createdBy", "createdAt", "checkedBy", "checkedAt", "rejectReason", "deletedBy", "deletedAt",
	"deleteReason", "documents", "records", "documentKind", "fileName", "exportFile", "size", "sha256"}

// historyRow is a row of history.csv by column key.
type historyRow map[string]string

func (d *exportData) checked(target string, state RecordState, by *int64, at *time.Time) (string, string) {
	switch state {
	case StateVerified:
		return d.userName(by), d.at(at, d.loc())
	case StateRejected:
		if e, ok := d.rejected[target]; ok {
			return d.userName(e.ActorUserID), d.at(&e.At, d.loc())
		}
	}
	return "", ""
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// writeHistory writes history.csv: by premise, every ownership, power of attorney, deleted or withdrawn record
// and document, deleted documents with who, when and why.
func (d *exportData) writeHistory(w io.Writer, missing map[int64]bool) error {
	c, err := d.newCSV(w)
	if err != nil {
		return err
	}
	if err := d.header(c, historyColumns); err != nil {
		return err
	}
	docs := d.docMap()
	rows := map[int64][]historyRow{}
	add := func(premise int64, r historyRow) {
		pl := d.place(premise)
		r["house"], r["entrance"], r["number"], r["type"] = pl[0], pl[1], pl[2], pl[3]
		rows[premise] = append(rows[premise], r)
	}
	for _, o := range d.ownerships {
		by, at := d.checked(OwnershipTarget(o.ID), o.State, o.VerifiedBy, o.VerifiedAt)
		add(o.PremiseID, historyRow{"record": d.word("r.ownership"), "id": strconv.FormatInt(o.ID, 10), "owner": d.owners[o.OwnerID].Name,
			"share": o.Share.String(), "validFrom": o.ValidFrom, "validTo": deref(o.ValidTo), "state": d.word("s." + string(o.State)),
			"source": d.word("src." + string(o.Source)), "createdBy": d.userName(o.CreatedBy), "createdAt": d.at(&o.CreatedAt, d.loc()),
			"checkedBy": by, "checkedAt": at, "rejectReason": o.RejectReason, "documents": d.docRefs(o.DocumentIDs, docs, missing)})
	}
	for _, p := range d.poas {
		by, at := d.checked(POATarget(p.ID), p.State, p.VerifiedBy, p.VerifiedAt)
		rep := p.RepName
		if p.RepUserID != nil {
			rep = d.userName(p.RepUserID)
		}
		add(p.PremiseID, historyRow{"record": d.word("r.poa"), "id": strconv.FormatInt(p.ID, 10), "owner": d.owners[p.OwnerID].Name,
			"rep": rep, "scope": p.Scope, "validFrom": p.ValidFrom, "validTo": deref(p.ValidTo), "state": d.word("s." + string(p.State)),
			"source": d.word("src." + string(p.Source)), "createdBy": d.userName(p.CreatedBy), "createdAt": d.at(&p.CreatedAt, d.loc()),
			"checkedBy": by, "checkedAt": at, "rejectReason": p.RejectReason, "documents": d.docRefs(p.DocumentIDs, docs, missing)})
	}
	for _, e := range d.deleted {
		r := d.deletedRow(e)
		add(detailID(e.Details, "premise"), r)
	}
	for _, doc := range d.docs {
		recs := []string{}
		for _, id := range doc.OwnershipIDs {
			recs = append(recs, d.word("r.ownership")+" "+strconv.FormatInt(id, 10))
		}
		for _, id := range doc.POAIDs {
			recs = append(recs, d.word("r.poa")+" "+strconv.FormatInt(id, 10))
		}
		r := historyRow{"record": d.word("r.document"), "id": strconv.FormatInt(doc.ID, 10), "createdBy": d.userName(doc.UploadedBy),
			"createdAt": d.at(&doc.UploadedAt, d.loc()), "records": strings.Join(recs, ", "), "documentKind": d.word("d." + string(doc.Kind)),
			"fileName": doc.FileName, "size": strconv.FormatInt(doc.Size, 10), "sha256": doc.SHA256}
		switch {
		case doc.Deleted():
			r["state"], r["deletedBy"], r["deletedAt"], r["deleteReason"] = d.word("s.deleted"), d.userName(doc.DeletedBy),
				d.at(doc.DeletedAt, d.loc()), doc.DeleteReason
		case missing[doc.ID]:
			r["exportFile"] = d.word("missing")
		default:
			r["exportFile"] = d.names[doc.ID]
		}
		add(doc.PremiseID, r)
	}
	for _, p := range d.premises {
		for _, r := range rows[p.ID] {
			cells := make([]string, len(historyColumns))
			for i, k := range historyColumns {
				cells[i] = r[k]
			}
			if err := c.row(cells...); err != nil {
				return err
			}
		}
	}
	return c.done()
}

// deletedRow is a record an admin deleted or a resident withdrew, as the audit log kept it.
func (d *exportData) deletedRow(e AuditEntry) historyRow {
	kind, id, _ := strings.Cut(e.Target, ":")
	state := "s.deleted"
	if e.Action == ActOwnershipWithdrawn || e.Action == ActPOAWithdrawn {
		state = "s.withdrawn"
	}
	r := historyRow{"record": d.word("r." + kind), "id": id, "owner": detailText(e.Details, "ownerName"),
		"share": detailText(e.Details, "share"), "rep": detailText(e.Details, "repName"), "scope": detailText(e.Details, "scope"),
		"validFrom": detailText(e.Details, "validFrom"), "validTo": detailText(e.Details, "validTo"), "state": d.word(state),
		"deletedBy": d.userName(e.ActorUserID), "deletedAt": d.at(&e.At, d.loc()), "deleteReason": detailText(e.Details, "reason")}
	if rep := detailID(e.Details, "repUser"); rep != 0 {
		r["rep"] = d.userName(&rep)
	}
	if state == "s.withdrawn" {
		r["source"] = d.word("src.cabinet")
	}
	return r
}

// fileName names the export's ZIP: register-<day>.zip, register-common-<day>.zip or register-<house>-<day>.zip.
func (d *exportData) fileName() string {
	switch d.req.Scope() {
	case ExportCommon:
		return "register-common-" + d.req.Day + ".zip"
	case ExportHouse:
		return fmt.Sprintf("register-%s-%s.zip", namePart(d.houses[*d.req.HouseID].Name), d.req.Day)
	}
	return "register-" + d.req.Day + ".zip"
}
