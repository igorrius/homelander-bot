package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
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
	out := make([]vehicleDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, toVehicle(v))
	}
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
