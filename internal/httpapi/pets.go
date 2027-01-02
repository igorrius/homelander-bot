package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerPetsCabinet adds a person's own pets and the calls about found animals, while the module is on.
func registerPetsCabinet(h handlerCtx) {
	if h.api.Pets == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/pets", RequireUser(http.HandlerFunc(h.myPets)))
	m.Handle("POST /api/v1/me/pets", RequireUser(http.HandlerFunc(h.addMyPet)))
	m.Handle("GET /api/v1/me/pets/household", RequireUser(http.HandlerFunc(h.petHousehold)))
	m.Handle("POST /api/v1/me/pets/photo", RequireUser(http.HandlerFunc(h.uploadPetPhoto)))
	m.Handle("PATCH /api/v1/me/pets/{id}", RequireUser(http.HandlerFunc(h.patchMyPet)))
	m.Handle("DELETE /api/v1/me/pets/{id}", RequireUser(http.HandlerFunc(h.deleteMyPet)))
	m.Handle("POST /api/v1/me/pets/{id}/qr", RequireUser(http.HandlerFunc(h.createMyPetQR)))
	m.Handle("DELETE /api/v1/me/pets/{id}/qr", RequireUser(http.HandlerFunc(h.deleteMyPetQR)))
	m.Handle("GET /api/v1/me/pet-calls", RequireUser(http.HandlerFunc(h.myPetCalls)))
	m.Handle("POST /api/v1/me/pet-calls", RequireUser(http.HandlerFunc(h.foundPet)))
	m.Handle("POST /api/v1/me/pet-calls/{id}/answer", RequireUser(http.HandlerFunc(h.answerPetCall)))
	m.Handle("POST /api/v1/me/pet-calls/{id}/close", RequireUser(http.HandlerFunc(h.closePetCall)))
}

// registerPetsAdmin adds everyone's pets, the call log and the module's settings.
func registerPetsAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Pets == nil {
		return
	}
	routes["GET /api/v1/admin/pets"] = adminRoute{domain.PermPetsManage, h.listPets}
	routes["DELETE /api/v1/admin/pets/{id}"] = adminRoute{domain.PermPetsManage, h.deletePet}
	routes["GET /api/v1/admin/pets/export.csv"] = adminRoute{domain.PermPrivacyManage, h.exportPets}
	routes["GET /api/v1/admin/pet-calls"] = adminRoute{domain.PermPetsManage, h.listPetCalls}
	routes["GET /api/v1/admin/pets/settings"] = adminRoute{domain.PermPetsManage, h.petSettings}
	routes["PUT /api/v1/admin/pets/settings"] = adminRoute{domain.PermPetsManage, h.savePetSettings}
}

type petDTO struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	About     string    `json:"about"`
	PhotoID   int64     `json:"photoId"` // 0: no photo
	PhotoURL  string    `json:"photoUrl"`
	Tag       string    `json:"tag"`
	HasQR     bool      `json:"hasQr"`
	ShowPhone bool      `json:"showPhone"`
	Household bool      `json:"household"` // shared with the people the owner lives with
	CreatedAt time.Time `json:"createdAt"`
}

func (h handlerCtx) toPet(p domain.Pet, viewer int64) petDTO {
	d := petDTO{ID: p.ID, Kind: p.Kind, About: p.About, PhotoURL: h.api.Pets.PhotoURL(p.PhotoID, viewer), Tag: p.Tag,
		HasQR: p.QRCode != "", ShowPhone: p.ShowPhone, Household: p.Household, CreatedAt: p.CreatedAt}
	if p.PhotoID != nil {
		d.PhotoID = *p.PhotoID
	}
	return d
}

// myPetDTO is a pet as its owner, or someone they share it with, sees it: with its code, when the community lets people call by one.
type myPetDTO struct {
	petDTO
	QROn   bool   `json:"qrOn"`
	QRLink string `json:"qrLink"` // "": no code yet
	Owner  string `json:"owner"`  // who added it; "": the viewer
}

func (h handlerCtx) toMyPet(ctx context.Context, p domain.Pet, qrOn bool, viewer int64) myPetDTO {
	out := myPetDTO{petDTO: h.toPet(p, viewer), QROn: qrOn}
	if p.UserID != viewer {
		out.Owner = h.api.Pets.OwnerName(ctx, p)
	}
	if qrOn {
		out.QRLink = h.api.Pets.QRLink(p)
	}
	return out
}

