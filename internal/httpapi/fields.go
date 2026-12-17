package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Custom fields (#382): the fields admins define (Property → Fields) and their values on ownership records.

func registerFields(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Fields == nil {
		return
	}
	routes["GET /api/v1/admin/fields"] = adminRoute{domain.PermStaff, h.listFields}
	routes["POST /api/v1/admin/fields"] = adminRoute{domain.PermLabelsManage, h.createField}
	routes["PATCH /api/v1/admin/fields/{id}"] = adminRoute{domain.PermLabelsManage, h.patchField}
	routes["GET /api/v1/admin/property/ownerships/{id}/fields/{code}"] = adminRoute{domain.PermPropertySensitive, h.revealFieldValue}
	routes["POST /api/v1/admin/fields/import"] = adminRoute{domain.PermPropertyManage, h.importFields} // values, as on a record
}

type fieldDTO struct {
	ID         int64                  `json:"id"`
	Code       string                 `json:"code"`
	Entity     domain.FieldEntity     `json:"entity"`
	Names      domain.LocalizedText   `json:"names"`
	Hint       domain.LocalizedText   `json:"hint"`
	Type       domain.FieldType       `json:"type"`
	Options    []domain.FieldOption   `json:"options"`
	Rules      domain.FieldRules      `json:"rules"`
	Visibility domain.FieldVisibility `json:"visibility"`
	Searchable bool                   `json:"searchable"`
	ListColumn bool                   `json:"listColumn"`
	Sensitive  bool                   `json:"sensitive"`
	Export     bool                   `json:"export"`
	SortOrder  int                    `json:"sortOrder"`
	Archived   bool                   `json:"archived"`
	// Filled counts the records with a value.
	Filled    int       `json:"filled"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toFieldDTO(d domain.FieldDef, filled int) fieldDTO {
	opts := d.Options
	if opts == nil {
		opts = []domain.FieldOption{}
	}
	hint := d.Hint
	if hint == nil {
		hint = domain.LocalizedText{}
	}
	return fieldDTO{ID: d.ID, Code: d.Code, Entity: d.Entity, Names: d.Names, Hint: hint, Type: d.Type, Options: opts, Rules: d.Rules,
		Visibility: d.Visibility, Searchable: d.Searchable, ListColumn: d.ListColumn, Sensitive: d.Sensitive, Export: d.Export, SortOrder: d.SortOrder,
		Archived: d.Archived, Filled: filled, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

// listFields lists the fields (?entity=ownership; ?archived=true adds archived ones) with how many records have a
// value, and the types and entities a field can have.
func (h handlerCtx) listFields(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	entity := domain.FieldEntity(q.Get("entity"))
	defs, err := h.api.Fields.Defs(r.Context(), entity, q.Get("archived") == "true")
	if err != nil {
		h.fail(w, err)
		return
	}
	stats, err := h.api.Fields.Stats(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]fieldDTO, 0, len(defs))
	for _, d := range defs {
		items = append(items, toFieldDTO(d, stats[d.ID]))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "types": domain.FieldTypes, "entities": domain.FieldEntities,
		"max": domain.MaxFields})
}

type fieldIn struct {
	Code       string                  `json:"code"`
	Entity     domain.FieldEntity      `json:"entity"`
	Names      domain.LocalizedText    `json:"names"`
	Hint       *domain.LocalizedText   `json:"hint"`
	Type       *domain.FieldType       `json:"type"`
	Options    *[]domain.FieldOption   `json:"options"`
	Rules      *domain.FieldRules      `json:"rules"`
	Visibility *domain.FieldVisibility `json:"visibility"`
	Searchable *bool                   `json:"searchable"`
	ListColumn *bool                   `json:"listColumn"`
	Sensitive  *bool                   `json:"sensitive"`
	Export     *bool                   `json:"export"`
	SortOrder  *int                    `json:"sortOrder"`
	Archived   *bool                   `json:"archived"`
}

func (in fieldIn) input() domain.FieldInput {
	return domain.FieldInput{Code: in.Code, Entity: in.Entity, Names: in.Names, Hint: in.Hint, Type: in.Type, Options: in.Options,
		Rules: in.Rules, Visibility: in.Visibility, Searchable: in.Searchable, ListColumn: in.ListColumn, Sensitive: in.Sensitive, Export: in.Export,
		SortOrder: in.SortOrder, Archived: in.Archived}
}

func (h handlerCtx) createField(w http.ResponseWriter, r *http.Request) {
	var in fieldIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Fields.CreateDef(r.Context(), in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toFieldDTO(d, 0))
}

func (h handlerCtx) patchField(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in fieldIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Fields.UpdateDef(r.Context(), id, in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	stats, err := h.api.Fields.Stats(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toFieldDTO(d, stats[d.ID]))
}

// setOwnershipFields changes an ownership record's custom field values: {"fields": {"<code>": value or null}}.
func (h handlerCtx) setOwnershipFields(w http.ResponseWriter, r *http.Request) {
	if h.api.Fields == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	vals, err := h.api.Fields.SetValues(r.Context(), domain.FieldOnOwnership, id, in.Fields, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"fields": n.fieldValues(vals)})
}

type fieldChangeDTO struct {
	Code   string `json:"code"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type fieldLineDTO struct {
	Line    int    `json:"line"`
	Premise string `json:"premise"`
	Owner   string `json:"owner"`
	Outcome string `json:"outcome"`
	// NewOwner, Share: a created record's owner card is new; its share. Warning: shares_over.
	NewOwner bool   `json:"newOwner"`
	Share    string `json:"share"`
	Warning  string `json:"warning"`
	// TaxID: the line gives the owner card a taxpayer number (never the number).
	TaxID   bool              `json:"taxId"`
	Changes []fieldChangeDTO  `json:"changes"`
	Errors  map[string]string `json:"errors"`
}

// importFields reads a file (or pasted cells) of ownership records and their values (multipart field "file"): lines
// whose record is not there add it for checking; ?dryRun=true only says what it would change.
func (h handlerCtx) importFields(w http.ResponseWriter, r *http.Request) {
	dryRun := r.URL.Query().Get("dryRun") == "true"
	data, ok := h.readUpload(w, r, "file")
	if !ok {
		return
	}
	res, err := h.api.Fields.ImportValues(r.Context(), data, dryRun, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	lines := make([]fieldLineDTO, 0, len(res.Lines))
	for _, l := range res.Lines {
		d := fieldLineDTO{Line: l.Line, Premise: l.Premise, Owner: l.Owner, Outcome: l.Outcome, NewOwner: l.NewOwner,
			Share: l.Share, Warning: l.Warning, TaxID: l.TaxID, Changes: []fieldChangeDTO{}, Errors: l.Errors}
		for _, c := range l.Changes {
			d.Changes = append(d.Changes, fieldChangeDTO{Code: c.Code, Before: c.Before, After: c.After})
		}
		if d.Errors == nil {
			d.Errors = map[string]string{}
		}
		lines = append(lines, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"dryRun": dryRun, "fields": res.Fields, "ignored": res.Ignored, "created": res.Created,
		"newOwners": res.NewOwners, "updated": res.Updated, "taxIds": res.TaxIDs,
		"same": res.Same, "errors": res.Errors, "values": res.Values, "lines": lines})
}

// revealFieldValue opens one sensitive field value of an ownership record (property.sensitive); every call is audited.
func (h handlerCtx) revealFieldValue(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Fields.RevealValue(r.Context(), domain.FieldOnOwnership, id, r.PathValue("code"), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]any{"value": v})
}
