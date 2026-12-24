package domain

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"
)

// SignedCopy is what the copy with stamps shows: the document's PDF with a line about its signatures on every
// page and a verification sheet at the end, one stamp per valid signature. The copy is for reading and printing;
// the original PDF and the signature files stay the evidence.
type SignedCopy struct {
	Lang      string
	Community string
	Location  *time.Location
	Made      time.Time

	DocID       int64
	Title       string
	SHA256      string
	State       string
	CreatedAt   time.Time
	CompletedAt *time.Time
	// Signers is how many people must sign.
	Signers int
	Stamps  []SignStamp
}

// SignStamp is one valid signature on the verification sheet. TaxID is read again from the signature file for the
// copy (it is never stored) and shown in full, as a stamp on paper shows it.
type SignStamp struct {
	// Signer is the person's name in the community.
	Signer      string
	CertName    string
	TaxID       string
	CertIssuer  string
	CertSerial  string
	Format      string
	Qualified   bool
	QSCD        bool
	PAdES       bool
	SigningTime *time.Time
	CheckedAt   *time.Time
}

// SignedCopyDrawer draws the copy with stamps over the document's PDF.
type SignedCopyDrawer interface {
	SignedCopy(ctx context.Context, w io.Writer, pdf []byte, c SignedCopy) error
}

// SignerReader reads whose a signature is from the file alone (no revocation check, no network): the tax number
// for a stamp.
type SignerReader interface {
	ReadSigner(ctx context.Context, signature, document []byte) (SignatureCheck, error)
}

// ActSignCopy is the audit action of making a copy with stamps (it shows the signers' tax numbers).
const ActSignCopy = "signatures.copy"

// ErrNoCopy means a copy with stamps cannot be drawn here (no drawer or engine).
var ErrNoCopy = errors.New("signatures: copies with stamps are not available")

// StampedCopy writes the document's copy with stamps in the person's language (locale) and records who made it.
func (s *SignatureService) StampedCopy(ctx context.Context, id int64, a Actor, locale string, w io.Writer) error {
	v, err := s.View(ctx, id)
	if err != nil {
		return err
	}
	reader, ok := s.Verifier.(SignerReader)
	if s.Copies == nil || !ok || s.Store == nil {
		return ErrNoCopy
	}
	_, pdf, err := s.readFile(ctx, id, v.File.ID)
	if err != nil {
		return err
	}
	lang := s.locale(ctx)
	if s.I18n != nil && locale != "" {
		lang = s.I18n.Pick(locale, lang)
	}
	names := map[int64]string{}
	for _, sg := range v.Signers {
		names[sg.ID] = sg.Name
		if sg.Role == SignerSurveyor && s.I18n != nil {
			names[sg.ID] = s.I18n.T(lang, "report.signcopy.stamp.surveyor", map[string]any{"Name": sg.Name}, nil)
		}
	}
	c := SignedCopy{Lang: lang, Location: s.zone(), Made: s.Now(), DocID: v.ID, Title: v.Title, SHA256: v.SHA256,
		State: v.State, CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt, Signers: len(v.Signers)}
	if site, err := s.R.Site.Get(ctx); err == nil {
		c.Community = reportCommunity(site, lang)
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	for _, g := range v.Signatures {
		if g.Status != SigValid {
			continue
		}
		f, sig, err := s.readFile(ctx, id, g.FileID)
		if err != nil {
			return err
		}
		st := SignStamp{Signer: names[g.SignerID], CertName: g.CertName, CertIssuer: g.CertIssuer, CertSerial: g.CertSerial,
			Format: g.Format, Qualified: g.Qualified, QSCD: g.QSCD, PAdES: f.ContentType == ContentTypePDF,
			SigningTime: g.SigningTime, CheckedAt: g.CheckedAt}
		if r, err := reader.ReadSigner(ctx, sig, pdf); err == nil {
			st.TaxID = r.TaxID
		}
		c.Stamps = append(c.Stamps, st)
	}
	var buf bytes.Buffer
	if err := s.Copies.SignedCopy(ctx, &buf, pdf, c); err != nil {
		return err
	}
	if err := s.audit(ctx, a, ActSignCopy, id, map[string]any{"stamps": len(c.Stamps)}); err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func (s *SignatureService) zone() *time.Location {
	if s.Location != nil {
		return s.Location
	}
	return time.Local
}
