package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The property module's admin routes. Nothing of it is served to residents, the site, the data space or MCP.
func registerProperty(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/property/queue"] = adminRoute{domain.PermPropertyManage, h.propertyQueue}
	routes["GET /api/v1/admin/property/states"] = adminRoute{domain.PermPropertyManage, h.propertyStates}
	routes["GET /api/v1/admin/premises/{id}/property"] = adminRoute{domain.PermPropertyManage, h.premiseProperty}
	routes["GET /api/v1/admin/property/owners"] = adminRoute{domain.PermPropertyManage, h.listOwners}
	routes["POST /api/v1/admin/property/owners"] = adminRoute{domain.PermPropertyManage, h.createOwner}
	routes["GET /api/v1/admin/property/owners/{id}"] = adminRoute{domain.PermPropertyManage, h.ownerCard}
	routes["PATCH /api/v1/admin/property/owners/{id}"] = adminRoute{domain.PermPropertyManage, h.patchOwner}
	routes["DELETE /api/v1/admin/property/owners/{id}"] = adminRoute{domain.PermPropertyManage, h.deleteOwner}
	routes["GET /api/v1/admin/property/owners/{id}/tax-id"] = adminRoute{domain.PermPropertySensitive, h.revealOwnerTaxID}
	routes["PUT /api/v1/admin/property/owners/{id}/tax-id"] = adminRoute{domain.PermPropertySensitive, h.setOwnerTaxID}
	routes["GET /api/v1/admin/property/owners/{id}/suggestions"] = adminRoute{domain.PermPropertyManage, h.ownerSuggestions}
	routes["POST /api/v1/admin/property/ownerships"] = adminRoute{domain.PermPropertyManage, h.createOwnership}
	routes["PATCH /api/v1/admin/property/ownerships/{id}"] = adminRoute{domain.PermPropertyManage, h.patchOwnership}
	routes["POST /api/v1/admin/property/ownerships/{id}/verify"] = adminRoute{domain.PermPropertyManage, h.verifyOwnership}
	routes["POST /api/v1/admin/property/ownerships/{id}/reject"] = adminRoute{domain.PermPropertyManage, h.rejectOwnership}
	routes["DELETE /api/v1/admin/property/ownerships/{id}"] = adminRoute{domain.PermPropertyManage, h.deleteOwnership}
	routes["PUT /api/v1/admin/property/ownerships/{id}/fields"] = adminRoute{domain.PermPropertyManage, h.setOwnershipFields}
	routes["POST /api/v1/admin/property/poas"] = adminRoute{domain.PermPropertyManage, h.createPOA}
	routes["PATCH /api/v1/admin/property/poas/{id}"] = adminRoute{domain.PermPropertyManage, h.patchPOA}
	routes["POST /api/v1/admin/property/poas/{id}/verify"] = adminRoute{domain.PermPropertyManage, h.verifyPOA}
	routes["POST /api/v1/admin/property/poas/{id}/reject"] = adminRoute{domain.PermPropertyManage, h.rejectPOA}
	routes["DELETE /api/v1/admin/property/poas/{id}"] = adminRoute{domain.PermPropertyManage, h.deletePOA}
	routes["POST /api/v1/admin/premises/{id}/documents"] = adminRoute{domain.PermPropertyManage, h.uploadDocument}
	routes["GET /api/v1/admin/property/documents/{id}/file"] = adminRoute{domain.PermPropertyManage, h.documentFile}
	routes["PUT /api/v1/admin/property/documents/{id}/links"] = adminRoute{domain.PermPropertyManage, h.setDocumentLinks}
	routes["DELETE /api/v1/admin/property/documents/{id}"] = adminRoute{domain.PermPropertyManage, h.deleteDocument}
	registerPropertyExport(h, routes)
}

// documentCSP lets the admin panel show a document in a frame of its own origin; nothing in it runs scripts.
const documentCSP = "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'"

