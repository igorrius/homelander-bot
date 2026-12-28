package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// maxSignBody is a sign template's JSON: 512 KB of SVG, escaped.
const maxSignBody = 2 << 20

// registerDoorbellCabinet adds the doorbells of a person's own flats.
func registerDoorbellCabinet(h handlerCtx) {
	if h.api.Doors == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/doorbell", RequireUser(http.HandlerFunc(h.myDoorbell)))
	m.Handle("PUT /api/v1/me/doorbell/{premise}/ring", RequireUser(h.myDoor(h.setMyRing)))
	m.Handle("POST /api/v1/me/doorbell/{premise}/mute", RequireUser(h.myDoor(h.muteMyDoor)))
	m.Handle("POST /api/v1/me/doorbell/{premise}/qr", RequireUser(h.myDoor(h.createMyDoorQR)))
	m.Handle("DELETE /api/v1/me/doorbell/{premise}/qr", RequireUser(h.myDoor(h.deleteMyDoorQR)))
	m.Handle("PUT /api/v1/me/doorbell/{premise}/actions", RequireUser(h.myDoor(h.setMyDoorActions)))
	m.Handle("GET /api/v1/me/doorbell/{premise}/sign", RequireUser(http.HandlerFunc(h.myDoorSign)))
	m.Handle("POST /api/v1/me/door-calls/{id}/answer", RequireUser(http.HandlerFunc(h.answerDoorCall)))
	m.Handle("POST /api/v1/me/door-calls/{id}/open", RequireUser(http.HandlerFunc(h.openDoorCall)))
}

// registerDoorbellAdmin adds the shared points and the module's settings (the housing stock's permission) and the
// designs of signs (their own).
func registerDoorbellAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Doors == nil {
		return
	}
	stock, signs := domain.PermStockManage, domain.PermSignsManage
	routes["GET /api/v1/admin/doorbell"] = adminRoute{stock, h.adminDoorbell}
	routes["PUT /api/v1/admin/doorbell/settings"] = adminRoute{stock, h.saveDoorSettings}
	routes["POST /api/v1/admin/doorbell/points"] = adminRoute{stock, h.createPoint}
	routes["PATCH /api/v1/admin/doorbell/points/{id}"] = adminRoute{stock, h.renamePoint}
	routes["PUT /api/v1/admin/doorbell/points/{id}/use"] = adminRoute{stock, h.setPointUse}
	routes["DELETE /api/v1/admin/doorbell/points/{id}"] = adminRoute{stock, h.deletePoint}
	routes["POST /api/v1/admin/doorbell/points/{id}/replace"] = adminRoute{stock, h.replacePoint}
	routes["GET /api/v1/admin/doorbell/points/{id}/sign"] = adminRoute{stock, h.pointSign}
	routes["GET /api/v1/admin/signs"] = adminRoute{signs, h.signTemplates}
	routes["POST /api/v1/admin/signs"] = adminRoute{signs, h.saveSignTemplate}
	routes["PUT /api/v1/admin/signs/{id}"] = adminRoute{signs, h.saveSignTemplate}
	routes["DELETE /api/v1/admin/signs/{id}"] = adminRoute{signs, h.deleteSignTemplate}
}

type myDoorDTO struct {
	PremiseID  int64            `json:"premiseId"`
	Title      string           `json:"title"`
	Rings      bool             `json:"rings"`
	Reason     string           `json:"reason"`
	Choice     *bool            `json:"choice"` // the person's own switch; null: by the rule
	MutedUntil *time.Time       `json:"mutedUntil"`
	QRLink     string           `json:"qrLink"` // "": the flat has no code of its own
	Actions    []pointActionDTO `json:"actions"`
}

// pointActionDTO is a module's action at a point; available false: no running module offers it now.
type pointActionDTO struct {
	domain.PointAction
	ModuleName map[string]string `json:"moduleName"`
	Label      map[string]string `json:"label"`
	Available  bool              `json:"available"`
}

