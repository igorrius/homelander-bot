package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/buildinfo"
	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	defaultPageSize = 25
	maxPageSize     = 100
	maxUpload       = 5<<20 + 1<<10
)

// adminRoute is an admin route's handler and the one permission it needs (roles and access, spec §5.2): default
// deny, every route names its permission.
type adminRoute struct {
	perm domain.Permission
	fn   http.HandlerFunc
}

// adminRoutes is every /api/v1/admin route of api's parts, by pattern ("METHOD /path").
func adminRoutes(h handlerCtx) map[string]adminRoute {
	staff, people, manage := domain.PermStaff, domain.PermPeopleView, domain.PermPeopleManage
	routes := map[string]adminRoute{
		"GET /api/v1/admin/summary":   {staff, h.summary},
		"GET /api/v1/admin/community": {staff, h.adminCommunity},

		"GET /api/v1/admin/users":                {people, h.listUsers},
		"GET /api/v1/admin/users/{id}":           {people, h.userCard},
		"PATCH /api/v1/admin/users/{id}":         {manage, h.patchUser},
		"POST /api/v1/admin/users/{id}/approve":  {domain.PermApplicationsReview, h.userAction(h.api.Users.Approve)},
		"POST /api/v1/admin/users/{id}/reject":   {domain.PermApplicationsReview, h.rejectUser},
		"POST /api/v1/admin/users/{id}/disable":  {manage, h.userAction(h.api.Users.Disable)},
		"POST /api/v1/admin/users/{id}/enable":   {manage, h.userAction(h.api.Users.Enable)},
		"POST /api/v1/admin/users/{id}/activate": {manage, h.userAction(h.api.Users.ActivateManually)},
		"POST /api/v1/admin/users/{id}/move-out": {manage, h.moveOut},
		// Erasing a person's data is people.erase; the queue of erasure requests (and turning one down) is the
		// privacy area's.
		"POST /api/v1/admin/users/{id}/erase":         {domain.PermPeopleErase, h.userAction(h.api.Users.Erase)},
		"POST /api/v1/admin/users/{id}/erase/decline": {domain.PermPrivacyManage, h.userAction(h.api.Users.DeclineErase)},
		"GET /api/v1/admin/users/erase-requests":      {domain.PermPrivacyManage, h.eraseRequests},
		// Merging a duplicate account into another (#497) is people.erase too: it closes an account for good.
		"GET /api/v1/admin/users/{id}/merge":                   {domain.PermPeopleErase, h.mergePreview},
		"POST /api/v1/admin/users/{id}/merge":                  {domain.PermPeopleErase, h.mergeUser},
		"DELETE /api/v1/admin/users/{id}/channels/{channelId}": {manage, h.unlink},
		"DELETE /api/v1/admin/users/{id}/mcp-grants/{grantId}": {domain.PermIntegrationsManage, h.revokeGrant},
		"PATCH /api/v1/admin/users/{id}/mcp-grants/{grantId}":  {domain.PermIntegrationsManage, h.setGrantScopes},
		"POST /api/v1/admin/users/{id}/residencies":            {manage, h.addResidency},
		"PATCH /api/v1/admin/residencies/{id}":                 {manage, h.patchResidency},
		"DELETE /api/v1/admin/residencies/{id}":                {manage, h.deleteResidency},

		"GET /api/v1/admin/houses":        {staff, h.listHouses},
		"POST /api/v1/admin/houses":       {domain.PermStockManage, h.createHouse},
		"GET /api/v1/admin/houses/{id}":   {staff, h.houseDetail},
		"PATCH /api/v1/admin/houses/{id}": {domain.PermStockManage, h.patchHouse},

		"GET /api/v1/admin/statuses":        {staff, h.listStatuses},
		"POST /api/v1/admin/statuses":       {domain.PermLabelsManage, h.createStatus},
		"PATCH /api/v1/admin/statuses/{id}": {domain.PermLabelsManage, h.patchStatus},

		"GET /api/v1/admin/site":          {domain.PermSiteManage, h.adminSite},
		"PUT /api/v1/admin/site":          {domain.PermSiteManage, h.saveSite},
		"GET /api/v1/admin/site/settings": {domain.PermSiteManage, h.siteSettings},
		"PUT /api/v1/admin/site/settings": {domain.PermSiteManage, h.saveSiteSettings},
		"POST /api/v1/admin/site/icon":    {domain.PermSiteManage, h.uploadSiteIcon},
		"DELETE /api/v1/admin/site/icon":  {domain.PermSiteManage, h.resetSiteIcon},
		"PUT /api/v1/admin/site/menu":     {domain.PermSiteManage, h.saveSiteMenu},

		"GET /api/v1/admin/audit": {domain.PermAuditView, h.audit},
	}
	registerRoles(h, routes)
	registerPersonNotes(h, routes)
	registerChats(h, routes)
	registerData(h, routes)
	registerPages(h, routes)
	registerModules(h, routes)
	registerBackup(h, routes)
	registerLanguages(h, routes)
	registerPremises(h, routes)
	registerProperty(h, routes)
	registerCommunityReports(h, routes)
	registerCommunityLife(h, routes)
	registerInvite(h, routes)
	registerInvitations(h, routes)
	registerGuestPassesAdmin(h, routes)
	registerProposals(h, routes)
	registerResidentList(h, routes)
	registerJoinRequests(h, routes)
	registerFields(h, routes)
	if h.api.Dashboard != nil {
		routes["GET "+MetricsDashboardPath] = adminRoute{domain.PermAuditView, dashboard(h.api.Dashboard).ServeHTTP}
	}
	return routes
}

