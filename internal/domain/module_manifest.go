package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ModuleAPI is the host API version a module's manifest names.
const ModuleAPI = "homelander/v1"

// ModuleManifest is what a module (JavaScript run by the core, see package
// modrt) declares about itself: who it is, which events it listens to, what
// it publishes and which data it may touch. Every host call is checked
// against it. The design is docs/superpowers/specs/2026-12-04-modules-design.md.
type ModuleManifest struct {
	Code        string            `json:"code"`
	Version     string            `json:"version"`
	API         string            `json:"api"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	// Changes says, by language, what this version brought; the panel shows it
	// in the list of versions.
	Changes map[string]string `json:"changes,omitempty"`
	// Events are what the module's on_event gets (see the ModuleEvent* names).
	Events    []string        `json:"events,omitempty"`
	Publishes []ModuleTopic   `json:"publishes,omitempty"`
	Webhooks  []ModuleWebhook `json:"webhooks,omitempty"`
	// Methods are what other modules may ask it to do; Calls are the methods of others it calls, "code.method".
	Methods  []ModuleMethod `json:"methods,omitempty"`
	Calls    []string       `json:"calls,omitempty"`
	Data     ModuleData     `json:"data"`
	Messages ModuleMessages `json:"messages"`
	Members  ModuleMembers  `json:"members,omitzero"`
	Vehicles ModuleVehicles `json:"vehicles,omitzero"`
	Requests ModuleRequests `json:"requests,omitzero"`
	Stock    ModuleStock    `json:"stock,omitzero"`
	// Property lets it read a premise's ownership records, owners as ids only (property.ownerships).
	Property ModuleProperty `json:"property,omitzero"`
	// Fields are the custom fields (#382) it reads and writes, by code.
	Fields ModuleFields `json:"fields,omitzero"`
	// HTTP are the hosts the module may call (http.fetch, http.send): names
	// on the internet, or local network addresses ("192.168.1.20:8123"),
	// which it reaches only when an admin lists them too (ModuleLocalNetwork).
	HTTP []string `json:"http,omitempty"`
	// PersonalData are the purposes the module processes personal data for;
	// not supported yet: a module never sees people.
	PersonalData []string             `json:"personal_data,omitempty"`
	Settings     ModuleSettingsSchema `json:"settings"`
	// Permissions are the module's own permissions roles may hold, as module:<code>.<key> (roles and access, spec §9).
	Permissions []ModuleRolePermission `json:"permissions,omitempty"`
	// Actions are what it offers residents in the bot and the cabinet, each guarded by one of its own permissions
	// (#236).
	Actions []ModuleAction `json:"actions,omitempty"`
	// MessageActions are what it does with a message a person hands it: forwarded to the bot, or by a command in reply
	// to it in a chat an admin chose.
	MessageActions []ModuleMessageAction `json:"message_actions,omitempty"`
	// Status is a data key it owns whose value (a string, or an object's "text") the bot and the cabinet show as the
	// current state next to its actions ("Barrier: closed").
	Status string `json:"status,omitempty"`
	// Pages and Forms are where people work with the module: menu items in the admin panel, the cabinet and the bot,
	// each guarded by one of its own permissions (module pages, 2026-12-14).
	Pages []ModulePage `json:"pages,omitempty"`
	Forms []ModuleForm `json:"forms,omitempty"`
	// People lets it read who holds its permissions, by name (people.with_permission, people.get).
	People ModulePeople `json:"people,omitzero"`
}

// ModuleTopic is an event a module publishes on the bus, with its payload's schema.
type ModuleTopic struct {
	Topic  string       `json:"topic"`
	Schema ModuleSchema `json:"schema,omitempty"`
	// Visibility "residents" lets residents' tokens (and service accounts
	// allowed to) follow the topic at /api/v1/ext/events; "" keeps it
	// between modules.
	Visibility string `json:"visibility,omitempty"`
}

// TopicResidents is the visibility of a topic residents may follow.
const TopicResidents = "residents"

// ModuleWebhook is a webhook outside systems call (#189), with its body's schema.
// Description (by language) and Example tell whoever connects a system what to
// send: they are in the webhooks' OpenAPI description and the panel's
// instructions for the integrator.
type ModuleWebhook struct {
	Name        string            `json:"name"`
	Schema      ModuleSchema      `json:"schema,omitempty"`
	Description map[string]string `json:"description,omitempty"`
	Example     json.RawMessage   `json:"example,omitempty"`
}

// moduleHookExampleMax is the largest webhook example a manifest may carry.
const moduleHookExampleMax = 4 << 10

// ModuleData are the data space keys a module writes (Own, under its code)
// and reads (Read). An entry is a key or a prefix ending in ".*".
type ModuleData struct {
	Own  []string `json:"own,omitempty"`
	Read []string `json:"read,omitempty"`
}

// ModuleMessages says whether a module may post to chats and write to people (#188).
type ModuleMessages struct {
	Send bool `json:"send,omitempty"`
	DM   bool `json:"dm,omitempty"`
	// Delete lets it delete messages in accepted groups (msg.delete_group),
	// such as the join and leave notices it gets as group.message (#299).
	Delete bool `json:"delete,omitempty"`
	// Tag lets it set Telegram member tags with msg.tag_members and msg.tag_user (#336): the core
	// finds the person and their residency, the module gives templates (#329).
	Tag bool `json:"tag,omitempty"`
	// Private lets it write to people privately without learning who they are (#312): to the residents of a
	// premise (msg.send_premise) and to whoever pressed its button (msg.reply).
	Private bool `json:"private,omitempty"`
}

// ModuleMembers says whether a module may let people into groups (#328) and take them out (#394).
type ModuleMembers struct {
	// Admit lets it hear chat.join_request and call chat.approve,
	// chat.decline and chat.invite.
	Admit bool `json:"admit,omitempty"`
	// Remove lets it take a person out of a group (chat.remove, #394), say, after bus:user.deactivated.
	Remove bool `json:"remove,omitempty"`
}

// ModuleVehicles says what a module may do with the Vehicles module's register (#344). vehicles.normalize needs
// nothing.
type ModuleVehicles struct {
	// Read lets it look a plate up (vehicles.lookup: the owners' user ids and premises) and hear the core events
	// bus:vehicle.added, bus:vehicle.changed, bus:vehicle.removed and bus:vehicle.call.
	Read bool `json:"read,omitempty"`
	// Call lets it call a car's owners on its own behalf (vehicles.call), say, from a plate camera.
	Call bool `json:"call,omitempty"`
}

// VehicleTopicPrefix starts the core events about the register and its calls.
const VehicleTopicPrefix = "vehicle."

// ModuleSchema maps a payload's fields to their types: string, number, bool,
// time (an RFC 3339 string) or json (anything), each optionally a list
// ("number[]") and optionally optional ("time?", "string[]?").
type ModuleSchema map[string]string

// Event names a module may list in its manifest.
const (
	ModuleEventInstall         = "install"           // the module was installed
	ModuleEventUpgrade         = "upgrade"           // a new version replaced the old one
	ModuleEventSettingsChanged = "settings.changed"  // an admin saved its settings
	ModuleEventGroupMessage    = "group.message"     // a message in an accepted group
	ModuleEventDataChanged     = "data.changed:"     // + a key or prefix.* it reads
	ModuleEventBus             = "bus:"              // + a topic another module publishes
	ModuleEventSchedule        = "schedule:"         // + a cron expression (#188)
	ModuleEventWebhook         = "webhook:"          // + one of its webhooks (#189)
	ModuleEventButton          = "button"            // a button it sent was pressed (#188)
	ModuleEventJoinRequest     = "chat.join_request" // someone asked to join an accepted chat (#328)
)

// ModuleMaxHops is how many times an event may pass from module to module
// before it is dropped (a loop guard).
const ModuleMaxHops = 8

var (
	moduleCodeRe      = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)
	moduleVersionRe   = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
	moduleNameRe      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	moduleTopicRe     = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	moduleLocaleRe    = regexp.MustCompile(`^[a-z]{2}$`)
	moduleLocalNameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)
	moduleHostRe      = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	schemaTypes       = []string{"string", "number", "bool", "time", "json"}
)

// moduleReservedCodes cannot name a module: the core's own data prefixes and
// words that would read as the system.
var moduleReservedCodes = []string{"core", "system", "homelander", "module", "modules", "admin", "admins", "data",
	"site", "mcp", "api", "bus", "premises", "stock", "service", "user", "users", "residents", "public", "vehicle", "request"}

// Validate checks the manifest on its own; Install also checks it against the
// built-in modules and the data space. builtin are the built-in module codes.
func (m *ModuleManifest) Validate(builtin []string) error {
	v := validation{}
	switch {
	case !moduleCodeRe.MatchString(m.Code):
		v.add("code", "invalid")
	case slices.Contains(moduleReservedCodes, m.Code) || slices.Contains(builtin, m.Code):
		v.add("code", "reserved")
	}
	if !moduleVersionRe.MatchString(m.Version) {
		v.add("version", "invalid")
	}
	if m.API != ModuleAPI {
		v.add("api", "unsupported")
	}
	checkLocalized(v, "name", m.Name, 60, true)
	checkLocalized(v, "description", m.Description, 500, false)
	checkLocalized(v, "changes", m.Changes, 500, false)
	m.Fields.check(v)
	m.Requests.check(v.add)
	topics := map[string]bool{}
	if len(m.Publishes) > moduleMaxPublishes {
		v.add("publishes", "too_many")
	}
	for i, t := range m.Publishes {
		f := "publishes." + strconv.Itoa(i)
		if !moduleTopicRe.MatchString(t.Topic) || !strings.HasPrefix(t.Topic, m.Code+".") || len(t.Topic) > 100 {
			v.add(f+".topic", "invalid")
		} else if topics[t.Topic] {
			v.add(f+".topic", "duplicate")
		}
		topics[t.Topic] = true
		checkSchema(v, f+".schema", t.Schema)
		if t.Visibility != "" && t.Visibility != TopicResidents {
			v.add(f+".visibility", "invalid")
		}
	}
	hooks := map[string]bool{}
	if len(m.Webhooks) > moduleMaxWebhooks {
		v.add("webhooks", "too_many")
	}
	for i, h := range m.Webhooks {
		f := "webhooks." + strconv.Itoa(i)
		if !moduleNameRe.MatchString(h.Name) || len(h.Name) > 50 {
			v.add(f+".name", "invalid")
		} else if hooks[h.Name] {
			v.add(f+".name", "duplicate")
		}
		hooks[h.Name] = true
		checkSchema(v, f+".schema", h.Schema)
		checkLocalized(v, f+".description", h.Description, 2000, false)
		if len(h.Example) > 0 {
			if len(h.Example) > moduleHookExampleMax {
				v.add(f+".example", "too_large")
			} else if h.Schema.CheckPayload(h.Example) != "" {
				v.add(f+".example", "invalid")
			}
		}
	}
	checkPatterns(v, "data.own", m.Data.Own, func(p string) bool { return p == m.Code+".*" || strings.HasPrefix(p, m.Code+".") })
	checkPatterns(v, "data.read", m.Data.Read, func(string) bool { return true })
	if len(m.Events) > moduleMaxEvents {
		v.add("events", "too_many")
	}
	seen := map[string]bool{}
	for i, e := range m.Events {
		f := "events." + strconv.Itoa(i)
		if seen[e] {
			v.add(f, "duplicate")
		}
		seen[e] = true
		if reason := m.checkEvent(e, hooks); reason != "" {
			v.add(f, reason)
		}
	}
	if len(m.HTTP) > moduleMaxHosts {
		v.add("http", "too_many")
	}
	for i, h := range m.HTTP {
		if moduleHostRe.MatchString(h) && len(h) <= 253 {
			continue
		}
		// A local network address: "host:port" or an IP in the building.
		if norm, ok := NormalizeLocalHost(h); !ok || norm != h {
			v.add("http."+strconv.Itoa(i), "invalid")
		}
	}
	if len(m.PersonalData) > 0 {
		v.add("personal_data", "unsupported")
	}
	// A private message is personal data: it needs a purpose, not supported yet.
	if m.Messages.DM {
		v.add("messages.dm", "unsupported")
	}
	m.Settings.check(v)
	checkRolePermissions(v, m)
	checkActions(v, m)
	checkMessageActions(v, m)
	checkMethods(v, m)
	checkPages(v, m)
	return v.err()
}

func checkLocalized(v validation, field string, m map[string]string, maxLen int, required bool) {
	if required && len(m) == 0 {
		v.add(field, "required")
	}
	for loc, s := range m {
		if !moduleLocaleRe.MatchString(loc) {
			v.add(field+"."+loc, "invalid")
		} else if utf8.RuneCountInString(s) > maxLen || (required && strings.TrimSpace(s) == "") {
			v.add(field+"."+loc, "invalid")
		}
	}
}

func checkSchema(v validation, field string, s ModuleSchema) {
	if len(s) > 50 {
		v.add(field, "too_many")
	}
	for name, t := range s {
		if !moduleNameRe.MatchString(name) || len(name) > 50 {
			v.add(field+"."+name, "invalid")
			continue
		}
		base := strings.TrimSuffix(strings.TrimSuffix(t, "?"), "[]")
		if !slices.Contains(schemaTypes, base) {
			v.add(field+"."+name, "invalid")
		}
	}
}

// validPattern reports whether p is a data key or a key prefix ending in ".*".
func validPattern(p string) bool {
	key := strings.TrimSuffix(p, ".*")
	return len(p) <= maxDataKey && dataKeyRe.MatchString(key)
}

func checkPatterns(v validation, field string, ps []string, allowed func(string) bool) {
	if len(ps) > 100 {
		v.add(field, "too_many")
	}
	for i, p := range ps {
		f := field + "." + strconv.Itoa(i)
		switch {
		case !validPattern(p):
			v.add(f, "invalid")
		case !allowed(p):
			v.add(f, "not_own")
		}
	}
}

// matchPattern reports whether key is p or lies under p's prefix ("power.*").
func matchPattern(p, key string) bool {
	if prefix, ok := strings.CutSuffix(p, ".*"); ok {
		return strings.HasPrefix(key, prefix+".")
	}
	return p == key
}

// coversPattern reports whether every key q names is also named by p.
func coversPattern(p, q string) bool {
	pp, ok := strings.CutSuffix(p, ".*")
	if !ok {
		return p == q
	}
	if qq, ok := strings.CutSuffix(q, ".*"); ok && qq == pp {
		return true
	}
	return strings.HasPrefix(q, pp+".")
}

func (m *ModuleManifest) checkEvent(e string, hooks map[string]bool) string {
	switch {
	case e == ModuleEventInstall, e == ModuleEventUpgrade, e == ModuleEventSettingsChanged,
		e == ModuleEventGroupMessage, e == ModuleEventButton:
		return ""
	case e == ModuleEventJoinRequest:
		if !m.Members.Admit {
			return "needs_members_admit"
		}
	case strings.HasPrefix(e, ModuleEventDataChanged):
		p := strings.TrimPrefix(e, ModuleEventDataChanged)
		if !validPattern(p) {
			return "invalid"
		}
		if !m.CanRead(p) {
			return "not_readable"
		}
	case strings.HasPrefix(e, ModuleEventBus):
		topic := strings.TrimPrefix(e, ModuleEventBus)
		if !moduleTopicRe.MatchString(topic) {
			return "invalid"
		}
		if strings.HasPrefix(topic, VehicleTopicPrefix) && !m.Vehicles.Read {
			return "needs_vehicles_read"
		}
		if strings.HasPrefix(topic, RequestTopicPrefix) && !m.Requests.Read {
			return "needs_requests_read"
		}
		if strings.HasPrefix(topic, FieldTopicPrefix) && len(m.Fields.Read)+len(m.Fields.Write) == 0 {
			return "needs_fields_read"
		}
	case strings.HasPrefix(e, ModuleEventScheduleSetting):
		key := strings.TrimPrefix(e, ModuleEventScheduleSetting)
		if !slices.ContainsFunc(m.Settings.Fields, func(f ModuleSettingField) bool {
			return f.Key == key && (f.Type == SettingSchedule || f.Type == SettingTime)
		}) {
			return "no_schedule_setting"
		}
	case strings.HasPrefix(e, ModuleEventSchedule):
		if err := checkCron(strings.TrimPrefix(e, ModuleEventSchedule)); err != nil {
			return "invalid"
		}
	case strings.HasPrefix(e, ModuleEventWebhook):
		if !hooks[strings.TrimPrefix(e, ModuleEventWebhook)] {
			return "unknown_webhook"
		}
	default:
		return "invalid"
	}
	return ""
}

// CanRead reports whether the module may read the key (or every key under
// the prefix.* pattern).
func (m *ModuleManifest) CanRead(key string) bool {
	for _, p := range append(slices.Clone(m.Data.Own), m.Data.Read...) {
		if coversPattern(p, key) {
			return true
		}
	}
	return false
}

// CanWrite reports whether the module may write the key.
func (m *ModuleManifest) CanWrite(key string) bool {
	if !strings.HasPrefix(key, m.Code+".") {
		return false
	}
	for _, p := range m.Data.Own {
		if matchPattern(p, key) {
			return true
		}
	}
	return false
}

// Listens reports whether the module gets an event of this kind: kind is an
// exact event name, "bus:<topic>" or "data.changed:<key>".
func (m *ModuleManifest) Listens(kind string) bool {
	if name, ok := strings.CutPrefix(kind, ModuleEventAction); ok {
		_, declared := m.Action(name)
		return declared
	}
	if name, ok := strings.CutPrefix(kind, ModuleEventMessage); ok {
		_, declared := m.MessageAction(name)
		return declared
	}
	if name, ok := strings.CutPrefix(kind, ModuleEventMethod); ok {
		_, declared := m.Method(name)
		return declared
	}
	if k, name, ok := pageEvent(kind); ok {
		if k == ModuleEventForm {
			_, declared := m.Form(name)
			return declared
		}
		_, declared := m.Page(name)
		return declared
	}
	for _, e := range m.Events {
		if e == kind {
			return true
		}
		if key, ok := strings.CutPrefix(kind, ModuleEventDataChanged); ok {
			if p, ok := strings.CutPrefix(e, ModuleEventDataChanged); ok && matchPattern(p, key) {
				return true
			}
		}
	}
	return false
}

// Topic returns the published topic named t.
func (m *ModuleManifest) Topic(t string) (ModuleTopic, bool) {
	for _, p := range m.Publishes {
		if p.Topic == t {
			return p, true
		}
	}
	return ModuleTopic{}, false
}

// CheckPayload checks a JSON object against the schema; an empty schema takes
// any object. It returns the first problem, or "".
func (s ModuleSchema) CheckPayload(raw json.RawMessage) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return "the payload must be an object"
	}
	if len(s) == 0 {
		return ""
	}
	for name := range obj {
		if _, ok := s[name]; !ok {
			return fmt.Sprintf("unknown field %q", name)
		}
	}
	for name, t := range s {
		optional := strings.HasSuffix(t, "?")
		t = strings.TrimSuffix(t, "?")
		val, ok := obj[name]
		if !ok || string(val) == "null" {
			if optional {
				continue
			}
			return fmt.Sprintf("field %q is required", name)
		}
		if base, list := strings.CutSuffix(t, "[]"); list {
			var items []json.RawMessage
			if json.Unmarshal(val, &items) != nil {
				return fmt.Sprintf("field %q must be a list", name)
			}
			for _, it := range items {
				if !schemaValue(base, it) {
					return fmt.Sprintf("field %q must be a list of %s", name, base)
				}
			}
			continue
		}
		if !schemaValue(t, val) {
			return fmt.Sprintf("field %q must be %s", name, t)
		}
	}
	return ""
}

func schemaValue(t string, raw json.RawMessage) bool {
	switch t {
	case "string":
		var s string
		return json.Unmarshal(raw, &s) == nil
	case "number":
		var f float64
		return json.Unmarshal(raw, &f) == nil
	case "bool":
		var b bool
		return json.Unmarshal(raw, &b) == nil
	case "time":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return false
		}
		_, err := time.Parse(time.RFC3339, s)
		return err == nil
	case "json":
		return true
	}
	return false
}
