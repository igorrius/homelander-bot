package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerProjectsAdmin adds the admin panel's project routes, all projects.manage. Its holders manage everything
// about every project there (owner, 2026-12-03): list, create, team, publish, delete, reopen and the module's
// settings, plus every management route of the cabinet under /admin/projects, served by the same handlers.
func registerProjectsAdmin(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/projects"] = adminRoute{domain.PermProjectsManage, h.adminProjects}
	routes["POST /api/v1/admin/projects"] = adminRoute{domain.PermProjectsManage, h.createProject}
	routes["GET /api/v1/admin/projects/settings"] = adminRoute{domain.PermProjectsManage, h.projectSettings}
	routes["PUT /api/v1/admin/projects/settings"] = adminRoute{domain.PermProjectsManage, h.saveProjectSettings}
	routes["GET /api/v1/admin/projects/{id}"] = adminRoute{domain.PermProjectsManage, h.adminProject}
	routes["PUT /api/v1/admin/projects/{id}/team"] = adminRoute{domain.PermProjectsManage, h.setProjectTeam}
	routes["POST /api/v1/admin/projects/{id}/publish"] = adminRoute{domain.PermProjectsManage, h.publishProject}
	routes["POST /api/v1/admin/projects/{id}/reopen"] = adminRoute{domain.PermProjectsManage, h.reopenProject}
	routes["POST /api/v1/admin/projects/{id}/delete"] = adminRoute{domain.PermProjectsManage, h.deleteProject}
	for pattern, fn := range h.projectManageRoutes() {
		routes[pattern] = adminRoute{domain.PermProjectsManage, fn}
	}
}

// projectManageRoutes are the management routes the cabinet's team and the admin panel share, keyed by method and
// the path after the place's base ("/api/v1/projects" or "/api/v1/admin/projects").
func (h handlerCtx) projectManageRoutes() map[string]http.HandlerFunc {
	shared := map[string]http.HandlerFunc{
		"GET /options":                           h.projectOptions,
		"GET /premises":                          h.projectPremises,
		"GET /queue":                             h.contributionQueue,
		"PATCH /{id}":                            h.patchProject,
		"POST /{id}/cover":                       h.uploadProjectCover,
		"DELETE /{id}/cover":                     h.deleteProjectCover,
		"POST /{id}/stages":                      h.addProjectStage,
		"PATCH /{id}/stages/{stageId}":           h.patchProjectStage,
		"DELETE /{id}/stages/{stageId}":          h.deleteProjectStage,
		"GET /{id}/contributions":                h.projectContributions,
		"POST /{id}/contributions":               h.recordContribution,
		"GET /{id}/contributions/{cid}":          h.projectContribution,
		"PATCH /{id}/contributions/{cid}":        h.editContribution,
		"POST /{id}/contributions/{cid}/confirm": h.confirmContribution,
		"POST /{id}/contributions/{cid}/reject":  h.rejectContribution,
		"POST /{id}/contributions/{cid}/cancel":  h.cancelContribution,
		"GET /{id}/report/{format}":              h.projectReport,
	}
	for route, fn := range h.expenseRoutes() {
		shared[route] = fn
	}
	for route, fn := range h.telegramRoutes() {
		shared[route] = fn
	}
	out := make(map[string]http.HandlerFunc, len(shared))
	for route, fn := range shared {
		method, path, _ := strings.Cut(route, " ")
		out[method+" /api/v1/admin/projects"+path] = fn
	}
	return out
}

// registerProjectsCabinet adds the cabinet's project routes: residents read, the team manages. Every route but the
// cover sees the person as CabinetUser gives them, so an admin acts here only as a resident and team member.
func registerProjectsCabinet(h handlerCtx) {
	m := h.s.API()
	for pattern, fn := range map[string]http.HandlerFunc{
		"GET /api/v1/projects":                          h.cabinetProjects,
		"GET /api/v1/projects/options":                  h.projectOptions,
		"GET /api/v1/projects/{id}":                     h.cabinetProject,
		"PATCH /api/v1/projects/{id}":                   h.patchProject,
		"POST /api/v1/projects/{id}/cover":              h.uploadProjectCover,
		"DELETE /api/v1/projects/{id}/cover":            h.deleteProjectCover,
		"POST /api/v1/projects/{id}/stages":             h.addProjectStage,
		"PATCH /api/v1/projects/{id}/stages/{stageId}":  h.patchProjectStage,
		"DELETE /api/v1/projects/{id}/stages/{stageId}": h.deleteProjectStage,
		"GET /api/v1/projects/{id}/report/{format}":     h.projectReport,
		"GET /api/v1/projects/{id}/report/post":         h.reportCardPreview,
		"POST /api/v1/projects/{id}/report/post":        h.postReportCard,
	} {
		m.Handle(pattern, RequireUser(asCabinetUser(fn)))
	}
	// The cover keeps the person's full rights: the admin panel shows a draft's cover from the same URL.
	m.Handle("GET /api/v1/projects/{id}/cover", RequireUser(http.HandlerFunc(h.projectCover)))
}

