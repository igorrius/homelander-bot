package domain_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// fakeVerifier answers by the signature file's text: "ok:<tax id>" passes with that person's tax number, "retry"
// cannot finish, "plain:<tax id>" passes on a certificate that is not qualified, anything else fails as a signature
// of another document. "garbage" is not a signature at all.
type fakeVerifier struct{ calls int }

func (f *fakeVerifier) VerifySignature(_ context.Context, sig, _ []byte) (domain.SignatureCheck, error) {
	f.calls++
	s, pades := strings.CutPrefix(string(sig), "%PDF-1.7 signed ") // a signed PDF (PAdES)
	at := time.Date(2026, 11, 27, 11, 0, 0, 0, time.UTC)
	c := domain.SignatureCheck{Format: "CAdES-T", CertName: "Іваненко Іван", CertIssuer: "КНЕДП Дія", CertSerial: "01",
		SigningTime: &at, Qualified: true, QSCD: true, Report: []byte(`{"ok":true}`)}
	switch {
	case s == "garbage":
		return c, errors.New("not a signature")
	case s == "retry":
		c.Outcome = domain.CheckRetry
	case strings.HasPrefix(s, "ok:"):
		c.Outcome, c.TaxID = domain.CheckPassed, s[3:]
	case strings.HasPrefix(s, "plain:"):
		c.Outcome, c.TaxID, c.Qualified = domain.CheckPassed, s[6:], false
	default:
		c.Outcome, c.Reason = domain.CheckFailed, domain.SigReasonOtherDocument
	}
	c.PAdES = pades
	return c, nil
}

// ReadSigner reads the tax number back, as the engine reads it from the file.
func (f *fakeVerifier) ReadSigner(ctx context.Context, sig, doc []byte) (domain.SignatureCheck, error) {
	c, err := f.VerifySignature(ctx, sig, doc)
	f.calls--
	return c, err
}

type signEnv struct {
	*env
	svc     *domain.SignatureService
	ver     *fakeVerifier
	admin   domain.User
	a, b, c domain.User
	label   domain.Label
}

const testPDF = "%PDF-1.7\n1 0 obj << >> endobj\n%%EOF\n"

