package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

// registerInstalledModules adds the panel's routes for modules agents built
// and admins installed: state, settings, log, metrics, data and versions.
func registerInstalledModules(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Runtime == nil {
		return
	}
	routes["GET /api/v1/admin/installed-modules"] = adminRoute{domain.PermModulesManage, h.listInstalled}
	routes["GET /api/v1/admin/installed-modules/{code}"] = adminRoute{domain.PermModulesManage, h.getInstalled}
	routes["PUT /api/v1/admin/installed-modules/{code}"] = adminRoute{domain.PermModulesManage, h.setInstalled}
	routes["PUT /api/v1/admin/installed-modules/{code}/settings"] = adminRoute{domain.PermModulesManage, h.saveInstalledSettings}
	routes["GET /api/v1/admin/module-map"] = adminRoute{domain.PermModulesManage, h.moduleMap}
	routes["GET /api/v1/admin/module-traces"] = adminRoute{domain.PermModulesManage, h.moduleTraces}
	routes["GET /api/v1/admin/installed-modules/{code}/logs"] = adminRoute{domain.PermModulesManage, h.installedLogs}
	routes["GET /api/v1/admin/installed-modules/{code}/metrics"] = adminRoute{domain.PermModulesManage, h.installedMetrics}
	routes["GET /api/v1/admin/installed-modules/{code}/kv"] = adminRoute{domain.PermModulesManage, h.installedKV}
	routes["GET /api/v1/admin/installed-modules/{code}/kv/value"] = adminRoute{domain.PermModulesManage, h.installedKVValue}
	routes["GET /api/v1/admin/installed-modules/{code}/versions/{version}"] = adminRoute{domain.PermModulesManage, h.installedVersion}
	routes["POST /api/v1/admin/installed-modules/{code}/rollback"] = adminRoute{domain.PermModulesManage, h.rollbackInstalled}
	routes["POST /api/v1/admin/installed-modules/{code}/run"] = adminRoute{domain.PermModulesManage, h.runInstalled}
	routes["DELETE /api/v1/admin/installed-modules/{code}"] = adminRoute{domain.PermModulesManage, h.removeInstalled}
	routes["POST /api/v1/admin/installed-modules/{code}/keep-data"] = adminRoute{domain.PermModulesManage, h.keepRemovedData}
	routes["DELETE /api/v1/admin/installed-modules/{code}/data"] = adminRoute{domain.PermModulesManage, h.deleteRemovedData}
	routes["GET /api/v1/admin/module-network"] = adminRoute{domain.PermModulesManage, h.getLocalNetwork}
	routes["PUT /api/v1/admin/module-network"] = adminRoute{domain.PermModulesManage, h.saveLocalNetwork}
}

// getLocalNetwork returns the addresses in the building's network modules
// may call.
func (h handlerCtx) getLocalNetwork(w http.ResponseWriter, r *http.Request) {
	n, err := h.api.Runtime.LocalNetwork(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, n)
}