// RegisterAdmin adds the /api/v1/admin routes, each behind RequirePermission with the permission it names. A route
// naming no known permission stops the server from starting.
func RegisterAdmin(s *Server, api API) {
	handleAdmin(s, adminRoutes(handlerCtx{s, api}))
}

// handleAdmin registers routes on s, each behind its permission. A route that names no catalog key or staff (an
// unknown key, or the Administrator's "*") panics: access is decided by the table, never by default.
func handleAdmin(s *Server, routes map[string]adminRoute) {
	for pattern, rt := range routes {
		if !domain.KnownPermission(rt.perm) || rt.perm == domain.PermAll {
			panic("admin route " + pattern + " names no known permission: " + string(rt.perm))
		}
		s.API().Handle(pattern, RequirePermission(rt.perm, rt.fn))
	}
}

// AdminRoutePermissions is the access table of the admin panel: every /api/v1/admin route of api's parts and the
// permission it needs.
func AdminRoutePermissions(api API) map[string]domain.Permission {
	routes := adminRoutes(handlerCtx{api: api})
	out := make(map[string]domain.Permission, len(routes))
	for pattern, rt := range routes {
		out[pattern] = rt.perm
	}
	return out
}

// MetricsDashboardPath is where admins see the metrics dashboard.
const MetricsDashboardPath = "/api/v1/admin/metrics/"

// dashboard serves the metrics dashboard; its event stream stays open
// longer than the server's write timeout allows a request.
func dashboard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/api/events") {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		}
		h.ServeHTTP(w, r)
	})
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

func queryBool(r *http.Request, key string, v validationFields) *bool {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		v[key] = "invalid"
		return nil
	}
	return &b
}

type validationFields map[string]string

func (v validationFields) err() error {
	if len(v) == 0 {
		return nil
	}
	return &domain.ValidationError{Fields: v}
}

// page reads page (1…) and pageSize (≤ 100, default 25) into limit/offset.
func page(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	size, err := strconv.Atoi(q.Get("pageSize"))
	if err != nil || size <= 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)
	p, err := strconv.Atoi(q.Get("page"))
	if err != nil || p < 1 {
		p = 1
	}
	return size, (p - 1) * size
}

