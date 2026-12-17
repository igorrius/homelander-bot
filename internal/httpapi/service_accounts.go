package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// HooksPath starts the module webhooks outside systems call with a service
// account's token: POST /api/v1/hooks/<module>/<hook>. They carry no
// session, so the CSRF header is not asked for.
const HooksPath = "/api/v1/hooks/"

// Webhook guards: a body of at most 64 KiB; per service account 60 calls a
// minute; per address 120 tries a minute, wrong tokens included.
const (
	hookMaxBody    = domain.ModuleHookMaxBody
	hookPerAccount = domain.ModuleHookPerMinute
	hookPerIP      = 120
)

// registerServiceAccounts adds the panel's routes for service accounts.
func registerServiceAccounts(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Runtime == nil || h.api.ServiceAccounts == nil {
		return
	}
	routes["GET /api/v1/admin/service-accounts"] = adminRoute{domain.PermIntegrationsManage, h.listServiceAccounts}
	routes["POST /api/v1/admin/service-accounts"] = adminRoute{domain.PermIntegrationsManage, h.createServiceAccount}
	routes["PUT /api/v1/admin/service-accounts/{id}"] = adminRoute{domain.PermIntegrationsManage, h.updateServiceAccount}
	routes["DELETE /api/v1/admin/service-accounts/{id}"] = adminRoute{domain.PermIntegrationsManage, h.revokeServiceAccount}
	routes["POST /api/v1/admin/service-accounts/{id}/token"] = adminRoute{domain.PermIntegrationsManage, h.rotateServiceAccount}
}

// registerHooks adds the module webhooks.
func registerHooks(h handlerCtx) {
	if h.api.Runtime == nil || h.api.ServiceAccounts == nil {
		return
	}
	h.s.API().HandleFunc("POST "+HooksPath+"{module}/{hook}", h.callHook)
	h.s.API().HandleFunc("GET "+HooksOpenAPIPath, h.hooksOpenAPI)
}

type serviceAccountDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Note        string     `json:"note"`
	Scopes      []string   `json:"scopes"`
	TokenPrefix string     `json:"tokenPrefix"`
	CreatedBy   *userRef   `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	RevokedAt   *time.Time `json:"revokedAt"`
	// Active is whether the token works now: not revoked, not expired.
	Active bool `json:"active"`
}

type serviceHookDTO struct {
	Module     string              `json:"module"`
	ModuleName map[string]string   `json:"moduleName"`
	Hook       string              `json:"hook"`
	Scope      string              `json:"scope"`
	Schema     domain.ModuleSchema `json:"schema"`
	// Description (by language) and Example tell the integrator what to send.
	Description map[string]string `json:"description,omitempty"`
	Example     json.RawMessage   `json:"example,omitempty"`
}

func (n *namer) toServiceAccount(r *http.Request, a domain.ServiceAccount, now time.Time) serviceAccountDTO {
	return serviceAccountDTO{ID: a.ID, Name: a.Name, Note: a.Note, Scopes: a.Scopes, TokenPrefix: a.TokenPrefix,
		CreatedBy: n.ref(r.Context(), a.CreatedBy), CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt, LastUsedAt: a.LastUsedAt,
		RevokedAt: a.RevokedAt, Active: a.Active(now)}
}

func (h handlerCtx) listServiceAccounts(w http.ResponseWriter, r *http.Request) {
	accs, err := h.api.ServiceAccounts.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	opts, err := h.api.ServiceAccounts.Options(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]serviceAccountDTO, 0, len(accs))
	for _, a := range accs {
		out = append(out, n.toServiceAccount(r, a, h.api.ServiceAccounts.Now()))
	}
	hs := make([]serviceHookDTO, 0, len(opts.Hooks))
	for _, k := range opts.Hooks {
		if k.Schema == nil {
			k.Schema = domain.ModuleSchema{}
		}
		hs = append(hs, serviceHookDTO{Module: k.Module, ModuleName: k.ModuleName, Hook: k.Hook, Scope: k.Scope, Schema: k.Schema,
			Description: k.Description, Example: k.Example})
	}
	keys := make([]map[string]any, 0, len(opts.Keys))
	for _, k := range opts.Keys {
		keys = append(keys, map[string]any{"key": k.Key, "visibility": k.Visibility, "scope": k.Scope})
	}
	topics := make([]map[string]any, 0, len(opts.Topics))
	for _, t := range opts.Topics {
		topics = append(topics, map[string]any{"topic": t.Topic, "module": t.Module, "moduleName": t.ModuleName, "scope": t.Scope})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"accounts": out, "hooks": hs, "keys": keys, "topics": topics, "hooksPath": HooksPath,
		"openapiPath": HooksOpenAPIPath, "extPath": ExtPath})
}

type serviceAccountIn struct {
	Name      string     `json:"name"`
	Note      string     `json:"note"`
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

func (in serviceAccountIn) domain() domain.ServiceAccountInput {
	return domain.ServiceAccountInput{Name: in.Name, Note: in.Note, Scopes: in.Scopes, ExpiresAt: in.ExpiresAt}
}

func (h handlerCtx) writeServiceAccount(w http.ResponseWriter, r *http.Request, status int, a domain.ServiceAccount, extra map[string]any) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	body := map[string]any{"account": n.toServiceAccount(r, a, h.api.ServiceAccounts.Now())}
	for k, v := range extra {
		body[k] = v
	}
	WriteJSON(w, status, body)
}

func (h handlerCtx) createServiceAccount(w http.ResponseWriter, r *http.Request) {
	var in serviceAccountIn
	if err := decode(r, &in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	a, token, err := h.api.ServiceAccounts.Create(r.Context(), in.domain(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeServiceAccount(w, r, http.StatusCreated, a, map[string]any{"token": token})
}

func (h handlerCtx) updateServiceAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	var in serviceAccountIn
	if err := decode(r, &in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	a, err := h.api.ServiceAccounts.Update(r.Context(), id, in.domain(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeServiceAccount(w, r, http.StatusOK, a, nil)
}

// rotateServiceAccount gives the account a new token, shown once; the old one stops at once.
func (h handlerCtx) rotateServiceAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	a, token, err := h.api.ServiceAccounts.Rotate(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeServiceAccount(w, r, http.StatusOK, a, map[string]any{"token": token})
}

func (h handlerCtx) revokeServiceAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	if err := h.api.ServiceAccounts.Revoke(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	WriteError(w, http.StatusTooManyRequests, "rate_limited")
}

// callHook takes a call of a module webhook: the token's service account
// needs the hook's scope; the body is checked against the webhook's schema
// and queued for the module, answered 202.
func (h handlerCtx) callHook(w http.ResponseWriter, r *http.Request) {
	lim := h.api.Limits
	if lim != nil && !lim.Allow("hook-ip:"+ClientIP(r, h.api.Cfg.TrustProxy), hookPerIP, time.Minute) {
		tooMany(w)
		return
	}
	acc, ok := h.bearer(w, r)
	if !ok {
		return
	}
	if lim != nil && !lim.Allow("hook:"+strconv.FormatInt(acc.ID, 10), hookPerAccount, time.Minute) {
		tooMany(w)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, hookMaxBody+1))
	if err != nil {
		h.fail(w, errBadRequest)
		return
	}
	if len(body) > hookMaxBody {
		WriteError(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	if !json.Valid(body) {
		h.fail(w, errBadRequest)
		return
	}
	if err := h.api.Runtime.Webhook(r.Context(), acc, r.PathValue("module"), r.PathValue("hook"), body); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"accepted": true})
}
