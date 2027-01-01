package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/telemetry"
	"github.com/igorrius/homelander-bot/internal/updatecheck"
)

// API bundles what the JSON handlers need.
type API struct {
	Users *domain.UserService
	// Roles gives roles to people and takes them away; nil serves no role routes.
	Roles   *domain.RoleService
	Catalog *domain.CatalogService
	Data    *domain.DataService
	Pages   *domain.PageService
	// SiteSettings keeps the site's own settings (nil: none).
	SiteSettings *domain.SiteSettingsService
	Auth         *domain.AuthService
	Chats        *domain.ChatService
	Labels       *domain.LabelService
	Notifier     *domain.Notifier
	Modules      *domain.ModuleService
	Feed         *domain.FeedService
	SimplePages  *domain.SimplePageService
	Penalties    *domain.PenaltyService
	Polls        *domain.PollService
	// Questionnaires are the questionnaires module; nil serves none of it.
	Questionnaires *domain.QuestionnaireService
	Stock          *domain.StockService
	Property       *domain.PropertyService
	// Fields are the custom fields admins define (#382); nil serves none of them.
	Fields   *domain.FieldService
	Projects *domain.ProjectService
	// Vehicles are residents' cars; nil serves none of it.
	Vehicles *domain.VehicleService
	// Pets are residents' animals; nil serves none of it.
	Pets *domain.PetService
	// Documents are the community's documents; nil serves none of it.
	Documents *domain.DocumentLibrary
	// Doors are the doorbell module; nil serves none of it.
	Doors *domain.DoorService
	// Requests is the requests module (epic #445); nil: its routes are left out.
	Requests *domain.RequestService
	// Signatures is the documents for signature module (#464); nil: off.
	Signatures *domain.SignatureService
	// Meetings is the general meetings module (#109); nil: off.
	Meetings *domain.MeetingService
	// CommunityReports builds the register and coverage reports.
	CommunityReports *domain.CommunityReportService
	// Life builds the admin Overview's "Community life" cards; nil serves none of it.
	Life *domain.CommunityLifeService
	// ReportCards posts report cards to chats; nil answers try_later.
	ReportCards *domain.ReportCards
	// Invites posts the invitation to join to chats; nil answers try_later.
	Invites *domain.InviteService
	// Invitations are the invitations of people who aren't residents (roles and access, spec §6); nil serves none.
	Invitations *domain.InvitationService
	// Guests are the guest passes (#412); nil serves none.
	Guests *domain.GuestPassService
	// MiniApp checks the launch data of the registration form opened as a
	// Telegram Mini App and names the account that opened it; nil refuses it.
	MiniApp func(initData string) (domain.MessengerAccount, error)
	// JoinGuard settles the join request query of a form opened from a join request (Guard Mode, #334) once the
	// person applied; nil: no guard.
	JoinGuard interface {
		Applied(ctx context.Context, queryID string)
	}
	// Privacy holds the personal data rules and consents; nil serves none of it.
	Privacy *domain.PrivacyService
	Backups *domain.BackupService
	// Reports draws reports; one per server.
	Reports ReportRenderer
	MCPAuth *domain.McpAuthService
	// Languages are the language packs; nil serves none of them.
	Languages *domain.LanguageService
	// Proposals are the changes agents asked for; nil serves none of it.
	Proposals *domain.ProposalService
	// Runtime runs the modules agents build; nil serves none of their pages.
	Runtime *domain.ModuleRuntime
	// ModuleBot shows module pages in the bot; page forms opened there as a Mini App report back through it.
	ModuleBot *domain.ModuleActionsBot
	// ServiceAccounts are the outside systems that call module webhooks; nil
	// (or no Runtime) serves no webhooks.
	ServiceAccounts *domain.ServiceAccountService
	// Events feeds /api/v1/ext/events; nil serves no stream.
	Events *domain.EventHub
	// Health serves a module's metrics; nil serves none.
	Health    telemetry.Summarizer
	Limits    *ratelimit.Limiter // nil disables the OAuth endpoint limits
	Messenger domain.Messenger
	// Updates tells admins about a newer release; nil when this build never checks.
	Updates *updatecheck.Checker
	// Dashboard is the metrics dashboard (PromTop) served to admins at
	// /api/v1/admin/metrics/; nil serves none.
	Dashboard http.Handler
	Cfg       config.Config
}

type handlerCtx struct {
	s   *Server
	api API
}

func (h handlerCtx) actor(r *http.Request) domain.Actor {
	a := domain.Actor{IP: ClientIP(r, h.api.Cfg.TrustProxy)}
	if u, ok := CurrentUser(r); ok {
		a.UserID = &u.ID
	}
	return a
}

func (h handlerCtx) fail(w http.ResponseWriter, err error) { writeDomainError(w, h.s.deps.Log, err) }

