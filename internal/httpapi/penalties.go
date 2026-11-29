package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerPenaltiesAdmin adds the admin routes of the penalties module.
func registerPenaltiesAdmin(h handlerCtx, routes map[string]http.HandlerFunc) {
	routes["GET /api/v1/admin/penalties"] = h.listPenalties
	routes["GET /api/v1/admin/penalties/{id}"] = h.getPenalty
	routes["POST /api/v1/admin/penalties/{id}/lift"] = h.liftPenalty
	routes["GET /api/v1/admin/penalties/people/{messenger}/{externalId}"] = h.penaltyPerson
	routes["GET /api/v1/admin/users/{id}/penalties"] = h.userPenalties
}

type penaltyPersonDTO struct {
	Messenger  string `json:"messenger"`
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	Username   string `json:"username"`
	UserID     *int64 `json:"userId"`
}

type penaltyChatDTO struct {
	ID         int64               `json:"id"`
	ChatID     int64               `json:"chatId"`
	Title      string              `json:"title"`
	State      domain.PenaltyState `json:"state"`
	EndsAt     *time.Time          `json:"endsAt"`
	LiftedAt   *time.Time          `json:"liftedAt"`
	LiftedBy   *userRef            `json:"liftedBy"`
	LiftReason string              `json:"liftReason"`
	Error      string              `json:"error,omitempty"`
}

type penaltyDTO struct {
	ID        int64               `json:"id"`
	Kind      domain.PenaltyKind  `json:"kind"`
	State     domain.PenaltyState `json:"state"`
	Person    penaltyPersonDTO    `json:"person"`
	Chats     []penaltyChatDTO    `json:"chats"`
	StartsAt  time.Time           `json:"startsAt"`
	EndsAt    *time.Time          `json:"endsAt"`
	Note      string              `json:"note"`
	IssuedBy  *userRef            `json:"issuedBy"`
	IssuedVia string              `json:"issuedVia"`
	CreatedAt time.Time           `json:"createdAt"`
}

type penaltyDetailDTO struct {
	penaltyDTO
	Evidence *domain.Evidence   `json:"evidence"`
	Notice   domain.OutboxState `json:"notice"`
	Audit    []auditDTO         `json:"audit"`
}

func (h handlerCtx) toPenalty(r *http.Request, n *namer, v domain.PenaltyView, errs map[int64]string) penaltyDTO {
	ctx := r.Context()
	n.chatNames(ctx)
	d := penaltyDTO{ID: v.ID, Kind: v.Kind, State: v.State(), StartsAt: v.StartsAt, EndsAt: v.EndsAt, Note: v.Note,
		IssuedVia: v.IssuedVia, CreatedAt: v.CreatedAt, Chats: []penaltyChatDTO{},
		Person: penaltyPersonDTO{Messenger: v.Messenger, ExternalID: v.ExternalUserID, Name: v.NameSnapshot,
			Username: v.UsernameSnapshot, UserID: v.UserID}}
	if v.IssuedBy != nil {
		d.IssuedBy = &userRef{ID: *v.IssuedBy, Name: n.userName(ctx, *v.IssuedBy)}
	}
	for _, row := range v.Rows {
		c := penaltyChatDTO{ID: row.ID, ChatID: row.ChatID, Title: n.chats[row.ChatID], State: row.State, EndsAt: row.EndsAt,
			LiftedAt: row.LiftedAt, LiftReason: row.LiftReason, Error: errs[row.ID]}
		if row.LiftedBy != nil {
			c.LiftedBy = &userRef{ID: *row.LiftedBy, Name: n.userName(ctx, *row.LiftedBy)}
		}
		d.Chats = append(d.Chats, c)
	}
	return d
}

func (h handlerCtx) penaltyList(w http.ResponseWriter, r *http.Request, vs []domain.PenaltyView, total int) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]penaltyDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, h.toPenalty(r, n, v, nil))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

func (h handlerCtx) listPenalties(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.PenaltyFilter{Messenger: q.Get("messenger"), ExternalUserID: q.Get("externalId"), ActiveOnly: q.Get("active") == "1"}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	vs, total, err := h.api.Penalties.List(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.penaltyList(w, r, vs, total)
}

func (h handlerCtx) getPenalty(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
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
	WriteJSON(w, http.StatusOK, penaltyDetailDTO{penaltyDTO: h.toPenalty(r, n, d.PenaltyView, d.RowErrors),
		Evidence: d.Evidence, Notice: d.Notice, Audit: toAudit(r.Context(), n, d.Audit)})
}

func (h handlerCtx) liftPenalty(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		ChatID *int64 `json:"chatId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Penalties.Lift(r.Context(), id, in.ChatID, domain.ViaPanel, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) penaltyPerson(w http.ResponseWriter, r *http.Request) {
	who, vs, err := h.api.Penalties.Person(r.Context(), r.PathValue("messenger"), r.PathValue("externalId"))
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
	type seenDTO struct {
		ChatID     int64     `json:"chatId"`
		Title      string    `json:"title"`
		LastSeenAt time.Time `json:"lastSeenAt"`
	}
	seen := make([]seenDTO, 0, len(who.Seen))
	for _, s := range who.Seen {
		seen = append(seen, seenDTO{ChatID: s.ChatID, Title: n.chats[s.ChatID], LastSeenAt: s.LastSeenAt})
	}
	out := make([]penaltyDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, h.toPenalty(r, n, v, nil))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "person": map[string]any{
		"messenger": who.Messenger, "externalId": who.ExternalUserID, "name": who.Name, "username": who.Username,
		"userId": who.UserID, "chats": seen}})
}

func (h handlerCtx) userPenalties(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	vs, err := h.api.Penalties.ForUser(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.penaltyList(w, r, vs, len(vs))
}
