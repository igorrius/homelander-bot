package httpapi

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The requests module (spec 2026-12-15, epic #445). One set of routes serves the cabinet and the team: the domain
// checks every call against the person (resident, assignee, category team, dispatcher). The panel's own routes are
// the board, the setup and the dispatcher's powers, each naming its permission.

func registerRequestsCabinet(h handlerCtx) {
	if h.api.Requests == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/requests", RequireUser(http.HandlerFunc(h.myRequests)))
	m.Handle("GET /api/v1/me/requests/catalog", RequireUser(http.HandlerFunc(h.requestCatalog)))
	m.Handle("POST /api/v1/me/requests", RequireUser(http.HandlerFunc(h.fileRequest)))
	m.Handle("POST /api/v1/me/requests/files", RequireUser(http.HandlerFunc(h.uploadRequestFile)))
	m.Handle("GET /api/v1/me/requests/{id}", RequireUser(http.HandlerFunc(h.getRequest)))
	m.Handle("POST /api/v1/me/requests/{id}/comments", RequireUser(http.HandlerFunc(h.commentRequest)))
	m.Handle("POST /api/v1/me/requests/{id}/transitions", RequireUser(http.HandlerFunc(h.transitionRequest)))
	m.Handle("POST /api/v1/me/requests/{id}/take", RequireUser(http.HandlerFunc(h.takeRequest)))
	m.Handle("POST /api/v1/me/requests/{id}/votes", RequireUser(http.HandlerFunc(h.voteRequest)))
	m.Handle("PUT /api/v1/me/requests/{id}/follow", RequireUser(http.HandlerFunc(h.followRequest)))
	m.Handle("DELETE /api/v1/me/requests/{id}/follow", RequireUser(http.HandlerFunc(h.followRequest)))
	m.Handle("GET /api/v1/me/requests/{id}/files/{name}", RequireUser(http.HandlerFunc(h.requestFile)))
}

func registerRequestsAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Requests == nil {
		return
	}
	routes["GET /api/v1/admin/requests"] = adminRoute{domain.PermRequestsWork, h.boardRequests}
	routes["GET /api/v1/admin/requests/stats"] = adminRoute{domain.PermRequestsWork, h.requestStats}
	routes["POST /api/v1/admin/requests"] = adminRoute{domain.PermRequestsFileFor, h.fileRequestStaff}
	routes["POST /api/v1/admin/requests/{id}/move"] = adminRoute{domain.PermRequestsDispatch, h.moveRequest}
	routes["PUT /api/v1/admin/requests/{id}/merge"] = adminRoute{domain.PermRequestsDispatch, h.mergeRequest}
	routes["DELETE /api/v1/admin/requests/{id}/merge"] = adminRoute{domain.PermRequestsDispatch, h.unmergeRequest}
	routes["PUT /api/v1/admin/requests/{id}/assignees"] = adminRoute{domain.PermRequestsDispatch, h.assignRequest}
	routes["POST /api/v1/admin/requests/{id}/entries/{entry}/publish"] = adminRoute{domain.PermRequestsWork, h.publishRequestEntry}
	routes["GET /api/v1/admin/requests/assignable"] = adminRoute{domain.PermRequestsDispatch, h.assignableRequest}
	routes["GET /api/v1/admin/requests/premise-people"] = adminRoute{domain.PermRequestsFileFor, h.requestPremisePeople}
	routes["GET /api/v1/admin/request-setup"] = adminRoute{domain.PermRequestsManage, h.requestSetup}
	routes["POST /api/v1/admin/request-setup/categories"] = adminRoute{domain.PermRequestsManage, h.saveRequestCategory}
	routes["PUT /api/v1/admin/request-setup/categories/{id}"] = adminRoute{domain.PermRequestsManage, h.saveRequestCategory}
	routes["POST /api/v1/admin/request-setup/urgencies"] = adminRoute{domain.PermRequestsManage, h.saveRequestUrgency}
	routes["PUT /api/v1/admin/request-setup/urgencies/{id}"] = adminRoute{domain.PermRequestsManage, h.saveRequestUrgency}
	routes["GET /api/v1/admin/request-setup/processes"] = adminRoute{domain.PermRequestsManage, h.listRequestProcesses}
	routes["POST /api/v1/admin/request-setup/processes"] = adminRoute{domain.PermRequestsManage, h.saveRequestProcess}
	routes["POST /api/v1/admin/request-setup/processes/validate"] = adminRoute{domain.PermRequestsManage, h.validateRequestProcess}
	routes["GET /api/v1/admin/request-setup/processes/{key}"] = adminRoute{domain.PermRequestsManage, h.getRequestProcess}
	routes["PUT /api/v1/admin/request-setup/processes/{key}"] = adminRoute{domain.PermRequestsManage, h.saveRequestProcess}
	routes["DELETE /api/v1/admin/request-setup/processes/{key}"] = adminRoute{domain.PermRequestsManage, h.deleteRequestProcess}
	routes["DELETE /api/v1/admin/request-setup/processes/{key}/draft"] = adminRoute{domain.PermRequestsManage, h.discardRequestProcess}
	routes["POST /api/v1/admin/request-setup/processes/{key}/draft-from/{version}"] = adminRoute{domain.PermRequestsManage, h.draftRequestProcessFrom}
	routes["GET /api/v1/admin/request-setup/processes/{key}/publish"] = adminRoute{domain.PermRequestsManage, h.previewRequestProcess}
	routes["POST /api/v1/admin/request-setup/processes/{key}/publish"] = adminRoute{domain.PermRequestsManage, h.publishRequestProcess}
	routes["POST /api/v1/admin/request-setup/deadlines"] = adminRoute{domain.PermRequestsManage, h.saveRequestDeadline}
	routes["PUT /api/v1/admin/request-setup/deadlines/{id}"] = adminRoute{domain.PermRequestsManage, h.saveRequestDeadline}
	routes["DELETE /api/v1/admin/request-setup/deadlines/{id}"] = adminRoute{domain.PermRequestsManage, h.deleteRequestDeadline}
	routes["POST /api/v1/admin/request-setup/rules"] = adminRoute{domain.PermRequestsManage, h.saveRequestRule}
	routes["PUT /api/v1/admin/request-setup/rules/{id}"] = adminRoute{domain.PermRequestsManage, h.saveRequestRule}
	routes["DELETE /api/v1/admin/request-setup/rules/{id}"] = adminRoute{domain.PermRequestsManage, h.deleteRequestRule}
	routes["POST /api/v1/admin/request-setup/rules/try"] = adminRoute{domain.PermRequestsManage, h.tryRequestRule}
	routes["PUT /api/v1/admin/request-setup/work-hours"] = adminRoute{domain.PermRequestsManage, h.saveRequestWorkHours}
	registerRequestProjects(h, routes)
}

