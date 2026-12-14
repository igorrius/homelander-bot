package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// issueIn is a penalty as the panel gives it, and what its preview renders.
type issueIn struct {
	Kind       domain.PenaltyKind `json:"kind"`
	Messenger  string             `json:"messenger"`
	ExternalID string             `json:"externalId"`
	Name       string             `json:"name"`
	Username   string             `json:"username"`
	ChatIDs    []int64            `json:"chatIds"`
	Duration   string             `json:"duration"` // "1d", "forever"; "" = not timed
	Rule       *struct {
		PageID  int64    `json:"pageId"`
		Edition int      `json:"edition"`
		Anchor  string   `json:"anchor"`  // one item; kept for older clients
		Anchors []string `json:"anchors"` // the cited items
	} `json:"rule"`
	Note       string `json:"note"`
	PurgeHours int    `json:"purgeHours"`
}

// request turns the body into a panel issue request.
func (in issueIn) request() (domain.IssueRequest, error) {
	req := domain.IssueRequest{Kind: in.Kind, Messenger: in.Messenger, ExternalUserID: in.ExternalID, Name: in.Name,
		Username: in.Username, ChatIDs: in.ChatIDs, Note: in.Note, PurgeHours: in.PurgeHours, Via: domain.ViaPanel,
		CheckChatAdmin: true}
	if in.Duration != "" {
		d, err := parseDuration(in.Duration)
		if err != nil {
			return req, err
		}
		req.Duration = d
	}
	if in.Rule != nil {
		anchors := in.Rule.Anchors
		if len(anchors) == 0 && in.Rule.Anchor != "" {
			anchors = []string{in.Rule.Anchor}
		}
		for _, a := range anchors {
			if strings.Contains(a, ",") {
				return req, &domain.ValidationError{Fields: map[string]string{"rule": "invalid"}}
			}
		}
		if len(anchors) > 0 {
			req.Rule = &domain.PageRef{PageID: in.Rule.PageID, Edition: in.Rule.Edition, Anchor: strings.Join(anchors, ",")}
		}
	}
	return req, nil
}

// parseDuration reads a panel duration; nil = forever.
func parseDuration(s string) (*time.Duration, error) {
	d, forever, err := domain.ParseDuration(s)
	if err != nil {
		return nil, err
	}
	if forever {
		return nil, nil
	}
	return &d, nil
}

func (h handlerCtx) issuePenalty(w http.ResponseWriter, r *http.Request) {
	var in issueIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	req, err := in.request()
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Penalties.Issue(r.Context(), req, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePenalty(w, r, p.ID, http.StatusCreated)
}

// writePenalty answers with one penalty as lists show it.
func (h handlerCtx) writePenalty(w http.ResponseWriter, r *http.Request, id int64, status int) {
	d, err := h.api.Penalties.Detail(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, h.toPenalty(r, n, d.PenaltyView, d.RowErrors))
}

func (h handlerCtx) previewPenalty(w http.ResponseWriter, r *http.Request) {
	var in issueIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	req, err := in.request()
	if err != nil {
		h.fail(w, err)
		return
	}
	pv, err := h.api.Penalties.Preview(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"notice": pv.Notice, "recent": map[string]int{"warnings": pv.Warnings, "mutes": pv.Mutes}})
}

func (h handlerCtx) changePenaltyEnd(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Duration string `json:"duration"`
		Reason   string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	d, err := parseDuration(in.Duration)
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Penalties.ChangeEnd(r.Context(), id, d, in.Reason, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writePenalty(w, r, id, http.StatusOK)
}

func (h handlerCtx) searchPenaltyPeople(w http.ResponseWriter, r *http.Request) {
	viewer, _ := CurrentUser(r)
	hits, err := h.api.Penalties.SearchPeople(r.Context(), r.URL.Query().Get("q"), 20, viewer)
	if err != nil {
		h.fail(w, err)
		return
	}
	type hitDTO struct {
		Messenger   string             `json:"messenger"`
		ExternalID  string             `json:"externalId"`
		Name        string             `json:"name"`
		Username    string             `json:"username"`
		UserID      *int64             `json:"userId"`
		House       string             `json:"house"`
		Premise     string             `json:"premise"`
		PremiseType domain.PremiseType `json:"premiseType"`
		ChatIDs     []int64            `json:"chatIds"`
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]hitDTO, 0, len(hits))
	for _, x := range hits {
		p := n.penaltyPerson(x.Messenger, x.ExternalUserID, x.Name, x.Username, x.UserID)
		out = append(out, hitDTO{p.Messenger, p.ExternalID, p.Name, p.Username, p.UserID, x.House, x.Premise, x.PremiseType, x.ChatIDs})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h handlerCtx) penaltyPersonChats(w http.ResponseWriter, r *http.Request) {
	cs, err := h.api.Penalties.PersonChats(r.Context(), r.PathValue("messenger"), r.PathValue("externalId"),
		domain.PenaltyKind(r.URL.Query().Get("kind")))
	if err != nil {
		h.fail(w, err)
		return
	}
	type chatDTO struct {
		ChatID         int64  `json:"chatId"`
		Title          string `json:"title"`
		Kind           string `json:"kind"`
		Seen           bool   `json:"seen"`
		DisabledReason string `json:"disabledReason"`
	}
	out := make([]chatDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, chatDTO{c.ChatID, c.Title, c.Kind, c.Seen, c.DisabledReason})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h handlerCtx) penaltyRules(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Modules.Require(r.Context(), domain.PenaltiesCode); err != nil {
		h.fail(w, err)
		return
	}
	var chatIDs []int64
	for _, raw := range r.URL.Query()["chatId"] {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"chatId": "invalid"}})
			return
		}
		chatIDs = append(chatIDs, id)
	}
	pages, err := h.api.Penalties.RulePages(r.Context(), chatIDs)
	if err != nil {
		h.fail(w, err)
		return
	}
	type itemDTO struct {
		Anchor string `json:"anchor"`
		Text   string `json:"text"`
		Level  int    `json:"level"`
		Kind   string `json:"kind"`
	}
	type pageDTO struct {
		PageID  int64     `json:"pageId"`
		Edition int       `json:"edition"`
		Title   string    `json:"title"`
		ChatIDs []int64   `json:"chatIds"`
		Items   []itemDTO `json:"items"`
	}
	out := make([]pageDTO, 0, len(pages))
	for _, p := range pages {
		d := pageDTO{PageID: p.PageID, Edition: p.Edition, Title: p.Title, ChatIDs: p.ChatIDs, Items: []itemDTO{}}
		for _, a := range p.Items {
			d.Items = append(d.Items, itemDTO{a.ID, a.Text, a.Level, a.Kind})
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"pages": out})
}

func (h handlerCtx) penaltySettings(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Modules.Require(r.Context(), domain.PenaltiesCode); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Penalties.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

func (h handlerCtx) savePenaltySettings(w http.ResponseWriter, r *http.Request) {
	var in domain.PenaltySettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Penalties.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}
