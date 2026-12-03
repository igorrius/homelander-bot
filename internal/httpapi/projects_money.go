package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The collection in the cabinet (projects design §5, §6): residents' "I contributed", the team's list,
// record form, decisions and history, and the confirmation queue. The team's routes are shared with the admin
// panel (projectManageRoutes).

func registerProjectsMoney(h handlerCtx) {
	m := h.s.API()
	for pattern, fn := range map[string]http.HandlerFunc{
		"GET /api/v1/projects/queue":                              h.contributionQueue,
		"GET /api/v1/projects/premises":                           h.projectPremises,
		"POST /api/v1/projects/{id}/contribute":                   h.contribute,
		"POST /api/v1/projects/{id}/contributions/{cid}/withdraw": h.withdrawContribution,
		"GET /api/v1/projects/{id}/contributions":                 h.projectContributions,
		"POST /api/v1/projects/{id}/contributions":                h.recordContribution,
		"GET /api/v1/projects/{id}/contributions/{cid}":           h.projectContribution,
		"PATCH /api/v1/projects/{id}/contributions/{cid}":         h.editContribution,
		"POST /api/v1/projects/{id}/contributions/{cid}/confirm":  h.confirmContribution,
		"POST /api/v1/projects/{id}/contributions/{cid}/reject":   h.rejectContribution,
		"POST /api/v1/projects/{id}/contributions/{cid}/cancel":   h.cancelContribution,
	} {
		m.Handle(pattern, RequireUser(asCabinetUser(fn)))
	}
}

type pendingDTO struct {
	Amount int64 `json:"amount"`
	Count  int   `json:"count"`
}

type otherSourceDTO struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

func otherSources(list []domain.OtherSourceSum) []otherSourceDTO {
	out := make([]otherSourceDTO, 0, len(list))
	for _, o := range list {
		out = append(out, otherSourceDTO{o.Name, o.Amount})
	}
	return out
}

type openCollectionDTO struct {
	StageID int64              `json:"stageId"`
	Title   string             `json:"title"` // "" for the project's own collection
	Target  *int64             `json:"target"`
	Suggest domain.SuggestMode `json:"suggest"`
}

type projectHomeDTO struct {
	Premise     premiseHitDTO `json:"premise"`
	Counted     bool          `json:"counted"`
	Contributed int64         `json:"contributed"`
	Suggested   *int64        `json:"suggested"`
}

type mySubmissionDTO struct {
	ID        int64                    `json:"id"`
	Premise   *premiseHitDTO           `json:"premise"`
	Amount    int64                    `json:"amount"`
	Day       string                   `json:"day"`
	Way       domain.PayWayKind        `json:"way"`
	Note      string                   `json:"note"`
	State     domain.ContributionState `json:"state"`
	Reason    string                   `json:"reason"`
	CreatedAt time.Time                `json:"createdAt"`
}

type teamSuggestDTO struct {
	PerPremise  *int64 `json:"perPremise"`  // the equal suggestion
	AreaMissing int    `json:"areaMissing"` // counted premises without an area in "by area" mode
}

// premiseRef is a premise as the cabinet names it.
func (n *namer) premiseRef(id int64) *premiseHitDTO {
	p, ok := n.premises[id]
	if !ok {
		return nil
	}
	return &premiseHitDTO{p.ID, houseRef(p.HouseID), n.houses[p.HouseID].Name, entranceRef(p.EntranceNumber), p.EntranceName, p.Number, p.Type}
}