// ---- DTOs ----

type requestCategoryDTO struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Icon             string  `json:"icon"`
	DefaultUrgencyID *int64  `json:"defaultUrgencyId"`
	ResidentsMayFile bool    `json:"residentsMayFile"`
	Process          string  `json:"process"`
	TeamRoleIDs      []int64 `json:"teamRoleIds"`
	Distribution     string  `json:"distribution"`
	NotifyLabelID    *int64  `json:"notifyLabelId"`
	Archived         bool    `json:"archived"`
}

func toRequestCategory(c domain.RequestCategory) requestCategoryDTO {
	if c.TeamRoleIDs == nil {
		c.TeamRoleIDs = []int64{}
	}
	return requestCategoryDTO{ID: c.ID, Name: c.Name, Icon: c.Icon, DefaultUrgencyID: c.DefaultUrgencyID,
		ResidentsMayFile: c.ResidentsMayFile, Process: c.Process, TeamRoleIDs: c.TeamRoleIDs, Distribution: c.Distribution,
		NotifyLabelID: c.NotifyLabelID, Archived: c.Archived}
}

type requestUrgencyDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Archived bool   `json:"archived"`
}

func toRequestUrgency(u domain.RequestUrgency) requestUrgencyDTO {
	return requestUrgencyDTO{ID: u.ID, Name: u.Name, Color: u.Color, Archived: u.Archived}
}