func (h handlerCtx) summary(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	for key, st := range map[string]domain.UserStatus{
		"pendingApplications": domain.StatusPendingApproval,
		"awaitingActivation":  domain.StatusAwaitingActivation,
		"activeUsers":         domain.StatusActive,
		"disabledUsers":       domain.StatusDisabled,
		"rejectedUsers":       domain.StatusRejected,
	} {
		n, err := h.api.Users.CountByStatus(r.Context(), st)
		if err != nil {
			h.fail(w, err)
			return
		}
		out[key] = n
	}
	chats, err := h.api.Chats.NewCount(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out["newChats"] = chats
	// Records waiting for a check in the property module (0 while it is off).
	pending, err := h.api.Property.PendingCount(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out["pendingProperty"] = pending
	// Changes agents proposed that wait for a decision: only the kinds the viewer may decide, as the list shows them.
	out["pendingProposals"] = 0
	if viewer, ok := CurrentUser(r); ok && h.api.Proposals != nil {
		if out["pendingProposals"], err = h.api.Proposals.PendingCountFor(r.Context(), viewer); err != nil {
			h.fail(w, err)
			return
		}
	}
	// Site versions and simple page drafts AI agents wrote: only an admin publishes them.
	out["agentSiteDrafts"], out["agentPageDrafts"] = 0, 0
	if h.api.Pages != nil {
		if out["agentSiteDrafts"], err = h.api.Pages.AgentDrafts(r.Context()); err != nil {
			h.fail(w, err)
			return
		}
	}
	if h.api.SimplePages != nil {
		if out["agentPageDrafts"], err = h.api.SimplePages.AgentDrafts(r.Context()); err != nil {
			h.fail(w, err)
			return
		}
	}
	// Appeals against penalties that wait for a decision (0 while the module is off).
	out["openAppeals"] = 0
	if h.api.Penalties != nil {
		if out["openAppeals"], err = h.api.Penalties.OpenAppealCount(r.Context()); err != nil {
			h.fail(w, err)
			return
		}
	}
	// Project contributions this admin may confirm (0 while the module is off).
	out["pendingContributions"] = 0
	if h.api.Projects != nil {
		u, _ := CurrentUser(r)
		if out["pendingContributions"], err = h.api.Projects.QueueCount(r.Context(), u); err != nil {
			h.fail(w, err)
			return
		}
	}
	// Requests waiting for the viewer: new ones for a dispatcher, their own open ones for a worker.
	out["waitingRequests"] = 0
	if h.api.Requests != nil {
		u, _ := CurrentUser(r)
		if out["waitingRequests"], err = h.api.Requests.WaitingCount(r.Context(), u); err != nil {
			h.fail(w, err)
			return
		}
	}
	// Signatures whose certificate waits for the viewer to confirm it is the signer's.
	out["signaturesToConfirm"] = 0
	if h.api.Signatures != nil {
		u, _ := CurrentUser(r)
		if out["signaturesToConfirm"], err = h.api.Signatures.ConfirmCount(r.Context(), u); err != nil {
			h.fail(w, err)
			return
		}
	}
	// The personal data rules name no controller yet: an admin must say who it is.
	out["privacyNoController"] = false
	if h.api.Privacy != nil {
		rs, err := h.api.Privacy.Ruleset(r.Context())
		if err != nil {
			h.fail(w, err)
			return
		}
		out["privacyNoController"] = rs.Controller.Kind == "" || rs.Controller.Name == ""
	}
	// Installed modules paused after failing too many runs in a row.
	out["pausedModules"] = 0
	if h.api.Runtime != nil {
		mods, err := h.api.Runtime.List(r.Context())
		if err != nil {
			h.fail(w, err)
			return
		}
		n := 0
		for _, m := range mods {
			if m.Enabled && m.PausedAt != nil {
				n++
			}
		}
		out["pausedModules"] = n
	}
	// A newer release, for admins only: null when there is none or this build never checks.
	out["update"] = h.api.Updates.Available()
	WriteJSON(w, http.StatusOK, out)
}

// adminUser builds the admin view of one user.
func (h handlerCtx) adminUser(ctx context.Context, n *namer, u domain.User) (userDTO, error) {
	card, err := h.api.Users.Card(ctx, u.ID)
	if err != nil {
		return userDTO{}, err
	}
	return n.toAdminUser(u, card.Residencies, hasType(card.Channels, h.api.Messenger.Type())), nil
}

func hasType(chans []domain.Channel, typ string) bool {
	for _, c := range chans {
		if c.Type == typ {
			return true
		}
	}
	return false
}

func (h handlerCtx) listUsers(w http.ResponseWriter, r *http.Request) {
	v := validationFields{}
	q := r.URL.Query()
	// role keeps the holders of the role with that key, staff=true the holders of any role, resident=true|false the
	// residents or everyone else.
	viewer, _ := CurrentUser(r)
	// Without people.contacts the search matches no phone: a hit would tell whose number it is (spec §5.4).
	// With people.notes the search also matches the staff notes.
	f := domain.UserFilter{Query: q.Get("q"), NoContacts: !viewer.Can(domain.PermPeopleContacts), Notes: viewer.Can(domain.PermPeopleNotes),
		RoleKey: q.Get("role"), Resident: queryBool(r, "resident", v)}
	// People who are only guests have a list of their own (guest passes) and would drown the residents here.
	noGuests := false
	f.Guests = &noGuests
	switch q.Get("staff") {
	case "":
	case "true":
		f.HasRole = true
	default:
		v["staff"] = "invalid"
	}
	f.Limit, f.Offset = page(r)
	if raw := q.Get("houseId"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			f.HouseID = &id
		} else {
			v["houseId"] = "invalid"
		}
	}
	if raw := q.Get("status"); raw != "" {
		st := domain.UserStatus(raw)
		switch st {
		case domain.StatusPendingApproval, domain.StatusAwaitingActivation, domain.StatusActive, domain.StatusRejected, domain.StatusDisabled:
			f.Status = &st
		default:
			v["status"] = "invalid"
		}
	}
	// The accounts kept only for the history (data erased, or merged into another) are hidden from the list and its
	// search unless asked for: erased=include shows them too, erased=only them.
	switch q.Get("erased") {
	case "":
		no := false
		f.Erased = &no
	case "include":
	case "only":
		yes := true
		f.Erased = &yes
	default:
		v["erased"] = "invalid"
	}
	switch q.Get("sort") {
	case "", "name":
	case "newest":
		f.NewestFirst = true
	default:
		v["sort"] = "invalid"
	}
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	users, total, err := h.api.Users.List(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	hints, err := h.api.Users.ListHints(r.Context(), users)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]userDTO, 0, len(users))
	for _, u := range users {
		d, err := h.adminUser(r.Context(), n, u)
		if err != nil {
			h.fail(w, err)
			return
		}
		d.ListHint = hints[u.ID]
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

type channelDTO struct {
	ID         int64     `json:"id"`
	Type       string    `json:"type"`
	ExternalID string    `json:"externalId"` // the messenger's user id; "" without people.contacts
	Username   string    `json:"username"`
	LinkedAt   time.Time `json:"linkedAt"`
}

type auditDTO struct {
	ID          int64                `json:"id"`
	At          time.Time            `json:"at"`
	Action      string               `json:"action"`
	Target      string               `json:"target"`
	TargetName  string               `json:"targetName"`
	TargetNames domain.LocalizedText `json:"targetNames"`
	// TargetPath is the panel page of the target ("" when it has none or no longer exists).
	TargetPath string `json:"targetPath"`
	// TargetGone: the object was deleted; TargetName(s) is the name it had, if the log kept one.
	TargetGone  bool   `json:"targetGone"`
	ActorUserID *int64 `json:"actorUserId"`
	ActorName   string `json:"actorName"`
	// ActorService is the module that acted by itself, "" otherwise; ActorServiceNames is its name.
	ActorService      string               `json:"actorService"`
	ActorServiceNames domain.LocalizedText `json:"actorServiceNames,omitempty"`
	Details           map[string]any       `json:"details"`
	IP                string               `json:"ip"`
}

// auditPath is the panel page of an audit target, or "" when it has none. ref is AuditTarget.Ref.
func auditPath(target string, ref int64) string {
	switch target {
	case domain.SiteTarget:
		return "/admin/site"
	case domain.BackupTarget:
		return "/admin/backups"
	case domain.NotificationsTarget:
		return "/admin/notifications"
	case domain.PrivacyTarget:
		return "/admin/privacy"
	}
	kind, raw, ok := strings.Cut(target, ":")
	if !ok || raw == "" {
		return ""
	}
	switch kind {
	case "module":
		switch raw {
		case "feed", "penalties", "polls", "questionnaires", "projects", "vehicles", "pets", "pages":
			return "/admin/modules/" + raw
		case "requests":
			return "/admin/requests"
		case "property":
			return "/admin/property"
		case "signatures":
			return "/admin/signatures"
		case "meetings":
			return "/admin/meetings"
		case "documents":
			return "/admin/documents"
		}
		return "/admin/modules/installed/" + url.PathEscape(raw)
	case "community_document":
		return "/admin/documents"
	case "requests_rules":
		return "/admin/requests?tab=setup"
	case "request_process":
		return "/admin/requests/processes/" + url.PathEscape(raw)
	case "data":
		return "/admin/data/" + url.PathEscape(raw)
	case "language":
		return "/admin/languages"
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return ""
	}
	n := strconv.FormatInt(id, 10)
	r := strconv.FormatInt(ref, 10)
	switch kind {
	case "user":
		return "/admin/users/" + n
	case "guest_pass":
		return "/admin/guests"
	case "guest_pass_type":
		return "/admin/guests?tab=types"
	case "house":
		return "/admin/houses/" + n
	case "status":
		return "/admin/statuses"
	case "chat", "topic":
		return "/admin/chats"
	case "label":
		return "/admin/chats/labels"
	case "role":
		return "/admin/roles/" + n
	case "feed_post":
		return "/admin/modules/feed/posts/" + n
	case "penalty":
		return "/admin/modules/penalties/" + n
	case "poll":
		return "/admin/modules/polls/" + n
	case "questionnaire":
		return "/admin/modules/questionnaires/" + n
	case "project":
		return "/admin/modules/projects/" + n
	case "simple_page":
		return "/admin/modules/pages/" + n
	case "page":
		return "/admin/pages/" + n
	case "service":
		return "/admin/service-accounts"
	case "premise":
		return "/admin/premises/" + n
	case "ownership", "poa", "document":
		if ref > 0 {
			return "/admin/premises/" + r
		}
	case "owner":
		return "/admin/property/owners/" + n
	case "entrance":
		if ref > 0 {
			return "/admin/stock/" + r
		}
	case "field":
		return "/admin/property/fields"
	case "request":
		return "/admin/requests/" + n
	case "sign_document":
		return "/admin/signatures/" + n
	case "meeting":
		return "/admin/meetings/" + n
	case "proposal":
		return "/admin/proposals/" + n
	case "vehicle":
		if ref > 0 {
			return "/admin/users/" + r
		}
	case "pet":
		if ref > 0 {
			return "/admin/users/" + r
		}
	case "pet_call":
		return "/admin/modules/pets"
	case "vehicle_call":
		return "/admin/modules/vehicles"
	}
	return ""
}

// toAudit adds the names and panel pages of the people and objects the entries mention. A deleted object keeps the
// name the log kept for it, without a page; a name that cannot be resolved stays empty and the client shows the raw
// target.
func toAudit(ctx context.Context, n *namer, es []domain.AuditEntry) []auditDTO {
	var targets []string
	for _, e := range es {
		targets = append(targets, e.Target)
		if e.ActorService != "" {
			targets = append(targets, domain.ModuleTarget(e.ActorService))
		}
	}
	named, err := n.api.Users.AuditTargets(ctx, targets)
	if err != nil {
		named = nil // the log still lists the entries, with raw targets
	}
	out := make([]auditDTO, 0, len(es))
	for _, e := range es {
		d := auditDTO{ID: e.ID, At: e.At, Action: e.Action, Target: e.Target, ActorUserID: e.ActorUserID, ActorService: e.ActorService,
			Details: n.details(e.Details), IP: e.IP}
		if e.ActorUserID != nil {
			d.ActorName = n.userName(ctx, *e.ActorUserID)
		}
		if e.ActorService != "" {
			d.ActorServiceNames = named[domain.ModuleTarget(e.ActorService)].Names
		}
		kind, raw, _ := strings.Cut(e.Target, ":")
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && kind == "user" {
			d.TargetName = n.userName(ctx, id)
			if d.TargetName != "" {
				d.TargetPath = auditPath(e.Target, 0)
			}
		} else if t, ok := named[e.Target]; ok {
			names := t.Names
			if len(names) == 0 && t.Gone {
				names = e.TargetName
			}
			// An owner or an invitation named by a phone shows it masked without people.contacts.
			if len(names) > 0 {
				masked := make(domain.LocalizedText, len(names))
				for k, v := range names {
					masked[k] = domain.MaskIfPhone(n.viewer, v)
				}
				names = masked
			}
			// A plain name is a string (as people's), names by language a map.
			if plain, one := names[""]; one && len(names) == 1 {
				d.TargetName = plain
			} else if len(names) > 0 {
				d.TargetNames = names
			}
			d.TargetGone = t.Gone
			if !t.Gone {
				d.TargetPath = auditPath(e.Target, t.Ref)
			}
		} else {
			d.TargetPath = auditPath(e.Target, 0)
		}
		out = append(out, d)
	}
	return out
}

// writeCard answers with the user card of id.
func (h handlerCtx) writeCard(w http.ResponseWriter, r *http.Request, id int64, status int) {
	card, err := h.api.Users.Card(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	chans := make([]channelDTO, 0, len(card.Channels))
	for _, c := range card.Channels {
		_, username := n.contacts("", c.Username)
		chans = append(chans, channelDTO{c.ID, c.Type, n.externalID(c.ExternalID), username, c.LinkedAt})
	}
	grants := []mcpGrantDTO{}
	if h.api.MCPAuth != nil {
		gs, err := h.api.MCPAuth.Grants(r.Context(), id)
		if err != nil {
			h.fail(w, err)
			return
		}
		for _, g := range gs {
			grants = append(grants, mcpGrantDTO{g.ID, g.ClientName, g.CreatedAt, g.LastUsedAt, g.Scopes})
		}
	}
	WriteJSON(w, status, map[string]any{
		"user":        n.toAdminUser(card.User, card.Residencies, hasType(card.Channels, h.api.Messenger.Type())),
		"channels":    chans,
		"residencies": n.residencies(card.Residencies),
		"labelIds":    ids(card.LabelIDs),
		"audit":       toAudit(r.Context(), n, card.Audit),
		"mcpGrants":   grants,
	})
}

type mcpGrantDTO struct {
	ID         int64      `json:"id"`
	ClientName string     `json:"clientName"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	Scopes     []string   `json:"scopes"`
}

// userGrant reads the user and grant ids of the path and checks the grant is
// one of the user's connected agents.
func (h handlerCtx) userGrant(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return 0, 0, false
	}
	grantID, err := pathID(r, "grantId")
	if err != nil {
		h.fail(w, err)
		return 0, 0, false
	}
	gs, err := h.api.MCPAuth.Grants(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return 0, 0, false
	}
	if !slices.ContainsFunc(gs, func(g domain.MCPGrant) bool { return g.ID == grantID }) {
		h.fail(w, domain.ErrNotFound)
		return 0, 0, false
	}
	return id, grantID, true
}

// setGrantScopes narrows what one of the user's agents may do; widening needs
// a new consent (403).
func (h handlerCtx) setGrantScopes(w http.ResponseWriter, r *http.Request) {
	id, grantID, ok := h.userGrant(w, r)
	if !ok {
		return
	}
	var in struct {
		Scopes []string `json:"scopes"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.MCPAuth.SetScopes(r.Context(), grantID, in.Scopes, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

// revokeGrant disconnects one of the user's agents.
func (h handlerCtx) revokeGrant(w http.ResponseWriter, r *http.Request) {
	id, grantID, ok := h.userGrant(w, r)
	if !ok {
		return
	}
	if err := h.api.MCPAuth.Revoke(r.Context(), grantID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

// oldRoleFlags are the role switches the user forms used to have. They are refused: a resident is someone with a
// residency, and roles are given through the role endpoints.
type oldRoleFlags struct {
	Resident *bool `json:"isResident"`
	Admin    *bool `json:"isAdmin"`
	Operator *bool `json:"isOperator"`
}

// refuse answers a validation error (use_roles) for every old flag the body carries, and reports whether it did.
func (f oldRoleFlags) refuse(h handlerCtx, w http.ResponseWriter) bool {
	fields := map[string]string{}
	for name, v := range map[string]*bool{"isResident": f.Resident, "isAdmin": f.Admin, "isOperator": f.Operator} {
		if v != nil {
			fields[name] = "use_roles"
		}
	}
	if len(fields) == 0 {
		return false
	}
	h.fail(w, &domain.ValidationError{Fields: fields})
	return true
}

func (h handlerCtx) userCard(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

func (h handlerCtx) patchUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		FirstName *string `json:"firstName"`
		LastName  *string `json:"lastName"`
		Phone     *string `json:"phone"`
		Locale    *string `json:"locale"`
		IsMCP     *bool   `json:"isMcp"`
		oldRoleFlags
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if in.refuse(h, w) {
		return
	}
	p := domain.UserPatch{FirstName: in.FirstName, LastName: in.LastName, Phone: in.Phone, Locale: in.Locale, IsMCP: in.IsMCP}
	if _, err := h.api.Users.Update(r.Context(), id, p, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

func (h handlerCtx) userAction(fn func(context.Context, int64, domain.Actor) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		if err := fn(r.Context(), id, h.actor(r)); err != nil {
			h.fail(w, err)
			return
		}
		h.writeCard(w, r, id, http.StatusOK)
	}
}

// rejectUser turns an application down (#407). The body {"reason": "..."} is optional: the reason goes to the person
// in the bot.
func (h handlerCtx) rejectUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		dec := json.NewDecoder(io.LimitReader(r.Body, maxJSONBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
			h.fail(w, errBadRequest)
			return
		}
	}
	if err := h.api.Users.Reject(r.Context(), id, in.Reason, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

// moveOut marks a person as moved out (#394), ending their ownership records on ownershipEnd when given.
func (h handlerCtx) moveOut(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		OwnershipEnd string `json:"ownershipEnd"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Users.MoveOut(r.Context(), id, domain.MoveOutInput{OwnershipEnd: in.OwnershipEnd}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

// eraseRequests lists the people who asked to have their data erased (#394), oldest first.
func (h handlerCtx) eraseRequests(w http.ResponseWriter, r *http.Request) {
	us, err := h.api.Users.EraseRequests(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		ID          int64     `json:"id"`
		Name        string    `json:"name"`
		RequestedAt time.Time `json:"requestedAt"`
	}
	viewer, _ := CurrentUser(r)
	out := make([]item, 0, len(us))
	for _, u := range us {
		out = append(out, item{u.ID, domain.DisplayName(viewer, u), *u.EraseRequestedAt})
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) unlink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	chID, err := pathID(r, "channelId")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Users.UnlinkChannel(r.Context(), id, chID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

type residencyIn struct {
	PremiseID int64 `json:"premiseId"`
	StatusID  int64 `json:"statusId"`
}

func (h handlerCtx) addResidency(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in residencyIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Users.AddResidency(r.Context(), id, domain.Residency{PremiseID: in.PremiseID, StatusID: in.StatusID}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusCreated)
}

func (h handlerCtx) patchResidency(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in residencyIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	owner, err := h.api.Users.ResidencyOwner(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Users.UpdateResidency(r.Context(), domain.Residency{ID: id, PremiseID: in.PremiseID, StatusID: in.StatusID}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, owner, http.StatusOK)
}

// setApplicationStatus changes the status a pending applicant claimed for one premise and answers their card.
func (h handlerCtx) setApplicationStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		StatusID int64 `json:"statusId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	owner, err := h.api.Users.ResidencyOwner(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Users.SetApplicationStatus(r.Context(), id, in.StatusID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, owner, http.StatusOK)
}

func (h handlerCtx) deleteResidency(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	owner, err := h.api.Users.ResidencyOwner(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Users.RemoveResidency(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, owner, http.StatusOK)
}

func (h handlerCtx) listHouses(w http.ResponseWriter, r *http.Request) {
	hs, err := h.api.Catalog.Houses(r.Context(), r.URL.Query().Get("archived") == "true")
	if err != nil {
		h.fail(w, err)
		return
	}
	counts, err := h.api.Stock.Counts(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]houseDTO, 0, len(hs))
	for _, x := range hs {
		d, n := toHouse(x), 0
		for _, c := range counts[x.ID] {
			n += c
		}
		d.Premises = &n
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) createHouse(w http.ResponseWriter, r *http.Request) {
	var in houseDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	got, err := h.api.Catalog.CreateHouse(r.Context(), in.domain(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toHouse(got))
}

func (h handlerCtx) patchHouse(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in houseDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	in.ID = id
	got, err := h.api.Catalog.UpdateHouse(r.Context(), in.domain(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toHouse(got))
}

func (h handlerCtx) houseDetail(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	house, st, err := h.api.Catalog.HouseDetail(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	byStatus := map[string]int{}
	for k, v := range st.ByResidencyStatus {
		byStatus[strconv.FormatInt(k, 10)] = v
	}
	type typeCount struct {
		Total         int `json:"total"`
		WithResidents int `json:"withResidents"`
	}
	byType := map[domain.PremiseType]typeCount{}
	for t, c := range st.ByType {
		byType[t] = typeCount{c.Total, c.WithResidents}
	}
	type entranceCount struct {
		ID         int64     `json:"id"`
		Number     int       `json:"number"`
		Name       string    `json:"name"`
		Premises   int       `json:"premises"`
		Apartments typeCount `json:"apartments"`
	}
	byEntrance := make([]entranceCount, 0, len(st.ByEntrance))
	for _, x := range st.ByEntrance {
		byEntrance = append(byEntrance, entranceCount{x.Entrance.ID, x.Entrance.Number, x.Entrance.Name, x.Premises,
			typeCount{x.Apartments.Total, x.Apartments.WithResidents}})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"house": toHouse(house), "stats": map[string]any{
		"people": st.People, "byResidencyStatus": byStatus, "byUserStatus": st.ByUserStatus, "byType": byType,
		"byEntrance": byEntrance,
	}})
}

func (h handlerCtx) listStatuses(w http.ResponseWriter, r *http.Request) {
	ss, err := h.api.Catalog.Statuses(r.Context(), true)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]statusDTO, 0, len(ss))
	for _, x := range ss {
		out = append(out, toStatus(x))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) createStatus(w http.ResponseWriter, r *http.Request) {
	var in statusDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	auto := in.AutoLabel == nil || *in.AutoLabel
	got, err := h.api.Catalog.CreateStatus(r.Context(), domain.ResidencyStatus{Code: in.Code, Names: in.Names, SortOrder: in.SortOrder,
		Archived: in.Archived, AutoLabel: auto}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toStatus(got))
}

func (h handlerCtx) patchStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in statusDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	cur, err := h.api.Catalog.Status(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	auto := cur.AutoLabel
	if in.AutoLabel != nil {
		auto = *in.AutoLabel
	}
	got, err := h.api.Catalog.UpdateStatus(r.Context(), domain.ResidencyStatus{ID: id, Code: in.Code, Names: in.Names, SortOrder: in.SortOrder,
		Archived: in.Archived, AutoLabel: auto}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toStatus(got))
}

func (h handlerCtx) writeSite(w http.ResponseWriter, r *http.Request, st domain.SiteSettings) {
	body, err := h.siteBody(r.Context(), st)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, body)
}

// siteBody is the answer of GET /api/v1/site for settings st; the web app's
// index.html carries it too (see spaSite), so the first paint already knows
// whether a site page replaces the built-in home.
func (h handlerCtx) siteBody(ctx context.Context, st domain.SiteSettings) (map[string]any, error) {
	pageURL, pages, titles, manifest, err := h.pageURL(ctx)
	if err != nil {
		return nil, err
	}
	icon, err := h.api.Catalog.SiteIcon(ctx)
	if err != nil {
		return nil, err
	}
	menu, err := h.api.Catalog.SiteMenu(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, l := range h.api.Catalog.AvailableLocales() {
		names[l] = domain.LanguageName(l)
	}
	if h.api.Languages != nil {
		list, err := h.api.Languages.Languages(ctx)
		if err != nil {
			return nil, err
		}
		for _, l := range list {
			names[l.Code] = l.Name
		}
	}
	return map[string]any{"communityName": st.CommunityName, "welcomeText": st.WelcomeText,
		"defaultLocale": st.DefaultLocale, "languages": st.Languages, "availableLanguages": h.api.Catalog.AvailableLocales(),
		"languageNames": names,
		"registerUrl":   h.api.Cfg.PublicURL.String() + "/register", "botUrl": h.api.Messenger.BotURL(), "pageUrl": pageURL, "pages": pages,
		"pageTitles":     titles,
		"pageLayout":     manifest.PageLayout(),
		"pageLoading":    manifest.Loading,
		"publicUrlLocal": h.api.Cfg.PublicURLLocal(),
		"homeItems":      toHomeItems(st.HomeItems),
		"iconUrl":        siteIconURL(icon, 192),
		"mobileMenu":     toMobileMenu(menu),
		"build":          map[string]string{"version": buildinfo.Display(), "commit": buildinfo.FullCommit(), "url": buildinfo.Link(), "repoUrl": buildinfo.RepoURL}}, nil
}

type homeItemDTO struct {
	Key   string               `json:"key"`
	Title domain.LocalizedText `json:"title"`
}

func toHomeItems(in []domain.HomeItem) []homeItemDTO {
	out := make([]homeItemDTO, 0, len(in))
	for _, it := range in {
		title := it.Title
		if title == nil {
			title = domain.LocalizedText{}
		}
		out = append(out, homeItemDTO{it.Key, title})
	}
	return out
}

type mobileMenuDTO struct {
	Center string   `json:"center"`
	Order  []string `json:"order"`
}

func toMobileMenu(m domain.MobileMenu) mobileMenuDTO {
	d := mobileMenuDTO{Center: m.Center, Order: m.Order}
	if d.Center == "" {
		d.Center = domain.MenuItemCabinet
	}
	if d.Order == nil {
		d.Order = []string{}
	}
	return d
}

// saveSiteMenu replaces the phone bottom bar's layout and answers like GET /api/v1/admin/site.
func (h handlerCtx) saveSiteMenu(w http.ResponseWriter, r *http.Request) {
	var in mobileMenuDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	if _, err := h.api.Catalog.SaveSiteMenu(r.Context(), domain.MobileMenu(in), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.adminSite(w, r)
}

func (h handlerCtx) adminSite(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Catalog.Site(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSite(w, r, st)
}

func (h handlerCtx) saveSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CommunityName domain.LocalizedText `json:"communityName"`
		WelcomeText   domain.LocalizedText `json:"welcomeText"`
		DefaultLocale string               `json:"defaultLocale"`
		Languages     *[]string            `json:"languages"`
		HomeItems     []homeItemDTO        `json:"homeItems"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	items := make([]domain.HomeItem, 0, len(in.HomeItems))
	for _, it := range in.HomeItems {
		items = append(items, domain.HomeItem(it))
	}
	var langs []string // nil keeps the languages as they are
	if in.Languages != nil {
		langs = append([]string{}, *in.Languages...)
	}
	st, err := h.api.Catalog.SaveSite(r.Context(), domain.SiteSettings{CommunityName: in.CommunityName, WelcomeText: in.WelcomeText,
		DefaultLocale: in.DefaultLocale, Languages: langs, HomeItems: items}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSite(w, r, st)
}

func (h handlerCtx) writeSiteSettings(w http.ResponseWriter, st domain.SiteSettingsState) {
	fields := st.Schema.Fields
	if fields == nil {
		fields = []domain.ModuleSettingField{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"published": st.Published, "fields": fields, "values": st.Values})
}

// siteSettings returns the published site's own settings (its homelander.json) and their values.
func (h handlerCtx) siteSettings(w http.ResponseWriter, r *http.Request) {
	if h.api.SiteSettings == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	st, err := h.api.SiteSettings.Get(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSiteSettings(w, st)
}

// saveSiteSettings replaces the values of the site's own settings: a field left out gets its default.
func (h handlerCtx) saveSiteSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Values json.RawMessage `json:"values"`
	}
	if err := decode(r, &in); err != nil || len(in.Values) == 0 || h.api.SiteSettings == nil {
		h.fail(w, errBadRequest)
		return
	}
	st, err := h.api.SiteSettings.Save(r.Context(), in.Values, true, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSiteSettings(w, st)
}

// readUpload reads the multipart file field, capped at maxUpload; problems are
// reported on that field and ok is false.
func (h handlerCtx) readUpload(w http.ResponseWriter, r *http.Request, field string) ([]byte, bool) {
	data, _, ok := h.readUploadLimit(w, r, field, maxUpload)
	return data, ok
}

// readUploadLimit reads the multipart file field of at most limit bytes and its file name; a bigger one is
// reported as {field: "size"}.
func (h handlerCtx) readUploadLimit(w http.ResponseWriter, r *http.Request, field string, limit int64) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	if err := r.ParseMultipartForm(min(limit, maxUpload)); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{field: "size"}})
			return nil, "", false
		}
		h.fail(w, errBadRequest)
		return nil, "", false
	}
	f, hdr, err := r.FormFile(field)
	if err != nil {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{field: "required"}})
		return nil, "", false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		h.fail(w, errBadRequest)
		return nil, "", false
	}
	if int64(len(data)) > limit {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{field: "size"}})
		return nil, "", false
	}
	return data, hdr.Filename, true
}

func (h handlerCtx) audit(w http.ResponseWriter, r *http.Request) {
	f := domain.AuditFilter{}
	f.Limit, f.Offset = page(r)
	if raw := r.URL.Query().Get("userId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"userId": "invalid"}})
			return
		}
		f.TargetUserID = &id
	}
	entries, total, err := h.api.Users.AuditLog(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": toAudit(r.Context(), n, entries), "total": total})
}
