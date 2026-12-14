package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerPenaltiesAdmin adds the admin routes of the penalties module.
func registerPenaltiesAdmin(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/penalties"] = adminRoute{domain.PermPenaltiesManage, h.listPenalties}
	routes["GET /api/v1/admin/penalties/{id}"] = adminRoute{domain.PermPenaltiesManage, h.getPenalty}
	routes["POST /api/v1/admin/penalties/{id}/lift"] = adminRoute{domain.PermPenaltiesManage, h.liftPenalty}
	routes["GET /api/v1/admin/penalties/people/{messenger}/{externalId}"] = adminRoute{domain.PermPenaltiesManage, h.penaltyPerson}
	routes["GET /api/v1/admin/users/{id}/penalties"] = adminRoute{domain.PermPenaltiesManage, h.userPenalties}
	routes["GET /api/v1/admin/penalties/people"] = adminRoute{domain.PermPenaltiesManage, h.searchPenaltyPeople}
	routes["GET /api/v1/admin/penalties/people/{messenger}/{externalId}/chats"] = adminRoute{domain.PermPenaltiesManage, h.penaltyPersonChats}
	routes["GET /api/v1/admin/penalties/rules"] = adminRoute{domain.PermPenaltiesManage, h.penaltyRules}
	routes["POST /api/v1/admin/penalties/preview"] = adminRoute{domain.PermPenaltiesManage, h.previewPenalty}
	routes["POST /api/v1/admin/penalties"] = adminRoute{domain.PermPenaltiesManage, h.issuePenalty}
	routes["POST /api/v1/admin/penalties/{id}/end"] = adminRoute{domain.PermPenaltiesManage, h.changePenaltyEnd}
	routes["GET /api/v1/admin/penalties/settings"] = adminRoute{domain.PermPenaltiesManage, h.penaltySettings}
	routes["PUT /api/v1/admin/penalties/settings"] = adminRoute{domain.PermPenaltiesManage, h.savePenaltySettings}
	routes["GET /api/v1/admin/penalties/appeals"] = adminRoute{domain.PermPenaltiesManage, h.listAppeals}
	routes["POST /api/v1/admin/penalties/{id}/appeal"] = adminRoute{domain.PermPenaltiesManage, h.decideAppeal}
}

type penaltyPersonDTO struct {
	Messenger  string `json:"messenger"`
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	Username   string `json:"username"`
	UserID     *int64 `json:"userId"`
}

// penaltyPerson is a punished messenger account as the viewer may see it. Penalties act on chat members by their
// messenger id, often people who aren't registered, so the penalties area (every route of it needs penalties.manage)
// keeps the id whole (spec §5.4, the exception); the username is a personal contact, "" without people.contacts.
// The name the messenger showed stays.
func (n *namer) penaltyPerson(messenger, externalID, name, username string, userID *int64) penaltyPersonDTO {
	_, username = n.contacts("", username)
	return penaltyPersonDTO{Messenger: messenger, ExternalID: externalID, Name: name, Username: username, UserID: userID}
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
	Rule      *penaltyRuleDTO     `json:"rule"`
	// ConfirmBy: a /ban waits for the admin's answer until then.
	ConfirmBy *time.Time `json:"confirmBy"`
	// AnnulledAt: an appeal against it was accepted.
	AnnulledAt *time.Time `json:"annulledAt"`
}

