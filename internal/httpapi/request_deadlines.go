package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Deadlines of requests in the panel (spec 2026-12-15 §7, stage 3): the rules and the working hours, for people with
// requests.manage.

type requestDueDTO struct {
	// At: when it is due; null while the clock stands (paused).
	At      *time.Time `json:"at"`
	Paused  bool       `json:"paused"`
	Overdue bool       `json:"overdue"`
	// Whole: from filing to closing; otherwise the present step's limit.
	Whole bool `json:"whole"`
	// AutoEdge: the edge the deadline takes by itself, if it does.
	AutoEdge string `json:"autoEdge,omitempty"`
}

func toRequestDue(d domain.RequestDue) requestDueDTO {
	out := requestDueDTO{At: d.At, Paused: d.Paused, Overdue: d.Overdue, Whole: d.Deadline.Whole()}
	for _, s := range d.Deadline.Steps {
		if s.Do == domain.DeadlineEdge {
			out.AutoEdge = s.Edge
		}
	}
	return out
}

type requestDeadlineStepDTO struct {
	After     int    `json:"after"`
	Do        string `json:"do"`
	LabelID   int64  `json:"labelId,omitempty"`
	UrgencyID int64  `json:"urgencyId,omitempty"`
	Edge      string `json:"edge,omitempty"`
	Text      string `json:"text,omitempty"`
}

type requestDeadlineDTO struct {
	ID         int64                    `json:"id"`
	CategoryID *int64                   `json:"categoryId"`
	UrgencyID  *int64                   `json:"urgencyId"`
	Process    string                   `json:"process"`
	State      string                   `json:"state"`
	Limit      int                      `json:"limit"`
	WorkHours  bool                     `json:"workHours"`
	Steps      []requestDeadlineStepDTO `json:"steps"`
	Enabled    bool                     `json:"enabled"`
}

func toRequestDeadline(d domain.RequestDeadline) requestDeadlineDTO {
	out := requestDeadlineDTO{ID: d.ID, CategoryID: d.CategoryID, UrgencyID: d.UrgencyID, Process: d.Process, State: d.State,
		Limit: d.Limit, WorkHours: d.WorkHours, Enabled: d.Enabled, Steps: []requestDeadlineStepDTO{}}
	for _, s := range d.Steps {
		out.Steps = append(out.Steps, requestDeadlineStepDTO(s))
	}
	return out
}

type requestWorkHoursDTO struct {
	Days    [7]*domain.WorkDay `json:"days"`
	DaysOff []string           `json:"daysOff"`
}

func toRequestWorkHours(h domain.WorkHours) requestWorkHoursDTO { return requestWorkHoursDTO(h) }

func (h handlerCtx) saveRequestDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := optionalPathID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestDeadlineDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	d := domain.RequestDeadline{ID: id, CategoryID: in.CategoryID, UrgencyID: in.UrgencyID, Process: in.Process, State: in.State,
		Limit: in.Limit, WorkHours: in.WorkHours, Enabled: in.Enabled}
	for _, s := range in.Steps {
		d.Steps = append(d.Steps, domain.DeadlineStep(s))
	}
	d, err = h.api.Requests.SaveDeadline(r.Context(), d, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestDeadline(d))
}

func (h handlerCtx) deleteRequestDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Requests.DeleteDeadline(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) saveRequestWorkHours(w http.ResponseWriter, r *http.Request) {
	var in requestWorkHoursDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	out, err := h.api.Requests.SaveWorkHours(r.Context(), domain.WorkHours(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestWorkHours(out))
}
