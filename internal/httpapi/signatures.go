package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

// The documents for signature (#464). The panel's routes need signatures.manage; a signer reaches only the documents
// they must sign, through /me.

func registerSignaturesCabinet(h handlerCtx) {
	if h.api.Signatures == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/signatures", RequireUser(http.HandlerFunc(h.mySignDocs)))
	m.Handle("GET /api/v1/me/signatures/{id}", RequireUser(http.HandlerFunc(h.mySignDoc)))
	m.Handle("GET /api/v1/me/signatures/{id}/document", RequireUser(http.HandlerFunc(h.mySignPDF)))
	m.Handle("POST /api/v1/me/signatures/{id}/sign", RequireUser(http.HandlerFunc(h.signDoc)))
}

func registerSignaturesAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Signatures == nil {
		return
	}
	p := domain.PermSignaturesManage
	routes["GET /api/v1/admin/signatures"] = adminRoute{p, h.signDocs}
	routes["POST /api/v1/admin/signatures"] = adminRoute{p, h.createSignDoc}
	routes["GET /api/v1/admin/signatures/{id}"] = adminRoute{p, h.getSignDoc}
	routes["PUT /api/v1/admin/signatures/{id}/signers"] = adminRoute{p, h.setSigners}
	routes["POST /api/v1/admin/signatures/{id}/cancel"] = adminRoute{p, h.cancelSignDoc}
	routes["POST /api/v1/admin/signatures/{id}/signatures/{sig}/review"] = adminRoute{p, h.reviewSignature}
	routes["GET /api/v1/admin/signatures/{id}/files/{file}"] = adminRoute{p, h.signFile}
	routes["GET /api/v1/admin/signatures/{id}/bundle"] = adminRoute{p, h.signBundle}
	routes["GET /api/v1/admin/signatures/{id}/copy"] = adminRoute{p, h.signCopy}
	routes["DELETE /api/v1/admin/signatures/identities/{user}"] = adminRoute{p, h.forgetSignIdentity}
}

// ---- DTOs ----

type signDocDTO struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Note        string     `json:"note"`
	State       string     `json:"state"`
	SHA256      string     `json:"sha256"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt"`
	CancelledAt *time.Time `json:"cancelledAt"`
	Signers     int        `json:"signers"`
	Signed      int        `json:"signed"`
	Confirm     int        `json:"confirm"`
	Source      string     `json:"source"`
}

func toSignDoc(d domain.SignDocument) signDocDTO {
	return signDocDTO{ID: d.ID, Title: d.Title, Note: d.Note, State: d.State, SHA256: d.SHA256, CreatedAt: d.CreatedAt,
		CompletedAt: d.CompletedAt, CancelledAt: d.CancelledAt, Source: d.Source}
}

func toSignSummary(s domain.SignDocSummary) signDocDTO {
	d := toSignDoc(s.SignDocument)
	d.Signers, d.Signed, d.Confirm = s.Signers, s.Signed, s.Confirm
	return d
}

type signFileDTO struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	FileName   string    `json:"fileName"`
	Size       int64     `json:"size"`
	SHA256     string    `json:"sha256"`
	UploadedAt time.Time `json:"uploadedAt"`
}

func toSignFile(f domain.SignFile) signFileDTO {
	return signFileDTO{ID: f.ID, Kind: f.Kind, FileName: f.FileName, Size: f.Size, SHA256: f.SHA256, UploadedAt: f.UploadedAt}
}

type signatureDTO struct {
	ID          int64      `json:"id"`
	SignerID    int64      `json:"signerId"`
	FileID      int64      `json:"fileId"`
	Status      string     `json:"status"`
	Reason      string     `json:"reason"`
	Detail      string     `json:"detail"`
	Format      string     `json:"format"`
	CertName    string     `json:"certName"`
	CertIssuer  string     `json:"certIssuer"`
	CertSerial  string     `json:"certSerial"`
	Qualified   bool       `json:"qualified"`
	QSCD        bool       `json:"qscd"`
	SigningTime *time.Time `json:"signingTime"`
	UploadedAt  time.Time  `json:"uploadedAt"`
	CheckedAt   *time.Time `json:"checkedAt"`
	NextCheckAt *time.Time `json:"nextCheckAt"`
	ReviewedAt  *time.Time `json:"reviewedAt"`
}

