package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

// registerVehiclesCabinet adds a person's own cars (any signed-in user, while the module is on).
func registerVehiclesCabinet(h handlerCtx) {
	if h.api.Vehicles == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/vehicles", RequireUser(http.HandlerFunc(h.myVehicles)))
	m.Handle("POST /api/v1/me/vehicles", RequireUser(http.HandlerFunc(h.addMyVehicle)))
	m.Handle("PATCH /api/v1/me/vehicles/{id}", RequireUser(http.HandlerFunc(h.patchMyVehicle)))
	m.Handle("DELETE /api/v1/me/vehicles/{id}", RequireUser(http.HandlerFunc(h.deleteMyVehicle)))
	m.Handle("POST /api/v1/me/vehicles/{id}/qr", RequireUser(http.HandlerFunc(h.createMyVehicleQR)))
	m.Handle("DELETE /api/v1/me/vehicles/{id}/qr", RequireUser(http.HandlerFunc(h.deleteMyVehicleQR)))
	m.Handle("GET /api/v1/me/vehicles/{id}/qr/{layout}", RequireUser(http.HandlerFunc(h.printMyVehicleQR)))
	m.HandleFunc("GET /api/v1/public/car-qr/{code}", h.printedQR)
}

// registerVehiclesAdmin adds the admins' view of everyone's cars.
func registerVehiclesAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Vehicles == nil {
		return
	}
	routes["GET /api/v1/admin/vehicles"] = adminRoute{domain.PermVehiclesManage, h.listVehicles}
	routes["PATCH /api/v1/admin/vehicles/{id}"] = adminRoute{domain.PermVehiclesManage, h.patchVehicle}
	routes["DELETE /api/v1/admin/vehicles/{id}"] = adminRoute{domain.PermVehiclesManage, h.deleteVehicle}
}