// RegisterPublic adds the routes that need no session or only a signed-in user.
func RegisterPublic(s *Server, api API) {
	h := handlerCtx{s, api}
	m := s.API()
	m.HandleFunc("GET /api/v1/site", h.site)
	m.HandleFunc("GET /api/v1/i18n/{code}", h.languageTexts)
	registerHooks(h)
	registerExt(h)
	m.HandleFunc("GET /api/v1/register/options", h.registerOptions)
	m.HandleFunc("POST /api/v1/register", h.register)
	m.HandleFunc("GET /api/v1/register/premises", h.registerPremises)
	m.HandleFunc("POST /api/v1/register/prefill", h.prefill)
	m.HandleFunc("POST /api/v1/auth/code", h.authCode)
	m.HandleFunc("POST /api/v1/auth/verify", h.authVerify)
	m.HandleFunc("POST /api/v1/auth/logout", h.logout)
	m.Handle("GET /api/v1/me", RequireUser(http.HandlerFunc(h.me)))
	m.Handle("GET /api/v1/me/data", RequireUser(http.HandlerFunc(h.myData)))
	m.HandleFunc("GET /api/v1/assets/{id}", h.asset)
	m.HandleFunc("GET /api/v1/public/data", h.publicData)
	m.HandleFunc("GET /api/v1/public/data/{key}", h.publicDataOne)
	registerSimplePagesPublic(h)
	registerDocumentsPublic(h)
	registerPrivacyPublic(h)
	registerSiteIcon(h)
	s.spaHead = h.spaSite
}

