package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

var (
	pdfBytes = []byte("%PDF-1.4\n% sample document\n1 0 obj << >> endobj\ntrailer << >>\n%%EOF\n")
	pngBytes = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 32)...)
)

type propEnv struct {
	*env
	s       *domain.PropertyService
	mods    *domain.ModuleService
	adm     domain.User
	a       domain.Actor
	dir     string
	removed []domain.Document
	uploads int // files uploaded through upload, each made distinct (a premise refuses a second copy of a file)
}

func newProp(t *testing.T) *propEnv {
	t.Helper()
	e := newEnv(t)
	p := &propEnv{env: e, dir: t.TempDir()}
	p.mods = &domain.ModuleService{R: e.r, Now: e.clock.Now}
	p.s = &domain.PropertyService{R: e.r, Now: e.clock.Now, Modules: p.mods, Store: docstore.New(p.dir), Location: time.UTC,
		Secret: []byte("property-test-secret-0123456789abcdef")}
	p.s.RemoveBackup = func(_ context.Context, d domain.Document) error { p.removed = append(p.removed, d); return nil }
	p.mods.Defs = []domain.ModuleDef{on(p.s.Def())}
	// The module starts off; parts of the core read its stored state directly (powers of attorney).
	if err := e.r.Modules.Save(ctx, domain.ModuleState{Code: domain.PropertyCode, Enabled: true, Settings: []byte("{}"), UpdatedAt: e.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	p.adm = e.mkUser("+380500000099", admin)
	p.a = actor(p.adm)
	return p
}

func ptrOf[T any](v T) *T { return &v }

// own records a share of premise n of the test house for a new owner.
func (p *propEnv) own(n int, name string, share domain.Share, from string) domain.Ownership {
	p.t.Helper()
	o, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, n),
		NewOwner: &domain.OwnerInput{Name: ptrOf(name)}, Share: &share, ValidFrom: &from}, p.a)
	p.must(err)
	return o
}

func (p *propEnv) upload(n int, data []byte, ownerships ...int64) domain.Document {
	p.t.Helper()
	if p.uploads++; p.uploads > 1 {
		data = append(slices.Clone(data), []byte("\n%"+strconv.Itoa(p.uploads))...)
	}
	in := domain.UploadInput{PremiseID: p.apt(p.house, n), Kind: domain.DocExtract, FileName: "extract.pdf",
		Data: data, OwnershipIDs: ownerships}
	if p.s.Privacy != nil { // the admin attests they may hand over someone else's papers
		att, err := p.s.Privacy.Text(ctx, domain.DocAttestation, domain.PurposePropertyVerification, "")
		p.must(err)
		in.AttestationDocumentID = att.ID
	}
	d, err := p.s.Upload(ctx, in, p.a)
	p.must(err)
	return d
}

func (p *propEnv) verified(n int, name string, share domain.Share, from string) domain.Ownership {
	p.t.Helper()
	o := p.own(n, name, share, from)
	p.upload(n, pdfBytes, o.ID)
	v, err := p.s.VerifyOwnership(ctx, o.ID, p.a)
	p.must(err)
	return v
}

func field(err error, name, reason string) bool {
	var ve *domain.ValidationError
	return errors.As(err, &ve) && ve.Fields[name] == reason
}

func (p *propEnv) details(action string) map[string]any {
	var d map[string]any
	_ = json.Unmarshal([]byte(p.lastAuditDetails(action)), &d)
	return d
}

func TestCreateOwnershipNewOwner(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "  Ivan   Sample ", domain.Share{Num: 1, Den: 2}, "2020-03-01")
	if o.State != domain.StatePending || o.Share.String() != "1/2" {
		t.Fatalf("ownership = %+v", o)
	}
	owner, _, _, err := p.s.OwnerCard(ctx, o.OwnerID)
	if err != nil || owner.Name != "Ivan Sample" || owner.Kind != domain.OwnerPerson {
		t.Fatalf("owner = %+v, %v", owner, err)
	}
	if p.auditCount(domain.ActOwnerCreated) != 1 || p.auditCount(domain.ActOwnershipCreated) != 1 {
		t.Error("not audited")
	}
	if d := p.details(domain.ActOwnershipCreated); d["share"] != "1/2" || d["ownerName"] != "Ivan Sample" {
		t.Errorf("details = %v", d)
	}
	_, err = p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 1), OwnerID: &o.OwnerID,
		Share: &domain.Share{Num: 3, Den: 2}, ValidFrom: ptrOf("2020-13-01")}, p.a)
	if !field(err, "share", "invalid") || !field(err, "validFrom", "invalid") {
		t.Errorf("bad input = %v", err)
	}
}