func toSignature(g domain.SignSignature) signatureDTO {
	return signatureDTO{ID: g.ID, SignerID: g.SignerID, FileID: g.FileID, Status: g.Status, Reason: g.Reason, Detail: g.Detail,
		Format: g.Format, CertName: g.CertName, CertIssuer: g.CertIssuer, CertSerial: g.CertSerial, Qualified: g.Qualified,
		QSCD: g.QSCD, SigningTime: g.SigningTime, UploadedAt: g.UploadedAt, CheckedAt: g.CheckedAt, NextCheckAt: g.NextCheckAt,
		ReviewedAt: g.ReviewedAt}
}

type signerDTO struct {
	ID     int64  `json:"id"`
	UserID *int64 `json:"userId"`
	Name   string `json:"name"`
	// For a signature waiting for confirmation: the person's name now and the names on their owner records.
	PersonName string   `json:"personName,omitempty"`
	OwnerNames []string `json:"ownerNames,omitempty"`
	// Identity is the certificate name confirmed for the person before ("" when none).
	Identity string `json:"identity"`
}

type signDocViewDTO struct {
	signDocDTO
	File       signFileDTO    `json:"file"`
	SignersOf  []signerDTO    `json:"signerList"`
	Signatures []signatureDTO `json:"signatures"`
	Files      []signFileDTO  `json:"files"`
}

func (h handlerCtx) toSignView(r *http.Request, v domain.SignDocView) (signDocViewDTO, error) {
	out := signDocViewDTO{signDocDTO: toSignDoc(v.SignDocument), File: toSignFile(v.File), SignersOf: []signerDTO{},
		Signatures: []signatureDTO{}, Files: []signFileDTO{}}
	confirm := map[int64]bool{}
	signed := map[int64]bool{}
	for _, g := range v.Signatures {
		out.Signatures = append(out.Signatures, toSignature(g))
		switch g.Status {
		case domain.SigConfirm:
			confirm[g.SignerID] = true
			out.Confirm++
		case domain.SigValid:
			signed[g.SignerID] = true
		}
	}
	for _, sg := range v.Signers {
		d := signerDTO{ID: sg.ID, UserID: sg.UserID, Name: sg.Name}
		if sg.UserID != nil {
			id, err := h.api.Signatures.Identity(r.Context(), *sg.UserID)
			if err != nil {
				return out, err
			}
			if id != nil {
				d.Identity = id.CertName
			}
			if confirm[sg.ID] {
				if d.PersonName, d.OwnerNames, err = h.api.Signatures.PersonNames(r.Context(), *sg.UserID); err != nil {
					return out, err
				}
			}
		}
		out.SignersOf = append(out.SignersOf, d)
	}
	out.Signers, out.Signed = len(v.Signers), len(signed)
	for _, f := range v.Files {
		out.Files = append(out.Files, toSignFile(f))
	}
	return out, nil
}

// ---- the panel ----

func (h handlerCtx) signDocs(w http.ResponseWriter, r *http.Request) {
	docs, err := h.api.Signatures.Documents(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]signDocDTO, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSignSummary(d))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) writeSignView(w http.ResponseWriter, r *http.Request, status int, v domain.SignDocView) {
	out, err := h.toSignView(r, v)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, out)
}

// formIDs reads a list of ids written "1,2,3" (a multipart field).
func formIDs(s string) ([]int64, error) {
	out := []int64{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n <= 0 {
			return nil, errBadRequest
		}
		out = append(out, n)
	}
	return out, nil
}

