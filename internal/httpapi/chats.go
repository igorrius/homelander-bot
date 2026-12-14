package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerChats adds the admin routes for chats, labels and notifications.
func registerChats(h handlerCtx, routes map[string]adminRoute) {
	// Every role picks chats as targets (feed, pages, notifications, module settings, labels).
	routes["GET /api/v1/admin/chats"] = adminRoute{domain.PermStaff, h.listChats}
	routes["POST /api/v1/admin/chats/{id}/accept"] = adminRoute{domain.PermChatsManage, h.chatAction(h.api.Chats.Accept)}
	routes["POST /api/v1/admin/chats/{id}/leave"] = adminRoute{domain.PermChatsManage, h.chatAction(h.api.Chats.Leave)}
	routes["POST /api/v1/admin/chats/{id}/mute"] = adminRoute{domain.PermChatsManage, h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.SetMuted(ctx, id, true, a)
	})}
	routes["POST /api/v1/admin/chats/{id}/unmute"] = adminRoute{domain.PermChatsManage, h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.SetMuted(ctx, id, false, a)
	})}
	routes["POST /api/v1/admin/chats/{id}/join-form-on"] = adminRoute{domain.PermChatsManage, h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.SetJoinForm(ctx, id, true, a)
	})}
	routes["POST /api/v1/admin/chats/{id}/join-form-off"] = adminRoute{domain.PermChatsManage, h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.SetJoinForm(ctx, id, false, a)
	})}
	routes["PUT /api/v1/admin/chats/{id}/labels"] = adminRoute{domain.PermChatsManage, h.setLabels(domain.TargetChat)}
	routes["PUT /api/v1/admin/topics/{id}/labels"] = adminRoute{domain.PermChatsManage, h.setLabels(domain.TargetTopic)}
	routes["PUT /api/v1/admin/users/{id}/labels"] = adminRoute{domain.PermPeopleManage, h.setLabels(domain.TargetUser)}
	routes["PATCH /api/v1/admin/topics/{id}"] = adminRoute{domain.PermChatsManage, h.renameTopic}
	routes["POST /api/v1/admin/chats/{id}/test"] = adminRoute{domain.PermChatsManage, h.testSend(h.api.Notifier.TestChat)}
	routes["POST /api/v1/admin/topics/{id}/test"] = adminRoute{domain.PermChatsManage, h.testSend(h.api.Notifier.TestTopic)}
	routes["POST /api/v1/admin/labels/{id}/test"] = adminRoute{domain.PermLabelsManage, h.testSend(h.api.Notifier.TestLabel)}
	// The delivery state of a test send (chat, topic or label): it tells only state and last error.
	routes["GET /api/v1/admin/outbox/{id}"] = adminRoute{domain.PermStaff, h.outboxStatus}
	routes["GET /api/v1/admin/labels"] = adminRoute{domain.PermStaff, h.listLabels}
	routes["POST /api/v1/admin/labels"] = adminRoute{domain.PermLabelsManage, h.createLabel}
	routes["PATCH /api/v1/admin/labels/{id}"] = adminRoute{domain.PermLabelsManage, h.updateLabel}
	routes["DELETE /api/v1/admin/labels/{id}"] = adminRoute{domain.PermLabelsManage, h.deleteLabel}
	routes["GET /api/v1/admin/settings/notifications"] = adminRoute{domain.PermNotificationsManage, h.getNotifications}
	routes["PUT /api/v1/admin/settings/notifications"] = adminRoute{domain.PermNotificationsManage, h.putNotifications}
}

type addedByDTO struct {
	ExternalID string `json:"externalId"`
	UserID     *int64 `json:"userId"`
}

type topicDTO struct {
	ID              int64     `json:"id"`
	ExternalID      string    `json:"externalId"`
	Title           string    `json:"title"`
	TitleSetByAdmin bool      `json:"titleSetByAdmin"`
	Gone            bool      `json:"gone"`
	LastSeenAt      time.Time `json:"lastSeenAt"`
	LabelIDs        []int64   `json:"labelIds"`
}

