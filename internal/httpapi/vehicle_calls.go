package httpapi

import (
	"bytes"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerVehicleCallsCabinet adds "call the owner" to the cabinet.
func registerVehicleCallsCabinet(h handlerCtx) {
	if h.api.Vehicles == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/vehicle-calls", RequireUser(http.HandlerFunc(h.myVehicleCalls)))
	m.Handle("POST /api/v1/me/vehicle-calls", RequireUser(http.HandlerFunc(h.callVehicleOwner)))
	m.Handle("POST /api/v1/me/vehicle-calls/{id}/answer", RequireUser(http.HandlerFunc(h.answerVehicleCall)))
}

// registerVehicleCallsAdmin adds the call log and the module's settings.
func registerVehicleCallsAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Vehicles == nil {
		return
	}
	routes["GET /api/v1/admin/vehicle-calls"] = adminRoute{domain.PermVehiclesManage, h.listVehicleCalls}
	routes["GET /api/v1/admin/vehicles/export.csv"] = adminRoute{domain.PermPrivacyManage, h.exportVehicles}
	routes["GET /api/v1/admin/vehicles/settings"] = adminRoute{domain.PermVehiclesManage, h.vehicleSettings}
	routes["PUT /api/v1/admin/vehicles/settings"] = adminRoute{domain.PermVehiclesManage, h.saveVehicleSettings}
}

type callPersonDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Premises string `json:"premises"`
	Phone    string `json:"phone,omitempty"`
	Outsider bool   `json:"outsider,omitempty"` // called by the car's QR code; id is 0
	Erased   bool   `json:"erased,omitempty"`   // an outsider whose data is gone
}

func toCallPerson(p *domain.CallPerson) *callPersonDTO {
	if p == nil {
		return nil
	}
	return &callPersonDTO{ID: p.ID, Name: p.Name, Premises: p.Premises, Phone: p.Phone, Outsider: p.Outsider, Erased: p.Erased}
}

// staffCallPerson is a person of a call in the staff's log: a phone, were it there, as the viewer may see it.
func staffCallPerson(p *domain.CallPerson, viewer domain.User) *callPersonDTO {
	d := toCallPerson(p)
	if d != nil {
		d.Phone, _ = domain.ContactsFor(viewer, d.Phone, "")
	}
	return d
}

type callDTO struct {
	ID        int64     `json:"id"`
	Plate     string    `json:"plate"`
	PlateNorm string    `json:"plateNorm"`
	Reason    string    `json:"reason"`
	Note      string    `json:"note"`
	State     string    `json:"state"`
	Answer    string    `json:"answer"`
	Escalated bool      `json:"escalated"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func toCall(c domain.VehicleCall) callDTO {
	return callDTO{ID: c.ID, Plate: c.Plate, PlateNorm: c.PlateNorm, Reason: c.Reason, Note: c.Note, State: c.State,
		Answer: c.Answer, Escalated: c.EscalatedAt != nil, CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt}
}

type outgoingCallDTO struct {
	callDTO
	Live       bool           `json:"live"`
	AnsweredBy *callPersonDTO `json:"answeredBy"`
	Owners     int            `json:"owners"`
	Declined   int            `json:"declined"`
}

type incomingCallDTO struct {
	callDTO
	CarName  string         `json:"carName"`
	CarPlate string         `json:"carPlate"`
	MyAnswer string         `json:"myAnswer"`
	Caller   *callPersonDTO `json:"caller"`
	Module   string         `json:"module,omitempty"`
	Answers  []string       `json:"answers"`
}

type myCallsDTO struct {
	Outgoing []outgoingCallDTO `json:"outgoing"`
	Incoming []incomingCallDTO `json:"incoming"`
}

func (h handlerCtx) myVehicleCalls(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	outs, ins, err := h.api.Vehicles.MyCallViews(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := myCallsDTO{Outgoing: make([]outgoingCallDTO, 0, len(outs)), Incoming: make([]incomingCallDTO, 0, len(ins))}
	for _, o := range outs {
		out.Outgoing = append(out.Outgoing, outgoingCallDTO{callDTO: toCall(o.Call), Live: o.Live, AnsweredBy: toCallPerson(o.AnsweredBy),
			Owners: o.Owners, Declined: o.Declined})
	}
	for _, in := range ins {
		out.Incoming = append(out.Incoming, incomingCallDTO{callDTO: toCall(in.Call), CarName: in.Target.CarName, CarPlate: in.Target.CarPlate,
			MyAnswer: in.Target.Answer, Caller: toCallPerson(in.Caller), Module: in.Module, Answers: in.Answers})
	}
	WriteJSON(w, http.StatusOK, out)
}

type callInputDTO struct {
	Plate  string `json:"plate"`
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

func (h handlerCtx) callVehicleOwner(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in callInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	c, err := h.api.Vehicles.Call(r.Context(), u.ID, domain.CallInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, outgoingCallDTO{callDTO: toCall(c), Live: true, Owners: len(c.Targets)})
}

type callAnswerDTO struct {
	Answer string `json:"answer"`
}

func (h handlerCtx) answerVehicleCall(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in callAnswerDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Vehicles.Answer(r.Context(), u.ID, id, in.Answer, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type adminCallDTO struct {
	callDTO
	Caller *callPersonDTO   `json:"caller"`
	Module string           `json:"module,omitempty"`
	Owners []adminCallOwner `json:"owners"`
}

type adminCallOwner struct {
	callPersonDTO
	Answer string `json:"answer"`
}

type adminCallPageDTO struct {
	Items []adminCallDTO `json:"items"`
	Total int            `json:"total"`
}

// listVehicleCalls: ?callerId=, ?ownerId=, ?limit=, ?offset=.
func (h handlerCtx) listVehicleCalls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.CallQuery{}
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
	for key, dst := range map[string]*int64{"callerId": &f.CallerID, "ownerId": &f.TargetID} {
		if raw := q.Get(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n <= 0 {
				bad[key] = "invalid"
				continue
			}
			*dst = n
		}
	}
	if len(bad) > 0 {
		h.fail(w, &domain.ValidationError{Fields: bad})
		return
	}
	u, _ := CurrentUser(r)
	calls, total, err := h.api.Vehicles.AdminCalls(r.Context(), u.ID, f)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := adminCallPageDTO{Items: make([]adminCallDTO, 0, len(calls)), Total: total}
	for _, c := range calls {
		item := adminCallDTO{callDTO: toCall(c.Call), Caller: staffCallPerson(c.Caller, u), Module: c.Module, Owners: make([]adminCallOwner, 0, len(c.Owners))}
		for _, p := range c.Owners {
			item.Owners = append(item.Owners, adminCallOwner{callPersonDTO: *staffCallPerson(&p, u), Answer: c.Answers[p.ID]})
		}
		out.Items = append(out.Items, item)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) vehicleSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Vehicles.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

func (h handlerCtx) saveVehicleSettings(w http.ResponseWriter, r *http.Request) {
	var in domain.VehicleSettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Vehicles.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// exportVehicles downloads the register as CSV in ?lang (uk: semicolons).
func (h handlerCtx) exportVehicles(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := h.api.Vehicles.ExportRegister(r.Context(), &buf, r.URL.Query().Get("lang"), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="vehicles.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