// penaltyRuleDTO is a penalty's citation of an item of the chat rules.
type penaltyRuleDTO struct {
	PageID    int64  `json:"pageId"`
	Edition   int    `json:"edition"`
	Anchor    string `json:"anchor"`
	Text      string `json:"text"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	IsCurrent bool   `json:"isCurrent"`
	PageGone  bool   `json:"pageGone"`
	// Items are the cited items, in page order; Anchor and Text sum them up.
	Items []citedItemDTO `json:"items"`
}

type citedItemDTO struct {
	Anchor string `json:"anchor"`
	Text   string `json:"text"`
	URL    string `json:"url"`
}

func citedItems(c *domain.Citation) []citedItemDTO {
	out := make([]citedItemDTO, 0, len(c.Items))
	for _, it := range c.Items {
		out = append(out, citedItemDTO{Anchor: it.Anchor, Text: it.Text, URL: it.URL})
	}
	return out
}

// citedText is the cited items' text: the single item's text, or one
// "number text" line per item.
func citedText(c *domain.Citation) string {
	if len(c.Items) == 1 {
		return c.Items[0].Text
	}
	lines := make([]string, 0, len(c.Items))
	for _, it := range c.Items {
		lines = append(lines, it.Anchor+" "+strings.TrimSpace(strings.TrimPrefix(it.Text, it.Anchor+".")))
	}
	return strings.Join(lines, "\n")
}

type penaltyDetailDTO struct {
	penaltyDTO
	Evidence  *domain.Evidence   `json:"evidence"`
	Notice    domain.OutboxState `json:"notice"`
	NoticeOff bool               `json:"noticeOff"`
	Audit     []auditDTO         `json:"audit"`
	Appeal    *appealDTO         `json:"appeal"`
}

func (h handlerCtx) toPenalty(r *http.Request, n *namer, v domain.PenaltyView, errs map[int64]string) penaltyDTO {
	ctx := r.Context()
	n.chatNames(ctx)
	d := penaltyDTO{ID: v.ID, Kind: v.Kind, State: v.State(), StartsAt: v.StartsAt, EndsAt: v.EndsAt, Note: v.Note,
		IssuedVia: v.IssuedVia, CreatedAt: v.CreatedAt, Chats: []penaltyChatDTO{}, ConfirmBy: v.ConfirmBy, AnnulledAt: v.AnnulledAt,
		Person: n.penaltyPerson(v.Messenger, v.ExternalUserID, v.NameSnapshot, v.UsernameSnapshot, v.UserID)}
	if v.IssuedBy != nil {
		d.IssuedBy = &userRef{ID: *v.IssuedBy, Name: n.userName(ctx, *v.IssuedBy)}
	}
	if c, err := h.api.Penalties.Cite(ctx, v.Penalty); err == nil && c != nil {
		d.Rule = &penaltyRuleDTO{PageID: *v.RulesPageID, Edition: *v.RulesEdition, Anchor: v.RuleNumbers(), Text: citedText(c),
			Title: c.Title, URL: c.URL, IsCurrent: c.IsCurrent, PageGone: c.PageGone, Items: citedItems(c)}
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
	f.Limit, f.Offset = pageOf(r)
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
	out := penaltyDetailDTO{penaltyDTO: h.toPenalty(r, n, d.PenaltyView, d.RowErrors),
		Evidence: d.Evidence, Notice: d.Notice, NoticeOff: d.NoticeOff, Audit: toAudit(r.Context(), n, d.Audit)}
	if d.Appeal != nil {
		a := toAppeal(r, n, *d.Appeal)
		a.Delivery = d.AppealDelivery
		out.Appeal = &a
	}
	WriteJSON(w, http.StatusOK, out)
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
	limit, offset := pageOf(r)
	who, vs, total, err := h.api.Penalties.Person(r.Context(), r.PathValue("messenger"), r.PathValue("externalId"), limit, offset)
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
	p := n.penaltyPerson(who.Messenger, who.ExternalUserID, who.Name, who.Username, who.UserID)
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "person": map[string]any{
		"messenger": p.Messenger, "externalId": p.ExternalID, "name": p.Name, "username": p.Username,
		"userId": p.UserID, "chats": seen}})
}

func (h handlerCtx) userPenalties(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	limit, offset := pageOf(r)
	vs, total, err := h.api.Penalties.ForUser(r.Context(), id, limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.penaltyList(w, r, vs, total)
}

// pageOf reads limit (1–100, default 50) and offset of a penalty list.
func pageOf(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	limit, _ = strconv.Atoi(q.Get("limit"))
	offset, _ = strconv.Atoi(q.Get("offset"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return limit, max(offset, 0)
}