type vehicleDTO struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Plate     string    `json:"plate"`
	PlateNorm string    `json:"plateNorm"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toVehicle(v domain.Vehicle) vehicleDTO {
	return vehicleDTO{ID: v.ID, Name: v.Name, Plate: v.Plate, PlateNorm: v.PlateNorm, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}
}

// myVehicleDTO is a car as its owner sees it: with its QR code, when the community lets outsiders call by one.
type myVehicleDTO struct {
	vehicleDTO
	QROn   bool   `json:"qrOn"`
	QRLink string `json:"qrLink"` // "": no code yet
}

func (h handlerCtx) toMyVehicle(v domain.Vehicle, qrOn bool) myVehicleDTO {
	out := myVehicleDTO{vehicleDTO: toVehicle(v), QROn: qrOn}
	if qrOn {
		out.QRLink = h.api.Vehicles.QRLink(v)
	}
	return out
}

type vehicleInputDTO struct {
	Name  string `json:"name"`
	Plate string `json:"plate"`
}

func (h handlerCtx) myVehicles(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	vs, err := h.api.Vehicles.Mine(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	qrOn, err := h.api.Vehicles.QROn(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]myVehicleDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, h.toMyVehicle(v, qrOn))
	}
	WriteJSON(w, http.StatusOK, out)
}

// createMyVehicleQR gives a car a QR code; {"replace": true} makes a new one, and the printed one stops working.
func (h handlerCtx) createMyVehicleQR(w http.ResponseWriter, r *http.Request) {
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
	v, err := h.api.Vehicles.CreateQR(r.Context(), u.ID, id, in.Replace, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, h.toMyVehicle(v, true))
}

func (h handlerCtx) deleteMyVehicleQR(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Vehicles.RemoveQR(r.Context(), u.ID, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// printMyVehicleQR draws a car's code to print: {layout} is card, sticker or sheet, ?lang= the language of its words.
func (h handlerCtx) printMyVehicleQR(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Vehicles.MyQRPrint(r.Context(), u.ID, id, r.PathValue("layout"), h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	var buf bytes.Buffer
	err = h.api.Reports.CarQR(r.Context(), &buf, p)
	switch {
	case errors.Is(err, report.ErrBusy):
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
	case errors.Is(err, report.ErrTimeout):
		WriteError(w, http.StatusServiceUnavailable, "report_timeout")
	case err != nil:
		h.fail(w, err)
	default:
		writeSheet(w, r, "qr-"+p.Layout+".pdf", buf.Bytes())
	}
}

const (
	carQRLimit  = 60
	carQRWindow = 10 * time.Minute
)

// printedQR is what the page behind a printed code needs: whether it is a car's, a door's or a pet's, and the bot's
// link. Of a car it says nothing more; of a door, its place; of a pet, its owner's phone if they chose to show it. A code that doesn't work, for any reason, is just not found.
func (h handlerCtx) printedQR(w http.ResponseWriter, r *http.Request) {
	if h.api.Limits != nil && !h.api.Limits.Allow("car-qr:"+ClientIP(r, h.api.Cfg.TrustProxy), carQRLimit, carQRWindow) {
		h.fail(w, domain.ErrRateLimited)
		return
	}
	code, botURL := r.PathValue("code"), h.api.Messenger.BotURL()
	out := map[string]any{"kind": "car"}
	link, err := h.api.Vehicles.QRBotLink(r.Context(), botURL, code)
	if errors.Is(err, domain.ErrNotFound) && h.api.Doors != nil {
		out["kind"] = "door"
		link, out["place"], out["rings"], err = h.api.Doors.QRBotLink(r.Context(), botURL, code, h.reportLocale(r))
	}
	if errors.Is(err, domain.ErrNotFound) && h.api.Pets != nil {
		out = map[string]any{"kind": "pet"}
		link, out["phone"], err = h.api.Pets.QRBotLink(r.Context(), botURL, code)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	out["botLink"] = link
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) addMyVehicle(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in vehicleInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Vehicles.Add(r.Context(), u.ID, domain.VehicleInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toVehicle(v))
}

func (h handlerCtx) patchMyVehicle(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in vehicleInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Vehicles.Update(r.Context(), u.ID, id, domain.VehicleInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toVehicle(v))
}

func (h handlerCtx) deleteMyVehicle(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Vehicles.Remove(r.Context(), u.ID, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type vehicleOwnerDTO struct {
	ID        int64  `json:"id"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

type adminVehicleDTO struct {
	vehicleDTO
	Owner vehicleOwnerDTO `json:"owner"`
}

type vehiclePageDTO struct {
	Items []adminVehicleDTO `json:"items"`
	Total int               `json:"total"`
}

// listVehicles: ?q= (plate or owner's name; their phone too for a viewer with people.contacts), ?userId=, ?limit=,
// ?offset=.
func (h handlerCtx) listVehicles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	viewer, _ := CurrentUser(r)
	f := domain.VehicleQuery{Q: q.Get("q"), NoContacts: !viewer.Can(domain.PermPeopleContacts)}
	bad := validationFields{}
	for key, dst := range map[string]*int{"limit": &f.Limit, "offset": &f.Offset} {
		if raw := q.Get(key); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				bad[key] = "invalid"
				continue
			}
			*dst = n
		}
	}
	if raw := q.Get("userId"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			bad["userId"] = "invalid"
		}
		f.UserID = n
	}
	if len(bad) > 0 {
		h.fail(w, &domain.ValidationError{Fields: bad})
		return
	}
	rows, total, err := h.api.Vehicles.List(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := vehiclePageDTO{Items: make([]adminVehicleDTO, 0, len(rows)), Total: total}
	for _, row := range rows {
		out.Items = append(out.Items, adminVehicleDTO{vehicleDTO: toVehicle(row.Vehicle),
			Owner: vehicleOwnerDTO{ID: row.UserID, FirstName: row.FirstName, LastName: row.LastName}})
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) patchVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in vehicleInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Vehicles.AdminUpdate(r.Context(), id, domain.VehicleInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toVehicle(v))
}

func (h handlerCtx) deleteVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Vehicles.AdminRemove(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