func TestVerifyNeedsDocument(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if _, err := p.s.VerifyOwnership(ctx, o.ID, p.a); !field(err, "document", "required") {
		t.Fatalf("verify without document = %v", err)
	}
	d := p.upload(1, pdfBytes, o.ID)
	p.must(p.s.DeleteDocument(ctx, d.ID, "wrong file", p.a))
	if _, err := p.s.VerifyOwnership(ctx, o.ID, p.a); !field(err, "document", "required") {
		t.Fatalf("verify with a deleted document = %v", err)
	}
}

func TestVerifyAndReject(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if o.State != domain.StateVerified || *o.VerifiedBy != p.adm.ID || o.VerifiedAt == nil {
		t.Fatalf("verified = %+v", o)
	}
	if _, err := p.s.RejectOwnership(ctx, o.ID, "  ", p.a); !field(err, "reason", "required") {
		t.Errorf("reject without reason = %v", err)
	}
	r, err := p.s.RejectOwnership(ctx, o.ID, "the share in the extract is 1/2", p.a)
	if err != nil || r.State != domain.StateRejected || r.VerifiedBy != nil || r.RejectReason != "the share in the extract is 1/2" {
		t.Fatalf("rejected = %+v, %v", r, err)
	}
	if p.auditCount(domain.ActOwnershipVerified) != 1 || p.auditCount(domain.ActOwnershipRejected) != 1 {
		t.Error("not audited")
	}
}

func TestAssertingChangeResetsToPending(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 2}, "2020-01-01")
	got, err := p.s.UpdateOwnership(ctx, o.ID, domain.OwnershipInput{Share: &domain.Share{Num: 1, Den: 3}}, p.a)
	if err != nil || got.State != domain.StatePending || got.VerifiedBy != nil || got.VerifiedAt != nil {
		t.Fatalf("after share change = %+v, %v", got, err)
	}
	d := p.details(domain.ActOwnershipUpdated)
	before, after := d["before"].(map[string]any), d["after"].(map[string]any)
	if before["share"] != "1/2" || after["share"] != "1/3" || before["state"] != "verified" || after["state"] != "pending" {
		t.Errorf("audit = %v", d)
	}
	// The same values again change nothing and write nothing.
	if _, err := p.s.UpdateOwnership(ctx, o.ID, domain.OwnershipInput{Share: &domain.Share{Num: 1, Den: 3}}, p.a); err != nil {
		t.Fatal(err)
	}
	if p.auditCount(domain.ActOwnershipUpdated) != 1 {
		t.Error("a no-op was audited")
	}
	// A new owner is an asserting change too.
	v, _ := p.s.VerifyOwnership(ctx, o.ID, p.a)
	other, _ := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Petro Sample")}, p.a)
	got, _ = p.s.UpdateOwnership(ctx, v.ID, domain.OwnershipInput{OwnerID: &other.ID}, p.a)
	if got.State != domain.StatePending || got.OwnerID != other.ID {
		t.Errorf("after owner change = %+v", got)
	}
}

func TestClosingKeepsState(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	got, err := p.s.UpdateOwnership(ctx, o.ID, domain.OwnershipInput{ValidTo: ptrOf("2024-05-10")}, p.a)
	if err != nil || got.State != domain.StateVerified || *got.ValidTo != "2024-05-10" {
		t.Fatalf("closed = %+v, %v", got, err)
	}
	if p.auditCount(domain.ActOwnershipClosed) != 1 || p.auditCount(domain.ActOwnershipUpdated) != 0 {
		t.Error("closing audited wrong")
	}
	if _, err := p.s.UpdateOwnership(ctx, o.ID, domain.OwnershipInput{ValidTo: ptrOf("2019-01-01")}, p.a); !field(err, "validTo", "before_from") {
		t.Errorf("end before start = %v", err)
	}
}

