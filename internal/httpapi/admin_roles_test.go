package httpapi_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestRoleEditorEndpoints: an Administrator creates, renames and deletes a role; the system role is refused.
func TestRoleEditorEndpoints(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000099", admin))

	r := e.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Editors", "description": "News",
		"permissions": []string{"feed.publish"}}, tok, "")
	if r.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	created := r.json()
	key, _ := created["key"].(string)
	if len(key) < 2 || key[:2] != "r_" || created["holders"] != float64(0) || created["name"] != "Editors" {
		t.Errorf("created = %v", created)
	}
	id := strconv.FormatInt(int64(created["id"].(float64)), 10)

	r = e.do("PATCH", "/api/v1/admin/roles/"+id, map[string]any{"name": "Writers", "description": "News",
		"permissions": []string{"feed.publish"}}, tok, "")
	if r.Code != http.StatusOK || r.json()["name"] != "Writers" {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}

	r = e.do("GET", "/api/v1/admin/roles", nil, tok, "")
	var found bool
	var list []map[string]any
	if err := jsonUnmarshal(r.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x["key"] == key {
			found = true
			if x["labelId"] == nil || x["name"] != "Writers" {
				t.Errorf("listed = %v", x)
			}
		}
	}
	if !found {
		t.Fatalf("role not listed: %s", r.Body)
	}

	if r = e.do("DELETE", "/api/v1/admin/roles/"+id, nil, tok, ""); r.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}

	adminRole, _ := e.r.Roles.GetByKey(ctx, domain.RoleKeyAdmin)
	r = e.do("PATCH", "/api/v1/admin/roles/"+strconv.FormatInt(adminRole.ID, 10),
		map[string]any{"name": "Boss", "description": "", "permissions": []string{"feed.publish"}}, tok, "")
	if r.Code != http.StatusForbidden || errCode(r) != "forbidden" {
		t.Errorf("patch admin = %d %s", r.Code, r.Body)
	}
}

// TestRoleEditorRefusesSentinel: "*" is never written into a role, even by an Administrator (a 422 validation
// answer with the field permissions).
func TestRoleEditorRefusesSentinel(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000099", admin))
	r := e.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Root", "description": "",
		"permissions": []string{"*"}}, tok, "")
	if r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sentinel = %d %s", r.Code, r.Body)
	}
	fields, _ := r.json()["error"].(map[string]any)["fields"].(map[string]any)
	if fields["permissions"] == nil {
		t.Errorf("fields = %v", fields)
	}
}

// TestPermissionCatalogEndpoint: the catalog in order, with groups, risk and implied keys.
func TestPermissionCatalogEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.holder("+380500000002", e.withRole("viewer", domain.PermPeopleView))
	r := e.do("GET", "/api/v1/admin/permissions", nil, tok, "")
	var list []struct {
		Key     string   `json:"key"`
		Group   string   `json:"group"`
		Risk    bool     `json:"risk"`
		Implies []string `json:"implies"`
	}
	if err := jsonUnmarshal(r.Body.Bytes(), &list); err != nil {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if len(list) != 39 || list[0].Key != "people.view" {
		t.Fatalf("catalog = %d entries, first %v", len(list), list[0])
	}
	risky := map[string]bool{"people.contacts": true, "people.erase": true, "roles.assign": true, "roles.manage": true,
		"modules.manage": true, "privacy.manage": true, "integrations.manage": true, "requests.manage": true,
		"signatures.manage": true, "meetings.manage": true, "meetings.votes": true, "people.notes": true, "property.sensitive": true}
	for _, p := range list {
		if p.Risk != risky[p.Key] || p.Implies == nil || p.Group == "" {
			t.Errorf("entry %+v", p)
		}
		if p.Key == "polls.manage" && (len(p.Implies) != 1 || p.Implies[0] != "polls.results.view") {
			t.Errorf("polls.manage implies %v", p.Implies)
		}
	}
}

