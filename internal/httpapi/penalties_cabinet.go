package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerPenaltiesCabinet adds the cabinet's penalty routes (any signed-in user).
func registerPenaltiesCabinet(h handlerCtx) {
	m := h.s.API()
	m.Handle("GET /api/v1/me/penalties", RequireUser(http.HandlerFunc(h.myPenalties)))
	m.Handle("POST /api/v1/me/penalties/{id}/appeal", RequireUser(http.HandlerFunc(h.myAppeal)))
}

// myPenaltyDTO is a penalty as the punished person sees it: no evidence, no
// issuer, nobody's ids.
type myPenaltyDTO struct {
	ID       int64               `json:"id"`
	Kind     domain.PenaltyKind  `json:"kind"`
	State    domain.PenaltyState `json:"state"`
	Annulled bool                `json:"annulled"`
	Chats    []myPenaltyChatDTO  `json:"chats"`
	StartsAt time.Time           `json:"startsAt"`
	EndsAt   *time.Time          `json:"endsAt"`
	Rule     *myRuleDTO          `json:"rule"`
	Note     string              `json:"note"`
	Appeal   *myAppealDTO        `json:"appeal"`
	// Appealable: the form may be shown; AppealUntil is when that ends (null: while it is in force).
	Appealable  bool       `json:"appealable"`
	AppealUntil *time.Time `json:"appealUntil"`
}

type myPenaltyChatDTO struct {
	Title  string              `json:"title"`
	State  domain.PenaltyState `json:"state"`
	EndsAt *time.Time          `json:"endsAt"`
}

type myRuleDTO struct {
	Anchor string         `json:"anchor"`
	Text   string         `json:"text"`
	Title  string         `json:"title"`
	URL    string         `json:"url"`
	Items  []citedItemDTO `json:"items"`
}

type myAppealDTO struct {
	State     domain.AppealState `json:"state"`
	Text      string             `json:"text"`
	Answer    string             `json:"answer"`
	CreatedAt time.Time          `json:"createdAt"`
	DecidedAt *time.Time         `json:"decidedAt"`
}

func toMyPenalty(m domain.MyPenalty, chats map[int64]string) myPenaltyDTO {
	d := myPenaltyDTO{ID: m.ID, Kind: m.Kind, State: m.State(), Annulled: m.AnnulledAt != nil, Chats: []myPenaltyChatDTO{},
		StartsAt: m.StartsAt, EndsAt: m.EndsAt, Note: m.Note, Appealable: m.Appealable, AppealUntil: m.AppealUntil}
	for _, r := range m.Rows {
		d.Chats = append(d.Chats, myPenaltyChatDTO{Title: chats[r.ChatID], State: r.State, EndsAt: r.EndsAt})
	}
	if m.Rule != nil {
		d.Rule = &myRuleDTO{Anchor: m.RuleNumbers(), Text: citedText(m.Rule), Title: m.Rule.Title, URL: m.Rule.URL,
			Items: citedItems(m.Rule)}
	}
	if a := m.Appeal; a != nil {
		d.Appeal = &myAppealDTO{State: a.State, Text: a.Text, Answer: a.Answer, CreatedAt: a.CreatedAt, DecidedAt: a.DecidedAt}
	}
	return d
}

func (h handlerCtx) myPenalties(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	mine, err := h.api.Penalties.Mine(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	n.chatNames(r.Context())
	out := make([]myPenaltyDTO, 0, len(mine))
	for _, m := range mine {
		out = append(out, toMyPenalty(m, n.chats))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h handlerCtx) myAppeal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Penalties.AppealFromCabinet(r.Context(), u.ID, id, in.Text); err != nil {
		h.fail(w, err)
		return
	}
	m, err := h.api.Penalties.MyPenalty(r.Context(), u.ID, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	n.chatNames(r.Context())
	WriteJSON(w, http.StatusCreated, toMyPenalty(m, n.chats))
}