func newSignEnv(t *testing.T) *signEnv {
	t.Helper()
	e := newEnv(t)
	s := &signEnv{env: e, ver: &fakeVerifier{}}
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now}
	s.svc = &domain.SignatureService{R: e.r, Now: e.clock.Now, Modules: mods, Store: docstore.New(t.TempDir()),
		Verifier: s.ver, Secret: []byte("test-secret")}
	mods.Defs = []domain.ModuleDef{on(s.svc.Def())}
	e.mkRole("signatures", domain.PermSignaturesManage)
	s.admin = e.get(e.mkUser("+380500000100", holding("signatures")).ID)
	s.a = e.mkResident("+380500000001", e.apt(e.house, 1))
	s.b = e.mkResident("+380500000002", e.apt(e.house, 2))
	s.c = e.mkResident("+380500000003", e.apt(e.house, 3))
	s.label = domain.Label{Name: "Board"}
	if err := e.r.Labels.Create(ctx, &s.label); err != nil {
		t.Fatal(err)
	}
	for _, u := range []domain.User{s.b, s.c} {
		if err := e.r.Labels.Bind(ctx, s.label.ID, domain.LabelTarget{Type: domain.TargetUser, ID: u.ID}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *signEnv) create(userIDs []int64, labelIDs []int64) domain.SignDocView {
	s.t.Helper()
	v, err := s.svc.Create(ctx, domain.SignDocInput{Title: "  Протокол  №1 ", File: domain.UploadFile{Name: "p.pdf",
		Data: []byte(testPDF)}, UserIDs: userIDs, LabelIDs: labelIDs}, actor(s.admin))
	if err != nil {
		s.t.Fatal(err)
	}
	return v
}

func (s *signEnv) sign(u domain.User, id int64, body string) domain.SignSignature {
	s.t.Helper()
	g, err := s.svc.Sign(ctx, u, id, domain.UploadFile{Name: "p.pdf.p7s", Data: []byte(body)})
	if err != nil {
		s.t.Fatal(err)
	}
	return g
}

func (s *signEnv) state(id int64) string {
	s.t.Helper()
	v, err := s.svc.View(ctx, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return v.State
}

func TestSignCreateExpandsLabels(t *testing.T) {
	s := newSignEnv(t)
	v := s.create([]int64{s.a.ID, s.b.ID}, []int64{s.label.ID})
	if v.Title != "Протокол №1" || v.State != domain.SignDocOpen || len(v.Signers) != 3 || v.File.Kind != domain.SignFileDocument {
		t.Fatalf("%+v", v)
	}
	// The label changes later: the signers do not.
	if err := s.r.Labels.Unbind(ctx, s.label.ID, domain.LabelTarget{Type: domain.TargetUser, ID: s.c.ID}); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.svc.View(ctx, v.ID); len(v.Signers) != 3 {
		t.Fatalf("signers %d", len(v.Signers))
	}
}

func TestSignCreateRefuses(t *testing.T) {
	s := newSignEnv(t)
	for name, in := range map[string]domain.SignDocInput{
		"no title":   {File: domain.UploadFile{Data: []byte(testPDF)}, UserIDs: []int64{s.a.ID}},
		"no signers": {Title: "x", File: domain.UploadFile{Data: []byte(testPDF)}},
		"not a pdf":  {Title: "x", File: domain.UploadFile{Data: []byte("\x89PNG\r\n\x1a\n0000")}, UserIDs: []int64{s.a.ID}},
		"no file":    {Title: "x", UserIDs: []int64{s.a.ID}},
	} {
		var ve *domain.ValidationError
		if _, err := s.svc.Create(ctx, in, actor(s.admin)); !errors.As(err, &ve) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestSignFirstSignatureIsConfirmedThenMatched(t *testing.T) {
	s := newSignEnv(t)
	d1 := s.create([]int64{s.a.ID}, nil)
	g := s.sign(s.a, d1.ID, "ok:1234567890")
	if g.Status != domain.SigConfirm || g.TaxHash != "" || g.Report != nil {
		t.Fatalf("first: %+v", g)
	}
	// Nobody confirms their own certificate.
	if _, err := s.svc.Review(ctx, g.ID, true, actor(s.a)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("own: %v", err)
	}
	v, err := s.svc.Review(ctx, g.ID, true, actor(s.admin))
	if err != nil {
		t.Fatal(err)
	}
	if v.State != domain.SignDocSigned || v.Signatures[0].Status != domain.SigValid || v.CompletedAt == nil {
		t.Fatalf("%+v", v)
	}
	id, err := s.svc.Identity(ctx, s.a.ID)
	if err != nil || id == nil || id.CertName != "Іваненко Іван" || id.TaxHash == "1234567890" {
		t.Fatalf("identity %+v %v", id, err)
	}
	// The next document: matched at once; a certificate with another number is refused.
	d2 := s.create([]int64{s.a.ID, s.b.ID}, nil)
	if g := s.sign(s.a, d2.ID, "ok:0000000000"); g.Status != domain.SigRejected || g.Reason != domain.SigReasonOtherPerson {
		t.Fatalf("other: %+v", g)
	}
	if g := s.sign(s.a, d2.ID, "ok:1234567890"); g.Status != domain.SigValid {
		t.Fatalf("again: %+v", g)
	}
	// One signature each: a second upload is refused while the first stands.
	if _, err := s.svc.Sign(ctx, s.a, d2.ID, domain.UploadFile{Data: []byte("ok:1234567890")}); err == nil {
		t.Fatal("second signature taken")
	}
	// b signs with a's certificate: it is a's, not b's.
	if g := s.sign(s.b, d2.ID, "ok:1234567890"); g.Status != domain.SigRejected || g.Reason != domain.SigReasonOtherPerson {
		t.Fatalf("b with a's: %+v", g)
	}
	if s.state(d2.ID) != domain.SignDocOpen {
		t.Fatal("signed too early")
	}
}

func TestSignRejections(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	for body, reason := range map[string]string{
		"other":            domain.SigReasonOtherDocument,
		"plain:1234567890": domain.SigReasonNotQualified,
		"ok:":              domain.SigReasonNoTaxID,
	} {
		if g := s.sign(s.a, d.ID, body); g.Status != domain.SigRejected || g.Reason != reason {
			t.Fatalf("%s: %+v", body, g)
		}
	}
	var ve *domain.ValidationError
	if _, err := s.svc.Sign(ctx, s.a, d.ID, domain.UploadFile{Data: []byte("garbage")}); !errors.As(err, &ve) {
		t.Fatalf("garbage: %v", err)
	}
	// Someone who is not a signer does not see the document.
	if _, err := s.svc.Sign(ctx, s.b, d.ID, domain.UploadFile{Data: []byte("ok:1")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
}

func TestSignRetryAndRecheck(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	g := s.sign(s.a, d.ID, "retry")
	if g.Status != domain.SigChecking || g.NextCheckAt == nil {
		t.Fatalf("%+v", g)
	}
	if n, err := s.svc.RecheckDue(ctx); err != nil || n != 0 {
		t.Fatalf("not due yet: %d %v", n, err)
	}
	s.clock.Advance(domain.SignatureRetry)
	if n, err := s.svc.RecheckDue(ctx); err != nil || n != 1 {
		t.Fatalf("due: %d %v", n, err)
	}
	v, _ := s.svc.View(ctx, d.ID)
	if v.Signatures[0].Status != domain.SigChecking || v.Signatures[0].CheckAttempts != 2 {
		t.Fatalf("%+v", v.Signatures[0])
	}
	// While it checks, another upload waits.
	if _, err := s.svc.Sign(ctx, s.a, d.ID, domain.UploadFile{Data: []byte("ok:1")}); err == nil {
		t.Fatal("upload while checking")
	}
	// Cancelling the document settles it.
	if _, err := s.svc.Cancel(ctx, d.ID, actor(s.admin)); err != nil {
		t.Fatal(err)
	}
	v, _ = s.svc.View(ctx, d.ID)
	if v.State != domain.SignDocCancelled || v.Signatures[0].Status != domain.SigRejected || v.Signatures[0].Reason != domain.SigReasonClosed {
		t.Fatalf("%+v", v)
	}
	if docs, _ := s.svc.MyDocuments(ctx, s.a); len(docs) != 0 {
		t.Fatalf("cancelled listed: %d", len(docs))
	}
}

func TestSignSignersFrozenOnceSigned(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	v, err := s.svc.SetSigners(ctx, d.ID, []int64{s.b.ID}, nil, []int64{s.a.ID}, actor(s.admin))
	if err != nil || len(v.Signers) != 1 || *v.Signers[0].UserID != s.b.ID {
		t.Fatalf("%+v %v", v.Signers, err)
	}
	s.sign(s.b, d.ID, "ok:42")
	if _, err := s.svc.SetSigners(ctx, d.ID, []int64{s.c.ID}, nil, nil, actor(s.admin)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("after a signature: %v", err)
	}
}

func TestSignPendingSettledByConfirmation(t *testing.T) {
	s := newSignEnv(t)
	d1 := s.create([]int64{s.a.ID}, nil)
	d2 := s.create([]int64{s.a.ID}, nil)
	g1 := s.sign(s.a, d1.ID, "ok:77")
	if g2 := s.sign(s.a, d2.ID, "ok:77"); g2.Status != domain.SigConfirm {
		t.Fatalf("%+v", g2)
	}
	if _, err := s.svc.Review(ctx, g1.ID, true, actor(s.admin)); err != nil {
		t.Fatal(err)
	}
	if s.state(d2.ID) != domain.SignDocSigned {
		t.Fatal("the second document waits for a confirmation already given")
	}
}

func TestSignRefusedConfirmation(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	g := s.sign(s.a, d.ID, "ok:77")
	v, err := s.svc.Review(ctx, g.ID, false, actor(s.admin))
	if err != nil || v.Signatures[0].Status != domain.SigRejected || v.Signatures[0].Reason != domain.SigReasonNotConfirmed {
		t.Fatalf("%+v %v", v.Signatures, err)
	}
	if id, _ := s.svc.Identity(ctx, s.a.ID); id != nil {
		t.Fatal("identity stored")
	}
}

func TestSignFiles(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	f, body, err := s.svc.MyPDF(ctx, s.a, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	_ = body.Close()
	if string(data) != testPDF || f.ContentType != "application/pdf" {
		t.Fatalf("%q %+v", data, f)
	}
	if _, _, err := s.svc.MyPDF(ctx, s.b, d.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	g := s.sign(s.a, d.ID, "ok:5")
	if _, body, err = s.svc.OpenFile(ctx, d.ID, g.FileID); err != nil {
		t.Fatal(err)
	}
	_ = body.Close()
	docs, err := s.r.Signatures.PendingBackups(ctx, s.clock.Now(), 10)
	if err != nil || len(docs) != 2 || docs[1].Ext() != "p7s" {
		t.Fatalf("backups %+v %v", docs, err)
	}
}