func (h handlerCtx) myPets(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	ps, err := h.api.Pets.Mine(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	qrOn, err := h.api.Pets.QROn(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]myPetDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, h.toMyPet(r.Context(), p, qrOn, u.ID))
	}
	WriteJSON(w, http.StatusOK, out)
}

// petHousehold names the people a pet would be shared with.
func (h handlerCtx) petHousehold(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	names, err := h.api.Pets.HouseholdNames(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"names": names})
}

type petInputDTO struct {
	Kind      string `json:"kind"`
	About     string `json:"about"`
	PhotoID   int64  `json:"photoId"`
	Tag       string `json:"tag"`
	ShowPhone bool   `json:"showPhone"`
	Household bool   `json:"household"`
}

func (h handlerCtx) addMyPet(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in petInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Pets.Add(r.Context(), u.ID, domain.PetInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.toPet(p, u.ID))
}

func (h handlerCtx) patchMyPet(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in petInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Pets.Update(r.Context(), u.ID, id, domain.PetInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, h.toPet(p, u.ID))
}

// uploadPetPhoto keeps a photo for a pet or a found animal; the form that is saved next takes it by its id.
func (h handlerCtx) uploadPetPhoto(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	f, err := h.api.Pets.UploadPhoto(r.Context(), u.ID, domain.UploadFile{Name: name, Data: data})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"photoId": f.ID, "photoUrl": h.api.Pets.PhotoURL(&f.ID, u.ID)})
}

// byID runs do for the signed-in person and the path's id, and answers with no content.
func (h handlerCtx) byID(w http.ResponseWriter, r *http.Request, do func(userID, id int64) error) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err == nil {
		err = do(u.ID, id)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) deleteMyPet(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, func(u, id int64) error { return h.api.Pets.Remove(r.Context(), u, id, h.actor(r)) })
}

func (h handlerCtx) deleteMyPetQR(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, func(u, id int64) error { return h.api.Pets.RemoveQR(r.Context(), u, id, h.actor(r)) })
}

func (h handlerCtx) closePetCall(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, func(u, id int64) error { return h.api.Pets.Close(r.Context(), u, id, h.actor(r)) })
}

func (h handlerCtx) deletePet(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, func(_, id int64) error { return h.api.Pets.AdminRemove(r.Context(), id, h.actor(r)) })
}

func (h handlerCtx) answerPetCall(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Answer string `json:"answer"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	h.byID(w, r, func(u, id int64) error {
		_, err := h.api.Pets.Answer(r.Context(), u, id, in.Answer, h.actor(r))
		return err
	})
}

// createMyPetQR gives a pet a code; {"replace": true} makes a new one, and the printed one stops working.
func (h handlerCtx) createMyPetQR(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Replace bool `json:"replace"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Pets.CreateQR(r.Context(), u.ID, id, in.Replace, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, h.toMyPet(r.Context(), p, true, u.ID))
}