func (h handlerCtx) saveLocalNetwork(w http.ResponseWriter, r *http.Request) {
	var in domain.ModuleLocalNetwork
	if err := decode(r, &in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	n, err := h.api.Runtime.SaveLocalNetwork(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, n)
}

type installedDTO struct {
	Code        string            `json:"code"`
	Version     string            `json:"version"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description"`
	Enabled     bool              `json:"enabled"`
	Shadow      bool              `json:"shadow"`
	ShadowTo    []int64           `json:"shadowLabels"`
	ActionsOff  []string          `json:"actionsOff"`
	Failures    int               `json:"failures"`
	PausedAt    *time.Time        `json:"pausedAt"`
	PauseReason string            `json:"pauseReason"`
	InstalledBy *userRef          `json:"installedBy"`
	InstalledAt time.Time         `json:"installedAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

func (n *namer) toInstalled(r *http.Request, m domain.InstalledModule) installedDTO {
	desc := m.Manifest.Description
	if desc == nil {
		desc = map[string]string{}
	}
	return installedDTO{Code: m.Code, Version: m.Version, Name: m.Manifest.Name, Description: desc, Enabled: m.Enabled,
		Shadow: m.Shadow, ShadowTo: shadowLabels(m.ShadowLabels), ActionsOff: orEmptyStrings(m.ActionsOff), Failures: m.Failures, PausedAt: m.PausedAt, PauseReason: m.PauseReason,
		InstalledBy: n.ref(r.Context(), m.InstalledBy), InstalledAt: m.InstalledAt, UpdatedAt: m.UpdatedAt}
}

// actionCallDTO is a call of one of the module's actions, as the module page's Activity shows it.
type actionCallDTO struct {
	At      time.Time `json:"at"`
	User    *userRef  `json:"user"`
	Action  string    `json:"action"`
	Surface string    `json:"surface"`
	Result  string    `json:"result"`
}

// moduleActivity is the last calls of a module's actions, newest first.
func (h handlerCtx) moduleActivity(r *http.Request, n *namer, code string) ([]actionCallDTO, error) {
	ctx := r.Context()
	entries, _, err := h.api.Users.AuditLog(ctx, domain.AuditFilter{Target: domain.ModuleTarget(code), Actions: []string{domain.ActModuleAction},
		Limit: 50})
	if err != nil {
		return nil, err
	}
	out := make([]actionCallDTO, 0, len(entries))
	for _, e := range entries {
		str := func(k string) string { s, _ := e.Details[k].(string); return s }
		out = append(out, actionCallDTO{At: e.At, User: n.ref(ctx, e.ActorUserID), Action: str("action"), Surface: str("surface"),
			Result: str("result")})
	}
	return out, nil
}

// shadowLabels is never null in JSON.
func shadowLabels(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

type moduleVersionDTO struct {
	Version     string            `json:"version"`
	Changes     map[string]string `json:"changes"`
	Hash        string            `json:"hash"`
	InstalledBy *userRef          `json:"installedBy"`
	InstalledAt time.Time         `json:"installedAt"`
	Current     bool              `json:"current"`
}

type moduleDataDTO struct {
	Key         string            `json:"key"`
	Kind        domain.DataKind   `json:"kind"`
	Description string            `json:"description"`
	Visibility  domain.Visibility `json:"visibility"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

// settingsView is what the panel shows of a module's settings: secrets are
// never sent back, only whether one is set.
func settingsView(m domain.InstalledModule) (map[string]json.RawMessage, []string) {
	s := map[string]json.RawMessage{}
	_ = json.Unmarshal(m.Settings, &s)
	set := []string{}
	for _, f := range m.Manifest.Settings.Fields {
		if f.Type != domain.SettingSecret {
			continue
		}
		if v, ok := s[f.Key]; ok && string(v) != "null" && string(v) != `""` {
			set = append(set, f.Key)
		}
		delete(s, f.Key)
	}
	return s, set
}

func (h handlerCtx) listInstalled(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Runtime.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]installedDTO, 0, len(list))
	for _, m := range list {
		out = append(out, n.toInstalled(r, m))
	}
	removals, err := h.api.Runtime.Removals(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.api.Data.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	removed := make([]removalDTO, 0, len(removals))
	for _, m := range removals {
		removed = append(removed, n.toRemoval(r, m, items))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "removed": removed})
}

// removalDTO is a removed module whose data waits.
type removalDTO struct {
	Code      string            `json:"code"`
	Version   string            `json:"version"`
	Name      map[string]string `json:"name"`
	RemovedBy *userRef          `json:"removedBy"`
	RemovedAt time.Time         `json:"removedAt"`
	DeleteAt  time.Time         `json:"deleteAt"`
	Data      []string          `json:"data"`
}

func (n *namer) toRemoval(r *http.Request, m domain.ModuleRemoval, items []domain.DataItem) removalDTO {
	name := m.Name
	if name == nil {
		name = map[string]string{}
	}
	out := removalDTO{Code: m.Code, Version: m.Version, Name: name, RemovedBy: n.ref(r.Context(), m.RemovedBy),
		RemovedAt: m.RemovedAt, DeleteAt: m.DeleteAt, Data: []string{}}
	owner := domain.ModuleOwner(m.Code)
	for _, it := range items {
		if it.Owner == owner {
			out.Data = append(out.Data, it.Key)
		}
	}
	return out
}