func TestRenamingOwnerKeepsState(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Smple", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if _, err := p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{Name: ptrOf("Ivan Sample")}, p.a); err != nil {
		t.Fatal(err)
	}
	again, _ := p.r.Property.Ownership(ctx, o.ID)
	if again.State != domain.StateVerified || p.auditCount(domain.ActOwnerUpdated) != 1 {
		t.Errorf("after rename = %+v", again)
	}
}

func TestLinkUserKeepsState(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	u := p.mkUser("+380500000010")
	owner, err := p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: &u.ID}, p.a)
	if err != nil || *owner.UserID != u.ID {
		t.Fatalf("linked = %+v, %v", owner, err)
	}
	again, _ := p.r.Property.Ownership(ctx, o.ID)
	if again.State != domain.StateVerified || p.auditCount(domain.ActOwnerLinked) != 1 || p.auditCount(domain.ActOwnerUpdated) != 0 {
		t.Errorf("after link = %+v", again)
	}
	if _, err := p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: ptrOf(int64(9999))}, p.a); !field(err, "userId", "not_found") {
		t.Errorf("unknown user = %v", err)
	}
}

func TestDeleteOnlyPending(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	v := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if err := p.s.DeleteOwnership(ctx, v.ID, "mistake", p.a); !field(err, "record", "not_pending") {
		t.Errorf("delete verified = %v", err)
	}
	o := p.own(2, "Petro Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if err := p.s.DeleteOwnership(ctx, o.ID, "", p.a); !field(err, "reason", "required") {
		t.Errorf("delete without reason = %v", err)
	}
	p.must(p.s.DeleteOwnership(ctx, o.ID, "entered for the wrong flat", p.a))
	if _, err := p.r.Property.Ownership(ctx, o.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("still there: %v", err)
	}
	if d := p.details(domain.ActOwnershipDeleted); d["reason"] != "entered for the wrong flat" || d["ownerName"] != "Petro Sample" {
		t.Errorf("audit = %v", d)
	}
}