// asCabinetUser runs next with the signed-in person as the cabinet sees them (domain.CabinetUser).
func asCabinetUser(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := CurrentUser(r); ok {
			r = r.WithContext(context.WithValue(r.Context(), userKey{}, domain.CabinetUser(u)))
		}
		next(w, r)
	})
}

// projectStageDTO is a stage; its money fields are there only while the project's collection is on, and spent
// only while its expenses are on (§4.3).
type projectStageDTO struct {
	ID     int64                `json:"id"`
	Title  string               `json:"title"`
	Status domain.ProjectStatus `json:"status"`
	*stageMoneyDTO
	Spent *int64 `json:"spent,omitempty"`
	// Closing is a Done stage's closing record, for signed-in viewers.
	Closing *stageClosingDTO `json:"closing,omitempty"`
}

type stageMoneyDTO struct {
	Target             *int64             `json:"target"`
	TargetFromEstimate bool               `json:"targetFromEstimate"`
	CollectionOpen     bool               `json:"collectionOpen"`
	Suggest            domain.SuggestMode `json:"suggest"`
	Collected          int64              `json:"collected"`
	OtherSources       []otherSourceDTO   `json:"otherSources"`
	Contributed        int                `json:"contributed"`
	Pending            *pendingDTO        `json:"pending,omitempty"` // the Money and Project team, admins
}

// projectProgressDTO is how far the work is: "stages" (done of total, cancelled ones left out) or the team's
// "percent".
type projectProgressDTO struct {
	Kind string `json:"kind"`
	// Done and Total are there for "stages" only; 0 done is still sent.
	Done    *int `json:"done,omitempty"`
	Total   *int `json:"total,omitempty"`
	Percent int  `json:"percent"`
}

type projectCollectionDTO struct {
	Target             *int64             `json:"target"`
	TargetFromEstimate bool               `json:"targetFromEstimate"`
	Open               bool               `json:"open"`
	Suggest            domain.SuggestMode `json:"suggest"`
}

type projectMemberDTO struct {
	UserID *int64 `json:"userId,omitempty"` // admins only
	Name   string `json:"name"`
	domain.ProjectPerms
}

type projectPollDTO struct {
	ID       int64            `json:"id"`
	Question string           `json:"question"`
	State    domain.PollState `json:"state"`
}

type projectTotalsDTO struct {
	Target       *int64 `json:"target"`
	Collected    int64  `json:"collected"`
	OtherSources int64  `json:"otherSources"`
	// Others are the other sources by name (§5.3).
	Others      []otherSourceDTO `json:"others"`
	Contributed int              `json:"contributed"`
	Pending     *pendingDTO      `json:"pending,omitempty"` // the Money and Project team, admins
}

// projectCanDTO is what the viewer may do, so the cabinet shows only those actions.
type projectCanDTO struct {
	Manage      bool `json:"manage"`      // open the management view
	Edit        bool `json:"edit"`        // the "Project" tick (or an admin)
	StageStatus bool `json:"stageStatus"` // the "Work" or "Project" tick
	Admin       bool `json:"admin"`
	Money       bool `json:"money"`       // record, confirm, reject, edit, cancel contributions
	SeeMoney    bool `json:"seeMoney"`    // who gave how much, pending, history
	Contribute  bool `json:"contribute"`  // say "I contributed" now
	Expenses    bool `json:"expenses"`    // record, edit and delete expenses
	SeeExpenses bool `json:"seeExpenses"` // the expense lines and receipts (§6)
	Export      bool `json:"export"`      // the CSVs
	Estimate    bool `json:"estimate"`    // change the estimate
	SeeEstimate bool `json:"seeEstimate"` // the estimate, plan and fact
	PostStatus  bool `json:"postStatus"`  // post the status message to the chats
	PostUpdate  bool `json:"postUpdate"`  // write an update (a Feed post)
}