// fillMoney adds the parts of the collection only some viewers see (§6): their homes and submissions, the
// open collection's premises and the team's suggestion summary. Totals are filled by toProject.
func (h handlerCtx) fillMoney(r *http.Request, n *namer, out *projectDTO, d domain.ProjectDetail) error {
	m := d.Money
	out.Totals.Collected, out.Totals.OtherSources, out.Totals.Contributed = m.Totals.Collected, m.Totals.OtherSources, m.Totals.Contributed
	out.Totals.Others = otherSources(m.Totals.Others)
	if m.SeesMoney {
		out.Totals.Pending = &pendingDTO{m.Totals.Pending, m.Totals.PendingCount}
		out.TeamSuggest = &teamSuggestDTO{PerPremise: m.TeamSuggested, AreaMissing: m.AreaMissing}
	}
	if m.Open != nil && d.Published() && !d.Status.Finished() {
		out.OpenCollection = &openCollectionDTO{StageID: m.Open.ID, Target: m.Open.Target, Suggest: m.Open.Suggest}
		if !m.Open.Hidden {
			out.OpenCollection.Title = m.Open.Title
		}
	}
	ids := append([]int64{}, m.Contributors...)
	for _, pp := range m.Premises {
		ids = append(ids, pp.PremiseID)
	}
	for _, c := range m.Submissions {
		if c.PremiseID != nil {
			ids = append(ids, *c.PremiseID)
		}
	}
	if err := n.loadPremises(r.Context(), ids); err != nil {
		return err
	}
	for _, pp := range m.Premises {
		ref := n.premiseRef(pp.PremiseID)
		if ref == nil {
			continue
		}
		out.Mine = append(out.Mine, projectHomeDTO{Premise: *ref, Counted: pp.Counted, Contributed: pp.Contributed, Suggested: pp.Suggested})
	}
	for _, c := range m.Submissions {
		dto := mySubmissionDTO{ID: c.ID, Amount: c.Amount, Day: c.Day, Way: c.Way, Note: c.Note, State: c.State, Reason: c.Reason, CreatedAt: c.CreatedAt}
		if c.PremiseID != nil {
			dto.Premise = n.premiseRef(*c.PremiseID)
		}
		out.MySubmissions = append(out.MySubmissions, dto)
	}
	if m.Contributors != nil {
		out.Contributors = []premiseHitDTO{}
		for _, id := range m.Contributors {
			if ref := n.premiseRef(id); ref != nil {
				out.Contributors = append(out.Contributors, *ref)
			}
		}
	}
	return nil
}

// contributionDTO is a contribution as the Money and Project team and admins see it.
type contributionDTO struct {
	ID          int64                     `json:"id"`
	StageID     int64                     `json:"stageId"`
	Premise     *premiseHitDTO            `json:"premise"`
	OtherName   string                    `json:"otherName"`
	Amount      int64                     `json:"amount"`
	Day         string                    `json:"day"`
	Way         domain.PayWayKind         `json:"way"`
	Note        string                    `json:"note"`
	State       domain.ContributionState  `json:"state"`
	Reason      string                    `json:"reason"`
	Origin      domain.ContributionOrigin `json:"origin"`
	CreatedBy   string                    `json:"createdBy"`
	ConfirmedBy string                    `json:"confirmedBy"`
	UpdatedBy   string                    `json:"updatedBy"`
	CreatedAt   time.Time                 `json:"createdAt"`
	DecidedAt   *time.Time                `json:"decidedAt"`
	UpdatedAt   time.Time                 `json:"updatedAt"`
}

func (n *namer) name(r *http.Request, id *int64) string {
	if id == nil {
		return ""
	}
	return n.userName(r.Context(), *id)
}

func (h handlerCtx) contributionDTOs(r *http.Request, n *namer, list []domain.Contribution) ([]contributionDTO, error) {
	ids := []int64{}
	for _, c := range list {
		if c.PremiseID != nil {
			ids = append(ids, *c.PremiseID)
		}
	}
	if err := n.loadPremises(r.Context(), ids); err != nil {
		return nil, err
	}
	out := make([]contributionDTO, 0, len(list))
	for _, c := range list {
		dto := contributionDTO{ID: c.ID, StageID: c.StageID, OtherName: c.OtherName, Amount: c.Amount, Day: c.Day, Way: c.Way,
			Note: c.Note, State: c.State, Reason: c.Reason, Origin: c.Origin, CreatedBy: n.name(r, c.CreatedBy),
			ConfirmedBy: n.name(r, c.ConfirmedBy), UpdatedBy: n.name(r, c.UpdatedBy), CreatedAt: c.CreatedAt, DecidedAt: c.DecidedAt,
			UpdatedAt: c.UpdatedAt}
		if c.PremiseID != nil {
			dto.Premise = n.premiseRef(*c.PremiseID)
		}
		out = append(out, dto)
	}
	return out, nil
}

