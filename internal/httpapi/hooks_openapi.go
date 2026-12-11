package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// HooksOpenAPIPath describes, as OpenAPI 3.1, the webhooks the calling
// service account may call: whoever connects a system (often with an AI
// model) reads what to send with the same token it sends with.
const HooksOpenAPIPath = HooksPath + "openapi.json"

// hooksOpenAPI answers GET /api/v1/hooks/openapi.json for a service
// account's token. ?lang= picks the language of the modules' texts.
func (h handlerCtx) hooksOpenAPI(w http.ResponseWriter, r *http.Request) {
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
	hooks, err := h.api.ServiceAccounts.HooksOf(r.Context(), acc)
	if err != nil {
		h.fail(w, err)
		return
	}
	server := ""
	if u := h.api.Cfg.PublicURL; u != nil {
		server = strings.TrimSuffix(u.String(), "/")
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, hooksOpenAPIDoc(server, acc.Name, r.URL.Query().Get("lang"), hooks))
}

// hooksOpenAPIDoc builds the OpenAPI document of the given webhooks.
func hooksOpenAPIDoc(server, account, lang string, hooks []domain.ServiceHook) map[string]any {
	errorBody := map[string]any{"$ref": "#/components/schemas/Error"}
	answer := func(desc string) map[string]any {
		return map[string]any{"description": desc, "content": map[string]any{"application/json": map[string]any{"schema": errorBody}}}
	}
	paths := map[string]any{}
	for _, k := range hooks {
		desc := pickLang(k.Description, lang)
		media := map[string]any{"schema": hookJSONSchema(k.Schema)}
		if len(k.Example) > 0 {
			media["example"] = json.RawMessage(k.Example)
		}
		op := map[string]any{
			"operationId": k.Module + "_" + k.Hook,
			"summary":     strings.TrimSpace(pickLang(k.ModuleName, lang) + " › " + k.Hook),
			"tags":        []string{k.Module},
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": media}},
			"responses": map[string]any{
				"202": map[string]any{"description": "Accepted: the module gets the body as the event webhook:" + k.Hook + ".",
					"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object",
						"properties": map[string]any{"accepted": map[string]any{"type": "boolean"}}}}}},
				"400": answer("The body is not JSON."),
				"401": answer("No token, or the token is wrong, expired or revoked."),
				"403": answer("This token may not call this webhook."),
				"404": answer("The module is not installed, does not take this webhook or is switched off (code module_disabled)."),
				"413": answer("The body is over 64 KiB."),
				"422": answer("The body does not match the schema: error.details.body says what is wrong."),
				"429": answer("Too many calls: at most 60 a minute per token. Wait for Retry-After seconds."),
			},
		}
		if desc != "" {
			op["description"] = desc
		}
		paths[HooksPath+k.Module+"/"+k.Hook] = map[string]any{"post": op}
	}
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "Homelander webhooks",
			"version": "1",
			"description": "The webhooks the service account \"" + account + "\" may call. Each call is one JSON object posted with " +
				"the header Authorization: Bearer <token>; it is checked against the schema and handed to the module, which " +
				"stores it or acts on it. A field not in the schema is refused. Send again on a network error or a 5xx answer.",
		},
		"paths": paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{"token": map[string]any{"type": "http", "scheme": "bearer",
				"description": "The service account's token, from Modules and integrations → Service accounts in the admin panel."}},
			"schemas": map[string]any{"Error": map[string]any{"type": "object", "properties": map[string]any{
				"error": map[string]any{"type": "object", "properties": map[string]any{
					"code":    map[string]any{"type": "string"},
					"fields":  map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"details": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
				}}}}},
		},
		"security": []any{map[string]any{"token": []string{}}},
	}
	if server != "" {
		doc["servers"] = []any{map[string]any{"url": server}}
	}
	return doc
}

// hookJSONSchema turns a module's payload schema into JSON Schema: an object
// with exactly those fields, optional ones also null.
func hookJSONSchema(s domain.ModuleSchema) map[string]any {
	if len(s) == 0 {
		return map[string]any{"type": "object"}
	}
	props := map[string]any{}
	required := []string{}
	for name, t := range s {
		optional := strings.HasSuffix(t, "?")
		t = strings.TrimSuffix(t, "?")
		var p map[string]any
		if base, list := strings.CutSuffix(t, "[]"); list {
			p = map[string]any{"type": "array", "items": schemaType(base)}
		} else {
			p = schemaType(t)
		}
		if optional {
			if tt, ok := p["type"].(string); ok {
				p["type"] = []string{tt, "null"}
			}
		} else {
			required = append(required, name)
		}
		props[name] = p
	}
	sort.Strings(required)
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func schemaType(t string) map[string]any {
	switch t {
	case "string":
		return map[string]any{"type": "string"}
	case "number":
		return map[string]any{"type": "number"}
	case "bool":
		return map[string]any{"type": "boolean"}
	case "time":
		return map[string]any{"type": "string", "format": "date-time"}
	}
	return map[string]any{} // json: any value
}

// pickLang picks a text by language: lang, then English, then the first.
func pickLang(m map[string]string, lang string) string {
	if s := m[lang]; s != "" {
		return s
	}
	if s := m["en"]; s != "" {
		return s
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if m[k] != "" {
			return m[k]
		}
	}
	return ""
}