type requestPlaceDTO struct {
	Scope          string `json:"scope"`
	HouseID        int64  `json:"houseId,omitempty"`
	HouseName      string `json:"houseName,omitempty"`
	EntranceID     int64  `json:"entranceId,omitempty"`
	EntranceNumber int    `json:"entranceNumber,omitempty"`
	EntranceName   string `json:"entranceName,omitempty"`
	PremiseID      int64  `json:"premiseId,omitempty"`
	PremiseNumber  string `json:"premiseNumber,omitempty"`
	Floor          *int   `json:"floor,omitempty"`
	Text           string `json:"text,omitempty"`
}

func toRequestPlace(p domain.RequestPlace) requestPlaceDTO {
	return requestPlaceDTO{Scope: p.Scope, HouseID: p.HouseID, HouseName: p.HouseName, EntranceID: p.EntranceID,
		EntranceNumber: p.EntranceNumber, EntranceName: p.EntranceName, PremiseID: p.PremiseID, PremiseNumber: p.PremiseNumber,
		Floor: p.Floor, Text: p.Text}
}

type requestItemDTO struct {
	ID             int64           `json:"id"`
	Number         int64           `json:"number"`
	Title          string          `json:"title"`
	CategoryID     int64           `json:"categoryId"`
	UrgencyID      int64           `json:"urgencyId"`
	State          string          `json:"state"`
	Process        string          `json:"process"`
	ProcessVersion int             `json:"processVersion"`
	Place          requestPlaceDTO `json:"place"`
	Source         string          `json:"source"`
	AuthorUserID   *int64          `json:"authorUserId"`
	AuthorModule   string          `json:"authorModule,omitempty"`
	OnBehalfUserID *int64          `json:"onBehalfUserId"`
	CallerName     string          `json:"callerName,omitempty"`
	CallerPhone    string          `json:"callerPhone,omitempty"`
	Assignees      []int64         `json:"assignees"`
	Team           bool            `json:"team"`
	Own            bool            `json:"own"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	ClosedAt       *time.Time      `json:"closedAt"`
	// DuplicateOf: merged into that request (its id; 0 to a viewer who can't open it); Duplicates: how many were
	// merged into this one.
	DuplicateOf *int64 `json:"duplicateOf"`
	Duplicates  int    `json:"duplicates"`
	// Project: the project the request is done in, as the viewer may see it (a draft: no id or title); null: none.
	Project *requestProjectDTO `json:"project"`
	// Due: the nearest deadline, for the team; null: none.
	Due *requestDueDTO `json:"due"`
}

type requestProjectDTO struct {
	ID         int64  `json:"id,omitempty"`
	Title      string `json:"title,omitempty"`
	StageID    *int64 `json:"stageId,omitempty"`
	StageTitle string `json:"stageTitle,omitempty"`
	Published  bool   `json:"published"`
}

func toRequestProject(p *domain.RequestProjectRef) *requestProjectDTO {
	if p == nil {
		return nil
	}
	return &requestProjectDTO{ID: p.ID, Title: p.Title, StageID: p.StageID, StageTitle: p.StageTitle, Published: p.Published}
}

func toRequestItem(r domain.Request, p domain.RequestPlace, team, own bool) requestItemDTO {
	if r.Assignees == nil {
		r.Assignees = []int64{}
	}
	return requestItemDTO{ID: r.ID, Number: r.Number, Title: r.Title, CategoryID: r.CategoryID, UrgencyID: r.UrgencyID,
		State: r.State, Process: r.Process, ProcessVersion: max(r.ProcessVersion, 1), Place: toRequestPlace(p), Source: r.Source, AuthorUserID: r.AuthorUserID,
		AuthorModule: r.AuthorModule, OnBehalfUserID: r.OnBehalfUserID, CallerName: r.CallerName, CallerPhone: r.CallerPhone,
		Assignees: r.Assignees, Team: team, Own: own, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ClosedAt: r.ClosedAt,
		DuplicateOf: r.DuplicateOf, Duplicates: r.Duplicates}
}

type requestRefDTO struct {
	ID     int64  `json:"id,omitempty"`
	Number int64  `json:"number"`
	Title  string `json:"title,omitempty"`
	State  string `json:"state,omitempty"`
}

func toRequestRef(r domain.RequestRef) requestRefDTO {
	return requestRefDTO{ID: r.ID, Number: r.Number, Title: r.Title, State: r.State}
}

type requestFileDTO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

func toRequestFile(f domain.RequestFile) requestFileDTO {
	return requestFileDTO{ID: f.ID, Name: f.StoredName, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size}
}

type requestEntryDTO struct {
	ID           int64            `json:"id"`
	Kind         string           `json:"kind"`
	Public       bool             `json:"public"`
	AuthorUserID *int64           `json:"authorUserId"`
	AuthorModule string           `json:"authorModule,omitempty"`
	Text         string           `json:"text"`
	Data         map[string]any   `json:"data"`
	Files        []requestFileDTO `json:"files"`
	CreatedAt    time.Time        `json:"createdAt"`
	Erased       bool             `json:"erased"`
}

func toRequestEntry(e domain.RequestEntry) requestEntryDTO {
	files := make([]requestFileDTO, 0, len(e.Files))
	for _, f := range e.Files {
		files = append(files, toRequestFile(f))
	}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	return requestEntryDTO{ID: e.ID, Kind: e.Kind, Public: e.Public, AuthorUserID: e.AuthorUserID, AuthorModule: e.AuthorModule,
		Text: e.Text, Data: e.Data, Files: files, CreatedAt: e.CreatedAt, Erased: e.ErasedAt != nil}
}

type requestEdgeDTO struct {
	ID      string                `json:"id"`
	To      string                `json:"to"`
	Label   map[string]string     `json:"label"`
	Require []domain.ProcessField `json:"require"`
}

// requestVoteDTO is a step the request waits on until enough people approve it.
type requestVoteDTO struct {
	Edge     string            `json:"edge"`
	To       string            `json:"to"`
	Label    map[string]string `json:"label"`
	Approved []int64           `json:"approved"`
	Need     int               `json:"need"`
	CanVote  bool              `json:"canVote"`
	Voted    bool              `json:"voted"`
}

type requestViewDTO struct {
	requestItemDTO
	Category   requestCategoryDTO `json:"category"`
	Urgency    requestUrgencyDTO  `json:"urgency"`
	Names      map[string]string  `json:"names"`
	Following  bool               `json:"following"`
	Followers  int                `json:"followers"`
	Entries    []requestEntryDTO  `json:"entries"`
	Edges      []requestEdgeDTO   `json:"edges"`
	Approvals  []requestVoteDTO   `json:"approvals"`
	Fields     map[string]string  `json:"fields"`
	CanMove    bool               `json:"canMove"`
	CanAssign  bool               `json:"canAssign"`
	CanComment bool               `json:"canComment"`
	CanFollow  bool               `json:"canFollow"`
	CanTake    bool               `json:"canTake"`
	CanMerge   bool               `json:"canMerge"`
	CanUnmerge bool               `json:"canUnmerge"`
	// CanLinkProject: a dispatcher may move the request into a project or take it out.
	CanLinkProject bool `json:"canLinkProject"`
	// Main: the request this one was merged into (id and title only if the viewer may open it); DuplicateList: the
	// requests merged into this one, team only.
	Main          *requestRefDTO  `json:"main"`
	DuplicateList []requestRefDTO `json:"duplicateList"`
	Process       domain.Process  `json:"processGraph"`
	// OnBehalfPhone: the phone of the person filed for, team only (masked without people.contacts).
	OnBehalfPhone string `json:"onBehalfPhone,omitempty"`
	// Dues: its deadlines, the nearest first, team only.
	Dues []requestDueDTO `json:"dues"`
}

func toRequestView(v domain.RequestView) requestViewDTO {
	item := toRequestItem(v.Request, v.Place, v.Team, v.Own)
	item.Project = toRequestProject(v.Project)
	out := requestViewDTO{requestItemDTO: item, CanLinkProject: v.CanLinkProject,
		Category: toRequestCategory(v.Category), Urgency: toRequestUrgency(v.Urgency), Names: map[string]string{},
		Following: v.Following, Followers: v.Followers, Entries: []requestEntryDTO{}, Edges: []requestEdgeDTO{},
		CanMove: v.CanMove, CanAssign: v.CanAssign, CanComment: v.CanComment, CanFollow: v.CanFollow, CanTake: v.CanTake, Process: v.Process,
		OnBehalfPhone: v.OnBehalfPhone, CanMerge: v.CanMerge, CanUnmerge: v.CanUnmerge, DuplicateList: []requestRefDTO{},
		Approvals: []requestVoteDTO{}, Fields: map[string]string{}, Dues: []requestDueDTO{}}
	for _, d := range v.Dues {
		out.Dues = append(out.Dues, toRequestDue(d))
	}
	if len(out.Dues) > 0 {
		out.Due = &out.Dues[0]
	}
	if v.Team {
		for k, x := range v.Fields { // the values steps set; residents see them only in public entries
			out.Fields[k] = x
		}
	}
	for _, a := range v.Approvals {
		out.Approvals = append(out.Approvals, requestVoteDTO{Edge: a.Edge.ID, To: a.Edge.To, Label: a.Edge.Label,
			Approved: a.Approved, Need: a.Need, CanVote: a.CanVote, Voted: a.Voted})
	}
	if v.Main != nil {
		m := toRequestRef(*v.Main)
		out.Main = &m
		if !v.MainVisible {
			out.DuplicateOf = nil
		}
	}
	for _, d := range v.DuplicateList {
		out.DuplicateList = append(out.DuplicateList, toRequestRef(d))
	}
	if !v.Team {
		out.Category.TeamRoleIDs = []int64{}
	}
	for id, n := range v.Names {
		out.Names[strconv.FormatInt(id, 10)] = n
	}
	for _, e := range v.Entries {
		out.Entries = append(out.Entries, toRequestEntry(e))
	}
	for _, e := range v.Edges {
		req := e.Require
		if req == nil {
			req = []domain.ProcessField{}
		}
		out.Edges = append(out.Edges, requestEdgeDTO{ID: e.ID, To: e.To, Label: e.Label, Require: req})
	}
	return out
}

// ---- reading ----

func (h handlerCtx) listRequests(w http.ResponseWriter, r *http.Request, mine bool) {
	u, _ := CurrentUser(r)
	q := r.URL.Query()
	f := domain.RequestQuery{State: q.Get("state"), Q: q.Get("q")}
	bad := validationFields{}
	f.Open = queryBool(r, "open", bad)
	if b := queryBool(r, "overdue", bad); b != nil && !mine {
		f.Overdue = *b
	}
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
	for key, dst := range map[string]*int64{"categoryId": &f.CategoryID, "urgencyId": &f.UrgencyID, "assigneeId": &f.AssigneeID,
		"entranceId": &f.EntranceID} {
		if raw := q.Get(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n <= 0 {
				bad[key] = "invalid"
				continue
			}
			*dst = n
		}
	}
	if q.Get("assignee") == "me" {
		f.AssigneeID = u.ID
	}
	if len(bad) > 0 {
		h.fail(w, &domain.ValidationError{Fields: bad})
		return
	}
	items, total, err := h.api.Requests.List(r.Context(), u, f, mine)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]requestItemDTO, 0, len(items))
	for _, it := range items {
		item := toRequestItem(it.Request, it.Place, it.Team, it.Own)
		item.Project = toRequestProject(it.Project)
		if it.Due != nil {
			d := toRequestDue(*it.Due)
			item.Due = &d
		}
		out = append(out, item)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

func (h handlerCtx) myRequests(w http.ResponseWriter, r *http.Request) { h.listRequests(w, r, true) }
func (h handlerCtx) boardRequests(w http.ResponseWriter, r *http.Request) {
	h.listRequests(w, r, false)
}

// requestCatalog gives what a form needs: the categories the person may file (residents: those open to them) and
// the urgencies.
func (h handlerCtx) requestCatalog(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	cats, err := h.api.Requests.Categories(r.Context(), false)
	if err != nil {
		h.fail(w, err)
		return
	}
	urgs, err := h.api.Requests.Urgencies(r.Context(), false)
	if err != nil {
		h.fail(w, err)
		return
	}
	staff := u.Can(domain.PermRequestsFileFor) || u.Can(domain.PermRequestsWork)
	oc := []requestCategoryDTO{}
	for _, c := range cats {
		if staff || c.ResidentsMayFile {
			d := toRequestCategory(c)
			if !staff {
				d.TeamRoleIDs = []int64{}
			}
			oc = append(oc, d)
		}
	}
	ou := []requestUrgencyDTO{}
	for _, x := range urgs {
		ou = append(ou, toRequestUrgency(x))
	}
	places, err := h.api.Requests.Places(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	if u.Can(domain.PermRequestsFileFor) {
		// Staff file anywhere: every house and entrance on top of their own places; premises are searched.
		all, err := h.api.Requests.AllPlaces(r.Context())
		if err != nil {
			h.fail(w, err)
			return
		}
		places = all
	}
	op := make([]requestPlaceDTO, 0, len(places))
	for _, p := range places {
		op = append(op, toRequestPlace(p))
	}
	procs, err := h.api.Requests.ProcessGraphs(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"categories": oc, "urgencies": ou, "processes": procs,
		"staff": staff, "fileFor": u.Can(domain.PermRequestsFileFor), "places": op})
}

func (h handlerCtx) getRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Requests.Get(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestView(v))
}

func (h handlerCtx) requestStats(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Requests.Stats(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestStats(st))
}

type requestStatsDTO struct {
	Open             int            `json:"open"`
	Closed           int            `json:"closed"`
	ByState          map[string]int `json:"byState"`
	ByCategory       map[string]int `json:"byCategory"`
	ByUrgency        map[string]int `json:"byUrgency"`
	MedianCloseHours float64        `json:"medianCloseHours"`
	Overdue          int            `json:"overdue"`
}

func toRequestStats(st domain.RequestStats) requestStatsDTO {
	out := requestStatsDTO{Open: st.Open, Closed: st.Closed, ByState: st.ByState, ByCategory: map[string]int{},
		ByUrgency: map[string]int{}, MedianCloseHours: st.MedianCloseHours, Overdue: st.Overdue}
	for k, v := range st.ByCategory {
		out.ByCategory[strconv.FormatInt(k, 10)] = v
	}
	for k, v := range st.ByUrgency {
		out.ByUrgency[strconv.FormatInt(k, 10)] = v
	}
	return out
}

// ---- filing and acting ----

type newRequestDTO struct {
	CategoryID     int64   `json:"categoryId"`
	UrgencyID      int64   `json:"urgencyId"`
	Title          string  `json:"title"`
	Text           string  `json:"text"`
	Scope          string  `json:"scope"`
	PremiseID      int64   `json:"premiseId"`
	EntranceID     int64   `json:"entranceId"`
	HouseID        int64   `json:"houseId"`
	PlaceText      string  `json:"placeText"`
	FileIDs        []int64 `json:"fileIds"`
	OnBehalfUserID int64   `json:"onBehalfUserId"`
	CallerName     string  `json:"callerName"`
	CallerPhone    string  `json:"callerPhone"`
	Source         string  `json:"source"`
}

func (in newRequestDTO) domain() domain.NewRequest {
	return domain.NewRequest{CategoryID: in.CategoryID, UrgencyID: in.UrgencyID, Title: in.Title, Text: in.Text, Scope: in.Scope,
		PremiseID: in.PremiseID, EntranceID: in.EntranceID, HouseID: in.HouseID, PlaceText: in.PlaceText, FileIDs: in.FileIDs,
		OnBehalfUserID: in.OnBehalfUserID, CallerName: in.CallerName, CallerPhone: in.CallerPhone, Source: in.Source}
}

func (h handlerCtx) fileRequestAs(w http.ResponseWriter, r *http.Request, staff bool) {
	u, _ := CurrentUser(r)
	var in newRequestDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	nr := in.domain()
	if !staff {
		// The cabinet never files for others or as the dispatcher; the panel's intake route does.
		nr.OnBehalfUserID, nr.CallerName, nr.CallerPhone = 0, "", ""
		if nr.Source != domain.RequestSourceBot {
			nr.Source = domain.RequestSourceCabinet
		}
	} else if nr.Source == "" {
		nr.Source = domain.RequestSourceDispatcher
	}
	req, err := h.api.Requests.File(r.Context(), u, nr, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"id": req.ID, "number": req.Number})
}

func (h handlerCtx) fileRequest(w http.ResponseWriter, r *http.Request) { h.fileRequestAs(w, r, false) }
func (h handlerCtx) fileRequestStaff(w http.ResponseWriter, r *http.Request) {
	h.fileRequestAs(w, r, true)
}

type requestCommentDTO struct {
	Text    string  `json:"text"`
	Public  bool    `json:"public"`
	FileIDs []int64 `json:"fileIds"`
}

func (h handlerCtx) commentRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestCommentDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	e, err := h.api.Requests.Comment(r.Context(), u, id, in.Text, in.Public, in.FileIDs, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toRequestEntry(e))
}

type requestTransitionDTO struct {
	Edge      string             `json:"edge"`
	Assignees []int64            `json:"assignees"`
	Texts     map[string]string  `json:"texts"`
	Files     map[string][]int64 `json:"files"`
	Values    map[string]string  `json:"values"`
	UrgencyID int64              `json:"urgencyId"`
}

func (h handlerCtx) transitionRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestTransitionDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Transition(r.Context(), u, id, in.Edge, domain.TransitionInput{Assignees: in.Assignees,
		Texts: in.Texts, Files: in.Files, Values: in.Values, UrgencyID: in.UrgencyID}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

// voteRequest approves or rejects a step that needs approvals.
func (h handlerCtx) voteRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Edge    string `json:"edge"`
		Approve bool   `json:"approve"`
		Text    string `json:"text"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Vote(r.Context(), u, id, in.Edge, in.Approve, in.Text, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

// takeRequest: a member of the category's team takes a new request themselves; 409 when someone was first.
func (h handlerCtx) takeRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Take(r.Context(), u, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) followRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Requests.Follow(r.Context(), u, id, r.Method == http.MethodPut); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type requestMoveDTO struct {
	To     string `json:"to"`
	Text   string `json:"text"`
	Public bool   `json:"public"`
}

func (h handlerCtx) moveRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestMoveDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Move(r.Context(), u, id, in.To, in.Text, in.Public, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) mergeRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Main int64 `json:"main"` // the main request's number
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Merge(r.Context(), u, id, in.Main, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) unmergeRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Unmerge(r.Context(), u, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) assignRequest(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Assignees []int64 `json:"assignees"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.Assign(r.Context(), u, id, in.Assignees, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequest(w, r)
}

func (h handlerCtx) publishRequestEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	entry, err := pathID(r, "entry")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Requests.PublishEntry(r.Context(), u, id, entry, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) assignableRequest(w http.ResponseWriter, r *http.Request) {
	cat, err := strconv.ParseInt(r.URL.Query().Get("categoryId"), 10, 64)
	if err != nil || cat <= 0 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"categoryId": "invalid"}})
		return
	}
	ps, err := h.api.Requests.Assignable(r.Context(), cat)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"id": p.ID, "name": p.Name})
	}
	WriteJSON(w, http.StatusOK, out)
}

// requestPremisePeople lists a premise's active residents for the intake form: picking one files for them and fills
// the caller's name and phone.
func (h handlerCtx) requestPremisePeople(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := strconv.ParseInt(r.URL.Query().Get("premiseId"), 10, 64)
	if err != nil || id <= 0 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"premiseId": "invalid"}})
		return
	}
	ps, err := h.api.Requests.PremisePeople(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	loc := h.userLocale(r)
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"id": p.ID, "name": p.Name, "phone": p.Phone, "status": statusName(p.Status, loc)})
	}
	WriteJSON(w, http.StatusOK, out)
}

// ---- setup ----

func (h handlerCtx) requestSetup(w http.ResponseWriter, r *http.Request) {
	cats, err := h.api.Requests.Categories(r.Context(), true)
	if err != nil {
		h.fail(w, err)
		return
	}
	urgs, err := h.api.Requests.Urgencies(r.Context(), true)
	if err != nil {
		h.fail(w, err)
		return
	}
	oc, ou := []requestCategoryDTO{}, []requestUrgencyDTO{}
	for _, c := range cats {
		oc = append(oc, toRequestCategory(c))
	}
	for _, u := range urgs {
		ou = append(ou, toRequestUrgency(u))
	}
	procs, err := h.api.Requests.Processes(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	op := make([]requestProcessDTO, 0, len(procs))
	for _, p := range procs {
		op = append(op, toRequestProcess(p))
	}
	rules, err := h.api.Requests.Deadlines(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	hours, err := h.api.Requests.WorkHours(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	od := make([]requestDeadlineDTO, 0, len(rules))
	for _, d := range rules {
		od = append(od, toRequestDeadline(d))
	}
	auto, topics, err := h.api.Requests.RulesAndTopics(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	oa := make([]requestRuleDTO, 0, len(auto))
	for _, x := range auto {
		oa = append(oa, toRequestRule(x))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"categories": oc, "urgencies": ou, "processes": op, "rules": oa, "topics": topics,
		"deadlines": od, "workHours": toRequestWorkHours(hours),
		"fieldTypes": domain.ProcessFieldTypes, "conditionOps": domain.ProcessConditionOps, "icons": domain.RequestCategoryIcons, "colors": domain.RequestUrgencyColors})
}

func optionalPathID(r *http.Request) (int64, error) {
	if r.PathValue("id") == "" {
		return 0, nil
	}
	return pathID(r, "id")
}

func (h handlerCtx) saveRequestCategory(w http.ResponseWriter, r *http.Request) {
	id, err := optionalPathID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestCategoryDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	c, err := h.api.Requests.SaveCategory(r.Context(), domain.RequestCategory{ID: id, Name: in.Name, Icon: in.Icon,
		DefaultUrgencyID: in.DefaultUrgencyID, ResidentsMayFile: in.ResidentsMayFile, Process: in.Process,
		TeamRoleIDs: in.TeamRoleIDs, Distribution: in.Distribution, NotifyLabelID: in.NotifyLabelID, Archived: in.Archived}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestCategory(c))
}

func (h handlerCtx) saveRequestUrgency(w http.ResponseWriter, r *http.Request) {
	id, err := optionalPathID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in requestUrgencyDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, err := h.api.Requests.SaveUrgency(r.Context(), domain.RequestUrgency{ID: id, Name: in.Name, Color: in.Color,
		Archived: in.Archived}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestUrgency(u))
}

// ---- files ----

func (h handlerCtx) uploadRequestFile(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	f, err := h.api.Requests.Upload(r.Context(), u, domain.UploadFile{Name: name, Data: data})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toRequestFile(f))
}

// requestFile serves a request's file to a person who sees its entry, never cached.
func (h handlerCtx) requestFile(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	f, body, err := h.api.Requests.OpenFile(r.Context(), u, id, r.PathValue("name"))
	if err != nil {
		h.fail(w, err)
		return
	}
	defer func() { _ = body.Close() }()
	disposition := "inline"
	if r.URL.Query().Get("download") != "" {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", f.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.FileName}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}