// removeInstalled removes a module; its data, if any, waits (see
// ModuleRuntime.Remove).
func (h handlerCtx) removeInstalled(w http.ResponseWriter, r *http.Request) {
	rec, err := h.api.Runtime.Remove(r.Context(), r.PathValue("code"), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := map[string]any{"removal": nil}
	if rec != nil {
		out["removal"] = map[string]any{"code": rec.Code, "deleteAt": rec.DeleteAt}
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) keepRemovedData(w http.ResponseWriter, r *http.Request) {
	keys, err := h.api.Runtime.KeepData(r.Context(), r.PathValue("code"), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"keys": orEmptyStrings(keys)})
}

func (h handlerCtx) deleteRemovedData(w http.ResponseWriter, r *http.Request) {
	keys, err := h.api.Runtime.DeleteData(r.Context(), r.PathValue("code"), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"keys": orEmptyStrings(keys)})
}

func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (h handlerCtx) getInstalled(w http.ResponseWriter, r *http.Request) {
	h.writeInstalled(w, r, r.PathValue("code"))
}

// writeInstalled answers with everything the module's page shows.
func (h handlerCtx) writeInstalled(w http.ResponseWriter, r *http.Request, code string) {
	ctx := r.Context()
	m, err := h.api.Runtime.Get(ctx, code)
	if err != nil {
		h.fail(w, err)
		return
	}
	versions, err := h.api.Runtime.Versions(ctx, code)
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.api.Data.List(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(ctx, h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	vs := make([]moduleVersionDTO, 0, len(versions))
	for _, v := range versions {
		changes := v.Manifest.Changes
		if changes == nil {
			changes = map[string]string{}
		}
		vs = append(vs, moduleVersionDTO{Version: v.Version, Changes: changes, Hash: v.Hash, InstalledBy: n.ref(ctx, v.InstalledBy),
			InstalledAt: v.InstalledAt, Current: v.Version == m.Version})
	}
	owner := domain.ModuleOwner(code)
	data := []moduleDataDTO{}
	for _, it := range items {
		if it.Owner == owner {
			data = append(data, moduleDataDTO{Key: it.Key, Kind: it.Kind, Description: it.Description, Visibility: it.Visibility, UpdatedAt: it.UpdatedAt})
		}
	}
	settings, secrets := settingsView(m)
	schedules := []map[string]string{}
	for _, e := range m.Manifest.Events {
		if expr, ok := domain.ScheduleEvents(m)[e]; ok {
			schedules = append(schedules, map[string]string{"event": e, "cron": expr})
		}
	}
	activity := []actionCallDTO{}
	if len(m.Manifest.Actions) > 0 {
		if activity, err = h.moduleActivity(r, n, code); err != nil {
			h.fail(w, err)
			return
		}
	}
	// people: who a person field of the settings may name (the holders of its module permission).
	people := map[string][]domain.PersonRef{}
	if h.api.Runtime != nil {
		if people, err = h.api.Runtime.PeopleFor(r.Context(), code, m.Manifest.Settings.Fields); err != nil {
			h.fail(w, err)
			return
		}
	}
	// kvKeys: how many keys its private state holds, for the Data tab's count.
	kvKeys := 0
	if h.api.Runtime != nil {
		st, err := h.api.Runtime.KVStats(r.Context(), code)
		if err != nil {
			h.fail(w, err)
			return
		}
		kvKeys = st.Keys
	}
	WriteJSON(w, http.StatusOK, map[string]any{"module": n.toInstalled(r, m), "manifest": m.Manifest,
		"settings": settings, "secretsSet": secrets, "versions": vs, "data": data, "schedules": schedules,
		"metrics": h.api.Health != nil, "activity": activity, "people": people, "kvKeys": kvKeys})
}

func (h handlerCtx) setInstalled(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled      *bool     `json:"enabled"`
		Shadow       *bool     `json:"shadow"`
		ShadowLabels *[]int64  `json:"shadowLabels"`
		ActionsOff   *[]string `json:"actionsOff"`
		Resume       bool      `json:"resume"`
	}
	if err := decode(r, &in); err != nil || (in.Enabled == nil && in.Shadow == nil && in.ShadowLabels == nil && in.ActionsOff == nil && !in.Resume) {
		h.fail(w, errBadRequest)
		return
	}
	ctx, code, a := r.Context(), r.PathValue("code"), h.actor(r)
	if in.Enabled != nil {
		if _, err := h.api.Runtime.SetEnabled(ctx, code, *in.Enabled, a); err != nil {
			h.fail(w, err)
			return
		}
	}
	if in.Shadow != nil {
		if _, err := h.api.Runtime.SetShadow(ctx, code, *in.Shadow, a); err != nil {
			h.fail(w, err)
			return
		}
	}
	if in.ShadowLabels != nil {
		if _, err := h.api.Runtime.SetShadowLabels(ctx, code, *in.ShadowLabels, a); err != nil {
			h.fail(w, err)
			return
		}
	}
	if in.ActionsOff != nil {
		if _, err := h.api.Runtime.SetActionsOff(ctx, code, *in.ActionsOff, a); err != nil {
			h.fail(w, err)
			return
		}
	}
	if in.Resume {
		if _, err := h.api.Runtime.Resume(ctx, code, a); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeInstalled(w, r, code)
}

func (h handlerCtx) saveInstalledSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := decode(r, &in); err != nil || len(in.Settings) == 0 {
		h.fail(w, errBadRequest)
		return
	}
	code := r.PathValue("code")
	if _, err := h.api.Runtime.SaveSettings(r.Context(), code, in.Settings, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInstalled(w, r, code)
}

type moduleLogDTO struct {
	ID      int64           `json:"id"`
	At      time.Time       `json:"at"`
	Level   string          `json:"level"`
	RunID   string          `json:"runId"`
	Message string          `json:"message"`
	Attrs   json.RawMessage `json:"attrs"`
}

func (h handlerCtx) installedLogs(w http.ResponseWriter, r *http.Request) {
	ctx, code := r.Context(), r.PathValue("code")
	if _, err := h.api.Runtime.Get(ctx, code); err != nil {
		h.fail(w, err)
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	lines, err := h.api.Runtime.Logs(ctx, code, before, limit)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]moduleLogDTO, 0, len(lines))
	for _, l := range lines {
		attrs := l.Attrs
		if len(attrs) == 0 {
			attrs = json.RawMessage("{}")
		}
		out = append(out, moduleLogDTO{ID: l.ID, At: l.At, Level: l.Level, RunID: l.RunID, Message: l.Message, Attrs: attrs})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "more": len(lines) == limit})
}