type ownerDTO struct {
	ID       int64            `json:"id"`
	Kind     domain.OwnerKind `json:"kind"`
	Name     string           `json:"name"`
	UserID   *int64           `json:"userId"`
	UserName string           `json:"userName"`
	Notes    string           `json:"notes"`
	// Premises counts the premises the owner has records on.
	Premises int `json:"premises"`
	// HasTaxID says the card has a taxpayer number; the number itself comes only from GET …/tax-id (property.sensitive).
	HasTaxID  bool      `json:"hasTaxId"`
	CreatedAt time.Time `json:"createdAt"`
}

// owner converts an owner party. A person entered without a name is named by their phone (a cabinet submission of
// a nameless user): masked without people.contacts.
func (n *namer) owner(ctx context.Context, o domain.Owner) ownerDTO {
	d := ownerDTO{ID: o.ID, Kind: o.Kind, Name: domain.MaskIfPhone(n.viewer, o.Name), UserID: o.UserID, Notes: o.Notes, Premises: o.Premises, HasTaxID: o.HasTaxID, CreatedAt: o.CreatedAt}
	if o.UserID != nil {
		d.UserName = n.userName(ctx, *o.UserID)
	}
	return d
}

func (n *namer) ref(ctx context.Context, id *int64) *userRef {
	if id == nil {
		return nil
	}
	return &userRef{ID: *id, Name: n.userName(ctx, *id)}
}

// checkDTO is the check part of a record.
type checkDTO struct {
	State        domain.RecordState `json:"state"`
	VerifiedBy   *userRef           `json:"verifiedBy"`
	VerifiedAt   *time.Time         `json:"verifiedAt"`
	RejectReason string             `json:"rejectReason"`
	// Source is where the record was entered: "admin" (the panel) or "cabinet" (a resident's submission).
	Source      domain.RecordSource `json:"source"`
	CreatedBy   *userRef            `json:"createdBy"`
	DocumentIDs []int64             `json:"documentIds"`
	CreatedAt   time.Time           `json:"createdAt"`
	UpdatedAt   time.Time           `json:"updatedAt"`
}

func (n *namer) check(ctx context.Context, state domain.RecordState, by *int64, at *time.Time, reason string, source domain.RecordSource,
	createdBy *int64, docs []int64, created, updated time.Time) checkDTO {
	return checkDTO{State: state, VerifiedBy: n.ref(ctx, by), VerifiedAt: at, RejectReason: reason, Source: source, CreatedBy: n.ref(ctx, createdBy),
		DocumentIDs: docs, CreatedAt: created, UpdatedAt: updated}
}

type ownershipDTO struct {
	ID        int64   `json:"id"`
	PremiseID int64   `json:"premiseId"`
	OwnerID   int64   `json:"ownerId"`
	Share     string  `json:"share"`
	ShareNum  int     `json:"shareNum"`
	ShareDen  int     `json:"shareDen"`
	ValidFrom string  `json:"validFrom"`
	ValidTo   *string `json:"validTo"`
	// Fields are the record's custom field values by code (#382).
	Fields domain.RecordValues `json:"fields"`
	checkDTO
}

func (n *namer) ownership(ctx context.Context, o domain.Ownership) ownershipDTO {
	d := ownershipDTO{ID: o.ID, PremiseID: o.PremiseID, OwnerID: o.OwnerID, Share: o.Share.String(), ShareNum: o.Share.Num,
		ShareDen: o.Share.Den, ValidFrom: o.ValidFrom, ValidTo: o.ValidTo, Fields: domain.RecordValues{},
		checkDTO: n.check(ctx, o.State, o.VerifiedBy, o.VerifiedAt, o.RejectReason, o.Source, o.CreatedBy, o.DocumentIDs, o.CreatedAt, o.UpdatedAt)}
	if n.api.Fields != nil {
		if vals, err := n.api.Fields.Values(ctx, domain.FieldOnOwnership, []int64{o.ID}); err == nil && vals[o.ID] != nil {
			d.Fields = n.fieldValues(vals[o.ID])
		}
	}
	return d
}