func toPointActions(vs []domain.PointActionView) []pointActionDTO {
	out := make([]pointActionDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, pointActionDTO(v))
	}
	return out
}

// doorOpenDTO is a button that lets a visitor in.
type doorOpenDTO struct {
	Key     string            `json:"key"`
	Label   map[string]string `json:"label"`
	Confirm bool              `json:"confirm"`
}

type doorCallDTO struct {
	ID        int64         `json:"id"`
	Place     string        `json:"place"`
	Visitor   string        `json:"visitor"`
	State     string        `json:"state"`
	Answer    string        `json:"answer"`  // the person's own
	Answers   []string      `json:"answers"` // what they may still press
	Open      []doorOpenDTO `json:"open"`
	CreatedAt time.Time     `json:"createdAt"`
	ExpiresAt time.Time     `json:"expiresAt"`
}

func (h handlerCtx) myDoorbell(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	ds, err := h.api.Doors.MyDoors(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	cs, err := h.api.Doors.MyCalls(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	doors, calls := make([]myDoorDTO, 0, len(ds)), make([]doorCallDTO, 0, len(cs))
	for _, d := range ds {
		doors = append(doors, myDoorDTO{PremiseID: d.PremiseID, Title: d.Title, Rings: d.Rings, Reason: d.Reason, Choice: d.Choice,
			MutedUntil: d.MutedUntil, QRLink: d.Link, Actions: toPointActions(d.Actions)})
	}
	for _, c := range cs {
		open := make([]doorOpenDTO, 0, len(c.Open))
		for _, v := range c.Open {
			open = append(open, doorOpenDTO{Key: domain.PointActionKey(v.Module, v.Name), Label: v.Label, Confirm: v.Confirm})
		}
		calls = append(calls, doorCallDTO{ID: c.Call.ID, Place: c.Place, Visitor: c.Visitor, State: c.Call.State, Answer: c.Answer,
			Answers: c.Answers, Open: open, CreatedAt: c.Call.CreatedAt, ExpiresAt: c.Call.ExpiresAt})
	}
	offered, err := h.api.Doors.OwnActions(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"doors": doors, "calls": calls, "offered": offered})
}

// myDoor runs a change of one of the person's flats and answers with 204.
func (h handlerCtx) myDoor(change func(r *http.Request, userID, premiseID int64) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := CurrentUser(r)
		id, err := pathID(r, "premise")
		if err == nil {
			err = change(r, u.ID, id)
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// setMyRing saves the person's own switch: {"ring": true, false or null for the rule}.
func (h handlerCtx) setMyRing(r *http.Request, userID, premiseID int64) error {
	var in struct {
		Ring *bool `json:"ring"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	return h.api.Doors.SetRing(r.Context(), userID, premiseID, in.Ring)
}

// muteMyDoor silences the flat for the person for some hours; {"off": true} ends it.
func (h handlerCtx) muteMyDoor(r *http.Request, userID, premiseID int64) error {
	var in struct {
		Off bool `json:"off"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	return h.api.Doors.Mute(r.Context(), userID, premiseID, in.Off)
}

// createMyDoorQR gives the flat a code; {"replace": true} makes a new one, and the printed one stops working.
func (h handlerCtx) createMyDoorQR(r *http.Request, userID, premiseID int64) error {
	var in struct {
		Replace bool `json:"replace"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	_, err := h.api.Doors.MakeFlatPoint(r.Context(), userID, premiseID, in.Replace, h.actor(r))
	return err
}

// setMyDoorActions chooses what the code on the flat's own door does besides ringing.
func (h handlerCtx) setMyDoorActions(r *http.Request, userID, premiseID int64) error {
	var in struct {
		Actions []domain.PointAction `json:"actions"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	return h.api.Doors.SetFlatActions(r.Context(), userID, premiseID, in.Actions, h.actor(r))
}

func (h handlerCtx) deleteMyDoorQR(r *http.Request, userID, premiseID int64) error {
	return h.api.Doors.RemoveFlatPoint(r.Context(), userID, premiseID, h.actor(r))
}

type signTemplateDTO struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	SVG  string `json:"svg"`
}

// signDTO is all the browser needs to draw a sign.
type signDTO struct {
	Link      string            `json:"link"`
	Title     string            `json:"title"`
	Modules   []string          `json:"modules"`
	Values    map[string]string `json:"values"`
	Templates []signTemplateDTO `json:"templates"`
}

func toSign(s domain.Sign) signDTO {
	out := signDTO{Link: s.Link, Title: s.Title, Modules: s.Modules, Values: s.Values, Templates: make([]signTemplateDTO, 0, len(s.Templates))}
	for _, t := range s.Templates {
		out.Templates = append(out.Templates, signTemplateDTO{Key: t.Key(), Name: t.Name, SVG: t.SVG})
	}
	return out
}

func (h handlerCtx) myDoorSign(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "premise")
	if err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.api.Doors.FlatSign(r.Context(), u.ID, id, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSign(s))
}

func (h handlerCtx) answerDoorCall(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Answer string `json:"answer"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Doors.Answer(r.Context(), u.ID, id, in.Answer); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// openDoorCall lets the visitor of a ring in with one of its "open" keys and returns what the module answered.
func (h handlerCtx) openDoorCall(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Key string `json:"key"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	o, err := h.api.Doors.Open(r.Context(), u.ID, id, in.Key, domain.ActionSurfaceCabinet)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, o.Result)
}

type pointDTO struct {
	ID      int64            `json:"id"`
	Kind    string           `json:"kind"`
	Name    string           `json:"name"` // only of a point with a name of its own
	Title   string           `json:"title"`
	Link    string           `json:"link"`
	Calls   int              `json:"calls"` // rings in the last 30 days
	Rings   bool             `json:"rings"` // a visitor may ring a flat
	Actions []pointActionDTO `json:"actions"`
}

type freePlaceDTO struct {
	EntranceID int64  `json:"entranceId,omitempty"`
	HouseID    int64  `json:"houseId,omitempty"`
	Title      string `json:"title"`
}

// doorStatsDays is the window of the panel's numbers: rings are kept no longer.
const doorStatsDays = 30

// adminDoorbell is the panel's page: the shared points, where one may still be made, the settings and the numbers.
func (h handlerCtx) adminDoorbell(w http.ResponseWriter, r *http.Request) {
	ctx, loc := r.Context(), h.reportLocale(r)
	ps, err := h.api.Doors.Points(ctx, loc)
	if err != nil {
		h.fail(w, err)
		return
	}
	free, err := h.api.Doors.FreePlaces(ctx, loc)
	if err != nil {
		h.fail(w, err)
		return
	}
	set, err := h.api.Doors.Settings(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Doors.Stats(ctx, doorStatsDays)
	if err != nil {
		h.fail(w, err)
		return
	}
	points, places := make([]pointDTO, 0, len(ps)), make([]freePlaceDTO, 0, len(free))
	for _, p := range ps {
		points = append(points, pointDTO{ID: p.Point.ID, Kind: p.Point.Kind, Name: p.Point.Name, Title: p.Title, Link: p.Link, Calls: p.Calls,
			Rings: p.Point.Rings, Actions: toPointActions(p.Actions)})
	}
	for _, f := range free {
		places = append(places, freePlaceDTO(f))
	}
	offered, err := h.api.Doors.OfferedActions(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"points": points, "free": places, "settings": set, "stats": st, "offered": offered})
}

func (h handlerCtx) saveDoorSettings(w http.ResponseWriter, r *http.Request) {
	var in domain.DoorSettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Doors.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

func (h handlerCtx) createPoint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		EntranceID int64  `json:"entranceId"`
		HouseID    int64  `json:"houseId"`
		Name       string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Doors.CreatePoint(r.Context(), domain.PointInput{EntranceID: in.EntranceID, HouseID: in.HouseID, Name: in.Name}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]int64{"id": p.ID})
}

func (h handlerCtx) renamePoint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	id, err := pathID(r, "id")
	if err == nil {
		err = decode(r, &in)
	}
	if err == nil {
		_, err = h.api.Doors.RenamePoint(r.Context(), id, in.Name, h.actor(r))
	}
	h.noContent(w, err)
}