type projectDTO struct {
	ID               int64                 `json:"id"`
	Title            string                `json:"title"`
	Summary          string                `json:"summary"`
	Description      string                `json:"description"`
	CoverURL         *string               `json:"coverUrl"`
	Status           domain.ProjectStatus  `json:"status"`
	Published        bool                  `json:"published"`
	PublishedAt      *time.Time            `json:"publishedAt"`
	Scope            domain.ProjectScope   `json:"scope"`
	HouseIDs         []int64               `json:"houseIds"`
	EntranceIDs      []int64               `json:"entranceIds"`
	ScopeText        string                `json:"scopeText"`
	PremiseTypes     []domain.PremiseType  `json:"premiseTypes"`
	PlannedStart     string                `json:"plannedStart"`
	PlannedEnd       string                `json:"plannedEnd"`
	ActualEnd        string                `json:"actualEnd"`
	PayWays          []domain.PayWay       `json:"payWays"`
	ShowContributors bool                  `json:"showContributors"`
	ShowExpenses     bool                  `json:"showExpenses"`
	ShowOnSite       bool                  `json:"showOnSite"`
	ShowBalance      bool                  `json:"showBalance"`    // the project's switch
	BalanceAllowed   bool                  `json:"balanceAllowed"` // the module's settings allow the switch
	SitePage         string                `json:"sitePage"`
	Polls            []projectPollDTO      `json:"polls"`
	Stages           []projectStageDTO     `json:"stages"`
	Collection       *projectCollectionDTO `json:"collection"` // the project's own, while it has no stages
	// CollectionOn and ExpensesOn are the project's parts (§4.3). While the collection is off Totals, Collection,
	// Counted and OpenCollection are null, PayWays and Mine are empty and the stages carry no money.
	CollectionOn bool `json:"collectionOn"`
	ExpensesOn   bool `json:"expensesOn"`
	// EstimateOn: the project keeps an estimate; ShowEstimate: residents see it (the lines: GET …/estimate).
	EstimateOn   bool              `json:"estimateOn"`
	ShowEstimate bool              `json:"showEstimate"`
	Totals       *projectTotalsDTO `json:"totals"`
	// Counted is how many premises count for the collection (§4.2).
	Counted *int `json:"counted"`
	// Spent is the live expenses' total while they are on; null while off.
	Spent *int64 `json:"spent"`
	// Balance is collected − spent while both parts are on: for the Money and Project team and admins, and for
	// everyone while the project shows it (Show the balance, allowed in the module's settings).
	Balance *int64 `json:"balance,omitempty"`
	// Progress is how far the work is (§4.3); null when only the status says it. ProgressPercent is the team's
	// setting for a project without stages.
	Progress        *projectProgressDTO `json:"progress"`
	ProgressPercent *int                `json:"progressPercent"`
	Team            []projectMemberDTO  `json:"team"`
	Currency        string              `json:"currency"`
	Can             projectCanDTO       `json:"can"`
	// MyPerms are the viewer's ticks in the team (all false outside it).
	MyPerms domain.ProjectPerms `json:"myPerms"`
	// OpenCollection is the collection "I contributed" goes to; null when none is open.
	OpenCollection *openCollectionDTO `json:"openCollection"`
	// Mine are the viewer's homes with what they gave and the suggestion; MySubmissions their own "I contributed".
	Mine          []projectHomeDTO  `json:"mine"`
	MySubmissions []mySubmissionDTO `json:"mySubmissions"`
	Contributors  []premiseHitDTO   `json:"contributors,omitempty"` // the team, and residents with Open collection
	TeamSuggest   *teamSuggestDTO   `json:"teamSuggest,omitempty"`  // the team
	// Report is the levels and files of the project's report the viewer may get; null: none (a draft).
	Report *projectReportDTO `json:"report"`
	// ReadyToFinish: every stage not cancelled is done but the project is not (the management pages' hint).
	ReadyToFinish bool `json:"readyToFinish"`
	// LabelIDs are Announce to, for those who may change them; FeedOn says whether updates can be written and shown.
	LabelIDs []int64 `json:"labelIds"`
	FeedOn   bool    `json:"feedOn"`
	// Requests are the requests the project leads (#459), on a single project only: the count for everyone, the
	// list for people who work requests.
	Requests  *projectRequestsDTO `json:"requests,omitempty"`
	CreatedAt time.Time           `json:"createdAt"`
	UpdatedAt time.Time           `json:"updatedAt"`
}