// fieldValues returns a record's custom field values as the viewer may see them: a phone field holds a person's
// phone, masked without people.contacts (the panel sends back only the values it changed).
func (n *namer) fieldValues(v domain.RecordValues) domain.RecordValues {
	if v == nil || n.viewer.Can(domain.PermPeopleContacts) {
		return v
	}
	return domain.RecordValues(n.details(v))
}

type poaDTO struct {
	ID          int64   `json:"id"`
	PremiseID   int64   `json:"premiseId"`
	OwnerID     int64   `json:"ownerId"`
	RepUserID   *int64  `json:"repUserId"`
	RepUserName string  `json:"repUserName"`
	RepName     string  `json:"repName"`
	Scope       string  `json:"scope"`
	ValidFrom   string  `json:"validFrom"`
	ValidTo     *string `json:"validTo"`
	checkDTO
}

func (n *namer) poa(ctx context.Context, p domain.PowerOfAttorney) poaDTO {
	d := poaDTO{ID: p.ID, PremiseID: p.PremiseID, OwnerID: p.OwnerID, RepUserID: p.RepUserID, RepName: p.RepName, Scope: p.Scope,
		ValidFrom: p.ValidFrom, ValidTo: p.ValidTo,
		checkDTO: n.check(ctx, p.State, p.VerifiedBy, p.VerifiedAt, p.RejectReason, p.Source, p.CreatedBy, p.DocumentIDs, p.CreatedAt, p.UpdatedAt)}
	if p.RepUserID != nil {
		d.RepUserName = n.userName(ctx, *p.RepUserID)
	}
	return d
}