type moduleTraceStepDTO struct {
	Step       string                  `json:"step"`
	Parent     string                  `json:"parent"`
	Module     string                  `json:"module"`
	Event      string                  `json:"event"`
	At         time.Time               `json:"at"`
	DurationMS float64                 `json:"durationMs"`
	Attempts   int                     `json:"attempts"`
	State      string                  `json:"state"`
	Error      string                  `json:"error"`
	Did        []domain.ModuleTraceDid `json:"did"`
}

type moduleTraceDTO struct {
	ID    int64                `json:"id"`
	Trace string               `json:"trace"`
	At    time.Time            `json:"at"`
	State string               `json:"state"`
	Steps []moduleTraceStepDTO `json:"steps"`
}

type moduleMapModuleDTO struct {
	Code     string            `json:"code"`
	Name     map[string]string `json:"name"`
	Version  string            `json:"version"`
	State    string            `json:"state"`
	HTTP     []string          `json:"http"`
	Webhooks []string          `json:"webhooks"`
}

type moduleMapRuleDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// moduleMap is which installed module depends on which.
func (h handlerCtx) moduleMap(w http.ResponseWriter, r *http.Request) {
	m, err := h.api.Runtime.Map(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	mods := make([]moduleMapModuleDTO, 0, len(m.Modules))
	for _, x := range m.Modules {
		mods = append(mods, moduleMapModuleDTO{Code: x.Code, Name: x.Name, Version: x.Version, State: x.State, HTTP: x.HTTP, Webhooks: x.Webhooks})
	}
	rules := make([]moduleMapRuleDTO, 0, len(m.Rules))
	for _, x := range m.Rules {
		rules = append(rules, moduleMapRuleDTO(x))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"modules": mods, "rules": rules, "links": m.Links})
}