// setPointUse chooses what a point's code does: rings flats, offers modules' actions, or both.
func (h handlerCtx) setPointUse(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rings   bool                 `json:"rings"`
		Actions []domain.PointAction `json:"actions"`
	}
	id, err := pathID(r, "id")
	if err == nil {
		err = decode(r, &in)
	}
	if err == nil {
		_, err = h.api.Doors.SetPointUse(r.Context(), id, domain.PointUse{Rings: in.Rings, Actions: in.Actions}, h.actor(r))
	}
	h.noContent(w, err)
}

func (h handlerCtx) deletePoint(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Doors.RemovePoint(r.Context(), id, h.actor(r))
	}
	h.noContent(w, err)
}

func (h handlerCtx) replacePoint(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		_, err = h.api.Doors.ReplacePoint(r.Context(), id, h.actor(r))
	}
	h.noContent(w, err)
}

func (h handlerCtx) noContent(w http.ResponseWriter, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) pointSign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.api.Doors.SignOf(r.Context(), id, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSign(s))
}

type adminSignDTO struct {
	ID      int64  `json:"id"` // 0: shipped with Homelander
	Key     string `json:"key"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	HouseID int64  `json:"houseId"` // 0: every house
	Enabled bool   `json:"enabled"`
	SVG     string `json:"svg"`
}

func toAdminSign(t domain.SignTemplate) adminSignDTO {
	return adminSignDTO{ID: t.ID, Key: t.Key(), Name: t.Name, Kind: t.Kind, HouseID: t.HouseID, Enabled: t.Enabled, SVG: t.SVG}
}

// signTemplates returns every design, with a sample of each kind to draw it and the houses one may be for.
func (h handlerCtx) signTemplates(w http.ResponseWriter, r *http.Request) {
	ctx, loc := r.Context(), h.reportLocale(r)
	ts, err := h.api.Doors.SignTemplates(ctx, loc)
	if err != nil {
		h.fail(w, err)
		return
	}
	samples := map[string]signDTO{}
	for _, kind := range domain.SignKinds {
		s, err := h.api.Doors.SignSample(loc, kind)
		if err != nil {
			h.fail(w, err)
			return
		}
		samples[kind] = toSign(s)
	}
	hs, err := h.api.Doors.R.Houses.List(ctx, false)
	if err != nil {
		h.fail(w, err)
		return
	}
	type houseDTO struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	houses, items := make([]houseDTO, 0, len(hs)), make([]adminSignDTO, 0, len(ts))
	for _, x := range hs {
		houses = append(houses, houseDTO{x.ID, x.Name})
	}
	for _, t := range ts {
		items = append(items, toAdminSign(t))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "samples": samples, "houses": houses})
}

// saveSignTemplate creates a design (POST) or replaces one (PUT).
func (h handlerCtx) saveSignTemplate(w http.ResponseWriter, r *http.Request) {
	var id int64
	if raw := r.PathValue("id"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			h.fail(w, domain.ErrNotFound)
			return
		}
		id = n
	}
	var in struct {
		Name    string `json:"name"`
		Kind    string `json:"kind"`
		HouseID int64  `json:"houseId"`
		Enabled bool   `json:"enabled"`
		SVG     string `json:"svg"`
	}
	if err := decodeLimit(r, &in, maxSignBody); err != nil {
		h.fail(w, err)
		return
	}
	t, err := h.api.Doors.SaveSignTemplate(r.Context(), domain.SignTemplate{ID: id, Name: in.Name, Kind: in.Kind, HouseID: in.HouseID,
		Enabled: in.Enabled, SVG: in.SVG}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toAdminSign(t))
}

func (h handlerCtx) deleteSignTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Doors.RemoveSignTemplate(r.Context(), id, h.actor(r))
	}
	h.noContent(w, err)
}
