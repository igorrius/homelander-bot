package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The resident list (People → Resident list, #370): phones admins know belong to residents, shown masked; an
// application whose phone Telegram proved and whose premises the list covers is approved at once. Also the
// application settings (the cap on pending applications) and approving several applications at once.

func registerResidentList(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/resident-list"] = adminRoute{domain.PermApplicationsReview, h.residentList}
	routes["POST /api/v1/admin/resident-list/import"] = adminRoute{domain.PermApplicationsReview, h.importResidentList}
	routes["POST /api/v1/admin/resident-list/delete"] = adminRoute{domain.PermApplicationsReview, h.deleteResidentList}
	routes["GET /api/v1/admin/applications/settings"] = adminRoute{domain.PermApplicationsReview, h.applicationSettings}
	routes["PUT /api/v1/admin/applications/settings"] = adminRoute{domain.PermApplicationsReview, h.saveApplicationSettings}
	routes["POST /api/v1/admin/applications/approve"] = adminRoute{domain.PermApplicationsReview, h.approveApplications}
	routes["PUT /api/v1/admin/applications/residencies/{id}/status"] = adminRoute{domain.PermApplicationsReview, h.setApplicationStatus}
}

type listPremiseDTO struct {
	ID             int64              `json:"id"`
	HouseName      string             `json:"houseName"`
	Number         string             `json:"number"`
	Type           domain.PremiseType `json:"type"`
	EntranceNumber *int               `json:"entranceNumber"`
	EntranceName   string             `json:"entranceName"`
}

type listUserDTO struct {
	ID        int64  `json:"id"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Status    string `json:"status"`
}

type residentListRowDTO struct {
	ID int64 `json:"id"`
	// Phone is masked: the list keeps no number whole.
	Phone       string               `json:"phone"`
	Premise     *listPremiseDTO      `json:"premise"`
	StatusNames domain.LocalizedText `json:"statusNames"`
	Note        string               `json:"note"`
	State       string               `json:"state"`
	User        *listUserDTO         `json:"user"`
	CreatedAt   time.Time            `json:"createdAt"`
}

func (h handlerCtx) residentList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.ResidentListFilter{State: q.Get("state"), Query: q.Get("q")}
	switch f.State {
	case "", domain.ListWaiting, domain.ListReview, domain.ListRegistered, domain.ListRejected, domain.ListDisabled:
	default:
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"state": "invalid"}})
		return
	}
	f.Limit, f.Offset = page(r)
	p, err := h.api.Users.ResidentList(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]residentListRowDTO, 0, len(p.Entries))
	for _, e := range p.Entries {
		d := residentListRowDTO{ID: e.Row.ID, Phone: e.Row.PhoneMasked, Note: e.Row.Note, State: e.State, CreatedAt: e.Row.CreatedAt}
		if e.Premise != nil {
			d.Premise = &listPremiseDTO{ID: e.Premise.ID, HouseName: e.House, Number: e.Premise.Number, Type: e.Premise.Type,
				EntranceName: e.Premise.EntranceName}
			if e.Premise.EntranceNumber > 0 {
				d.Premise.EntranceNumber = &e.Premise.EntranceNumber
			}
		}
		if e.Status != nil {
			d.StatusNames = e.Status.Names
		}
		if e.User != nil {
			d.User = &listUserDTO{ID: e.User.ID, FirstName: e.User.FirstName, LastName: e.User.LastName, Status: string(e.User.Status)}
		}
		items = append(items, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": p.Total, "counts": p.Counts})
}

type listLineDTO struct {
	Line    int               `json:"line"`
	Phone   string            `json:"phone"`
	Premise string            `json:"premise"`
	Outcome string            `json:"outcome"`
	Errors  map[string]string `json:"errors"`
}

// importResidentList reads a list file or pasted cells (multipart field "file"): ?dryRun=true only says what it
// would do.
func (h handlerCtx) importResidentList(w http.ResponseWriter, r *http.Request) {
	dryRun := r.URL.Query().Get("dryRun") == "true"
	data, ok := h.readUpload(w, r, "file")
	if !ok {
		return
	}
	res, err := h.api.Users.ImportResidentList(r.Context(), data, dryRun, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	lines := make([]listLineDTO, 0, len(res.Lines))
	for _, l := range res.Lines {
		lines = append(lines, listLineDTO{Line: l.Line, Phone: l.PhoneMasked, Premise: l.Premise, Outcome: l.Outcome, Errors: l.Errors})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"dryRun": dryRun, "added": res.Added, "duplicates": res.Duplicates,
		"existing": res.Existing, "errors": res.Errors, "approved": res.Approved, "lines": lines})
}

func (h handlerCtx) deleteResidentList(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Users.DeleteResidentList(r.Context(), in.IDs, in.All, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func (h handlerCtx) applicationSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Users.ApplicationSettings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"pendingCap": st.PendingCap, "minPendingCap": domain.MinPendingCap,
		"maxPendingCap": domain.MaxPendingCap, "joinFormHours": int(st.JoinFormDeadline() / time.Hour), "maxJoinFormHours": domain.MaxJoinFormHours,
		"rejectedEraseDays": int(st.RejectedKeep() / (24 * time.Hour)), "maxRejectedEraseDays": domain.MaxRejectedEraseDays})
}

func (h handlerCtx) saveApplicationSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PendingCap        int  `json:"pendingCap"`
		JoinFormHours     *int `json:"joinFormHours"`
		RejectedEraseDays *int `json:"rejectedEraseDays"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Users.SaveApplicationSettings(r.Context(), domain.ApplicationSettings{PendingCap: in.PendingCap, JoinFormHours: in.JoinFormHours, RejectedEraseDays: in.RejectedEraseDays}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.applicationSettings(w, r)
}

func (h handlerCtx) approveApplications(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	n, failed, err := h.api.Users.ApproveMany(r.Context(), in.IDs, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"approved": n, "failed": failed})
}