func (h handlerCtx) site(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Catalog.Site(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeSite(w, r, st)
}

func (h handlerCtx) registerOptions(w http.ResponseWriter, r *http.Request) {
	houses, err := h.api.Catalog.Houses(r.Context(), false)
	if err != nil {
		h.fail(w, err)
		return
	}
	statuses, err := h.api.Catalog.Statuses(r.Context(), false)
	if err != nil {
		h.fail(w, err)
		return
	}
	top, err := h.api.Stock.TopFloors(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	// The built-in page's quarter draws every house as tall as the highest
	// floor of its premises (none: a default height).
	type houseOpt struct {
		ID     int64            `json:"id"`
		Name   string           `json:"name"`
		Kind   domain.HouseKind `json:"kind"`
		Floors *int             `json:"floors"`
	}
	ho := make([]houseOpt, 0, len(houses))
	for _, x := range houses {
		var floors *int
		if f, ok := top[x.ID]; ok && f > 0 {
			floors = &f
		}
		ho = append(ho, houseOpt{x.ID, x.Name, x.Kind, floors})
	}
	so := make([]statusDTO, 0, len(statuses))
	for _, x := range statuses {
		so = append(so, toStatus(x))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"houses": ho, "statuses": so})
}

func (h handlerCtx) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone     string `json:"phone"`
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		// Premises are the premises the person applies for, each with its status;
		// without them the single premiseId and statusId are used.
		Premises []struct {
			PremiseID int64 `json:"premiseId"`
			StatusID  int64 `json:"statusId"`
		} `json:"premises"`
		PremiseID int64 `json:"premiseId"`
		StatusID  int64 `json:"statusId"`
		Consent   bool  `json:"consent"`
		// The consent text the form showed; 0 means the current one.
		ConsentDocumentID int64  `json:"consentDocumentId"`
		AgeConfirmed      bool   `json:"ageConfirmed"`
		Locale            string `json:"locale"`
		Token             string `json:"token"`
		// InitData: the form runs as a Telegram Mini App; it stands in for Token.
		InitData string `json:"initData"`
		// Note: the optional "additional information" for the admins (#407).
		Note string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	var acct *domain.MessengerAccount
	if in.Token == "" && in.InitData != "" {
		a, err := h.miniAppAccount(in.InitData)
		if err != nil {
			h.fail(w, err)
			return
		}
		acct = &a
	}
	premises := make([]domain.ApplicationPremise, 0, len(in.Premises))
	for _, p := range in.Premises {
		premises = append(premises, domain.ApplicationPremise{PremiseID: p.PremiseID, StatusID: p.StatusID})
	}
	err := h.api.Users.Apply(r.Context(), domain.Application{Phone: in.Phone, FirstName: in.FirstName, LastName: in.LastName,
		Premises: premises, PremiseID: in.PremiseID, StatusID: in.StatusID, Consent: in.Consent,
		ConsentDocumentID: in.ConsentDocumentID, AgeConfirmed: in.AgeConfirmed, Locale: in.Locale, Token: in.Token, Account: acct, Note: in.Note}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	if acct != nil && h.api.JoinGuard != nil {
		// The launch data checked out above; a form opened from a join request names its query.
		if v, err := url.ParseQuery(in.InitData); err == nil && v.Get("chat_join_request_query_id") != "" {
			h.api.JoinGuard.Applied(r.Context(), v.Get("chat_join_request_query_id"))
		}
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{"status": "received"})
}

// The registration page's premise search: per address, like the other public endpoints.
const (
	premiseSearchLimit  = 60
	premiseSearchWindow = time.Minute
)

// registerPremises finds premises a person can register in by the start of
// their number: at most 20, with house, number and type only, never who lives there.
func (h handlerCtx) registerPremises(w http.ResponseWriter, r *http.Request) {
	if h.api.Limits != nil && !h.api.Limits.Allow("premises:"+ClientIP(r, h.api.Cfg.TrustProxy), premiseSearchLimit, premiseSearchWindow) {
		h.fail(w, domain.ErrRateLimited)
		return
	}
	hits, err := h.api.Stock.Search(r.Context(), r.URL.Query().Get("q"), domain.RegistrationTypes, 20)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": premiseHits(hits)})
}

// miniAppAccount names the Telegram account whose Mini App sent initData;
// launch data that does not check out reads as an invalid registration link.
func (h handlerCtx) miniAppAccount(initData string) (domain.MessengerAccount, error) {
	if h.api.MiniApp == nil {
		return domain.MessengerAccount{}, domain.ErrTokenInvalid
	}
	a, err := h.api.MiniApp(initData)
	if err != nil {
		return domain.MessengerAccount{}, domain.ErrTokenInvalid
	}
	return a, nil
}

// prefill returns the phone a registration link from the bot proved: by the
// link's token, or, in a Telegram Mini App, by the account that opened it.
func (h handlerCtx) prefill(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		InitData string `json:"initData"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	var phone string
	var err error
	if in.Token == "" && in.InitData != "" {
		var acct domain.MessengerAccount
		if acct, err = h.miniAppAccount(in.InitData); err == nil {
			if h.api.Chats != nil {
				h.api.Chats.JoinFormOpened(r.Context(), acct.Type, acct.ExternalID) // the admins' list of join requests
			}
			phone, err = h.api.Users.PrefillForAccount(r.Context(), acct)
		}
	} else {
		phone, err = h.api.Users.PrefillRegistration(r.Context(), in.Token)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"phone": phone})
}

func (h handlerCtx) authCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone string `json:"phone"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Auth.RequestCode(r.Context(), in.Phone, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{"status": "sent_if_allowed"})
}

func (h handlerCtx) authVerify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, token, err := h.api.Auth.VerifyCode(r.Context(), in.Phone, in.Code, r.UserAgent(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	SetSessionCookie(w, token, h.api.Cfg.SessionMaxTTL)
	me, err := h.meDTO(r, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": me})
}

func (h handlerCtx) logout(w http.ResponseWriter, r *http.Request) {
	if tok := sessionToken(r); tok != "" {
		if err := h.api.Auth.Logout(r.Context(), tok, h.actor(r)); err != nil {
			h.fail(w, err)
			return
		}
	}
	ClearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// meView is the signed-in person as /me shows them: the public view of the user and the permissions the panel and
// the cabinet build their menus from (roles and access, spec §7).
type meView struct {
	userDTO
	// Permissions is the effective set of the person's roles, staff included when they hold any; ["*"] for an
	// Administrator.
	Permissions []string `json:"permissions"`
}

func (h handlerCtx) meDTO(r *http.Request, u domain.User) (meView, error) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		return meView{}, err
	}
	card, err := h.api.Users.Card(r.Context(), u.ID)
	if err != nil {
		return meView{}, err
	}
	return meView{n.toUser(card.User, card.Residencies), mePermissions(card.User)}, nil
}

// mePermissions lists what u may do, sorted: nothing for an inactive person, "*" alone for an Administrator.
func mePermissions(u domain.User) []string {
	out := []string{}
	switch {
	case u.Status != domain.StatusActive:
		return out
	case u.IsAdministrator():
		return []string{string(domain.PermAll)}
	}
	for p := range u.Perms {
		out = append(out, string(p))
	}
	// The module permissions the Residents role gives a resident (the site's viewer gets them too).
	for p := range u.ResidentPerms {
		if !u.Perms.Has(p) && u.Can(p) {
			out = append(out, string(p))
		}
	}
	if u.HasRole() {
		out = append(out, string(domain.PermStaff))
	}
	slices.Sort(out)
	return out
}

func (h handlerCtx) me(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	me, err := h.meDTO(r, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, me)
}

func (h handlerCtx) asset(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	public, blocked, err := h.api.Data.AssetAccess(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if public {
		// Short: an item made non-public must stop being served by caches soon.
		h.serveAsset(w, r, id, "public, max-age=60")
		return
	}
	// A signed URL from /me/data: a residents-level image for a page's frame,
	// which sends no cookie. Not for an image only a module that is off uses.
	q := r.URL.Query()
	if !blocked && h.api.Data.ValidAssetSig(id, q.Get("exp"), q.Get("sig")) {
		h.serveAsset(w, r, id, "private, max-age=600")
		return
	}
	WriteError(w, http.StatusNotFound, "not_found")
}

// serveAsset writes a stored file with headers that keep it from running as a page.
func (h handlerCtx) serveAsset(w http.ResponseWriter, r *http.Request, id int64, cache string) {
	a, err := h.api.Catalog.Asset(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.serveAssetData(w, a, cache)
}

// serveAssetData writes an asset already read.
func (h handlerCtx) serveAssetData(w http.ResponseWriter, a domain.Asset, cache string) {
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(a.Data)
}