func TestOwnersOnSaleDay(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	a := p.verified(1, "Seller Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.s.UpdateOwnership(ctx, a.ID, domain.OwnershipInput{ValidTo: ptrOf("2024-05-10")}, p.a)
	p.must(err)
	b := p.verified(1, "Buyer Sample", domain.Share{Num: 1, Den: 1}, "2024-05-10")
	for day, want := range map[string]int64{"2024-05-09": a.ID, "2024-05-10": b.ID, "2026-01-01": b.ID} {
		got, err := p.s.OwnersOn(ctx, p.apt(p.house, 1), day)
		if err != nil || len(got) != 1 || got[0].ID != want {
			t.Errorf("on %s = %+v, %v", day, got, err)
		}
		pp, _ := p.s.Premise(ctx, p.apt(p.house, 1), day)
		if !pp.Shares.OK || pp.Shares.Text() != "1/1" {
			t.Errorf("sum on %s = %s", day, pp.Shares.Text())
		}
	}
	if got, _ := p.s.OwnersOn(ctx, p.apt(p.house, 1), "2019-12-31"); len(got) != 0 {
		t.Errorf("before the first = %+v", got)
	}
}

func TestSharesWarning(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.verified(1, "One Sample", domain.Share{Num: 1, Den: 3}, "2020-01-01")
	p.verified(1, "Two Sample", domain.Share{Num: 1, Den: 3}, "2020-01-01")
	p.own(1, "Three Sample", domain.Share{Num: 1, Den: 3}, "2020-01-01") // pending: does not count
	pp, err := p.s.Premise(ctx, p.apt(p.house, 1), "")
	if err != nil || pp.Shares.OK || pp.Shares.Text() != "2/3" || pp.Shares.Day != "2026-11-27" {
		t.Fatalf("shares = %+v, %v", pp.Shares, err)
	}
	if len(pp.Ownerships) != 3 || len(pp.Owners) != 3 || len(pp.Documents) != 2 {
		t.Errorf("premise property = %d/%d/%d", len(pp.Ownerships), len(pp.Owners), len(pp.Documents))
	}
	items, total, err := p.s.Queue(ctx, domain.QueueFilter{Limit: 10})
	if err != nil || total != 1 || items[0].Shares.Text() != "2/3" || items[0].Owner.Name != "Three Sample" {
		t.Errorf("queue = %+v, %d, %v", items, total, err)
	}
}

// The grantor of a power of attorney needs no ownership record: any owner party, or just a name.
func TestPOAGrantor(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	stranger, _ := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Stranger Sample")}, p.a)
	in := domain.POAInput{PremiseID: p.apt(p.house, 1), RepName: ptrOf("Rep Sample"),
		Scope: ptrOf("voting at meetings"), ValidFrom: ptrOf("2025-01-01")}
	if _, err := p.s.CreatePOA(ctx, in, p.a); !field(err, "grantor", "required") {
		t.Errorf("no grantor = %v", err)
	}
	in.OwnerID = &stranger.ID
	if poa, err := p.s.CreatePOA(ctx, in, p.a); err != nil || poa.OwnerID != stranger.ID {
		t.Errorf("grantor without an ownership record = %+v, %v", poa, err)
	}
	in.OwnerID, in.Grantor = nil, ptrOf("  ivan   SAMPLE ")
	if poa, err := p.s.CreatePOA(ctx, in, p.a); err != nil || poa.OwnerID != o.OwnerID {
		t.Errorf("named grantor on record = %+v, %v (want owner %d)", poa, err, o.OwnerID)
	}
	in.OwnerID = &o.OwnerID
	in.RepName = nil
	if _, err := p.s.CreatePOA(ctx, in, p.a); !field(err, "rep", "required") {
		t.Errorf("no representative = %v", err)
	}
	in.RepName = ptrOf("Rep Sample")
	poa, err := p.s.CreatePOA(ctx, in, p.a)
	if err != nil || poa.State != domain.StatePending || poa.RepName != "Rep Sample" {
		t.Fatalf("poa = %+v, %v", poa, err)
	}
}

func TestPOAValidToInclusive(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: o.PremiseID, OwnerID: &o.OwnerID, RepName: ptrOf("Rep Sample"),
		Scope: ptrOf("voting"), ValidFrom: ptrOf("2025-01-01"), ValidTo: ptrOf("2025-12-31")}, p.a)
	p.must(err)
	if !poa.HeldOn("2025-12-31") || poa.HeldOn("2026-01-01") || poa.HeldOn("2024-12-31") {
		t.Errorf("HeldOn wrong: %+v", poa)
	}
}

func TestPOAAssertingChange(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: o.PremiseID, OwnerID: &o.OwnerID, RepName: ptrOf("Rep Sample"),
		Scope: ptrOf("voting"), ValidFrom: ptrOf("2025-01-01")}, p.a)
	p.must(err)
	d := p.upload(1, pdfBytes)
	_, err = p.s.SetLinks(ctx, d.ID, nil, []int64{poa.ID}, 0, p.a)
	p.must(err)
	v, err := p.s.VerifyPOA(ctx, poa.ID, p.a)
	if err != nil || v.State != domain.StateVerified {
		t.Fatalf("verify = %+v, %v", v, err)
	}
	closed, err := p.s.UpdatePOA(ctx, poa.ID, domain.POAInput{ValidTo: ptrOf("2025-06-30")}, p.a)
	if err != nil || closed.State != domain.StateVerified || p.auditCount(domain.ActPOAClosed) != 1 {
		t.Fatalf("closed = %+v, %v", closed, err)
	}
	got, err := p.s.UpdatePOA(ctx, poa.ID, domain.POAInput{Scope: ptrOf("voting and signing")}, p.a)
	if err != nil || got.State != domain.StatePending || p.auditCount(domain.ActPOAUpdated) != 1 {
		t.Fatalf("scope change = %+v, %v", got, err)
	}
	u := p.mkUser("+380500000011")
	got, _ = p.s.UpdatePOA(ctx, poa.ID, domain.POAInput{RepUserID: &u.ID}, p.a)
	if got.RepName != "" || *got.RepUserID != u.ID {
		t.Errorf("rep user = %+v", got)
	}
}

func TestPremiseInUseWithOwnership(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	p.upload(2, pdfBytes)
	st := p.stock()
	for _, n := range []int{1, 2} {
		if err := st.DeletePremise(ctx, p.apt(p.house, n), p.a); !field(err, "premise", "in_use") {
			t.Errorf("delete premise %d = %v", n, err)
		}
	}
}