// createSignDoc takes a multipart form: the PDF in "file", "title", "note", and "userIds" and "labelIds" as lists.
func (h handlerCtx) createSignDoc(w http.ResponseWriter, r *http.Request) {
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	users, err := formIDs(r.FormValue("userIds"))
	if err != nil {
		h.fail(w, err)
		return
	}
	labels, err := formIDs(r.FormValue("labelIds"))
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Signatures.Create(r.Context(), domain.SignDocInput{Title: r.FormValue("title"), Note: r.FormValue("note"),
		File: domain.UploadFile{Name: name, Data: data}, UserIDs: users, LabelIDs: labels}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignView(w, r, http.StatusCreated, v)
}

func (h handlerCtx) getSignDoc(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Signatures.View(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignView(w, r, http.StatusOK, v)
}

type setSignersDTO struct {
	Add       []int64 `json:"add"`
	AddLabels []int64 `json:"addLabels"`
	Remove    []int64 `json:"remove"`
}

func (h handlerCtx) setSigners(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in setSignersDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Signatures.SetSigners(r.Context(), id, in.Add, in.AddLabels, in.Remove, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignView(w, r, http.StatusOK, v)
}

func (h handlerCtx) cancelSignDoc(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Signatures.Cancel(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignView(w, r, http.StatusOK, v)
}

func (h handlerCtx) reviewSignature(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	sig, err := pathID(r, "sig")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if g, err := h.api.Signatures.R.Signatures.Signature(r.Context(), sig); err != nil || g.DocumentID != id {
		h.fail(w, domain.ErrNotFound)
		return
	}
	v, err := h.api.Signatures.Review(r.Context(), sig, in.Confirm, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignView(w, r, http.StatusOK, v)
}

func (h handlerCtx) forgetSignIdentity(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "user")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Signatures.ForgetIdentity(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveSignFile writes a stored file, never cached.
func serveSignFile(w http.ResponseWriter, r *http.Request, f domain.SignFile, body io.ReadCloser) {
	defer func() { _ = body.Close() }()
	disposition := "inline"
	if r.URL.Query().Get("download") != "" || f.Kind == domain.SignFileSignature {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", f.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.FileName}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

// maySeeSigned keeps how a person voted from those who only look after the signatures: a voting sheet's files need
// meetings.votes.
func (h handlerCtx) maySeeSigned(r *http.Request, id int64) error {
	d, err := h.api.Signatures.View(r.Context(), id)
	if err != nil {
		return err
	}
	if u, _ := CurrentUser(r); d.Source == domain.SignSourceMeeting && !u.Can(domain.PermMeetingsVotes) {
		return domain.ErrForbidden
	}
	return nil
}

func (h handlerCtx) signFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	fileID, err := pathID(r, "file")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.maySeeSigned(r, id); err != nil {
		h.fail(w, err)
		return
	}
	f, body, err := h.api.Signatures.OpenFile(r.Context(), id, fileID)
	if err != nil {
		h.fail(w, err)
		return
	}
	serveSignFile(w, r, f, body)
}

// signCopy is the document's copy with stamps: its pages with a line about the signatures and the verification
// sheet. It shows the signers' tax numbers, so it is made on request, journalled and never cached.
func (h handlerCtx) signCopy(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.maySeeSigned(r, id); err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignCopy(w, r, id)
}

func (h handlerCtx) writeSignCopy(w http.ResponseWriter, r *http.Request, id int64) {
	var buf bytes.Buffer
	err := h.api.Signatures.StampedCopy(r.Context(), id, h.actor(r), h.reportLocale(r), &buf)
	switch {
	case errors.Is(err, report.ErrBusy):
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
		return
	case errors.Is(err, report.ErrTimeout):
		WriteError(w, http.StatusServiceUnavailable, "report_timeout")
		return
	case errors.Is(err, domain.ErrNoCopy):
		WriteError(w, http.StatusServiceUnavailable, "copy_unavailable")
		return
	case err != nil:
		h.fail(w, err)
		return
	}
	disposition := "inline"
	if r.URL.Query().Get("download") != "" {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", "application/pdf")
	hd.Set("Content-Length", strconv.Itoa(buf.Len()))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{
		"filename": fmt.Sprintf("document-%d-signed-copy.pdf", id)}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// signBundle is a ZIP of the PDF, every valid signature and the checks' reports: what to keep or hand over.
func (h handlerCtx) signBundle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.maySeeSigned(r, id); err != nil {
		h.fail(w, err)
		return
	}
	h.writeSignBundle(w, r, id)
}

func (h handlerCtx) writeSignBundle(w http.ResponseWriter, r *http.Request, id int64) {
	v, err := h.api.Signatures.View(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	signers := map[int64]domain.SignSigner{}
	for _, sg := range v.Signers {
		signers[sg.ID] = sg
	}
	hd := w.Header()
	hd.Set("Content-Type", "application/zip")
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": fmt.Sprintf("signatures-%d.zip", v.ID)}))
	hd.Set("Cache-Control", "private, no-store")
	zw := zip.NewWriter(w)
	add := func(name string, fileID int64) error {
		f, body, err := h.api.Signatures.OpenFile(r.Context(), id, fileID)
		if err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
		out, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: f.UploadedAt})
		if err != nil {
			return err
		}
		_, err = io.Copy(out, body)
		return err
	}
	type entry struct {
		Signer      string     `json:"signer"`
		File        string     `json:"file"`
		CertName    string     `json:"certName"`
		CertIssuer  string     `json:"certIssuer"`
		CertSerial  string     `json:"certSerial"`
		Format      string     `json:"format"`
		Qualified   bool       `json:"qualified"`
		QSCD        bool       `json:"qscd"`
		SigningTime *time.Time `json:"signingTime"`
		CheckedAt   *time.Time `json:"checkedAt"`
		Report      any        `json:"report"`
	}
	summary := struct {
		Title      string    `json:"title"`
		SHA256     string    `json:"sha256"`
		State      string    `json:"state"`
		Signatures []entry   `json:"signatures"`
		Made       time.Time `json:"made"`
	}{Title: v.Title, SHA256: v.SHA256, State: v.State, Signatures: []entry{}, Made: time.Now().UTC()}
	files := map[int64]domain.SignFile{}
	for _, f := range v.Files {
		files[f.ID] = f
	}
	pdfName := "document.pdf"
	if err := add(pdfName, v.File.ID); err != nil {
		return // the headers are out: the broken ZIP says it failed
	}
	for i, g := range v.Signatures {
		if g.Status != domain.SigValid {
			continue
		}
		name := fmt.Sprintf("%s.%d.p7s", pdfName, i+1)
		if f, ok := files[g.FileID]; ok {
			switch f.ContentType {
			case domain.ContentTypePDF: // a PDF with the signature inside (PAdES)
				name = fmt.Sprintf("signed.%d.pdf", i+1)
			case domain.ContentTypeASiCE, domain.ContentTypeASiCS: // the container holds the PDF and the signature
				name = fmt.Sprintf("signed.%d.%s", i+1, f.Ext())
			case domain.ContentTypeXAdES:
				name = fmt.Sprintf("%s.%d.xml", pdfName, i+1)
			}
		}
		if err := add(name, g.FileID); err != nil {
			return
		}
		var report any
		_ = json.Unmarshal(g.Report, &report)
		summary.Signatures = append(summary.Signatures, entry{Signer: signers[g.SignerID].Name, File: name, CertName: g.CertName,
			CertIssuer: g.CertIssuer, CertSerial: g.CertSerial, Format: g.Format, Qualified: g.Qualified, QSCD: g.QSCD,
			SigningTime: g.SigningTime, CheckedAt: g.CheckedAt, Report: report})
	}
	out, err := zw.Create("verification.json")
	if err != nil {
		return
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
	_ = zw.Close()
}

// ---- the signer ----

type mySignDocDTO struct {
	signDocDTO
	File       signFileDTO    `json:"file"`
	Signatures []signatureDTO `json:"signatures"`
}

func (h handlerCtx) mySignDocs(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	docs, err := h.api.Signatures.MyDocuments(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]signDocDTO, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSignSummary(d))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) mySignDoc(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Signatures.MyDocument(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := mySignDocDTO{signDocDTO: toSignDoc(d.SignDocument), File: toSignFile(d.File), Signatures: []signatureDTO{}}
	out.Signers, out.Signed = d.Signers, d.Signed
	for _, g := range d.Signatures {
		out.Signatures = append(out.Signatures, toSignature(g))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) mySignPDF(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	f, body, err := h.api.Signatures.MyPDF(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	serveSignFile(w, r, f, body)
}

func (h handlerCtx) signDoc(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxSignatureSize)
	if !ok {
		return
	}
	g, err := h.api.Signatures.Sign(r.Context(), u, id, domain.UploadFile{Name: name, Data: data})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toSignature(g))
}
