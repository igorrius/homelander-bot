package mcpserver_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/mcpserver"
)

const adminRefused = "the Administrator role is never changed through an agent; an Administrator does it in the panel"

// rolesSession is an agent of e.admin whose admin ticked roles.
func (e *env) rolesSession() *mcp.ClientSession {
	e.t.Helper()
	return e.session(e.tokenWith(e.admin, "read", []string{domain.ScopeRoles}))
}

// mkRole makes a role as the admin in the panel.
func (e *env) mkRole(name string, perms ...domain.Permission) domain.Role {
	e.t.Helper()
	r, err := e.deps.Roles.Create(ctx, domain.RoleInput{Name: name, Permissions: perms}, domain.Actor{UserID: &e.admin.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// mkPerson makes a named person with a large id (so it cannot pass for a count or a role id in an answer), holding
// the roles with keys.
func (e *env) mkPerson(phone string, keys ...string) domain.User {
	e.t.Helper()
	// Users take the next id after the largest: a placeholder moved to a large id makes the person's id large too.
	filler := e.mkUser("+380500009870", func(*domain.User) {})
	if _, err := e.db.Exec(`UPDATE users SET id = 987000 WHERE id = ?`, filler.ID); err != nil {
		e.t.Fatal(err)
	}
	u := e.mkUser(phone, func(u *domain.User) {
		u.FirstName, u.LastName = "Olena", "Holder"
		for _, k := range keys {
			u.Roles = append(u.Roles, domain.RoleRef{Key: k})
		}
	})
	if u.ID < 987000 {
		e.t.Fatalf("person id = %d", u.ID)
	}
	return u
}

func (e *env) holds(userID int64, key string) bool {
	e.t.Helper()
	u, err := e.r.Users.Get(ctx, userID)
	if err != nil {
		e.t.Fatal(err)
	}
	return slices.ContainsFunc(u.Roles, func(r domain.RoleRef) bool { return r.Key == key })
}

func (e *env) adminRoleID() int64 {
	e.t.Helper()
	r, err := e.r.Roles.GetByKey(ctx, domain.RoleKeyAdmin)
	if err != nil {
		e.t.Fatal(err)
	}
	return r.ID
}

// leaks reports what of the person body names: their phone (any spelling of its digits), name or id.
func leaks(body string, u domain.User) []string {
	var out []string
	digits := strings.TrimPrefix(u.Phone, "+")
	for _, s := range []string{digits, digits[len(digits)-9:], u.FirstName, u.LastName, strconv.FormatInt(u.ID, 10)} {
		if strings.Contains(body, s) {
			out = append(out, s)
		}
	}
	return out
}

// namesPerson reports what of the person body names: their name or id. (A proposal's payload holds the phone the
// agent itself gave.)
func namesPerson(body string, u domain.User) []string {
	var out []string
	for _, s := range []string{u.FirstName, u.LastName, strconv.FormatInt(u.ID, 10)} {
		if strings.Contains(body, s) {
			out = append(out, s)
		}
	}
	return out
}

func TestMCPRolesScope(t *testing.T) {
	e := newEnv(t)
	roleTools := []string{"role_list", "role_get", "permission_catalog", "role_save", "role_delete", "role_assign", "role_unassign"}
	for _, name := range roleTools {
		if mcpserver.ToolScopes[name] != domain.ScopeRoles {
			t.Errorf("%s needs scope %q", name, mcpserver.ToolScopes[name])
		}
	}
	// The default agent and one that asked for roles without the admin ticking it list none of them.
	for _, tok := range []string{e.access, e.tokenWith(e.admin, "read roles", nil)} {
		names := e.toolNames(tok)
		for _, name := range roleTools {
			if slices.Contains(names, name) {
				t.Errorf("tools without roles list %s", name)
			}
		}
		res := call(t, e.session(tok), "role_list", nil)
		if !res.IsError || !strings.Contains(text(res), "insufficient_scope") || !strings.Contains(text(res), `"roles"`) {
			t.Errorf("role_list without roles = %v %q", res.IsError, text(res))
		}
	}
	names := e.toolNames(e.tokenWith(e.admin, "read", []string{domain.ScopeRoles}))
	for _, name := range roleTools {
		if !slices.Contains(names, name) {
			t.Errorf("tools with roles lack %s: %v", name, names)
		}
	}
}

func TestMCPRoleReads(t *testing.T) {
	e := newEnv(t)
	news := e.mkRole("News", domain.PermFeedPublish)
	person := e.mkPerson("+380501234512", news.Key)
	gate := domain.ModuleManifest{Code: "gate", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Gate"},
		Events: []string{"install"}, Data: domain.ModuleData{Own: []string{"gate.*"}},
		Permissions: []domain.ModuleRolePermission{
			{Key: "open", Name: map[string]string{"en": "Open the barrier", "uk": "Відчиняти шлагбаум"},
				Description: map[string]string{"en": "Press the button"}},
			{Key: "cameras.view", Name: map[string]string{"uk": "Камери", "de": "Kameras"}, Risk: true},
		}}
	if err := e.r.InstalledModules.Save(ctx, domain.InstalledModule{Code: "gate", Version: "1.0.0", Manifest: gate,
		Source: `export function on_event() {}`, Enabled: true, InstalledAt: e.deps.Now(), UpdatedAt: e.deps.Now()}); err != nil {
		t.Fatal(err)
	}
	s := e.rolesSession()

	res := call(t, s, "role_list", nil)
	if res.IsError {
		t.Fatal(text(res))
	}
	body := text(res)
	if l := leaks(body, person); len(l) > 0 {
		t.Errorf("role_list names the holder (%v): %s", l, body)
	}
	var list struct {
		Roles []map[string]any `json:"roles"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	want := []string{"description", "holders", "id", "key", "name", "permissions", "system"}
	var got map[string]any
	for _, r := range list.Roles {
		if keys := slices.Sorted(maps.Keys(r)); !slices.Equal(keys, want) {
			t.Errorf("role keys = %v", keys)
		}
		if r["key"] == news.Key {
			got = r
		}
	}
	if len(list.Roles) != 3 || list.Roles[0]["key"] != domain.RoleKeyAdmin || list.Roles[0]["system"] != true ||
		list.Roles[1]["key"] != domain.RoleKeyResident || list.Roles[1]["system"] != true || got == nil ||
		got["holders"] != float64(1) || got["name"] != "News" || !reflect.DeepEqual(got["permissions"], []any{"feed.publish"}) {
		t.Errorf("role_list = %s", body)
	}

	one := call(t, s, "role_get", map[string]any{"id": news.ID})
	if one.IsError || leaks(text(one), person) != nil {
		t.Errorf("role_get = %s", text(one))
	}
	if r := ok(t, s, "role_get", map[string]any{"id": news.ID})["role"].(map[string]any); r["holders"] != float64(1) || r["key"] != news.Key {
		t.Errorf("role_get = %v", r)
	}
	if res := call(t, s, "role_get", map[string]any{"id": 9999}); !res.IsError || !strings.Contains(text(res), "not found") {
		t.Errorf("role_get of no role = %s", text(res))
	}

	perms := ok(t, s, "permission_catalog", nil)["permissions"].([]any)
	byKey := map[string]map[string]any{}
	for _, p := range perms {
		m := p.(map[string]any)
		byKey[m["key"].(string)] = m
	}
	if len(perms) != len(domain.PermissionCatalog)+2 {
		t.Errorf("catalog has %d entries", len(perms))
	}
	view := byKey["people.view"]
	if view == nil || view["name"] != e.deps.PermissionTexts[domain.PermPeopleView].Name || view["name"] != "See people" ||
		view["description"] == "" || view["group"] != "people" || view["risk"] != false || view["module"] != nil {
		t.Errorf("people.view = %v", view)
	}
	if manage := byKey["people.manage"]; manage == nil || !reflect.DeepEqual(manage["implies"], []any{"people.view"}) {
		t.Errorf("people.manage = %v", manage)
	}
	open := byKey["module:gate.open"]
	if open == nil || open["module"] != "gate" || open["name"] != "Open the barrier" || open["description"] != "Press the button" ||
		open["group"] != "module" || open["risk"] != false || !reflect.DeepEqual(open["implies"], []any{}) {
		t.Errorf("module:gate.open = %v", open)
	}
	// No English name: the first language in sorted order.
	if cams := byKey["module:gate.cameras.view"]; cams == nil || cams["name"] != "Kameras" || cams["risk"] != true {
		t.Errorf("module:gate.cameras.view = %v", cams)
	}
}

func TestMCPRoleSave(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()

	// Creating: at once.
	out := ok(t, s, "role_save", map[string]any{"name": "Gardeners", "description": "The yard", "permissions": []string{"feed.publish"}})
	created, _ := out["role"].(map[string]any)
	if created == nil || out["proposal"] != nil || created["name"] != "Gardeners" || created["holders"] != float64(0) ||
		!reflect.DeepEqual(created["permissions"], []any{"feed.publish"}) {
		t.Fatalf("create = %v", out)
	}

	held := e.mkRole("News", domain.PermFeedPublish, domain.PermPollsManage)
	e.mkPerson("+380501234512", held.Key)
	// Narrowing a held role: at once.
	out = ok(t, s, "role_save", map[string]any{"id": held.ID, "name": "News desk", "permissions": []string{"feed.publish"}})
	if r, _ := out["role"].(map[string]any); r == nil || out["proposal"] != nil || r["name"] != "News desk" ||
		!reflect.DeepEqual(r["permissions"], []any{"feed.publish"}) || r["holders"] != float64(1) {
		t.Fatalf("narrow = %v", out)
	}
	// Widening a held role: a proposal, the role unchanged.
	out = ok(t, s, "role_save", map[string]any{"id": held.ID, "name": "News desk", "permissions": []string{"feed.publish", "pages.manage"},
		"note": "they write pages too"})
	prop, _ := out["proposal"].(map[string]any)
	if out["role"] != nil || prop == nil || prop["status"] != "pending" || !strings.HasPrefix(prop["admin_url"].(string), pubURL+"/admin/proposals/") {
		t.Fatalf("widen held = %v", out)
	}
	if r, _ := e.r.Roles.Get(ctx, held.ID); !slices.Equal(r.Permissions, []domain.Permission{domain.PermFeedPublish}) {
		t.Errorf("widened role at once: %v", r.Permissions)
	}
	got := ok(t, s, "proposal_get", map[string]any{"id": prop["id"]})
	if got["kind"] != domain.ProposalRoleSave || got["target"] != domain.RoleTarget(held.ID) || got["note"] != "they write pages too" ||
		got["preview"] == nil {
		t.Errorf("proposal_get = %v", got)
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if r, _ := e.r.Roles.Get(ctx, held.ID); !slices.Contains(r.Permissions, domain.PermPagesManage) {
		t.Errorf("applied: %v", r.Permissions)
	}
	// Widening a role nobody holds: at once.
	out = ok(t, s, "role_save", map[string]any{"id": created["id"], "name": "Gardeners", "permissions": []string{"feed.publish", "pages.manage"}})
	if r, _ := out["role"].(map[string]any); r == nil || out["proposal"] != nil || len(r["permissions"].([]any)) != 2 {
		t.Errorf("widen unheld = %v", out)
	}
	// What the agent may not give is a validation error.
	if res := call(t, s, "role_save", map[string]any{"name": "Everything", "permissions": []string{"*"}}); !res.IsError ||
		!strings.Contains(text(res), "validation failed") {
		t.Errorf("PermAll = %s", text(res))
	}
}

func TestMCPRoleDelete(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	free := e.mkRole("Free", domain.PermFeedPublish)
	held := e.mkRole("Held", domain.PermFeedPublish)
	person := e.mkPerson("+380501234512", held.Key)

	if out := ok(t, s, "role_delete", map[string]any{"id": free.ID}); out["deleted"] != true || out["proposal"] != nil {
		t.Errorf("delete unheld = %v", out)
	}
	if _, err := e.r.Roles.Get(ctx, free.ID); err == nil {
		t.Error("unheld role still there")
	}
	out := ok(t, s, "role_delete", map[string]any{"id": held.ID, "note": "unused"})
	prop, _ := out["proposal"].(map[string]any)
	if out["deleted"] != false || prop == nil || prop["status"] != "pending" {
		t.Fatalf("delete held = %v", out)
	}
	if _, err := e.r.Roles.Get(ctx, held.ID); err != nil || !e.holds(person.ID, held.Key) {
		t.Errorf("held role deleted at once: %v", err)
	}
	if l := namesPerson(text(call(t, s, "proposal_get", map[string]any{"id": prop["id"]})), person); l != nil {
		t.Errorf("role.delete proposal names the holder: %v", l)
	}
}

// withoutIDs is a proposal answer without what differs between two proposals anyway: the id and the link to it.
func withoutIDs(m map[string]any) map[string]any {
	out := maps.Clone(m)
	delete(out, "id")
	delete(out, "admin_url")
	delete(out, "created_at")
	return out
}

func TestMCPRoleAssignSameAnswer(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	news := e.mkRole("News", domain.PermFeedPublish)
	// The two phones differ only where the mask hides digits.
	known := e.mkPerson("+380501234512")
	const unknown = "+380509876512"

	rk, ru := call(t, s, "role_assign", map[string]any{"phone": known.Phone, "role_id": news.ID}),
		call(t, s, "role_assign", map[string]any{"phone": unknown, "role_id": news.ID})
	if rk.IsError || ru.IsError {
		t.Fatalf("role_assign = %s / %s", text(rk), text(ru))
	}
	for _, res := range []*mcp.CallToolResult{rk, ru} {
		if l := leaks(text(res), known); l != nil {
			t.Errorf("role_assign names the person (%v): %s", l, text(res))
		}
		if strings.Contains(text(res), "9876512") {
			t.Errorf("role_assign holds the full phone: %s", text(res))
		}
	}
	var ak, au map[string]any
	_ = json.Unmarshal([]byte(text(rk)), &ak)
	_ = json.Unmarshal([]byte(text(ru)), &au)
	if keys := slices.Sorted(maps.Keys(ak)); !slices.Equal(keys, []string{"proposal"}) || !slices.Equal(keys, slices.Sorted(maps.Keys(au))) {
		t.Fatalf("answers = %v / %v", ak, au)
	}
	pk, pu := ak["proposal"].(map[string]any), au["proposal"].(map[string]any)
	if pk["status"] != "pending" || !reflect.DeepEqual(withoutIDs(pk), withoutIDs(pu)) || pk["id"] == pu["id"] {
		t.Errorf("known %v, unknown %v", pk, pu)
	}
	for _, p := range []map[string]any{pk, pu} {
		res := call(t, s, "proposal_get", map[string]any{"id": p["id"]})
		var got map[string]any
		_ = json.Unmarshal([]byte(text(res)), &got)
		if res.IsError || got["kind"] != domain.ProposalRoleAssign || got["preview"] != nil || got["result"] != nil {
			t.Errorf("proposal_get = %s", text(res))
		}
		if l := namesPerson(text(res), known); l != nil {
			t.Errorf("proposal_get names the person (%v): %s", l, text(res))
		}
	}
	if body := text(call(t, s, "proposal_list", nil)); leaks(body, known) != nil {
		t.Errorf("proposal_list names the person: %s", body)
	}

	// Applied: the person holds the role; the agent still reads neither preview nor result.
	e.applyProposal(int64(pk["id"].(float64)))
	if !e.holds(known.ID, news.Key) {
		t.Fatal("applied, but the person lacks the role")
	}
	res := call(t, s, "proposal_get", map[string]any{"id": pk["id"]})
	var got map[string]any
	_ = json.Unmarshal([]byte(text(res)), &got)
	if got["status"] != "applied" || got["preview"] != nil || got["result"] != nil || namesPerson(text(res), known) != nil {
		t.Errorf("applied proposal_get = %s", text(res))
	}

	// An invalid phone is the agent's input error.
	if res := call(t, s, "role_assign", map[string]any{"phone": "not a phone", "role_id": news.ID}); !res.IsError ||
		!strings.Contains(text(res), "invalid input") {
		t.Errorf("invalid phone = %s", text(res))
	}
	// A role that does not exist: not found, whoever has the phone.
	if res := call(t, s, "role_assign", map[string]any{"phone": unknown, "role_id": news.ID, "until": "tomorrow"}); !res.IsError ||
		!strings.Contains(text(res), "RFC 3339") {
		t.Errorf("a malformed until = %s", text(res))
	}
	if res := call(t, s, "role_assign", map[string]any{"phone": unknown, "role_id": 9999}); !res.IsError || text(res) != "not found" {
		t.Errorf("no role = %s", text(res))
	}
}

// TestMCPRoleAssignOnePhone: the phone is read once, so its spellings are one target and the newer proposal replaces
// the older.
func TestMCPRoleAssignOnePhone(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	news := e.mkRole("News", domain.PermFeedPublish)
	var ids []any
	for _, phone := range []string{"+380 50 123 45 12", "+380501234512", "050 123 4512"} {
		ids = append(ids, ok(t, s, "role_assign", map[string]any{"phone": phone, "role_id": news.ID})["proposal"].(map[string]any)["id"])
	}
	var targets []any
	for i, id := range ids {
		got := ok(t, s, "proposal_get", map[string]any{"id": id})
		want := "superseded"
		if i == len(ids)-1 {
			want = "pending"
		}
		if got["status"] != want {
			t.Errorf("proposal %d: %v", i, got["status"])
		}
		if p, _ := got["payload"].(map[string]any); p["phone"] != domain.MaskPhone("+380501234512") {
			t.Errorf("payload %d = %v", i, got["payload"])
		}
		targets = append(targets, got["target"])
	}
	if targets[0] != targets[1] || targets[1] != targets[2] || strings.Contains(targets[0].(string), "1234512") {
		t.Errorf("targets = %v", targets)
	}
}

// TestMCPRoleAuditHidden: audit_list never shows role entries (they target a person), and a role.assign proposal's
// own entries carry no person.
func TestMCPRoleAuditHidden(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read", []string{domain.ScopeRoles}))
	news := e.mkRole("News", domain.PermFeedPublish)
	person := e.mkPerson("+380501234512")
	p := ok(t, s, "role_assign", map[string]any{"phone": person.Phone, "role_id": news.ID})["proposal"].(map[string]any)
	e.applyProposal(int64(p["id"].(float64)))
	ok(t, s, "role_save", map[string]any{"name": "Yard", "permissions": []string{"feed.publish"}})
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM audit_log WHERE action IN ('role.assigned', 'role.created')`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("role entries in the log = %d, %v", n, err)
	}

	res := call(t, s, "audit_list", map[string]any{"limit": 100})
	var out struct {
		Entries []struct {
			Action  string         `json:"action"`
			Target  string         `json:"target"`
			Details map[string]any `json:"details"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(text(res)), &out); err != nil {
		t.Fatal(text(res))
	}
	applied := 0
	for _, en := range out.Entries {
		if strings.HasPrefix(en.Action, "role.") || strings.HasPrefix(en.Target, "user:") {
			t.Errorf("audit_list shows %s %s", en.Action, en.Target)
		}
		if en.Action == domain.ActProposalApplied && en.Details["kind"] == domain.ProposalRoleAssign {
			applied++
		}
	}
	if applied != 1 {
		t.Errorf("proposal.applied entries for role.assign = %d", applied)
	}
	if l := leaks(text(res), person); l != nil {
		t.Errorf("audit_list names the person (%v): %s", l, text(res))
	}
	if res := call(t, s, "audit_list", map[string]any{"action": "role."}); !res.IsError {
		t.Error("audit_list read role entries")
	}
}

func TestMCPRoleUnassign(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	news := e.mkRole("News", domain.PermFeedPublish)
	holder := e.mkPerson("+380501234512", news.Key)

	unknown := call(t, s, "role_unassign", map[string]any{"phone": "+380509876512", "role_id": news.ID})
	held := call(t, s, "role_unassign", map[string]any{"phone": "050 123 4512", "role_id": news.ID})
	again := call(t, s, "role_unassign", map[string]any{"phone": holder.Phone, "role_id": news.ID})
	if unknown.IsError || text(unknown) != text(held) || text(held) != text(again) {
		t.Errorf("answers differ: %q / %q / %q", text(unknown), text(held), text(again))
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(text(held)), &out)
	if out["done"] != true || out["note"] != "If a person with this phone held the role, they no longer do." {
		t.Errorf("role_unassign = %s", text(held))
	}
	if e.holds(holder.ID, news.Key) {
		t.Error("the holder kept the role")
	}
	if res := call(t, s, "role_unassign", map[string]any{"phone": "nope", "role_id": news.ID}); !res.IsError ||
		!strings.Contains(text(res), "invalid input") {
		t.Errorf("invalid phone = %s", text(res))
	}

	// Administrator: never through an agent, whatever the tool.
	admin := e.adminRoleID()
	other, _ := e.r.Users.GetByPhone(ctx, "+380500000098")
	for name, args := range map[string]map[string]any{
		"role_unassign": {"phone": "+380500000098", "role_id": admin},
		"role_assign":   {"phone": "+380501234512", "role_id": admin},
		"role_save":     {"id": admin, "name": "Boss", "permissions": []string{}},
		"role_delete":   {"id": admin},
	} {
		res := call(t, s, name, args)
		if !res.IsError || text(res) != adminRefused {
			t.Errorf("%s on Administrator = %v %q", name, res.IsError, text(res))
		}
	}
	if !e.holds(other.ID, domain.RoleKeyAdmin) {
		t.Error("an Administrator lost the role")
	}
	if _, n, _ := e.deps.Proposals.List(ctx, domain.ProposalFilter{UserID: e.admin.ID}); n != 0 {
		t.Errorf("%d proposals made", n)
	}
}

// proposal_get shows a role.assign payload with the phone masked and the role id kept; no full phone anywhere.
func TestMCPRoleAssignPayloadMasked(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	news := e.mkRole("News", domain.PermFeedPublish)
	const phone = "+380509876512"
	p := ok(t, s, "role_assign", map[string]any{"phone": phone, "role_id": news.ID})["proposal"].(map[string]any)
	res := call(t, s, "proposal_get", map[string]any{"id": p["id"]})
	if res.IsError {
		t.Fatalf("proposal_get = %s", text(res))
	}
	var got map[string]any
	_ = json.Unmarshal([]byte(text(res)), &got)
	payload, _ := got["payload"].(map[string]any)
	if payload["phone"] != domain.MaskPhone(phone) || payload["role_id"] != float64(news.ID) {
		t.Errorf("payload = %v", got["payload"])
	}
	body := text(res)
	for _, full := range []string{phone, "380509876512", "+38 050 987 65 12"} {
		if strings.Contains(body, full) {
			t.Errorf("proposal_get holds the full phone %q: %s", full, body)
		}
	}
}

// role_unassign reads a phone written with spaces and dashes the same as its E.164 form.
func TestMCPRoleUnassignFormattedPhone(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	news := e.mkRole("News", domain.PermFeedPublish)
	holder := e.mkPerson("+380501234512", news.Key)
	res := call(t, s, "role_unassign", map[string]any{"phone": "+38 050-123-45-12", "role_id": news.ID})
	if res.IsError || e.holds(holder.ID, news.Key) {
		t.Errorf("role_unassign = %s, holder kept the role: %v", text(res), e.holds(holder.ID, news.Key))
	}
}

const residentsRefused = "the Residents role is held by every resident automatically: nobody gives, takes or deletes it; change only its permissions with role_save"

// TestMCPResidentsRole: an agent reads the Residents role and changes its permissions (a widening while anyone lives
// here is a proposal, a narrowing happens at once), but never deletes, gives or takes it.
func TestMCPResidentsRole(t *testing.T) {
	e := newEnv(t)
	s := e.rolesSession()
	gate := domain.ModuleManifest{Code: "gate", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Gate"},
		Events: []string{"install"}, Data: domain.ModuleData{Own: []string{"gate.*"}},
		Permissions: []domain.ModuleRolePermission{{Key: "open", Name: map[string]string{"en": "Open"}},
			{Key: "close", Name: map[string]string{"en": "Close"}}, {Key: "cams", Name: map[string]string{"en": "Cameras"}, Risk: true}}}
	e.must(e.r.InstalledModules.Save(ctx, domain.InstalledModule{Code: "gate", Version: "1.0.0", Manifest: gate,
		Source: `export function on_event() {}`, Enabled: true, InstalledAt: e.deps.Now(), UpdatedAt: e.deps.Now()}))
	house := domain.House{Name: "A"}
	e.must(e.r.Houses.Create(ctx, &house))
	flat := domain.Premise{HouseID: house.ID, Number: "1", Type: domain.PremiseApartment, SortKey: domain.PremiseSortKey("1"),
		Origin: domain.OriginMigrated}
	e.must(e.r.Premises.Create(ctx, &flat))
	sts, err := e.r.Statuses.List(ctx, false)
	e.must(err)
	person := e.mkPerson("+380501234512")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: person.ID, PremiseID: flat.ID, StatusID: sts[0].ID}))
	res, err := e.r.Roles.GetByKey(ctx, domain.RoleKeyResident)
	e.must(err)

	r := ok(t, s, "role_get", map[string]any{"id": res.ID})["role"].(map[string]any)
	if r["key"] != domain.RoleKeyResident || r["holders"] != float64(1) || r["system"] != true {
		t.Errorf("role_get = %v", r)
	}
	// Widening while someone lives here: a proposal; applied, the resident has it.
	out := ok(t, s, "role_save", map[string]any{"id": res.ID, "name": "Residents", "permissions": []string{"module:gate.open", "module:gate.close"}})
	prop, _ := out["proposal"].(map[string]any)
	if out["role"] != nil || prop == nil || prop["status"] != "pending" {
		t.Fatalf("widen = %v", out)
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if u, _ := e.r.Users.Get(ctx, person.ID); !u.Can("module:gate.close") || len(u.Roles) != 0 {
		t.Errorf("after the proposal: can %v, roles %v", u.Can("module:gate.close"), u.Roles)
	}
	// Narrowing: at once.
	out = ok(t, s, "role_save", map[string]any{"id": res.ID, "name": "Residents", "permissions": []string{"module:gate.open"}})
	if r, _ := out["role"].(map[string]any); r == nil || out["proposal"] != nil || !reflect.DeepEqual(r["permissions"], []any{"module:gate.open"}) {
		t.Errorf("narrow = %v", out)
	}
	// Core and risky permissions are refused.
	for _, p := range []string{"feed.publish", "module:gate.cams"} {
		if res := call(t, s, "role_save", map[string]any{"id": res.ID, "name": "Residents", "permissions": []string{p}}); !res.IsError ||
			!strings.Contains(text(res), "validation failed") {
			t.Errorf("role_save with %s = %s", p, text(res))
		}
	}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"role_delete", map[string]any{"id": res.ID}},
		{"role_assign", map[string]any{"phone": person.Phone, "role_id": res.ID}},
		{"role_unassign", map[string]any{"phone": person.Phone, "role_id": res.ID}},
	} {
		if got := call(t, s, c.tool, c.args); !got.IsError || !strings.Contains(text(got), residentsRefused) {
			t.Errorf("%s = %s", c.tool, text(got))
		}
	}
	if _, err := e.r.Roles.Get(ctx, res.ID); err != nil {
		t.Errorf("Residents gone: %v", err)
	}
}