func TestPropertyModuleOff(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.mods.SetEnabled(ctx, domain.PropertyCode, false, p.a)
	p.must(err)
	checks := []error{
		func() error { _, err := p.s.VerifyOwnership(ctx, o.ID, p.a); return err }(),
		func() error { _, _, err := p.s.Owners(ctx, domain.OwnerFilter{}); return err }(),
		func() error { _, err := p.s.Premise(ctx, o.PremiseID, ""); return err }(),
		func() error { _, _, err := p.s.Queue(ctx, domain.QueueFilter{}); return err }(),
		func() error {
			_, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: o.PremiseID, Kind: domain.DocOther, Data: pdfBytes}, p.a)
			return err
		}(),
	}
	for i, err := range checks {
		if !errors.Is(err, domain.ErrModuleOff) {
			t.Errorf("call %d = %v", i, err)
		}
	}
	if n, err := p.s.PendingCount(ctx); n != 0 || err != nil {
		t.Errorf("PendingCount off = %d, %v", n, err)
	}
}

func TestSuggestions(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	byPhone := p.mkUser("+380670000001", func(u *domain.User) { u.FirstName, u.LastName = "Someone", "Else" })
	byName := p.mkUser("+380670000002", func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Ivanenko" })
	p.mkUser("+380670000003", func(u *domain.User) { u.FirstName, u.LastName = "Petro", "Ivanenko" })
	owner, err := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Ivanenko Olena Petrivna"), Notes: ptrOf("call +380 67 000 00 01")}, p.a)
	p.must(err)
	got, err := p.s.Suggestions(ctx, owner.ID, p.adm)
	if err != nil || len(got) != 2 || got[0].ID != byPhone.ID || got[1].ID != byName.ID {
		t.Fatalf("Suggestions = %+v, %v", got, err)
	}
}

func TestUploadSniffs(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	d, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocOther, FileName: `C:\scans\x.pdf`, Data: pngBytes}, p.a)
	if err != nil || d.ContentType != "image/png" || !strings.HasSuffix(d.StoredName, ".png") || d.FileName != "x.pdf" || d.Size != int64(len(pngBytes)) {
		t.Fatalf("upload = %+v, %v", d, err)
	}
	if _, err := os.Stat(p.dir + "/" + d.StoredName); err != nil {
		t.Errorf("file: %v", err)
	}
	if p.auditCount(domain.ActDocumentUploaded) != 1 {
		t.Error("not audited")
	}
}

func TestUploadRejectsHTML(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	_, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocOther, FileName: "x.pdf",
		Data: []byte("<html><script>alert(1)</script></html>")}, p.a)
	if !field(err, "file", "type") {
		t.Errorf("html = %v", err)
	}
	if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
		t.Errorf("written: %v", entries)
	}
}

func TestUploadTooLarge(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	big := append(append([]byte{}, pdfBytes...), make([]byte, domain.MaxDocumentSize+1-len(pdfBytes))...)
	if _, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocOther, Data: big}, p.a); !field(err, "file", "size") {
		t.Errorf("too large = %v", err)
	}
	if _, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocOther, Data: big[:domain.MaxDocumentSize]}, p.a); err != nil {
		t.Errorf("exactly 10 MB = %v", err)
	}
}

func TestUploadLinksOtherPremise(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	if _, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 2), Kind: domain.DocOther, Data: pdfBytes,
		OwnershipIDs: []int64{o.ID}}, p.a); !field(err, "ownershipIds", "other_premise") {
		t.Errorf("other premise = %v", err)
	}
	if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
		t.Errorf("written: %v", entries)
	}
}

