package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Residents' ownership documents in the cabinet (design §11). A resident sees their own records and, as a
// co-owner, only how many owners are verified: no other owner's name, share, document or id.
func registerPropertyCabinet(h handlerCtx) {
	m := h.s.API()
	m.Handle("GET /api/v1/me/property", RequireUser(http.HandlerFunc(h.myProperty)))
	m.Handle("POST /api/v1/me/property/submissions", RequireUser(http.HandlerFunc(h.submitProperty)))
	m.Handle("DELETE /api/v1/me/property/{kind}/{id}", RequireUser(http.HandlerFunc(h.withdrawProperty)))
}

// maxSubmissionBody caps a submission: five files of 10 MB and the form fields.
const maxSubmissionBody = 5*domain.MaxDocumentSize + 256<<10

type myDocumentDTO struct {
	ID       int64               `json:"id"`
	Kind     domain.DocumentKind `json:"kind"`
	FileName string              `json:"fileName"`
	Size     int64               `json:"size"`
}

// myRecordDTO is a record as its resident sees it. Grantor and Scope are set for a power of attorney, Share for
// an ownership.
type myRecordDTO struct {
	Kind         domain.SubmissionKind `json:"kind"`
	ID           int64                 `json:"id"`
	State        domain.RecordState    `json:"state"`
	RejectReason string                `json:"rejectReason"`
	FromCabinet  bool                  `json:"fromCabinet"`
	Share        string                `json:"share,omitempty"`
	Grantor      string                `json:"grantor,omitempty"`
	Scope        string                `json:"scope,omitempty"`
	ValidFrom    string                `json:"validFrom"`
	ValidTo      *string               `json:"validTo"`
	Documents    []myDocumentDTO       `json:"documents"`
	Withdrawable bool                  `json:"withdrawable"`
	// Fields are the additional fields of an ownership the owner may see (#382).
	Fields    []myFieldDTO `json:"fields"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

type myFieldDTO struct {
	Names   domain.LocalizedText `json:"names"`
	Type    domain.FieldType     `json:"type"`
	Options []domain.FieldOption `json:"options"`
	Value   any                  `json:"value"`
}

func toMyRecord(r domain.MyRecord, fields map[int64][]domain.SelfValue) myRecordDTO {
	d := myRecordDTO{Kind: r.Kind, Documents: make([]myDocumentDTO, 0, len(r.Documents)), Withdrawable: r.Withdrawable,
		Fields: []myFieldDTO{}}
	if o := r.Ownership; o != nil {
		for _, f := range fields[o.ID] {
			opts := f.Options
			if opts == nil {
				opts = []domain.FieldOption{}
			}
			d.Fields = append(d.Fields, myFieldDTO{Names: f.Names, Type: f.Type, Options: opts, Value: f.Value})
		}
	}
	if o := r.Ownership; o != nil {
		d.ID, d.State, d.RejectReason, d.Share, d.ValidFrom, d.ValidTo = o.ID, o.State, o.RejectReason, o.Share.String(), o.ValidFrom, o.ValidTo
		d.FromCabinet, d.CreatedAt, d.UpdatedAt = o.Source == domain.RecordFromCabinet, o.CreatedAt, o.UpdatedAt
	} else {
		p := r.POA
		d.ID, d.State, d.RejectReason, d.Grantor, d.Scope, d.ValidFrom, d.ValidTo = p.ID, p.State, p.RejectReason, r.OwnerName, p.Scope, p.ValidFrom, p.ValidTo
		d.FromCabinet, d.CreatedAt, d.UpdatedAt = p.Source == domain.RecordFromCabinet, p.CreatedAt, p.UpdatedAt
	}
	for _, doc := range r.Documents {
		d.Documents = append(d.Documents, myDocumentDTO{ID: doc.ID, Kind: doc.Kind, FileName: doc.FileName, Size: doc.Size})
	}
	return d
}

type myPremiseDTO struct {
	PremiseID int64              `json:"premiseId"`
	Resident  bool               `json:"resident"`
	HouseName string             `json:"houseName"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
	Records   []myRecordDTO      `json:"records"`
	Summary   *coOwnersDTO       `json:"summary"`
}

type coOwnersDTO struct {
	Verified int `json:"verified"`
	Total    int `json:"total"`
}