func (h handlerCtx) writeContribution(w http.ResponseWriter, r *http.Request, status int, c domain.Contribution) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out, err := h.contributionDTOs(r, n, []domain.Contribution{c})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, out[0])
}

type contributionInputDTO struct {
	StageID   int64             `json:"stageId"`
	PremiseID *int64            `json:"premiseId"`
	OtherName string            `json:"otherName"`
	Amount    int64             `json:"amount"`
	Day       string            `json:"day"`
	Way       domain.PayWayKind `json:"way"`
	Note      string            `json:"note"`
	Reason    string            `json:"reason"` // an edit's reason
}

func (in contributionInputDTO) domain() domain.ContributionInput {
	return domain.ContributionInput{StageID: in.StageID, PremiseID: in.PremiseID, OtherName: in.OtherName, Amount: in.Amount,
		Day: in.Day, Way: in.Way, Note: in.Note}
}

func pathIDs(r *http.Request) (int64, int64, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, 0, err
	}
	cid, err := pathID(r, "cid")
	return id, cid, err
}

// contribute is a resident's "I contributed"; it answers with the project as they now see it.
func (h handlerCtx) contribute(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in contributionInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	in.StageID, in.OtherName = 0, ""
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.Submit(r.Context(), id, in.domain(), u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusCreated)
}