func TestDeleteOnlyDocumentOfVerified(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	first := o.DocumentIDs[0]
	doc, _ := p.r.Property.Document(ctx, first)
	p.must(p.r.Files.BackupDone(ctx, doc.FileID, "s3", "homelander-doc-x.age", p.clock.Now()))
	if err := p.s.DeleteDocument(ctx, first, "passport by mistake", p.a); !field(err, "document", "last_of_verified") {
		t.Fatalf("delete only = %v", err)
	}
	if _, err := p.s.SetLinks(ctx, first, nil, nil, 0, p.a); !field(err, "document", "last_of_verified") {
		t.Fatalf("unlink only = %v", err)
	}
	p.upload(1, pngBytes, o.ID)
	p.must(p.s.DeleteDocument(ctx, first, "passport by mistake", p.a))
	d, _ := p.r.Property.Document(ctx, first)
	if !d.Deleted() || d.DeleteReason != "passport by mistake" || *d.DeletedBy != p.adm.ID {
		t.Errorf("deleted = %+v", d)
	}
	if _, err := os.Stat(p.dir + "/" + d.StoredName); !os.IsNotExist(err) {
		t.Errorf("file stays: %v", err)
	}
	if len(p.removed) != 1 || p.removed[0].ID != first {
		t.Errorf("backup copy not removed: %+v", p.removed)
	}
	if p.auditCount(domain.ActDocumentDeleted) != 1 {
		t.Error("not audited")
	}
	again, _ := p.r.Property.Ownership(ctx, o.ID)
	if again.State != domain.StateVerified || len(again.DocumentIDs) != 2 {
		t.Errorf("record after delete = %+v", again)
	}
	if _, _, err := p.s.OpenDocument(ctx, first, p.a); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open deleted = %v", err)
	}
}