type deletedDTO struct {
	By     *userRef  `json:"by"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

type documentDTO struct {
	ID           int64               `json:"id"`
	PremiseID    int64               `json:"premiseId"`
	Kind         domain.DocumentKind `json:"kind"`
	FileName     string              `json:"fileName"`
	ContentType  string              `json:"contentType"`
	Size         int64               `json:"size"`
	UploadedBy   *userRef            `json:"uploadedBy"`
	UploadedAt   time.Time           `json:"uploadedAt"`
	Deleted      *deletedDTO         `json:"deleted"`
	BackedUp     bool                `json:"backedUp"`
	BackupDest   string              `json:"backupDest"`
	OwnershipIDs []int64             `json:"ownershipIds"`
	POAIDs       []int64             `json:"poaIds"`
}

func (n *namer) document(ctx context.Context, d domain.Document) documentDTO {
	out := documentDTO{ID: d.ID, PremiseID: d.PremiseID, Kind: d.Kind, FileName: d.FileName, ContentType: d.ContentType, Size: d.Size,
		UploadedBy: n.ref(ctx, d.UploadedBy), UploadedAt: d.UploadedAt, BackedUp: d.BackedUpAt != nil, BackupDest: d.BackupDest,
		OwnershipIDs: d.OwnershipIDs, POAIDs: d.POAIDs}
	if d.DeletedAt != nil {
		out.Deleted = &deletedDTO{By: n.ref(ctx, d.DeletedBy), At: *d.DeletedAt, Reason: d.DeleteReason}
	}
	return out
}

type sharesDTO struct {
	Day string `json:"day"`
	Sum string `json:"sum"`
	OK  bool   `json:"ok"`
}

func toShares(s domain.ShareSum) sharesDTO { return sharesDTO{Day: s.Day, Sum: s.Text(), OK: s.OK} }

// houseQuery reads ?house=<id>|common into a filter pointer (nil when absent).
func houseQuery(r *http.Request, v validationFields) *int64 {
	switch raw := r.URL.Query().Get("house"); raw {
	case "":
		return nil
	case "common":
		return new(int64)
	default:
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			v["house"] = "invalid"
			return nil
		}
		return &id
	}
}

func (h handlerCtx) propertyQueue(w http.ResponseWriter, r *http.Request) {
	v := validationFields{}
	f := domain.QueueFilter{HouseID: houseQuery(r, v)}
	f.Limit, f.Offset = page(r)
	if raw := r.URL.Query().Get("entrance"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			f.EntranceID = &id
		} else {
			v["entrance"] = "invalid"
		}
	}
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	items, total, err := h.api.Property.Queue(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		Kind      string        `json:"kind"`
		Ownership *ownershipDTO `json:"ownership"`
		POA       *poaDTO       `json:"poa"`
		Premise   premiseDTO    `json:"premise"`
		Owner     ownerDTO      `json:"owner"`
		Documents []documentDTO `json:"documents"`
		Shares    sharesDTO     `json:"shares"`
		// GrantorOwns: false for a power of attorney whose owner has no ownership record on the premise.
		GrantorOwns bool `json:"grantorOwns"`
	}
	ctx := r.Context()
	out := make([]item, 0, len(items))
	for _, x := range items {
		it := item{Premise: n.premise(x.Premise), Owner: n.owner(ctx, x.Owner), Documents: []documentDTO{}, Shares: toShares(x.Shares),
			GrantorOwns: x.GrantorOwns}
		if x.Ownership != nil {
			o := n.ownership(ctx, *x.Ownership)
			it.Kind, it.Ownership = "ownership", &o
		} else {
			p := n.poa(ctx, *x.POA)
			it.Kind, it.POA = "poa", &p
		}
		for _, d := range x.Documents {
			it.Documents = append(it.Documents, n.document(ctx, d))
		}
		out = append(out, it)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

func (h handlerCtx) propertyStates(w http.ResponseWriter, r *http.Request) {
	v := validationFields{}
	house := houseQuery(r, v)
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	states, err := h.api.Property.States(r.Context(), house)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make(map[string]domain.OwnershipState, len(states))
	for id, s := range states {
		out[strconv.FormatInt(id, 10)] = s
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) premiseProperty(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	pp, err := h.api.Property.Premise(r.Context(), id, r.URL.Query().Get("on"))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	ctx := r.Context()
	ownerships := make([]ownershipDTO, 0, len(pp.Ownerships))
	for _, o := range pp.Ownerships {
		ownerships = append(ownerships, n.ownership(ctx, o))
	}
	poas := make([]poaDTO, 0, len(pp.POAs))
	for _, p := range pp.POAs {
		poas = append(poas, n.poa(ctx, p))
	}
	docs := make([]documentDTO, 0, len(pp.Documents))
	for _, d := range pp.Documents {
		docs = append(docs, n.document(ctx, d))
	}
	owners := make([]ownerDTO, 0, len(pp.Owners))
	for _, o := range pp.Owners {
		owners = append(owners, n.owner(ctx, o))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"ownerships": ownerships, "poas": poas, "documents": docs, "owners": owners,
		"shares": toShares(pp.Shares)})
}

func (h handlerCtx) listOwners(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	viewer, _ := CurrentUser(r)
	// With property.sensitive a whole taxpayer number finds its card (never a part of one).
	f := domain.OwnerFilter{Query: q.Get("q"), FieldOp: q.Get("fieldOp"), NoRecords: q.Get("records") == "none",
		TaxSearch: viewer.Can(domain.PermPropertySensitive)}
	if raw := q.Get("field"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || (f.FieldOp != domain.FieldMissing && f.FieldOp != domain.FieldFilled) {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"field": "invalid"}})
			return
		}
		f.FieldID = id
	}
	f.Limit, f.Offset = page(r)
	list, total, err := h.api.Property.Owners(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	cols, recs, err := h.ownerColumns(r.Context(), n, list)
	if err != nil {
		h.fail(w, err)
		return
	}
	type ownerRow struct {
		ownerDTO
		// Fields are the values of the "shown in lists" fields on the owner's current records, by code.
		Fields map[string][]any `json:"fields"`
		// Records are the owner's current records, each with its premise and its "shown in lists" values.
		Records []ownerRecordDTO `json:"records"`
	}
	out := make([]ownerRow, 0, len(list))
	for _, o := range list {
		rs := recs[o.ID]
		if rs == nil {
			rs = []ownerRecordDTO{}
		}
		out = append(out, ownerRow{ownerDTO: n.owner(r.Context(), o), Fields: cols[o.ID], Records: rs})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// ownerRecordDTO is one current record of an owner in the owners list: where, what share, and the values of the
// fields shown in lists (a missing one is absent).
type ownerRecordDTO struct {
	ID      int64          `json:"id"`
	Premise premiseDTO     `json:"premise"`
	Share   string         `json:"share"`
	Fields  map[string]any `json:"fields"`
}

// ownerColumns collects, per owner, their current records (not rejected, not ended) with the values of the
// ownership fields shown in lists (ListColumn), and those values merged per owner, each once.
func (h handlerCtx) ownerColumns(ctx context.Context, n *namer, owners []domain.Owner) (map[int64]map[string][]any, map[int64][]ownerRecordDTO, error) {
	out := map[int64]map[string][]any{}
	records := map[int64][]ownerRecordDTO{}
	if len(owners) == 0 {
		return out, records, nil
	}
	shown := map[string]bool{}
	if h.api.Fields != nil {
		defs, err := h.api.Fields.Defs(ctx, domain.FieldOnOwnership, false)
		if err != nil {
			return nil, nil, err
		}
		for _, d := range defs {
			if d.ListColumn {
				shown[d.Code] = true
			}
		}
	}
	byRecord := map[int64]int64{}
	at := map[int64]int{} // a record's index in records[owner]
	var ids, premises []int64
	var all []domain.Ownership
	for _, o := range owners {
		recs, err := h.api.Property.CurrentOwnerships(ctx, o.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, x := range recs {
			byRecord[x.ID] = o.ID
			ids = append(ids, x.ID)
			premises = append(premises, x.PremiseID)
			all = append(all, x)
		}
	}
	if err := n.loadPremises(ctx, premises); err != nil {
		return nil, nil, err
	}
	for _, x := range all {
		at[x.ID] = len(records[x.OwnerID])
		records[x.OwnerID] = append(records[x.OwnerID], ownerRecordDTO{ID: x.ID, Premise: n.premise(n.premises[x.PremiseID]),
			Share: x.Share.String(), Fields: map[string]any{}})
	}
	if len(shown) == 0 || len(ids) == 0 {
		return out, records, nil
	}
	vals, err := h.api.Fields.Values(ctx, domain.FieldOnOwnership, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		for code, v := range n.fieldValues(vals[id]) {
			if !shown[code] || v == nil || v == "" {
				continue
			}
			records[byRecord[id]][at[id]].Fields[code] = v
			row := out[byRecord[id]]
			if row == nil {
				row = map[string][]any{}
				out[byRecord[id]] = row
			}
			if !slices.ContainsFunc(row[code], func(x any) bool { return reflect.DeepEqual(x, v) }) {
				row[code] = append(row[code], v)
			}
		}
	}
	return out, records, nil
}

// ownerIn is an owner party's fields; a missing one stays, "userId": null unlinks the user.
type ownerIn struct {
	Kind   *domain.OwnerKind `json:"kind"`
	Name   *string           `json:"name"`
	Notes  *string           `json:"notes"`
	UserID rawField          `json:"userId"`
}

// rawField keeps whether a JSON field was there at all.
type rawField struct {
	Set   bool
	Value []byte
}

func (f *rawField) UnmarshalJSON(b []byte) error {
	f.Set, f.Value = true, append([]byte(nil), b...)
	return nil
}

func (in ownerIn) input() (domain.OwnerInput, error) {
	out := domain.OwnerInput{Kind: in.Kind, Name: in.Name, Notes: in.Notes}
	if in.UserID.Set {
		v := validationFields{}
		out.UserID, out.ClearUser = nullable[int64](in.UserID.Value, "userId", v)
		if err := v.err(); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (h handlerCtx) writeOwner(w http.ResponseWriter, r *http.Request, id int64, status int) {
	o, os, ps, err := h.api.Property.OwnerCard(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	ctx := r.Context()
	var ids []int64
	for _, x := range os {
		ids = append(ids, x.PremiseID)
	}
	for _, x := range ps {
		ids = append(ids, x.PremiseID)
	}
	if err := n.loadPremises(ctx, ids); err != nil {
		h.fail(w, err)
		return
	}
	premises := map[string]premiseDTO{}
	for _, id := range ids {
		premises[strconv.FormatInt(id, 10)] = n.premise(n.premises[id])
	}
	ownerships := make([]ownershipDTO, 0, len(os))
	for _, x := range os {
		ownerships = append(ownerships, n.ownership(ctx, x))
	}
	poas := make([]poaDTO, 0, len(ps))
	for _, x := range ps {
		poas = append(poas, n.poa(ctx, x))
	}
	WriteJSON(w, status, map[string]any{"owner": n.owner(ctx, o), "ownerships": ownerships, "poas": poas, "premises": premises})
}

func (h handlerCtx) ownerCard(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeOwner(w, r, id, http.StatusOK)
}

func (h handlerCtx) createOwner(w http.ResponseWriter, r *http.Request) {
	var in ownerIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	oi, err := in.input()
	if err != nil {
		h.fail(w, err)
		return
	}
	o, err := h.api.Property.CreateOwner(r.Context(), oi, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeOwner(w, r, o.ID, http.StatusCreated)
}

// deleteOwner removes an owner card no record names; {"reason"} is required.
func (h handlerCtx) deleteOwner(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Property.DeleteOwner(r.Context(), id, in.Reason, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) patchOwner(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in ownerIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	oi, err := in.input()
	if err != nil {
		h.fail(w, err)
		return
	}
	if oi.Name != nil {
		// A name the viewer was shown masked comes back as it was shown: the stored phone stays.
		o, _, _, err := h.api.Property.OwnerCard(r.Context(), id)
		if err != nil {
			h.fail(w, err)
			return
		}
		if viewer, _ := CurrentUser(r); *oi.Name != o.Name && *oi.Name == domain.MaskIfPhone(viewer, o.Name) {
			oi.Name = nil
		}
	}
	if _, err := h.api.Property.UpdateOwner(r.Context(), id, oi, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeOwner(w, r, id, http.StatusOK)
}

func (h handlerCtx) ownerSuggestions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	viewer, _ := CurrentUser(r)
	us, err := h.api.Property.Suggestions(r.Context(), id, viewer)
	if err != nil {
		h.fail(w, err)
		return
	}
	type suggestion struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	out := make([]suggestion, 0, len(us))
	for _, u := range us {
		phone, _ := domain.ContactsFor(viewer, u.Phone, "")
		out = append(out, suggestion{u.ID, strings.TrimSpace(u.FirstName + " " + u.LastName), phone})
	}
	WriteJSON(w, http.StatusOK, out)
}

// recordIn is an ownership's or a power of attorney's fields; a missing one stays, "validTo": null reopens.
type recordIn struct {
	PremiseID   int64    `json:"premiseId"`
	OwnerID     *int64   `json:"ownerId"`
	NewOwner    *ownerIn `json:"newOwner"`
	ShareNum    *int     `json:"shareNum"`
	ShareDen    *int     `json:"shareDen"`
	ValidFrom   *string  `json:"validFrom"`
	ValidTo     rawField `json:"validTo"`
	RepUserID   *int64   `json:"repUserId"`
	RepName     *string  `json:"repName"`
	Grantor     *string  `json:"grantor"`
	Scope       *string  `json:"scope"`
	DocumentIDs []int64  `json:"documentIds"`
	// AttestationDocumentID: the attestation text the admin confirmed when documentIds are someone else's papers.
	AttestationDocumentID int64  `json:"attestationDocumentId"`
	Reason                string `json:"reason"`
}

func (in recordIn) validTo(v validationFields) (*string, bool) {
	if !in.ValidTo.Set {
		return nil, false
	}
	switch string(in.ValidTo.Value) {
	case "null", `""`:
		return nil, true
	}
	var s string
	if err := json.Unmarshal(in.ValidTo.Value, &s); err != nil {
		v["validTo"] = "invalid"
		return nil, false
	}
	return &s, false
}

func (in recordIn) ownership() (domain.OwnershipInput, error) {
	v := validationFields{}
	out := domain.OwnershipInput{PremiseID: in.PremiseID, OwnerID: in.OwnerID, ValidFrom: in.ValidFrom, DocumentIDs: in.DocumentIDs,
		AttestationDocumentID: in.AttestationDocumentID}
	out.ValidTo, out.ClearValidTo = in.validTo(v)
	if in.ShareNum != nil || in.ShareDen != nil {
		if in.ShareNum == nil || in.ShareDen == nil {
			v["share"] = "invalid"
		} else {
			out.Share = &domain.Share{Num: *in.ShareNum, Den: *in.ShareDen}
		}
	}
	if in.NewOwner != nil {
		oi, err := in.NewOwner.input()
		if err != nil {
			return out, err
		}
		out.NewOwner = &oi
	}
	return out, v.err()
}

func (in recordIn) poa() (domain.POAInput, error) {
	v := validationFields{}
	out := domain.POAInput{PremiseID: in.PremiseID, OwnerID: in.OwnerID, Grantor: in.Grantor, RepUserID: in.RepUserID, RepName: in.RepName, Scope: in.Scope,
		ValidFrom: in.ValidFrom, DocumentIDs: in.DocumentIDs, AttestationDocumentID: in.AttestationDocumentID}
	out.ValidTo, out.ClearValidTo = in.validTo(v)
	return out, v.err()
}

func (h handlerCtx) writeOwnership(w http.ResponseWriter, r *http.Request, o domain.Ownership, status int) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, n.ownership(r.Context(), o))
}

func (h handlerCtx) writePOA(w http.ResponseWriter, r *http.Request, p domain.PowerOfAttorney, status int) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, n.poa(r.Context(), p))
}

// recordCall decodes a record body (and the path id, when the route has one) and runs fn.
func (h handlerCtx) recordCall(w http.ResponseWriter, r *http.Request, withID bool, fn func(id int64, in recordIn) error) {
	var id int64
	if withID {
		var err error
		if id, err = pathID(r, "id"); err != nil {
			h.fail(w, err)
			return
		}
	}
	var in recordIn
	if r.ContentLength != 0 {
		if err := decode(r, &in); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := fn(id, in); err != nil {
		h.fail(w, err)
	}
}

func (h handlerCtx) createOwnership(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, false, func(_ int64, in recordIn) error {
		oi, err := in.ownership()
		if err != nil {
			return err
		}
		o, err := h.api.Property.CreateOwnership(r.Context(), oi, h.actor(r))
		if err == nil {
			h.writeOwnership(w, r, o, http.StatusCreated)
		}
		return err
	})
}

func (h handlerCtx) patchOwnership(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		oi, err := in.ownership()
		if err != nil {
			return err
		}
		o, err := h.api.Property.UpdateOwnership(r.Context(), id, oi, h.actor(r))
		if err == nil {
			h.writeOwnership(w, r, o, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) verifyOwnership(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, _ recordIn) error {
		o, err := h.api.Property.VerifyOwnership(r.Context(), id, h.actor(r))
		if err == nil {
			h.writeOwnership(w, r, o, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) rejectOwnership(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		o, err := h.api.Property.RejectOwnership(r.Context(), id, in.Reason, h.actor(r))
		if err == nil {
			h.writeOwnership(w, r, o, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) deleteOwnership(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		err := h.api.Property.DeleteOwnership(r.Context(), id, in.Reason, h.actor(r))
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
		}
		return err
	})
}

func (h handlerCtx) createPOA(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, false, func(_ int64, in recordIn) error {
		pi, err := in.poa()
		if err != nil {
			return err
		}
		p, err := h.api.Property.CreatePOA(r.Context(), pi, h.actor(r))
		if err == nil {
			h.writePOA(w, r, p, http.StatusCreated)
		}
		return err
	})
}

func (h handlerCtx) patchPOA(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		pi, err := in.poa()
		if err != nil {
			return err
		}
		p, err := h.api.Property.UpdatePOA(r.Context(), id, pi, h.actor(r))
		if err == nil {
			h.writePOA(w, r, p, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) verifyPOA(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, _ recordIn) error {
		p, err := h.api.Property.VerifyPOA(r.Context(), id, h.actor(r))
		if err == nil {
			h.writePOA(w, r, p, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) rejectPOA(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		p, err := h.api.Property.RejectPOA(r.Context(), id, in.Reason, h.actor(r))
		if err == nil {
			h.writePOA(w, r, p, http.StatusOK)
		}
		return err
	})
}

func (h handlerCtx) deletePOA(w http.ResponseWriter, r *http.Request) {
	h.recordCall(w, r, true, func(id int64, in recordIn) error {
		err := h.api.Property.DeletePOA(r.Context(), id, in.Reason, h.actor(r))
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
		}
		return err
	})
}

// idList reads "1,2,3" (empty: none).
func idList(raw, field string, v validationFields) []int64 {
	var out []int64
	for _, x := range strings.Split(raw, ",") {
		if x = strings.TrimSpace(x); x == "" {
			continue
		}
		id, err := strconv.ParseInt(x, 10, 64)
		if err != nil || id <= 0 {
			v[field] = "invalid"
			return nil
		}
		out = append(out, id)
	}
	return out
}

// uploadDocument takes a multipart form: file, kind, ownershipIds and poaIds (comma lists).
func (h handlerCtx) uploadDocument(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	// The module check comes first, so a turned-off module never reads the file.
	if err := h.api.Modules.Require(r.Context(), domain.PropertyCode); err != nil {
		h.fail(w, err)
		return
	}
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	v := validationFields{}
	in := domain.UploadInput{PremiseID: id, Kind: domain.DocumentKind(r.FormValue("kind")), FileName: name, Data: data,
		OwnershipIDs: idList(r.FormValue("ownershipIds"), "ownershipIds", v), POAIDs: idList(r.FormValue("poaIds"), "poaIds", v)}
	if a := r.FormValue("attestationDocumentId"); a != "" {
		if in.AttestationDocumentID, err = strconv.ParseInt(a, 10, 64); err != nil {
			v["attestationDocumentId"] = "invalid"
		}
	}
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Property.Upload(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, n.document(r.Context(), d))
}

// documentFile serves a document's file to admins, shown in the panel, never cached.
func (h handlerCtx) documentFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	d, f, err := h.api.Property.OpenDocument(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	defer func() { _ = f.Close() }()
	hd := w.Header()
	hd.Set("Content-Type", d.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(d.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": d.FileName}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (h handlerCtx) setDocumentLinks(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		OwnershipIDs []int64 `json:"ownershipIds"`
		POAIDs       []int64 `json:"poaIds"`
		// AttestationDocumentID: the attestation text the admin confirmed, for papers of someone else.
		AttestationDocumentID int64 `json:"attestationDocumentId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Property.SetLinks(r.Context(), id, in.OwnershipIDs, in.POAIDs, in.AttestationDocumentID, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, n.document(r.Context(), d))
}

func (h handlerCtx) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Property.DeleteDocument(r.Context(), id, in.Reason, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// revealOwnerTaxID opens an owner's taxpayer number (property.sensitive); every call is audited.
func (h handlerCtx) revealOwnerTaxID(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Property.RevealOwnerTaxID(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]string{"taxId": v})
}

// setOwnerTaxID sets, changes or (with "") clears an owner's taxpayer number (property.sensitive).
func (h handlerCtx) setOwnerTaxID(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		TaxID string `json:"taxId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Property.SetOwnerTaxID(r.Context(), id, in.TaxID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