// moduleTraces lists chains of module runs, newest first: ?module=, ?failed=1, ?before= an id, ?limit=.
func (h handlerCtx) moduleTraces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	chains, more, err := h.api.Runtime.Traces(r.Context(), domain.ModuleTraceFilter{Module: q.Get("module"), Failed: q.Get("failed") == "1",
		Before: before, Limit: limit})
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]moduleTraceDTO, 0, len(chains))
	for _, c := range chains {
		steps := make([]moduleTraceStepDTO, 0, len(c.Steps))
		for _, s := range c.Steps {
			did := s.Did
			if did == nil {
				did = []domain.ModuleTraceDid{}
			}
			steps = append(steps, moduleTraceStepDTO{Step: s.Step, Parent: s.Parent, Module: s.Module, Event: s.Kind, At: s.At,
				DurationMS: s.DurationMS, Attempts: s.Attempts, State: s.State, Error: s.Error, Did: did})
		}
		out = append(out, moduleTraceDTO{ID: c.ID, Trace: c.Trace, At: c.At, State: c.State, Steps: steps})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "more": more})
}

// installedMetrics is the module's part of the metrics summary: kept in
// memory over the last minutes, no history.
func (h handlerCtx) installedMetrics(w http.ResponseWriter, r *http.Request) {
	ctx, code := r.Context(), r.PathValue("code")
	if _, err := h.api.Runtime.Get(ctx, code); err != nil {
		h.fail(w, err)
		return
	}
	if h.api.Health == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	doc, err := telemetry.ModuleSummary(ctx, h.api.Health, code)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, doc)
}

func (h handlerCtx) installedVersion(w http.ResponseWriter, r *http.Request) {
	ctx, code, version := r.Context(), r.PathValue("code"), r.PathValue("version")
	versions, err := h.api.Runtime.Versions(ctx, code)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, v := range versions {
		if v.Version == version {
			WriteJSON(w, http.StatusOK, map[string]any{"version": v.Version, "manifest": v.Manifest, "source": v.Source,
				"installedAt": v.InstalledAt})
			return
		}
	}
	h.fail(w, domain.ErrNotFound)
}

func (h handlerCtx) rollbackInstalled(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version string `json:"version"`
	}
	if err := decode(r, &in); err != nil || in.Version == "" {
		h.fail(w, errBadRequest)
		return
	}
	code := r.PathValue("code")
	if _, err := h.api.Runtime.Rollback(r.Context(), code, in.Version, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInstalled(w, r, code)
}

// runInstalled runs one of a module's schedule events now (see
// ModuleRuntime.RunNow).
func (h handlerCtx) runInstalled(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Event string `json:"event"`
	}
	if err := decode(r, &in); err != nil || in.Event == "" {
		h.fail(w, errBadRequest)
		return
	}
	if err := h.api.Runtime.RunNow(r.Context(), r.PathValue("code"), in.Event, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]any{"queued": true})
}

// moduleKVEntryDTO is one key of a module's private state.
type moduleKVEntryDTO struct {
	Key       string     `json:"key"`
	Size      int        `json:"size"`
	ExpiresAt *time.Time `json:"expiresAt"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func kvEntryDTO(e domain.ModuleKVEntry) moduleKVEntryDTO {
	return moduleKVEntryDTO{Key: e.Key, Size: e.Size, ExpiresAt: e.ExpiresAt, UpdatedAt: e.UpdatedAt}
}

// installedKV lists the module's private state (kv): keys with sizes and
// times, its totals and limits. Read only: the admins see what the module
// keeps, the module alone writes it.
func (h handlerCtx) installedKV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.api.Runtime.KVKeys(r.Context(), r.PathValue("code"), q.Get("prefix"), q.Get("after"), limit)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]moduleKVEntryDTO, 0, len(page.Items))
	for _, e := range page.Items {
		items = append(items, kvEntryDTO(e))
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"items": items, "more": page.More,
		"stats":  map[string]any{"keys": page.Stats.Keys, "bytes": page.Stats.Bytes, "largest": page.Stats.Largest, "largestKey": page.Stats.LargestKey},
		"limits": map[string]any{"maxKeys": page.Limits.MaxKeys, "maxValue": page.Limits.MaxValue, "maxTtlSeconds": page.Limits.MaxTTLSeconds},
	})
}

// installedKVValue is one key of the module's private state with its value.
func (h handlerCtx) installedKVValue(w http.ResponseWriter, r *http.Request) {
	e, v, err := h.api.Runtime.KVValue(r.Context(), r.PathValue("code"), r.URL.Query().Get("key"))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"entry": kvEntryDTO(e), "value": v})
}