func coverURL(p domain.Project) *string {
	if p.CoverAssetID == nil {
		return nil
	}
	u := "/api/v1/projects/" + strconv.FormatInt(p.ID, 10) + "/cover?v=" + strconv.FormatInt(*p.CoverAssetID, 10)
	return &u
}

// toProject is a project as the viewer may see it (§6): team user ids only for admins,
// linked polls that are drafts never.
func (h handlerCtx) toProject(r *http.Request, n *namer, set domain.ProjectSettings, d domain.ProjectDetail) (projectDTO, error) {
	currency := set.Currency
	ctx := r.Context()
	p, acc := d.Project, d.Access
	out := projectDTO{ID: p.ID, Title: p.Title, Summary: p.Summary, Description: p.Description, CoverURL: coverURL(p),
		Status: p.Status, Published: p.Published(), PublishedAt: p.PublishedAt, Scope: p.Scope, HouseIDs: ids(p.HouseIDs),
		EntranceIDs: ids(p.EntranceIDs), PremiseTypes: premiseTypes(p.PremiseTypes), PlannedStart: p.PlannedStart,
		PlannedEnd: p.PlannedEnd, ActualEnd: p.ActualEnd, PayWays: p.PayWays, ShowContributors: p.ShowContributors,
		ShowExpenses: p.ShowExpenses, ShowOnSite: p.ShowOnSite, ShowBalance: p.ShowBalance, BalanceAllowed: set.BalanceAllowed, SitePage: p.SitePage, Polls: []projectPollDTO{},
		Stages: []projectStageDTO{}, Team: []projectMemberDTO{}, Currency: currency, MyPerms: acc.Perms,
		ReadyToFinish: d.ReadyToFinish(), Report: projectReport(acc, p), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	if out.PayWays == nil || !p.CollectionOn {
		out.PayWays = []domain.PayWay{}
	}
	out.CollectionOn, out.ExpensesOn, out.ProgressPercent = p.CollectionOn, p.ExpensesOn, p.Progress
	if pg := d.Progress(); pg != nil {
		out.Progress = &projectProgressDTO{Kind: "percent", Percent: pg.Percent}
		if pg.FromStages {
			out.Progress.Kind, out.Progress.Done, out.Progress.Total = "stages", &pg.Done, &pg.Total
		}
	}
	m := d.Money
	if p.ExpensesOn {
		out.Spent = new(d.SpentTotal)
	}
	if b, ok := d.Balance(); ok {
		out.Balance = &b
	}
	seesMoney := acc.UserID != 0 && acc.SeesMoney(p)
	out.Can = projectCanDTO{Manage: acc.Manages(p), Edit: acc.Can(p, domain.OpProjectEdit) == nil,
		StageStatus: acc.Can(p, domain.OpStageStatus) == nil, Admin: acc.Admin,
		Money: p.CollectionOn && acc.Can(p, domain.OpProjectMoney) == nil, SeeMoney: m.SeesMoney, Contribute: m.CanContribute,
		Expenses: p.ExpensesOn && acc.Can(p, domain.OpExpenses) == nil, SeeExpenses: acc.SeesExpenseLines(p),
		Export:   seesMoney && (p.CollectionOn || p.ExpensesOn),
		Estimate: p.EstimateOn && acc.Can(p, domain.OpExpenses) == nil, SeeEstimate: acc.SeesEstimate(p)}
	out.EstimateOn, out.ShowEstimate = p.EstimateOn, p.ShowEstimate
	feedOn, err := h.api.Projects.FeedOn(ctx)
	if err != nil {
		return out, err
	}
	out.FeedOn, out.LabelIDs = feedOn, []int64{}
	if out.Can.Edit {
		out.LabelIDs = ids(p.LabelIDs)
		out.Can.PostStatus = p.Published() && !p.Status.Finished()
		out.Can.PostUpdate = p.Published() && feedOn
	}
	if out.ScopeText, err = h.api.Projects.ScopeText(ctx, h.userLocale(r), p); err != nil {
		return out, err
	}
	var totals projectTotalsDTO
	for _, st := range d.Stages {
		if st.Target != nil {
			t := *st.Target
			if totals.Target != nil {
				t += *totals.Target
			}
			totals.Target = &t
		}
		if st.Hidden {
			if p.CollectionOn {
				out.Collection = &projectCollectionDTO{Target: st.Target, TargetFromEstimate: st.TargetFromEstimate, Open: st.CollectionOpen, Suggest: st.Suggest}
			}
			continue
		}
		dto := projectStageDTO{ID: st.ID, Title: st.Title, Status: st.Status}
		if p.CollectionOn {
			sm := m.Stages[st.ID]
			dto.stageMoneyDTO = &stageMoneyDTO{Target: st.Target, TargetFromEstimate: st.TargetFromEstimate, CollectionOpen: st.CollectionOpen, Suggest: st.Suggest,
				Collected: sm.Collected, OtherSources: otherSources(sm.Others), Contributed: sm.Contributed}
			if m.SeesMoney {
				dto.Pending = &pendingDTO{sm.Pending, sm.PendingCount}
			}
		}
		if p.ExpensesOn {
			dto.Spent = new(d.Spent[st.ID])
		}
		if st.Status == domain.ProjectDone && st.ClosedAt != nil && acc.UserID != 0 {
			dto.Closing = &stageClosingDTO{Note: st.ClosedNote, ClosedBy: n.name(r, st.ClosedBy), ClosedAt: st.ClosedAt,
				Files: fileDTOs(r, d.Closing[st.ID])}
		}
		out.Stages = append(out.Stages, dto)
	}
	out.Mine, out.MySubmissions = []projectHomeDTO{}, []mySubmissionDTO{}
	if p.CollectionOn {
		out.Totals, out.Counted = &totals, &d.Counted
		if err := h.fillMoney(r, n, &out, d); err != nil {
			return out, err
		}
	}
	for _, m := range d.Team {
		u, err := h.api.Users.Get(ctx, m.UserID)
		if err != nil || u.Status != domain.StatusActive {
			continue // a blocked or deleted user is no longer in the team (§8)
		}
		dto := projectMemberDTO{Name: n.userName(ctx, m.UserID), ProjectPerms: m.Perms}
		if d.TeamHidden[m.UserID] {
			dto.Name = "" // the rules ask consent to show the name, and it was not given
		}
		if acc.Admin {
			dto.UserID = &m.UserID
		}
		out.Team = append(out.Team, dto)
	}
	for _, id := range p.PollIDs {
		poll, err := h.api.Polls.Get(ctx, id)
		switch {
		case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrModuleOff):
			continue
		case err != nil:
			return out, err
		}
		if poll.State == domain.PollDraft {
			continue
		}
		out.Polls = append(out.Polls, projectPollDTO{ID: poll.ID, Question: poll.Question, State: poll.State})
	}
	return out, nil
}

