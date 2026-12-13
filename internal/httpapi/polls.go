package httpapi

import (
	"context"
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// maxListedFailures caps the failed deliveries listed on a poll's page.
const maxListedFailures = 50

func registerPollsAdmin(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/polls"] = adminRoute{domain.PermPollsResultsView, h.listPolls}
	routes["POST /api/v1/admin/polls"] = adminRoute{domain.PermPollsManage, h.createPoll}
	routes["GET /api/v1/admin/polls/{id}"] = adminRoute{domain.PermPollsResultsView, h.getPoll}
	routes["PATCH /api/v1/admin/polls/{id}"] = adminRoute{domain.PermPollsManage, h.patchPoll}
	routes["DELETE /api/v1/admin/polls/{id}"] = adminRoute{domain.PermPollsManage, h.deletePoll}
	routes["POST /api/v1/admin/polls/{id}/publish"] = adminRoute{domain.PermPollsManage, h.pollAction("publish")}
	routes["POST /api/v1/admin/polls/{id}/close"] = adminRoute{domain.PermPollsManage, h.pollAction("close")}
	routes["POST /api/v1/admin/polls/{id}/cancel"] = adminRoute{domain.PermPollsManage, h.pollAction("cancel")}
	routes["GET /api/v1/admin/polls/{id}/ballots"] = adminRoute{domain.PermPollsResultsView, h.pollBallots}
	routes["GET /api/v1/admin/polls/{id}/export.csv"] = adminRoute{domain.PermPollsResultsView, h.pollCSV}
	routes["GET /api/v1/admin/polls/{id}/report/{format}"] = adminRoute{domain.PermPollsResultsView, h.adminPollReport}
}

// registerPollsCabinet adds the cabinet's poll routes (residents and admins).
func registerPollsCabinet(h handlerCtx) {
	m := h.s.API()
	m.Handle("GET /api/v1/polls", RequireUser(http.HandlerFunc(h.cabinetPolls)))
	m.Handle("GET /api/v1/polls/{id}", RequireUser(http.HandlerFunc(h.cabinetPoll)))
	m.Handle("POST /api/v1/polls/{id}/vote", RequireUser(http.HandlerFunc(h.cabinetVote)))
	m.Handle("GET /api/v1/polls/{id}/report/pdf", RequireUser(http.HandlerFunc(h.cabinetPollReport)))
}

type pollOptionDTO struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

type pollResultDTO struct {
	Counts   []int `json:"counts"`
	Cast     int   `json:"cast"`
	Eligible int   `json:"eligible"`
	Passed   *bool `json:"passed"`
}

type houseTurnoutDTO struct {
	HouseID  *int64 `json:"houseId"` // null: community premises
	Name     string `json:"name"`
	Voted    int    `json:"voted"`
	Eligible int    `json:"eligible"`
}

type adminPollDTO struct {
	ID           int64                `json:"id"`
	Question     string               `json:"question"`
	Description  string               `json:"description"`
	Standard     bool                 `json:"standard"`
	Options      []pollOptionDTO      `json:"options"`
	Multiple     bool                 `json:"multiple"`
	MaxChoices   int                  `json:"maxChoices"`
	HouseIDs     []int64              `json:"houseIds"`
	EntranceIDs  []int64              `json:"entranceIds"`
	StatusIDs    []int64              `json:"statusIds"`
	LabelIDs     []int64              `json:"labelIds"`
	PremiseTypes []domain.PremiseType `json:"premiseTypes"`
	Count        domain.CountMode     `json:"count"`
	EndsAt       time.Time            `json:"endsAt"`
	LiveResults  bool                 `json:"liveResults"`
	OpenVote     bool                 `json:"openVote"`
	ShowOnSite   bool                 `json:"showOnSite"`
	RuleOption   *int                 `json:"ruleOption"`
	RulePercent  int                  `json:"rulePercent"`
	RuleBase     domain.RuleBase      `json:"ruleBase"`
	State        domain.PollState     `json:"state"`
	PublishedAt  *time.Time           `json:"publishedAt"`
	ClosedAt     *time.Time           `json:"closedAt"`
	CancelReason string               `json:"cancelReason"`
	Result       *pollResultDTO       `json:"result"`
	Houses       []houseTurnoutDTO    `json:"houses,omitempty"`
	CreatedAt    time.Time            `json:"createdAt"`
	UpdatedAt    time.Time            `json:"updatedAt"`
	CreatedBy    *userRef             `json:"createdBy"`
	UpdatedBy    *userRef             `json:"updatedBy"`
	Delivery     deliveryCountDTO     `json:"delivery"`
	Deliveries   []deliveryDTO        `json:"deliveries,omitempty"`
}

// userLocale is the language to show a signed-in person texts in.
func (h handlerCtx) userLocale(r *http.Request) string {
	if u, ok := CurrentUser(r); ok && u.Locale != "" {
		return u.Locale
	}
	return h.api.Cfg.DefaultLocale
}

func (h handlerCtx) pollOptions(loc string, p domain.Poll) []pollOptionDTO {
	out := make([]pollOptionDTO, 0, len(p.Options))
	for _, o := range p.Options {
		out = append(out, pollOptionDTO{o.Index, h.api.Polls.OptionText(loc, p, o.Index)})
	}
	return out
}

func resultDTO(r *domain.PollResult) *pollResultDTO {
	if r == nil {
		return nil
	}
	return &pollResultDTO{Counts: r.Counts, Cast: r.Cast, Eligible: r.Eligible, Passed: r.Passed}
}

func (h handlerCtx) toAdminPoll(r *http.Request, n *namer, p domain.Poll, detail bool) (adminPollDTO, error) {
	ctx := r.Context()
	d := adminPollDTO{ID: p.ID, Question: p.Question, Description: p.Description, Standard: p.Standard,
		Options: h.pollOptions(h.userLocale(r), p), Multiple: p.Multiple, MaxChoices: p.MaxChoices,
		HouseIDs: ids(p.HouseIDs), EntranceIDs: ids(p.EntranceIDs), StatusIDs: ids(p.StatusIDs), LabelIDs: ids(p.LabelIDs), PremiseTypes: premiseTypes(p.PremiseTypes),
		Count: p.Count, EndsAt: p.EndsAt,
		LiveResults: p.LiveResults, OpenVote: p.OpenVote, ShowOnSite: p.ShowOnSite, RuleOption: p.RuleOption,
		RulePercent: p.RulePercent, RuleBase: p.RuleBase, State: p.State, PublishedAt: p.PublishedAt, ClosedAt: p.ClosedAt,
		CancelReason: p.CancelReason, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	ref := func(id *int64) *userRef {
		if id == nil {
			return nil
		}
		return &userRef{ID: *id, Name: n.userName(ctx, *id)}
	}
	d.CreatedBy, d.UpdatedBy = ref(p.CreatedBy), ref(p.UpdatedBy)
	switch p.State {
	case domain.PollClosed:
		d.Result = resultDTO(p.Result)
	case domain.PollOpen: // admins always see the live tally
		t, err := h.api.Polls.Tally(ctx, p)
		if err != nil {
			return d, err
		}
		d.Result = resultDTO(&t)
	}
	if p.State == domain.PollDraft {
		return d, nil
	}
	rows, err := h.api.Polls.Deliveries(ctx, p.ID)
	if err != nil {
		return d, err
	}
	for _, it := range rows {
		switch it.State {
		case domain.OutboxPending:
			d.Delivery.Pending++
		case domain.OutboxSent:
			d.Delivery.Sent++
		case domain.OutboxFailed:
			d.Delivery.Failed++
		}
	}
	if detail {
		// Only the failed ones are listed: a poll sends a ballot to every voter.
		failed := make([]domain.OutboxItem, 0)
		for _, it := range rows {
			if it.State == domain.OutboxFailed && len(failed) < maxListedFailures {
				failed = append(failed, it)
			}
		}
		d.Deliveries = h.deliveryRows(ctx, n, failed)
		turnout, err := h.api.Polls.TurnoutByHouse(ctx, p)
		if err != nil {
			return d, err
		}
		for _, t := range turnout {
			d.Houses = append(d.Houses, houseTurnoutDTO{houseRef(t.HouseID), n.houses[t.HouseID].Name, t.Voted, t.Eligible})
		}
	}
	return d, nil
}

func (h handlerCtx) writePoll(w http.ResponseWriter, r *http.Request, status int, p domain.Poll) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.toAdminPoll(r, n, p, true)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, d)
}