// TestPermissionCatalogEndpointModules: after the core keys, every installed module's permissions with the module's
// code and name, their own names and their risk.
func TestPermissionCatalogEndpointModules(t *testing.T) {
	e := newAPIEnv(t)
	m := domain.ModuleManifest{Code: "gate", Version: "1.0.0", API: domain.ModuleAPI,
		Name: map[string]string{"en": "Gate"}, Events: []string{"install"},
		Data: domain.ModuleData{Own: []string{"gate.*"}},
		Permissions: []domain.ModuleRolePermission{
			{Key: "open", Name: map[string]string{"en": "Open the barrier"}},
			{Key: "cameras.view", Name: map[string]string{"en": "See the cameras"}, Risk: true},
		}}
	if err := e.r.InstalledModules.Save(ctx, domain.InstalledModule{Code: "gate", Version: "1.0.0", Manifest: m,
		Source: `export function on_event() {}`, Enabled: true, InstalledAt: e.now, UpdatedAt: e.now}); err != nil {
		t.Fatal(err)
	}
	_, tok := e.holder("+380500000002", e.withRole("viewer", domain.PermPeopleView))
	r := e.do("GET", "/api/v1/admin/permissions", nil, tok, "")
	var list []struct {
		Key        string            `json:"key"`
		Group      string            `json:"group"`
		Risk       bool              `json:"risk"`
		Implies    []string          `json:"implies"`
		Module     string            `json:"module"`
		ModuleName map[string]string `json:"moduleName"`
		Name       map[string]string `json:"name"`
	}
	if err := jsonUnmarshal(r.Body.Bytes(), &list); err != nil {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if len(list) != 41 {
		t.Fatalf("catalog = %d entries: %s", len(list), r.Body)
	}
	for _, p := range list[:39] {
		if p.Group == "module" || p.Module != "" || p.Name != nil {
			t.Errorf("core entry %+v", p)
		}
	}
	open, cams := list[39], list[40]
	if open.Key != "module:gate.open" || open.Group != "module" || open.Module != "gate" ||
		open.Name["en"] != "Open the barrier" || open.ModuleName["en"] != "Gate" || open.Risk ||
		open.Implies == nil || len(open.Implies) != 0 {
		t.Errorf("open = %+v", open)
	}
	if cams.Key != "module:gate.cameras.view" || cams.Group != "module" || !cams.Risk ||
		cams.Name["en"] != "See the cameras" {
		t.Errorf("cameras = %+v", cams)
	}
}

// TestRoleHoldersMaskNameless: a nameless holder is "#<id>" to a viewer without people.contacts.
func TestRoleHoldersMaskNameless(t *testing.T) {
	e := newAPIEnv(t)
	role := e.withRole("crew", domain.PermFeedPublish)
	holder, _ := e.holder("+380500000002", role)
	nameless := e.mkResident("+380500000003", e.apt(e.house, 3), func(u *domain.User) {
		u.FirstName, u.LastName = "", ""
		u.Roles = []domain.RoleRef{{ID: role.ID, Key: role.Key, Name: role.Name}}
	})
	_, tok := e.holder("+380500000004", e.withRole("viewer", domain.PermPeopleView))

	r := e.do("GET", "/api/v1/admin/roles/"+strconv.FormatInt(role.ID, 10)+"/holders", nil, tok, "")
	var list []map[string]any
	if err := jsonUnmarshal(r.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("holders = %d %s", r.Code, r.Body)
	}
	for _, x := range list {
		switch int64(x["id"].(float64)) {
		case nameless.ID:
			if x["name"] != "#"+strconv.FormatInt(nameless.ID, 10) || x["status"] != "active" {
				t.Errorf("nameless = %v", x)
			}
		case holder.ID:
			if x["name"] != "F L" {
				t.Errorf("holder = %v", x)
			}
		default:
			t.Errorf("unexpected %v", x)
		}
	}
}

// TestResidentsRoleEndpoints: Residents is listed second, automatic, with the residents as its holders count; its
// holders list is empty (the count says it); its permissions change, its name doesn't; it is never deleted or given.
func TestResidentsRoleEndpoints(t *testing.T) {
	e := newAPIEnv(t)
	boss := e.mkUser("+380500000099", admin)
	tok := e.login(boss)
	alice := e.mkResident("+380500000002", e.apt(e.house, 2))
	res, err := e.r.Roles.GetByKey(ctx, domain.RoleKeyResident)
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(res.ID, 10)

	var list []map[string]any
	if err := jsonUnmarshal(e.do("GET", "/api/v1/admin/roles", nil, tok, "").Body.Bytes(), &list); err != nil || len(list) < 2 {
		t.Fatalf("roles = %v, %v", list, err)
	}
	if x := list[1]; x["key"] != domain.RoleKeyResident || x["system"] != true || x["automatic"] != true || x["holders"] != float64(1) ||
		x["labelId"] != nil {
		t.Errorf("Residents = %v", x)
	}
	if list[0]["automatic"] != false {
		t.Errorf("Administrator = %v", list[0])
	}
	r := e.do("GET", "/api/v1/admin/roles/"+id+"/holders", nil, tok, "")
	if r.Code != http.StatusOK || r.Body.String() != "[]\n" {
		t.Errorf("holders = %d %q", r.Code, r.Body)
	}
	r = e.do("PATCH", "/api/v1/admin/roles/"+id, map[string]any{"name": "Мешканці", "permissions": []string{"feed.publish"}}, tok, "")
	if r.Code != http.StatusUnprocessableEntity {
		t.Errorf("patch with a core permission = %d %s", r.Code, r.Body)
	}
	r = e.do("PATCH", "/api/v1/admin/roles/"+id, map[string]any{"name": "Мешканці", "permissions": []string{}}, tok, "")
	if r.Code != http.StatusOK || r.json()["name"] != "Residents" {
		t.Errorf("patch = %d %s", r.Code, r.Body)
	}
	if r = e.do("DELETE", "/api/v1/admin/roles/"+id, nil, tok, ""); r.Code != http.StatusForbidden {
		t.Errorf("delete = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(alice.ID, 10)+"/roles", map[string]any{"roleId": res.ID}, tok, "")
	if r.Code != http.StatusForbidden {
		t.Errorf("assign = %d %s", r.Code, r.Body)
	}
}