func TestLinkingKeepsState(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.verified(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	d := p.upload(1, pngBytes)
	got, err := p.s.SetLinks(ctx, d.ID, []int64{o.ID}, nil, 0, p.a)
	if err != nil || len(got.OwnershipIDs) != 1 || p.auditCount(domain.ActDocumentLinked) != 1 {
		t.Fatalf("link = %+v, %v", got, err)
	}
	again, _ := p.r.Property.Ownership(ctx, o.ID)
	if again.State != domain.StateVerified {
		t.Errorf("state = %s", again.State)
	}
}

// TestOwnerSuggestionsNoPhoneMatchWithoutContacts (spec §5.4): a phone in the owner's notes finds a person only for a
// viewer who may read phones; otherwise the suggestion would tell whose number it is.
func TestOwnerSuggestionsNoPhoneMatchWithoutContacts(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	byPhone := p.mkUser("+15550101234", func(u *domain.User) { u.FirstName, u.LastName = "Someone", "Else" })
	owner, err := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Nobody Known"), Notes: ptrOf("call +1 555 010 1234")}, p.a)
	p.must(err)
	keeper := p.mkUser("+380500000098", holding(p.mkRole("keeper", domain.PermPropertyManage).Key))
	if got, err := p.s.Suggestions(ctx, owner.ID, keeper); err != nil || len(got) != 0 {
		t.Errorf("without people.contacts = %+v, %v", got, err)
	}
	privacy := p.mkUser("+380500000097", holding(p.mkRole("privacy", domain.PermPropertyManage, domain.PermPrivacyManage).Key))
	if got, err := p.s.Suggestions(ctx, owner.ID, privacy); err != nil || len(got) != 1 || got[0].ID != byPhone.ID {
		t.Errorf("with privacy.manage = %+v, %v", got, err)
	}
}

func TestOpenDocumentAudited(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	d := p.upload(1, pngBytes)
	_, f, err := p.s.OpenDocument(ctx, d.ID, p.a)
	p.must(err)
	_ = f.Close()
	if p.auditCount(domain.ActDocumentViewed) != 1 {
		t.Fatal("view not audited")
	}
	if got := p.details(domain.ActDocumentViewed); got["fileName"] != d.FileName || got["kind"] != string(d.Kind) {
		t.Errorf("details = %v", got)
	}
}

// An owner card is deleted only while no record of any state names it; the card and the reason go to the audit.
func TestDeleteOwnerWithoutRecords(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	o := p.own(1, "Family Member", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.s.RejectOwnership(ctx, o.ID, "not the owner", p.a)
	p.must(err)
	if err := p.s.DeleteOwner(ctx, o.OwnerID, "moved to the real owner", p.a); !field(err, "owner", "has_records") {
		t.Fatalf("delete with a rejected record = %v", err)
	}
	// A card made by hand has no records until one names it.
	card, err := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Real Owner")}, p.a)
	p.must(err)
	list, total, err := p.s.Owners(ctx, domain.OwnerFilter{NoRecords: true})
	p.must(err)
	if total != 1 || list[0].ID != card.ID {
		t.Fatalf("no records = %+v", list)
	}
	if err := p.s.DeleteOwner(ctx, card.ID, "", p.a); !field(err, "reason", "required") {
		t.Fatalf("delete without reason = %v", err)
	}
	p.must(p.s.DeleteOwner(ctx, card.ID, "made by mistake", p.a))
	if _, err := p.r.Property.Owner(ctx, card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("still there: %v", err)
	}
	if d := p.details(domain.ActOwnerDeleted); d["reason"] != "made by mistake" || d["name"] != "Real Owner" {
		t.Fatalf("audit = %v", d)
	}
}

// A card that a change leaves without any record goes with that change: it holds no fact of its own.
func TestEmptyOwnerCardGoes(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	gone := func(id int64, cause string) {
		t.Helper()
		if _, err := p.r.Property.Owner(ctx, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("card %d still there: %v", id, err)
		}
		if d := p.details(domain.ActOwnerDeleted); d["cause"] != cause {
			t.Fatalf("audit = %v, want cause %s", d, cause)
		}
	}
	// The record moves to the real owner: the family member's card goes.
	o := p.own(1, "Family Member", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.s.UpdateOwnership(ctx, o.ID, domain.OwnershipInput{NewOwner: &domain.OwnerInput{Name: ptrOf("Real Owner")}}, p.a)
	p.must(err)
	gone(o.OwnerID, domain.OwnershipTarget(o.ID))

	// A card with another record stays.
	a := p.own(2, "Two Flats", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	b, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 3), OwnerID: &a.OwnerID,
		Share: &domain.Share{Num: 1, Den: 2}, ValidFrom: ptrOf("2020-01-01")}, p.a)
	p.must(err)
	_, err = p.s.UpdateOwnership(ctx, b.ID, domain.OwnershipInput{NewOwner: &domain.OwnerInput{Name: ptrOf("Buyer")}}, p.a)
	p.must(err)
	if _, err := p.r.Property.Owner(ctx, a.OwnerID); err != nil {
		t.Fatalf("card with a record left = %v", err)
	}

	// A pending record deleted as a mistake takes its empty card along.
	m := p.own(4, "Typo Name", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	p.must(p.s.DeleteOwnership(ctx, m.ID, "typed by mistake", p.a))
	gone(m.OwnerID, domain.OwnershipTarget(m.ID))

	// So does a power of attorney's grantor.
	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: p.apt(p.house, 5), Grantor: ptrOf("Grantor Sample"), RepName: ptrOf("Rep Sample"), Scope: ptrOf("vote"),
		ValidFrom: ptrOf("2026-01-01")}, p.a)
	p.must(err)
	p.must(p.s.DeletePOA(ctx, poa.ID, "typed by mistake", p.a))
	gone(poa.OwnerID, domain.POATarget(poa.ID))
}

// The owners search finds a name in any case and script: SQLite's own lower() only folds ASCII.
func TestOwnersSearchCyrillicCase(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	card, err := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Ножко Олена"), Notes: ptrOf("Живе в Ірпені")}, p.a)
	p.must(err)
	for _, q := range []string{"но", "НОЖ", "олена ножко", "ірпен"} {
		list, total, err := p.s.Owners(ctx, domain.OwnerFilter{Query: q})
		p.must(err)
		if total != 1 || list[0].ID != card.ID {
			t.Fatalf("%q found %+v", q, list)
		}
	}
}

// One scan backs any number of records by linking it: a second copy of a file on the premise is refused.
func TestUploadRefusesACopy(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	a := p.own(1, "Family Member", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	p.upload(1, pdfBytes, a.ID)
	_, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocExtract, FileName: "again.pdf",
		Data: pdfBytes}, p.a)
	if !field(err, "file", "already_uploaded") {
		t.Fatalf("second copy = %v", err)
	}
	// Another premise may hold the same file.
	if _, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 2), Kind: domain.DocExtract, FileName: "extract.pdf",
		Data: pdfBytes}, p.a); err != nil {
		t.Fatalf("same file on another premise = %v", err)
	}
}
