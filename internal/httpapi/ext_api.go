package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// ExtPath starts the external read API: a resident's personal token or a
// service account reads data items and follows module topics. Like the
// webhooks it reads no session.
const ExtPath = "/api/v1/ext/"

// External API guards: per token 60 reads a minute and 3 open event streams;
// a ping every 25 s keeps a stream open through proxies.
const (
	extPerToken  = 60
	extStreams   = 3
	extMaxTopics = 20
)

// extPing is how often a stream is pinged; each ping checks the token again, so a token revoked or expired, or
// whose resident lost access, ends its open streams within this time. A variable for the tests.
var extPing = 25 * time.Second

// registerExt adds the external read API and the cabinet's personal tokens.
func registerExt(h handlerCtx) {
	if h.api.ServiceAccounts == nil || h.api.ServiceAccounts.Data == nil {
		return
	}
	m := h.s.API()
	m.HandleFunc("GET "+ExtPath+"data", h.extData)
	m.HandleFunc("GET "+ExtPath+"data/{key}", h.extDataOne)
	if h.api.Events != nil {
		m.HandleFunc("GET "+ExtPath+"events", h.extEvents)
	}
	m.Handle("GET /api/v1/me/tokens", RequireUser(http.HandlerFunc(h.myTokens)))
	m.Handle("POST /api/v1/me/tokens", RequireUser(http.HandlerFunc(h.createMyToken)))
	m.Handle("DELETE /api/v1/me/tokens/{id}", RequireUser(http.HandlerFunc(h.revokeMyToken)))
}

// bearer returns the active token of the request, or answers 401.
func (h handlerCtx) bearer(w http.ResponseWriter, r *http.Request) (domain.ServiceAccount, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(token) == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="homelander"`)
		WriteError(w, http.StatusUnauthorized, "unauthorized")
		return domain.ServiceAccount{}, false
	}
	acc, err := h.api.ServiceAccounts.Authenticate(r.Context(), strings.TrimSpace(token))
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="homelander", error="invalid_token"`)
		}
		h.fail(w, err)
		return domain.ServiceAccount{}, false
	}
	return acc, true
}

// extToken checks the address limit, the token and its own limit.
func (h handlerCtx) extToken(w http.ResponseWriter, r *http.Request) (domain.ServiceAccount, bool) {
	lim := h.api.Limits
	if lim != nil && !lim.Allow("ext-ip:"+ClientIP(r, h.api.Cfg.TrustProxy), hookPerIP, time.Minute) {
		tooMany(w)
		return domain.ServiceAccount{}, false
	}
	acc, ok := h.bearer(w, r)
	if !ok {
		return acc, false
	}
	if lim != nil && !lim.Allow("ext:"+strconv.FormatInt(acc.ID, 10), extPerToken, time.Minute) {
		tooMany(w)
		return acc, false
	}
	return acc, true
}

// extItem is publicItem with residents images as signed URLs.
func (h handlerCtx) extItem(v domain.DataView) any {
	image := publicAssetURL
	if v.Item.Visibility != domain.VisPublic {
		image = h.api.Data.SignedAssetURL
	}
	return publicItem(v, image)
}

func (h handlerCtx) extData(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.extToken(w, r)
	if !ok {
		return
	}
	list, err := h.api.ServiceAccounts.ExtData(r.Context(), acc)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make(map[string]any, len(list))
	for _, v := range list {
		out[v.Item.Key] = h.extItem(v)
	}
	writeTagged(w, r, out, "private, no-cache")
}

func (h handlerCtx) extDataOne(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.extToken(w, r)
	if !ok {
		return
	}
	v, err := h.api.ServiceAccounts.ExtDataOne(r.Context(), acc, r.PathValue("key"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeTagged(w, r, h.extItem(v), "private, no-cache")
}

// extEvents streams the events of residents topics as Server-Sent Events:
// "event: <topic>", "data: {topic, module, payload, at}". ?topics=a,b
// narrows them; without it every topic the token may follow.
func (h handlerCtx) extEvents(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.extToken(w, r)
	if !ok {
		return
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	var asked []string
	for _, t := range strings.Split(r.URL.Query().Get("topics"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			asked = append(asked, t)
		}
	}
	if len(asked) > extMaxTopics {
		h.fail(w, errBadRequest)
		return
	}
	topics, err := h.api.ServiceAccounts.ExtTopics(r.Context(), acc, asked)
	if err != nil {
		h.fail(w, err)
		return
	}
	events, stop, ok := h.api.Events.Subscribe(acc.ID, topics, extStreams)
	if !ok {
		tooMany(w)
		return
	}
	defer stop()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // a stream outlives the server's write timeout
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	topicsJSON, _ := json.Marshal(topics)
	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"topics\":%s}\n\n", topicsJSON)
	_ = rc.Flush()
	ping := time.NewTicker(extPing)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := h.api.ServiceAccounts.Authenticate(r.Context(), token); err != nil {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case e := <-events:
			data, err := json.Marshal(e)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Topic, data); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

type personalTokenDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	RevokedAt   *time.Time `json:"revokedAt"`
	Active      bool       `json:"active"`
}

func (h handlerCtx) myTokens(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	list, err := h.api.ServiceAccounts.PersonalTokens(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	now := h.api.ServiceAccounts.Now()
	out := make([]personalTokenDTO, 0, len(list))
	for _, a := range list {
		out = append(out, personalTokenDTO{ID: a.ID, Name: a.Name, TokenPrefix: a.TokenPrefix, CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt,
			LastUsedAt: a.LastUsedAt, RevokedAt: a.RevokedAt, Active: a.Active(now)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "canCreate": domain.CanReadResidents(u), "extPath": ExtPath})
}

func (h handlerCtx) createMyToken(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in struct {
		Name      string     `json:"name"`
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	a, token, err := h.api.ServiceAccounts.CreatePersonal(r.Context(), u, in.Name, in.ExpiresAt, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"token": token, "item": personalTokenDTO{ID: a.ID, Name: a.Name,
		TokenPrefix: a.TokenPrefix, CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt, Active: true}})
}

func (h handlerCtx) revokeMyToken(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	if err := h.api.ServiceAccounts.RevokePersonal(r.Context(), u.ID, id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