type chatDTO struct {
	ID          int64      `json:"id"`
	Messenger   string     `json:"messenger"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	IsForum     bool       `json:"isForum"`
	State       string     `json:"state"`
	BotStatus   string     `json:"botStatus"`
	CanSend     bool       `json:"canSend"`
	CanRestrict bool       `json:"canRestrict"`
	CanDelete   bool       `json:"canDelete"`
	Muted       bool       `json:"muted"`
	JoinForm    bool       `json:"joinForm"`
	AddedBy     addedByDTO `json:"addedBy"`
	LeaveAt     *time.Time `json:"leaveAt"`
	LeftAt      *time.Time `json:"leftAt"`
	FirstSeenAt time.Time  `json:"firstSeenAt"`
	LastSeenAt  time.Time  `json:"lastSeenAt"`
	LabelIDs    []int64    `json:"labelIds"`
	Topics      []topicDTO `json:"topics"`
}

func ids(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}

// toChat converts a chat view for viewer: the messenger id of who added the bot is a personal contact, "" without
// people.contacts.
func toChat(c domain.ChatView, viewer domain.User) chatDTO {
	out := chatDTO{ID: c.ID, Messenger: c.Messenger, Kind: c.Kind, Title: c.Title, IsForum: c.IsForum, State: string(c.State),
		BotStatus: c.BotStatus, CanSend: c.CanSend, CanRestrict: c.CanRestrict, CanDelete: c.CanDelete, Muted: c.Muted, JoinForm: c.JoinForm,
		AddedBy: addedByDTO{domain.ExternalIDFor(viewer, c.AddedByExternalID), c.AddedByUserID},
		LeaveAt: c.LeaveAt, LeftAt: c.LeftAt, FirstSeenAt: c.FirstSeenAt, LastSeenAt: c.LastSeenAt,
		LabelIDs: ids(c.LabelIDs), Topics: []topicDTO{}}
	for _, t := range c.Topics {
		out.Topics = append(out.Topics, topicDTO{ID: t.ID, ExternalID: t.ExternalID, Title: t.Title, TitleSetByAdmin: t.TitleSetByAdmin,
			Gone: t.Gone, LastSeenAt: t.LastSeenAt, LabelIDs: ids(t.LabelIDs)})
	}
	return out
}

func (h handlerCtx) listChats(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Chats.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	viewer, _ := CurrentUser(r)
	out := make([]chatDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toChat(c, viewer))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) chatAction(fn func(ctx context.Context, id int64, a domain.Actor) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err == nil {
			err = fn(r.Context(), id, h.actor(r))
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h handlerCtx) setLabels(targetType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		var in struct {
			LabelIDs []int64 `json:"labelIds"`
		}
		if err := decode(r, &in); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.api.Labels.SetLabels(r.Context(), domain.LabelTarget{Type: targetType, ID: id}, in.LabelIDs, h.actor(r)); err != nil {
			h.fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h handlerCtx) renameTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Chats.RenameTopic(r.Context(), id, in.Title, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) testSend(fn func(ctx context.Context, id int64) ([]int64, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		got, err := fn(r.Context(), id)
		if err != nil {
			h.fail(w, err)
			return
		}
		WriteJSON(w, http.StatusAccepted, map[string]any{"outboxIds": ids(got)})
	}
}

func (h handlerCtx) outboxStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	it, err := h.api.Notifier.Status(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"state": string(it.State), "lastError": it.LastError})
}

type labelTargetDTO struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

// labelUserDTO is a user a label hangs on; reachable when messages to the
// label would reach them now.
type labelUserDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Reachable bool   `json:"reachable"`
}

type labelDTO struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Targets     []labelTargetDTO `json:"targets"`
	Users       []labelUserDTO   `json:"users"`
	// UsedByNotices are the kinds of the system's notices that go to the label.
	UsedByNotices []string `json:"usedByNotices"`
	// StatusID is set on a label the system keeps for a residency status.
	StatusID *int64 `json:"statusId"`
	// Grants are the module access fields naming the label: its people may use what they guard.
	Grants []domain.AccessGrant `json:"grants"`
}

// toLabel converts a label view; userName names its users (nil when it has none).
func toLabel(v domain.LabelView, userName func(id int64) string) labelDTO {
	out := labelDTO{ID: v.ID, Name: v.Name, Description: v.Description, Targets: []labelTargetDTO{}, Users: []labelUserDTO{},
		UsedByNotices: v.UsedByNotices, StatusID: v.StatusID, Grants: v.Grants}
	if out.Grants == nil {
		out.Grants = []domain.AccessGrant{}
	}
	if out.UsedByNotices == nil {
		out.UsedByNotices = []string{}
	}
	for _, t := range v.Targets {
		out.Targets = append(out.Targets, labelTargetDTO(t))
	}
	for _, u := range v.Users {
		out.Users = append(out.Users, labelUserDTO{ID: u.ID, Name: userName(u.ID), Reachable: u.Reachable})
	}
	return out
}

func (h handlerCtx) listLabels(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Labels.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]labelDTO, 0, len(list))
	for _, v := range list {
		out = append(out, toLabel(v, func(id int64) string { return n.userName(r.Context(), id) }))
	}
	WriteJSON(w, http.StatusOK, out)
}

type labelIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h handlerCtx) createLabel(w http.ResponseWriter, r *http.Request) {
	var in labelIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	l, err := h.api.Labels.Create(r.Context(), in.Name, in.Description, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toLabel(domain.LabelView{Label: l}, nil))
}

func (h handlerCtx) updateLabel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in labelIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	l, err := h.api.Labels.Update(r.Context(), id, in.Name, in.Description, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toLabel(domain.LabelView{Label: l}, nil))
}

func (h handlerCtx) deleteLabel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Labels.Delete(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type noticeRouteDTO struct {
	To       string  `json:"to"`
	LabelIDs []int64 `json:"labelIds"`
}

// notificationsDTO is where each kind of the system's notices goes. A PUT may leave kinds out: they keep their route.
type notificationsDTO struct {
	Routes map[string]noticeRouteDTO `json:"routes"`
}

func (h handlerCtx) getNotifications(w http.ResponseWriter, r *http.Request) {
	n, err := h.api.Labels.Notifications(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := notificationsDTO{Routes: map[string]noticeRouteDTO{}}
	for kind, x := range n.All() {
		out.Routes[kind] = noticeRouteDTO{To: x.To, LabelIDs: x.LabelIDs}
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) putNotifications(w http.ResponseWriter, r *http.Request) {
	var in notificationsDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	n := domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{}}
	for kind, x := range in.Routes {
		n.Routes[kind] = domain.NoticeRoute{To: x.To, LabelIDs: x.LabelIDs}
	}
	if err := h.api.Labels.SaveNotifications(r.Context(), n, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getNotifications(w, r)
}