func (h handlerCtx) projectDTOs(r *http.Request, list []domain.ProjectDetail) ([]projectDTO, error) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		return nil, err
	}
	set, err := h.api.Projects.Settings(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]projectDTO, 0, len(list))
	for _, d := range list {
		dto, err := h.toProject(r, n, set, d)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

func (h handlerCtx) writeProject(w http.ResponseWriter, r *http.Request, status int, d domain.ProjectDetail) {
	out, err := h.projectDTOs(r, []domain.ProjectDetail{d})
	if err != nil {
		h.fail(w, err)
		return
	}
	if out[0].Requests, err = h.projectRequests(r, d.ID); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, out[0])
}

// reload answers with the project as the caller now sees it.
func (h handlerCtx) reloadProject(w http.ResponseWriter, r *http.Request, id int64, status int) {
	u, _ := CurrentUser(r)
	d, err := h.api.Projects.Get(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeProject(w, r, status, d)
}

func (h handlerCtx) adminProjects(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	tab := r.URL.Query().Get("tab")
	if tab != domain.ProjectTabDrafts && tab != domain.ProjectTabFinished {
		tab = domain.ProjectTabActive
	}
	limit, offset := page(r)
	list, total, err := h.api.Projects.AdminList(r.Context(), tab, u, limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.projectDTOs(r, list)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h handlerCtx) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title   *string `json:"title"`
		Summary *string `json:"summary"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if in.Title == nil {
		in.Title = new(string)
	}
	u, _ := CurrentUser(r)
	p, err := h.api.Projects.Create(r.Context(), domain.ProjectInput{Title: in.Title, Summary: in.Summary}, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, p.ID, http.StatusCreated)
}

func (h handlerCtx) adminProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) setProjectTeam(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Members []struct {
			UserID int64 `json:"userId"`
			domain.ProjectPerms
		} `json:"members"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	members := make([]domain.TeamMember, 0, len(in.Members))
	for _, m := range in.Members {
		members = append(members, domain.TeamMember{UserID: m.UserID, Perms: m.ProjectPerms})
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.SetTeam(r.Context(), id, members, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) publishProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.Publish(r.Context(), id, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) reopenProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Status domain.ProjectStatus `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.Reopen(r.Context(), id, in.Status, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.Delete(r.Context(), id, in.Reason, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) projectSettings(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Modules.Require(r.Context(), domain.ProjectsCode); err != nil {
		h.fail(w, err)
		return
	}
	set, err := h.api.Projects.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, set)
}

func (h handlerCtx) saveProjectSettings(w http.ResponseWriter, r *http.Request) {
	var in domain.ProjectSettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	set, err := h.api.Projects.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, set)
}

// cabinetProjects lists a tab: "active" and "finished" are the published projects
// (residents, and admins as residents), "mine" the projects of the person's teams (drafts included).
func (h handlerCtx) cabinetProjects(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	ctx := r.Context()
	manages, err := h.api.Projects.ManagesAny(ctx, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	var (
		list  []domain.ProjectDetail
		total int
	)
	switch tab := r.URL.Query().Get("tab"); tab {
	case "mine":
		list, err = h.api.Projects.Mine(ctx, u)
		total = len(list)
	case domain.ProjectTabFinished, domain.ProjectTabActive, "":
		if tab == "" {
			tab = domain.ProjectTabActive
		}
		limit, offset := page(r)
		list, total, err = h.api.Projects.List(ctx, tab, u, limit, offset)
	default:
		err = &domain.ValidationError{Fields: map[string]string{"tab": "invalid"}}
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.projectDTOs(r, list)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "managesAny": manages})
}

func (h handlerCtx) cabinetProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

type stageInputDTO struct {
	Title              *string               `json:"title"`
	Status             *domain.ProjectStatus `json:"status"`
	Target             *int64                `json:"target"`
	CollectionOpen     *bool                 `json:"collectionOpen"`
	Suggest            *domain.SuggestMode   `json:"suggest"`
	TargetFromEstimate *bool                 `json:"targetFromEstimate"`
}

func (s stageInputDTO) domain() domain.StageInput {
	return domain.StageInput{Title: s.Title, Status: s.Status, Target: s.Target, CollectionOpen: s.CollectionOpen, Suggest: s.Suggest,
		TargetFromEstimate: s.TargetFromEstimate}
}

func (h handlerCtx) patchProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Title            *string               `json:"title"`
		Summary          *string               `json:"summary"`
		Description      *string               `json:"description"`
		Status           *domain.ProjectStatus `json:"status"`
		Scope            *domain.ProjectScope  `json:"scope"`
		HouseIDs         *[]int64              `json:"houseIds"`
		EntranceIDs      *[]int64              `json:"entranceIds"`
		PremiseTypes     *[]domain.PremiseType `json:"premiseTypes"`
		PlannedStart     *string               `json:"plannedStart"`
		PlannedEnd       *string               `json:"plannedEnd"`
		ActualEnd        *string               `json:"actualEnd"`
		PayWays          *[]domain.PayWay      `json:"payWays"`
		ShowContributors *bool                 `json:"showContributors"`
		ShowExpenses     *bool                 `json:"showExpenses"`
		ShowOnSite       *bool                 `json:"showOnSite"`
		ShowBalance      *bool                 `json:"showBalance"`
		SitePage         *string               `json:"sitePage"`
		PollIDs          *[]int64              `json:"pollIds"`
		Collection       *stageInputDTO        `json:"collection"`
		CollectionOn     *bool                 `json:"collectionOn"`
		ExpensesOn       *bool                 `json:"expensesOn"`
		EstimateOn       *bool                 `json:"estimateOn"`
		ShowEstimate     *bool                 `json:"showEstimate"`
		ProgressPercent  json.RawMessage       `json:"progressPercent"` // a number, or null to clear
		LabelIDs         *[]int64              `json:"labelIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v := validationFields{}
	progress, clearProgress := nullable[int](in.ProgressPercent, "progressPercent", v)
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	pin := domain.ProjectInput{Title: in.Title, Summary: in.Summary, Description: in.Description, Status: in.Status, Scope: in.Scope,
		HouseIDs: in.HouseIDs, EntranceIDs: in.EntranceIDs, PremiseTypes: in.PremiseTypes, PlannedStart: in.PlannedStart,
		PlannedEnd: in.PlannedEnd, ActualEnd: in.ActualEnd, PayWays: in.PayWays, ShowContributors: in.ShowContributors,
		ShowExpenses: in.ShowExpenses, ShowOnSite: in.ShowOnSite, ShowBalance: in.ShowBalance, SitePage: in.SitePage, PollIDs: in.PollIDs,
		CollectionOn: in.CollectionOn, ExpensesOn: in.ExpensesOn, EstimateOn: in.EstimateOn, ShowEstimate: in.ShowEstimate, Progress: progress, ClearProgress: clearProgress, LabelIDs: in.LabelIDs}
	if in.Collection != nil {
		c := in.Collection.domain()
		pin.Collection = &c
	}
	u, _ := CurrentUser(r)
	d, err := h.api.Projects.Update(r.Context(), id, pin, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeProject(w, r, http.StatusOK, d)
}

func (h handlerCtx) projectCover(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	a, err := h.api.Projects.Cover(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.serveAssetData(w, a, "private, max-age=3600")
}

func (h handlerCtx) uploadProjectCover(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	data, ok := h.readUpload(w, r, "file")
	if !ok {
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.SetCover(r.Context(), id, data, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) deleteProjectCover(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.SetCover(r.Context(), id, nil, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) addProjectStage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in stageInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.AddStage(r.Context(), id, in.domain(), u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusCreated)
}

func (h handlerCtx) patchProjectStage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	stageID, err := pathID(r, "stageId")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in stageInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.UpdateStage(r.Context(), id, stageID, in.domain(), u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) deleteProjectStage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	stageID, err := pathID(r, "stageId")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.DeleteStage(r.Context(), id, stageID, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

type entranceOptionDTO struct {
	ID        int64  `json:"id"`
	HouseID   int64  `json:"houseId"`
	HouseName string `json:"houseName"`
	Label     string `json:"label"`
}

// projectOptions are the choices of the management forms (houses, entrances, polls) for
// people who manage a project: admins in the admin panel, the team in the cabinet.
func (h handlerCtx) projectOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, _ := CurrentUser(r)
	manages, err := h.api.Projects.ManagesAny(ctx, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !manages {
		h.fail(w, domain.ErrForbidden)
		return
	}
	houses, err := h.api.Catalog.Houses(ctx, false)
	if err != nil {
		h.fail(w, err)
		return
	}
	type houseOpt struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	outHouses := make([]houseOpt, 0, len(houses))
	names := map[int64]string{}
	for _, hs := range houses {
		outHouses = append(outHouses, houseOpt{hs.ID, hs.Name})
		names[hs.ID] = hs.Name
	}
	ents, err := h.api.Stock.Entrances(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	loc := h.userLocale(r)
	outEnts := make([]entranceOptionDTO, 0, len(ents))
	for _, e := range ents {
		if _, ok := names[e.HouseID]; !ok {
			continue // an archived house
		}
		outEnts = append(outEnts, entranceOptionDTO{e.ID, e.HouseID, names[e.HouseID], domain.EntranceLabel(h.api.Projects.I18n, loc, e.Number, e.Name)})
	}
	polls := []projectPollDTO{}
	for _, tab := range []string{"open", "finished"} {
		list, _, err := h.api.Polls.List(ctx, tab, 100, 0)
		if errors.Is(err, domain.ErrModuleOff) {
			break
		} else if err != nil {
			h.fail(w, err)
			return
		}
		for _, p := range list {
			polls = append(polls, projectPollDTO{p.ID, p.Question, p.State})
		}
	}
	type labelOpt struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	labels, err := h.api.Labels.List(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	outLabels := make([]labelOpt, 0, len(labels))
	for _, l := range labels {
		outLabels = append(outLabels, labelOpt{l.ID, l.Name})
	}
	// The Feed's default labels prefill an update's labels.
	feedLabels := []int64{}
	if on, err := h.api.Projects.FeedOn(ctx); err == nil && on {
		if st, err := h.api.Feed.Settings(ctx); err == nil {
			feedLabels = ids(st.DefaultLabelIDs)
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"houses": outHouses, "entrances": outEnts, "polls": polls, "labels": outLabels,
		"feedLabelIds": feedLabels})
}
