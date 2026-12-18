package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Requests done in a project (#459): the dispatcher's picker, moving requests in and out, a project made of
// requests, and the project page's list.

func registerRequestProjects(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Requests == nil || h.api.Projects == nil {
		return
	}
	routes["GET /api/v1/admin/requests/project-options"] = adminRoute{domain.PermRequestsDispatch, h.requestProjectOptions}
	routes["POST /api/v1/admin/projects/{id}/requests"] = adminRoute{domain.PermRequestsDispatch, h.linkRequests}
	routes["DELETE /api/v1/admin/requests/{id}/project"] = adminRoute{domain.PermRequestsDispatch, h.unlinkRequest}
	routes["POST /api/v1/admin/projects/from-requests"] = adminRoute{domain.PermRequestsDispatch, h.projectFromRequests}
}

type projectOptionDTO struct {
	ID        int64                   `json:"id"`
	Title     string                  `json:"title"`
	Status    domain.ProjectStatus    `json:"status"`
	Published bool                    `json:"published"`
	Stages    []projectStageOptionDTO `json:"stages"`
}

type projectStageOptionDTO struct {
	ID     int64                `json:"id"`
	Title  string               `json:"title"`
	Status domain.ProjectStatus `json:"status"`
}

func (h handlerCtx) requestProjectOptions(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	list, err := h.api.Requests.ProjectOptions(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]projectOptionDTO, 0, len(list))
	for _, p := range list {
		o := projectOptionDTO{ID: p.ID, Title: p.Title, Status: p.Status, Published: p.Published, Stages: []projectStageOptionDTO{}}
		for _, st := range p.Stages {
			o.Stages = append(o.Stages, projectStageOptionDTO{ID: st.ID, Title: st.Title, Status: st.Status})
		}
		out = append(out, o)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) linkRequests(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		StageID    *int64  `json:"stageId"`
		RequestIDs []int64 `json:"requestIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	list, err := h.api.Requests.LinkToProject(r.Context(), u, in.RequestIDs, id, in.StageID, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"linked": len(list)})
}

func (h handlerCtx) unlinkRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.UnlinkFromProject(r.Context(), u, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) projectFromRequests(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in struct {
		Title      string  `json:"title"`
		Summary    string  `json:"summary"`
		RequestIDs []int64 `json:"requestIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Requests.ProjectFromRequests(r.Context(), h.api.Projects, u, in.Title, in.Summary, in.RequestIDs, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"id": p.ID, "title": p.Title})
}

// projectRequestsDTO is a project's side of the link: the count for everyone, the list for people who work requests.
type projectRequestsDTO struct {
	Count int                `json:"count"`
	Items []linkedRequestDTO `json:"items,omitempty"`
}

type linkedRequestDTO struct {
	ID             int64           `json:"id"`
	Number         int64           `json:"number"`
	Title          string          `json:"title"`
	State          string          `json:"state"`
	Process        string          `json:"process"`
	ProcessVersion int             `json:"processVersion"`
	Place          requestPlaceDTO `json:"place"`
	StageID        *int64          `json:"stageId"`
	Duplicates     int             `json:"duplicates"`
	CreatedAt      time.Time       `json:"createdAt"`
}

// projectRequests is the requests a project leads as the viewer may see them; nil while «Звернення» is off.
func (h handlerCtx) projectRequests(r *http.Request, projectID int64) (*projectRequestsDTO, error) {
	if h.api.Requests == nil {
		return nil, nil
	}
	u, _ := CurrentUser(r)
	pr, err := h.api.Requests.ProjectRequests(r.Context(), projectID, u)
	if err != nil {
		return nil, err
	}
	out := &projectRequestsDTO{Count: pr.Count}
	if pr.Items != nil {
		out.Items = []linkedRequestDTO{}
		for _, it := range pr.Items {
			out.Items = append(out.Items, linkedRequestDTO{ID: it.ID, Number: it.Number, Title: it.Title, State: it.State,
				Process: it.Process, ProcessVersion: max(it.ProcessVersion, 1), Place: toRequestPlace(it.Place),
				StageID: it.ProjectStageID, Duplicates: it.Duplicates, CreatedAt: it.CreatedAt})
		}
	}
	return out, nil
}