func (h handlerCtx) listPolls(w http.ResponseWriter, r *http.Request) {
	limit, offset := page(r)
	polls, total, err := h.api.Polls.List(r.Context(), r.URL.Query().Get("tab"), limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]adminPollDTO, 0, len(polls))
	for _, p := range polls {
		d, err := h.toAdminPoll(r, n, p, false)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// pollIn is a poll's settings in a request; absent fields stay as they are.
type pollIn struct {
	Question    *string   `json:"question"`
	Description *string   `json:"description"`
	Standard    *bool     `json:"standard"`
	Options     *[]string `json:"options"`
	Multiple    *bool     `json:"multiple"`
	MaxChoices  *int      `json:"maxChoices"`
	HouseIDs    *[]int64  `json:"houseIds"`
	EntranceIDs *[]int64  `json:"entranceIds"`
	StatusIDs   *[]int64  `json:"statusIds"`
	LabelIDs    *[]int64  `json:"labelIds"`
	// PremiseTypes are the premise types that vote in apartment mode.
	PremiseTypes *[]domain.PremiseType `json:"premiseTypes"`
	Count        *domain.CountMode     `json:"count"`
	EndsAt       *time.Time            `json:"endsAt"`
	LiveResults  *bool                 `json:"liveResults"`
	OpenVote     *bool                 `json:"openVote"`
	ShowOnSite   *bool                 `json:"showOnSite"`
	// RuleOption: -1 removes the decision rule.
	RuleOption  *int             `json:"ruleOption"`
	RulePercent *int             `json:"rulePercent"`
	RuleBase    *domain.RuleBase `json:"ruleBase"`
}

func (in pollIn) input() domain.PollInput {
	return domain.PollInput{Question: in.Question, Description: in.Description, Standard: in.Standard, Options: in.Options,
		Multiple: in.Multiple, MaxChoices: in.MaxChoices, HouseIDs: in.HouseIDs, EntranceIDs: in.EntranceIDs, StatusIDs: in.StatusIDs, LabelIDs: in.LabelIDs,
		PremiseTypes: in.PremiseTypes, Count: in.Count, EndsAt: in.EndsAt, LiveResults: in.LiveResults, OpenVote: in.OpenVote, ShowOnSite: in.ShowOnSite,
		RuleOption: in.RuleOption, RulePercent: in.RulePercent, RuleBase: in.RuleBase}
}

func (h handlerCtx) createPoll(w http.ResponseWriter, r *http.Request) {
	var in pollIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Polls.Create(r.Context(), in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePoll(w, r, http.StatusCreated, p)
}

func (h handlerCtx) getPoll(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Polls.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePoll(w, r, http.StatusOK, p)
}

func (h handlerCtx) patchPoll(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in pollIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Polls.Update(r.Context(), id, in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePoll(w, r, http.StatusOK, p)
}

func (h handlerCtx) deletePoll(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Polls.Delete(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pollAction publishes, closes or cancels a poll and answers with it.
func (h handlerCtx) pollAction(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		switch op {
		case "publish":
			err = h.api.Polls.Publish(r.Context(), id, h.actor(r))
		case "close":
			err = h.api.Polls.Close(r.Context(), id, h.actor(r))
		case "cancel":
			var in struct {
				Reason string `json:"reason"`
			}
			if err = decode(r, &in); err == nil {
				err = h.api.Polls.Cancel(r.Context(), id, in.Reason, h.actor(r))
			}
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		p, err := h.api.Polls.Get(r.Context(), id)
		if err != nil {
			h.fail(w, err)
			return
		}
		h.writePoll(w, r, http.StatusOK, p)
	}
}

type ballotChangeDTO struct {
	From []int     `json:"from"`
	To   []int     `json:"to"`
	By   *userRef  `json:"by"`
	Via  string    `json:"via"`
	At   time.Time `json:"at"`
}

type adminBallotDTO struct {
	Unit      string             `json:"unit"`
	HouseID   *int64             `json:"houseId"`
	HouseName string             `json:"houseName"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
	sortKey   string
	Person    string            `json:"person"`
	Options   []int             `json:"options"`
	CastBy    *userRef          `json:"castBy"`
	CastAt    time.Time         `json:"castAt"`
	Via       string            `json:"via"`
	History   []ballotChangeDTO `json:"history"`
}

func (h handlerCtx) adminBallots(ctx context.Context, n *namer, id int64) ([]adminBallotDTO, error) {
	ballots, err := h.api.Polls.Ballots(ctx, id)
	if err != nil {
		return nil, err
	}
	history, err := h.api.Polls.History(ctx, id)
	if err != nil {
		return nil, err
	}
	ref := func(uid int64) *userRef {
		if uid == 0 {
			return nil
		}
		return &userRef{ID: uid, Name: n.userName(ctx, uid)}
	}
	if err := n.loadPremises(ctx, ballotPremises(ballots)); err != nil {
		return nil, err
	}
	out := make([]adminBallotDTO, 0, len(ballots))
	for _, b := range ballots {
		pr := n.premises[b.Unit.PremiseID]
		d := adminBallotDTO{Unit: b.Unit.Key(), HouseName: n.houses[pr.HouseID].Name, Number: pr.Number, Type: pr.Type, sortKey: pr.SortKey,
			Options: domain.MaskOptions(b.Mask), CastBy: ref(b.CastBy), CastAt: b.CastAt, Via: b.Via, History: []ballotChangeDTO{}}
		if b.Unit.UserID != 0 {
			d.Person = n.userName(ctx, b.Unit.UserID)
		} else {
			d.HouseID = houseRef(pr.HouseID)
		}
		for _, c := range history {
			if c.Unit == b.Unit {
				d.History = append(d.History, ballotChangeDTO{domain.MaskOptions(c.From), domain.MaskOptions(c.To), ref(c.By), c.Via, c.At})
			}
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b adminBallotDTO) int {
		if c := strings.Compare(a.HouseName, b.HouseName); c != 0 {
			return c
		}
		if c := strings.Compare(a.sortKey, b.sortKey); c != 0 {
			return c
		}
		return strings.Compare(a.Person, b.Person)
	})
	return out, nil
}

func (h handlerCtx) pollBallots(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	all, err := h.adminBallots(r.Context(), n, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	// Filters: house (id, or "common" for community premises), option (index),
	// q (a premise number or a part of a name).
	q := r.URL.Query()
	house, _ := strconv.ParseInt(q.Get("house"), 10, 64)
	common := q.Get("house") == "common"
	option, optErr := strconv.Atoi(q.Get("option"))
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	out := []adminBallotDTO{}
	for _, b := range all {
		switch {
		case house > 0 && (b.HouseID == nil || *b.HouseID != house):
			continue
		case common && (b.HouseID != nil || b.Number == ""):
			continue
		case optErr == nil && !slices.Contains(b.Options, option):
			continue
		case search != "" && strings.ToLower(b.Number) != search &&
			!strings.Contains(strings.ToLower(b.Person), search) && !strings.Contains(strings.ToLower(refName(b.CastBy)), search):
			continue
		}
		out = append(out, b)
	}
	limit, offset := page(r)
	total := len(out)
	out = out[min(offset, total):min(offset+limit, total)]
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

func refName(r *userRef) string {
	if r == nil {
		return ""
	}
	return r.Name
}

// pollCSV exports a poll's ballots: unit, vote (option texts), who, when.
func (h handlerCtx) pollCSV(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Polls.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.adminBallots(r.Context(), n, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	loc := h.userLocale(r)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="poll-`+strconv.FormatInt(id, 10)+`.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"unit", "vote", "by", "at"})
	for _, b := range rows {
		unit := b.Person
		if unit == "" {
			unit = b.HouseName + " / " + b.Number
		}
		var vote []string
		for _, i := range b.Options {
			vote = append(vote, h.api.Polls.OptionText(loc, p, i))
		}
		by := ""
		if b.CastBy != nil {
			by = b.CastBy.Name
		}
		_ = cw.Write([]string{csvSafe(unit), csvSafe(strings.Join(vote, "; ")), csvSafe(by), b.CastAt.UTC().Format(time.RFC3339)})
	}
	cw.Flush()
}

// csvSafe keeps a spreadsheet from reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// --- cabinet ---

type cabinetPollDTO struct {
	ID           int64              `json:"id"`
	Question     string             `json:"question"`
	Description  string             `json:"description"`
	Options      []pollOptionDTO    `json:"options"`
	Multiple     bool               `json:"multiple"`
	MaxChoices   int                `json:"maxChoices"`
	Count        domain.CountMode   `json:"count"`
	Statuses     []string           `json:"statuses"`
	Houses       []string           `json:"houses"`
	EndsAt       time.Time          `json:"endsAt"`
	State        domain.PollState   `json:"state"`
	ClosedAt     *time.Time         `json:"closedAt"`
	CancelReason string             `json:"cancelReason"`
	LiveResults  bool               `json:"liveResults"`
	OpenVote     bool               `json:"openVote"`
	Voted        int                `json:"voted"`
	Eligible     int                `json:"eligible"`
	Results      *pollResultDTO     `json:"results"`
	RuleOption   *int               `json:"ruleOption"`
	RulePercent  int                `json:"rulePercent"`
	RuleBase     domain.RuleBase    `json:"ruleBase"`
	MyTurn       bool               `json:"myTurn"`
	Mine         []unitBallotDTO    `json:"mine"`
	Apartments   []apartmentVoteDTO `json:"apartments,omitempty"`
	// Report says the person may download the poll's report (open level).
	Report bool `json:"report"`
}

type unitBallotDTO struct {
	Unit       string             `json:"unit"`
	HouseName  string             `json:"houseName"`
	Number     string             `json:"number"`
	Type       domain.PremiseType `json:"type"`
	Options    []int              `json:"options"`
	Version    int                `json:"version"`
	CastByName string             `json:"castByName"`
	// CastByMe is false when someone else of the flat cast the vote.
	CastByMe bool       `json:"castByMe"`
	CastAt   *time.Time `json:"castAt"`
}

type apartmentVoteDTO struct {
	HouseName string             `json:"houseName"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
	Options   []int              `json:"options"`
	sortKey   string
}

func toUnitBallot(ub domain.UnitBallot) unitBallotDTO {
	d := unitBallotDTO{Unit: ub.Unit.Key(), HouseName: ub.HouseName, Number: ub.Number, Type: ub.Type, CastByName: ub.CastByName,
		CastByMe: ub.Ballot != nil && !ub.ByOther}
	if ub.Ballot != nil {
		d.Options, d.Version, d.CastAt = domain.MaskOptions(ub.Ballot.Mask), ub.Ballot.Version, &ub.Ballot.CastAt
	}
	return d
}

// cabinetUser is the signed-in person, when they may use the cabinet's polls.
func (h handlerCtx) cabinetUser(r *http.Request) (domain.User, error) {
	u, ok := CurrentUser(r)
	if !ok {
		return u, domain.ErrNeedsLogin
	}
	// Residents vote; people with a role read the cabinet too (owner, Q6).
	if !u.Resident() && !u.HasRole() {
		return u, domain.ErrResidentsOnly
	}
	return u, nil
}

func (h handlerCtx) toCabinetPoll(r *http.Request, n *namer, u domain.User, p domain.Poll, detail bool) (cabinetPollDTO, error) {
	ctx, loc := r.Context(), h.userLocale(r)
	d := cabinetPollDTO{ID: p.ID, Question: p.Question, Description: p.Description, Options: h.pollOptions(loc, p),
		Multiple: p.Multiple, MaxChoices: p.MaxChoices, Count: p.Count, EndsAt: p.EndsAt, State: p.State,
		ClosedAt: p.ClosedAt, CancelReason: p.CancelReason, LiveResults: p.LiveResults, OpenVote: p.OpenVote,
		RuleOption: p.RuleOption, RulePercent: p.RulePercent, RuleBase: p.RuleBase, Statuses: []string{}, Houses: []string{},
		Mine: []unitBallotDTO{}}
	for _, id := range p.StatusIDs {
		d.Statuses = append(d.Statuses, statusName(n.statuses[id], loc))
	}
	for _, id := range p.HouseIDs {
		d.Houses = append(d.Houses, n.houses[id].Name)
	}
	entrances, err := h.api.Polls.EntranceNames(ctx, loc, p)
	if err != nil {
		return d, err
	}
	d.Houses = append(d.Houses, entrances...)
	if p.Result != nil {
		d.Voted, d.Eligible = p.Result.Cast, p.Result.Eligible
	} else if p.State == domain.PollOpen {
		t, err := h.api.Polls.Tally(ctx, p)
		if err != nil {
			return d, err
		}
		d.Voted, d.Eligible = t.Cast, t.Eligible
	}
	res, err := h.api.Polls.Results(ctx, p)
	if err != nil {
		return d, err
	}
	d.Results = resultDTO(res)
	if p.AcceptsVotes(h.api.Polls.Now()) {
		mine, err := h.api.Polls.MyBallots(ctx, p.ID, u.ID)
		if err != nil {
			return d, err
		}
		for _, ub := range mine {
			d.Mine = append(d.Mine, toUnitBallot(ub))
			if ub.Ballot == nil {
				d.MyTurn = true
			}
		}
	}
	if detail && (p.State == domain.PollOpen || p.State == domain.PollClosed) {
		if d.Report, err = h.api.Polls.InReportScope(ctx, p, u); err != nil {
			return d, err
		}
	}
	if detail && p.OpenVote && res != nil {
		ballots, err := h.api.Polls.Ballots(ctx, p.ID)
		if err != nil {
			return d, err
		}
		if err := n.loadPremises(ctx, ballotPremises(ballots)); err != nil {
			return d, err
		}
		for _, b := range ballots {
			pr := n.premises[b.Unit.PremiseID]
			d.Apartments = append(d.Apartments, apartmentVoteDTO{n.houses[pr.HouseID].Name, pr.Number, pr.Type, domain.MaskOptions(b.Mask), pr.SortKey})
		}
		slices.SortFunc(d.Apartments, func(a, b apartmentVoteDTO) int {
			if c := strings.Compare(a.HouseName, b.HouseName); c != 0 {
				return c
			}
			return strings.Compare(a.sortKey, b.sortKey)
		})
	}
	return d, nil
}

func statusName(s domain.ResidencyStatus, loc string) string {
	if v := s.Names[loc]; v != "" {
		return v
	}
	for _, v := range s.Names {
		return v
	}
	return s.Code
}

func (h handlerCtx) cabinetPolls(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	tab := r.URL.Query().Get("tab")
	if tab != "open" && tab != "finished" {
		tab = "open"
	}
	limit, offset := page(r)
	polls, total, err := h.api.Polls.List(r.Context(), tab, limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]cabinetPollDTO, 0, len(polls))
	for _, p := range polls {
		d, err := h.toCabinetPoll(r, n, u, p, false)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// cabinetPublished returns a published poll; drafts are not there for residents.
func (h handlerCtx) cabinetPublished(r *http.Request) (domain.Poll, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return domain.Poll{}, err
	}
	p, err := h.api.Polls.Get(r.Context(), id)
	if err == nil && p.State == domain.PollDraft {
		err = domain.ErrNotFound
	}
	return p, err
}

func (h handlerCtx) cabinetPoll(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.cabinetPublished(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.toCabinetPoll(r, n, u, p, true)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

func (h handlerCtx) cabinetVote(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.cabinetPublished(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Unit    string `json:"unit"`
		Options []int  `json:"options"`
		Version int    `json:"version"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	unit, err := domain.ParsePollUnit(in.Unit)
	if err != nil {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"unit": "invalid"}})
		return
	}
	var mask uint16
	for _, i := range in.Options {
		if i < 0 || i >= 16 {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"options": "invalid"}})
			return
		}
		mask |= 1 << i
	}
	res, err := h.api.Polls.Cast(r.Context(), p.ID, u.ID, unit, mask, in.Version, "cabinet")
	if err != nil {
		h.fail(w, err)
		return
	}
	mine, err := h.api.Polls.MyBallots(r.Context(), p.ID, u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	var now unitBallotDTO
	for _, ub := range mine {
		if ub.Unit == unit {
			now = toUnitBallot(ub)
		}
	}
	if res.Conflict != nil {
		WriteJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "conflict"}, "conflict": now})
		return
	}
	WriteJSON(w, http.StatusOK, now)
}

// ballotPremises lists the premises the ballots were cast for.
func ballotPremises(bs []domain.Ballot) []int64 {
	out := make([]int64, 0, len(bs))
	for _, b := range bs {
		if b.Unit.PremiseID != 0 {
			out = append(out, b.Unit.PremiseID)
		}
	}
	return out
}

// premiseTypes never encodes as null.
func premiseTypes(ts []domain.PremiseType) []domain.PremiseType {
	if ts == nil {
		return []domain.PremiseType{}
	}
	return ts
}