func (h handlerCtx) withdrawContribution(w http.ResponseWriter, r *http.Request) {
	id, cid, err := pathIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.Withdraw(r.Context(), id, cid, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

func (h handlerCtx) projectContributions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	q := r.URL.Query()
	f := domain.ContributionFilter{}
	if st := q.Get("state"); st != "" {
		switch s := domain.ContributionState(st); s {
		case domain.ContribPending, domain.ContribConfirmed, domain.ContribRejected, domain.ContribCancelled:
			f.States = []domain.ContributionState{s}
		default:
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"state": "invalid"}})
			return
		}
	}
	if raw := q.Get("stage"); raw != "" {
		if f.StageID, err = strconv.ParseInt(raw, 10, 64); err != nil {
			h.fail(w, errBadRequest)
			return
		}
	}
	f.Limit, f.Offset = page(r)
	u, _ := CurrentUser(r)
	list, total, err := h.api.Projects.Contributions(r.Context(), id, f, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.contributionDTOs(r, n, list)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h handlerCtx) recordContribution(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in contributionInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	c, err := h.api.Projects.Record(r.Context(), id, in.domain(), u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeContribution(w, r, http.StatusCreated, c)
}

type contributionEventDTO struct {
	At      time.Time                `json:"at"`
	By      string                   `json:"by"`
	Action  string                   `json:"action"`
	Reason  string                   `json:"reason"`
	Premise *premiseHitDTO           `json:"premise"`
	Other   string                   `json:"otherName"`
	StageID int64                    `json:"stageId"`
	Amount  int64                    `json:"amount"`
	Day     string                   `json:"day"`
	Way     domain.PayWayKind        `json:"way"`
	Note    string                   `json:"note"`
	State   domain.ContributionState `json:"state"`
}

func (h handlerCtx) projectContribution(w http.ResponseWriter, r *http.Request) {
	id, cid, err := pathIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	c, evs, err := h.api.Projects.ContributionHistory(r.Context(), id, cid, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	ids := []int64{}
	for _, e := range evs {
		if e.Snapshot.PremiseID != nil {
			ids = append(ids, *e.Snapshot.PremiseID)
		}
	}
	if err := n.loadPremises(r.Context(), ids); err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.contributionDTOs(r, n, []domain.Contribution{c})
	if err != nil {
		h.fail(w, err)
		return
	}
	history := make([]contributionEventDTO, 0, len(evs))
	for _, e := range evs {
		s := e.Snapshot
		dto := contributionEventDTO{At: e.At, By: n.name(r, e.By), Action: e.Action, Reason: e.Reason, Other: s.OtherName, StageID: s.StageID,
			Amount: s.Amount, Day: s.Day, Way: s.Way, Note: s.Note, State: s.State}
		if s.PremiseID != nil {
			dto.Premise = n.premiseRef(*s.PremiseID)
		}
		history = append(history, dto)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"contribution": items[0], "history": history})
}

func (h handlerCtx) editContribution(w http.ResponseWriter, r *http.Request) {
	id, cid, err := pathIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in contributionInputDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	c, err := h.api.Projects.EditContribution(r.Context(), id, cid, in.domain(), in.Reason, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeContribution(w, r, http.StatusOK, c)
}

// decideContribution confirms, rejects (with a reason) or cancels (with a reason) one contribution.
func (h handlerCtx) decideContribution(w http.ResponseWriter, r *http.Request, action string) {
	id, cid, err := pathIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if action != "confirm" {
		if err := decode(r, &in); err != nil {
			h.fail(w, err)
			return
		}
	}
	u, _ := CurrentUser(r)
	var c domain.Contribution
	switch action {
	case "confirm":
		c, err = h.api.Projects.Confirm(r.Context(), id, cid, u, h.actor(r))
	case "reject":
		c, err = h.api.Projects.Reject(r.Context(), id, cid, in.Reason, u, h.actor(r))
	default:
		c, err = h.api.Projects.CancelContribution(r.Context(), id, cid, in.Reason, u, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeContribution(w, r, http.StatusOK, c)
}

func (h handlerCtx) confirmContribution(w http.ResponseWriter, r *http.Request) {
	h.decideContribution(w, r, "confirm")
}

func (h handlerCtx) rejectContribution(w http.ResponseWriter, r *http.Request) {
	h.decideContribution(w, r, "reject")
}

func (h handlerCtx) cancelContribution(w http.ResponseWriter, r *http.Request) {
	h.decideContribution(w, r, "cancel")
}

type queueItemDTO struct {
	contributionDTO
	Project struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Currency string `json:"currency"`
	} `json:"project"`
	StageTitle string `json:"stageTitle"` // "" for a project without stages
}

// contributionQueue lists the pending contributions the person may confirm, oldest first.
func (h handlerCtx) contributionQueue(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	can, err := h.api.Projects.CanConfirm(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !can {
		WriteJSON(w, http.StatusOK, map[string]any{"items": []queueItemDTO{}, "canConfirm": false})
		return
	}
	list, err := h.api.Projects.Queue(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	set, err := h.api.Projects.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	cs := make([]domain.Contribution, 0, len(list))
	for _, it := range list {
		cs = append(cs, it.Contribution)
	}
	dtos, err := h.contributionDTOs(r, n, cs)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]queueItemDTO, 0, len(list))
	for i, it := range list {
		q := queueItemDTO{contributionDTO: dtos[i]}
		q.Project.ID, q.Project.Title, q.Project.Currency = it.Project.ID, it.Project.Title, set.Currency
		if !it.Stage.Hidden {
			q.StageTitle = it.Stage.Title
		}
		items = append(items, q)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "canConfirm": true})
}

// projectPremises finds any premise by number for the team's record form (people who may confirm somewhere).
func (h handlerCtx) projectPremises(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	can, err := h.api.Projects.CanConfirm(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !can {
		h.fail(w, domain.ErrForbidden)
		return
	}
	hits, err := h.api.Stock.Search(r.Context(), r.URL.Query().Get("q"), domain.PremiseTypes, 20)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": premiseHits(hits)})
}