type petCallDTO struct {
	ID        int64     `json:"id"`
	Via       string    `json:"via"`
	Kind      string    `json:"kind"`
	Note      string    `json:"note"`
	PhotoURL  string    `json:"photoUrl"`
	MapLink   string    `json:"mapLink"`
	State     string    `json:"state"`
	Answer    string    `json:"answer"`
	Announced bool      `json:"announced"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (h handlerCtx) toPetCall(c domain.PetCall, viewer int64) petCallDTO {
	return petCallDTO{ID: c.ID, Via: c.Via, Kind: c.Kind, Note: c.Note, PhotoURL: h.api.Pets.PhotoURL(c.PhotoID, viewer), MapLink: c.PetMapLink(),
		State: c.State, Answer: c.Answer, Announced: c.Announced, CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt}
}

type myPetCallDTO struct {
	petCallDTO
	Live       bool           `json:"live"`
	Owners     int            `json:"owners"`     // of a call the person made: how many people it reached
	AnsweredBy *callPersonDTO `json:"answeredBy"` // only once that owner sent their number
	About      string         `json:"about"`      // of a call about the person's own pet: which one
	MyAnswer   string         `json:"myAnswer"`
	Answers    []string       `json:"answers"`
	Finder     *callPersonDTO `json:"finder"`
}

func (h handlerCtx) toMyPetCalls(vs []domain.PetCallView, viewer int64) []myPetCallDTO {
	out := make([]myPetCallDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, myPetCallDTO{petCallDTO: h.toPetCall(v.Call, viewer), Live: v.Live, Owners: v.Owners, AnsweredBy: toCallPerson(v.AnsweredBy),
			About: v.Target.About, MyAnswer: v.Target.Answer, Answers: v.Answers, Finder: toCallPerson(v.Finder)})
	}
	return out
}

func (h handlerCtx) myPetCalls(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	cs, err := h.api.Pets.MyCalls(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	set, err := h.api.Pets.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"made": h.toMyPetCalls(cs.Made, u.ID), "received": h.toMyPetCalls(cs.Received, u.ID),
		"found": h.toMyPetCalls(cs.Found, u.ID), "announces": set.AnnounceLabelID != 0})
}

// foundPet tells an owner their animal was found: {code} as scanned or typed, or {kind, photoId}; {note} says where.
func (h handlerCtx) foundPet(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in struct {
		Code    string `json:"code"`
		Kind    string `json:"kind"`
		PhotoID int64  `json:"photoId"`
		Note    string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	c, err := h.api.Pets.Found(r.Context(), u.ID, domain.FoundInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, myPetCallDTO{petCallDTO: h.toPetCall(c, u.ID), Live: true, Owners: len(c.Targets), Answers: []string{}})
}

// pageOf reads ?limit= and ?offset=, and ?userId= where userID is given; false when it answered a bad one.
func (h handlerCtx) pageOf(w http.ResponseWriter, r *http.Request, limit, offset *int, userID *int64) bool {
	q, bad := r.URL.Query(), validationFields{}
	for key, dst := range map[string]*int{"limit": limit, "offset": offset} {
		if raw := q.Get(key); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				bad[key] = "invalid"
			}
			*dst = n
		}
	}
	if raw := q.Get("userId"); raw != "" && userID != nil {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			bad["userId"] = "invalid"
		}
		*userID = n
	}
	if len(bad) > 0 {
		h.fail(w, &domain.ValidationError{Fields: bad})
		return false
	}
	return true
}

// listPets: ?q= (description, tag or owner's name; their phone too for a viewer with people.contacts), ?userId=, ?limit=, ?offset=.
func (h handlerCtx) listPets(w http.ResponseWriter, r *http.Request) {
	viewer, _ := CurrentUser(r)
	f := domain.PetQuery{Q: r.URL.Query().Get("q"), NoContacts: !viewer.Can(domain.PermPeopleContacts)}
	if !h.pageOf(w, r, &f.Limit, &f.Offset, &f.UserID) {
		return
	}
	rows, total, err := h.api.Pets.List(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		petDTO
		Owner vehicleOwnerDTO `json:"owner"`
	}
	items := make([]item, 0, len(rows))
	for _, p := range rows {
		items = append(items, item{h.toPet(p.Pet, viewer.ID), vehicleOwnerDTO{ID: p.UserID, FirstName: p.FirstName, LastName: p.LastName}})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h handlerCtx) listPetCalls(w http.ResponseWriter, r *http.Request) {
	viewer, _ := CurrentUser(r)
	var f domain.PetCallQuery
	if !h.pageOf(w, r, &f.Limit, &f.Offset, nil) {
		return
	}
	calls, total, err := h.api.Pets.AdminCalls(r.Context(), viewer.ID, f)
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		petCallDTO
		Finder *callPersonDTO   `json:"finder"`
		Owners []adminCallOwner `json:"owners"`
	}
	items := make([]item, 0, len(calls))
	for _, c := range calls {
		it := item{h.toPetCall(c.Call, viewer.ID), staffCallPerson(c.Finder, viewer), make([]adminCallOwner, 0, len(c.Owners))}
		for _, p := range c.Owners {
			it.Owners = append(it.Owners, adminCallOwner{callPersonDTO: *staffCallPerson(&p, viewer), Answer: c.Answers[p.ID]})
		}
		items = append(items, it)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h handlerCtx) petSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Pets.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

func (h handlerCtx) savePetSettings(w http.ResponseWriter, r *http.Request) {
	var in domain.PetSettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Pets.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// exportPets downloads the register as CSV in ?lang (uk: semicolons).
func (h handlerCtx) exportPets(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := h.api.Pets.ExportRegister(r.Context(), &buf, r.URL.Query().Get("lang"), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pets.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