func (h handlerCtx) myProperty(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	mine, err := h.api.Property.Mine(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	ids := make([]int64, len(mine))
	for i, p := range mine {
		ids[i] = p.PremiseID
	}
	premises, err := h.api.Stock.PremisesByID(r.Context(), ids)
	if err != nil {
		h.fail(w, err)
		return
	}
	var fields map[int64][]domain.SelfValue
	if h.api.Fields != nil {
		var oids []int64
		for _, p := range mine {
			for _, rec := range p.Records {
				if rec.Ownership != nil {
					oids = append(oids, rec.Ownership.ID)
				}
			}
		}
		if fields, err = h.api.Fields.SelfValues(r.Context(), oids); err != nil {
			h.fail(w, err)
			return
		}
	}
	out := make([]myPremiseDTO, 0, len(mine))
	for _, p := range mine {
		pr := premises[p.PremiseID]
		d := myPremiseDTO{PremiseID: p.PremiseID, Resident: p.Resident, HouseName: n.houses[pr.HouseID].Name, Number: pr.Number, Type: pr.Type,
			Records: make([]myRecordDTO, 0, len(p.Records))}
		for _, rec := range p.Records {
			d.Records = append(d.Records, toMyRecord(rec, fields))
		}
		if p.Summary != nil {
			d.Summary = &coOwnersDTO{Verified: p.Summary.Verified, Total: p.Summary.Total}
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"premises": out})
}

// formInt reads an optional whole number of a form; "" is nil.
func formInt(r *http.Request, name string, v validationFields, field string) *int {
	raw := r.FormValue(name)
	if raw == "" {
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		v[field] = "invalid"
		return nil
	}
	return &n
}

// formDay reads an optional date of a form; "" is nil.
func formDay(r *http.Request, name string) *string {
	if raw := r.FormValue(name); raw != "" {
		return &raw
	}
	return nil
}

// submitProperty takes a multipart form: premiseId, kind (ownership | poa), shareNum, shareDen, validFrom,
// validTo, documentKind, grantor, scope, attestationDocumentId and 1–5 "files".
func (h handlerCtx) submitProperty(w http.ResponseWriter, r *http.Request) {
	// The module check comes first, so a turned-off module never reads the files.
	if err := h.api.Modules.Require(r.Context(), domain.PropertyCode); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxSubmissionBody)
	if err := r.ParseMultipartForm(maxUpload); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"files": "size"}})
			return
		}
		h.fail(w, errBadRequest)
		return
	}
	v := validationFields{}
	premise, err := strconv.ParseInt(r.FormValue("premiseId"), 10, 64)
	if err != nil || premise <= 0 {
		v["premiseId"] = "invalid"
	}
	in := domain.SubmissionInput{PremiseID: premise, Kind: domain.SubmissionKind(r.FormValue("kind")), ValidFrom: formDay(r, "validFrom"),
		ValidTo: formDay(r, "validTo"), DocumentKind: domain.DocumentKind(r.FormValue("documentKind")), Grantor: r.FormValue("grantor"),
		Scope: r.FormValue("scope")}
	if a := r.FormValue("attestationDocumentId"); a != "" {
		if in.AttestationDocumentID, err = strconv.ParseInt(a, 10, 64); err != nil {
			v["attestation"] = "invalid"
		}
	}
	if in.Kind == domain.SubmitOwnership {
		num, den := formInt(r, "shareNum", v, "share"), formInt(r, "shareDen", v, "share")
		if num != nil && den != nil {
			in.Share = &domain.Share{Num: *num, Den: *den}
		}
	}
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			h.fail(w, errBadRequest)
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, domain.MaxDocumentSize+1))
		_ = f.Close()
		if err != nil {
			h.fail(w, errBadRequest)
			return
		}
		in.Files = append(in.Files, domain.SubmissionFile{Name: fh.Filename, Data: data})
	}
	rec, err := h.api.Property.Submit(r.Context(), u.ID, in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toMyRecord(rec, nil))
}

func (h handlerCtx) withdrawProperty(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	kind := domain.SubmissionKind(r.PathValue("kind"))
	id, err := pathID(r, "id")
	if err != nil || (kind != domain.SubmitOwnership && kind != domain.SubmitPOA) {
		h.fail(w, domain.ErrNotFound)
		return
	}
	if err := h.api.Property.Withdraw(r.Context(), u.ID, kind, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
