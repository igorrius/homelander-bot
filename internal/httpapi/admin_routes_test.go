package httpapi_test

import (
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

const routesGolden = "testdata/admin_route_permissions.txt"

// routeEnv is an API env with every optional part on, so that every admin route is served, and a fixture person
// (id 1, a resident without roles) for the routes that act on {id}.
func routeEnv(t *testing.T) *apiEnv {
	t.Helper()
	e := newAPIEnv(t)
	clock := func() time.Time { return e.now }
	silent := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	e.api.Runtime = &domain.ModuleRuntime{R: e.r, Now: clock, Engine: eng, Data: e.api.Data, Modules: e.api.Modules, Log: silent}
	e.api.Health = fakeSummary{}
	e.api.ServiceAccounts = &domain.ServiceAccountService{R: e.r, Now: clock, Data: e.api.Data}
	e.api.Fields = &domain.FieldService{R: e.r, Now: clock, Region: "UA", Property: e.api.Property}
	packs, err := privacy.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	p := &domain.PrivacyService{R: e.r, Now: clock, Modules: e.api.Modules, I18n: e.api.Users.I18n, Packs: packs,
		DefaultPack: "ua", Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://example.com",
		DefaultLocale: e.api.Users.DefaultLocale}
	if err := p.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	e.api.Privacy = p
	e.api.Requests = &domain.RequestService{R: e.r, Now: clock, Modules: e.api.Modules, Region: "UA"}
	e.api.Signatures = &domain.SignatureService{R: e.r, Now: clock, Modules: e.api.Modules}
	e.api.Meetings = &domain.MeetingService{R: e.r, Now: clock, Modules: e.api.Modules}
	e.api.Dashboard = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	e.rebuild()
	if fixture := e.mkResident("+380500000001", e.apt(e.house, 1)); fixture.ID != 1 {
		t.Fatalf("fixture person has id %d, want 1", fixture.ID)
	}
	return e
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// routeRequest is a request to an admin route pattern, its path parameters filled with 1.
func routeRequest(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	return method, pathParam.ReplaceAllString(path, "1")
}

// denied reports whether the answer is RequirePermission's refusal: 403 with the code permission_denied (a domain
// refusal of a route the person may use has its own code).
func denied(r resp) bool {
	if r.Code != http.StatusForbidden {
		return false
	}
	var v struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body.Bytes(), &v)
	return v.Error.Code == "permission_denied"
}

// sortedRoutes returns the admin route patterns of e in a fixed order.
func sortedRoutes(e *apiEnv) []string {
	routes := httpapi.AdminRoutePermissions(e.api)
	out := make([]string, 0, len(routes))
	for p := range routes {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// withRole stores a role holding perms and returns it.
func (e *apiEnv) withRole(key string, perms ...domain.Permission) domain.Role {
	e.t.Helper()
	role := domain.Role{Key: key, Name: key, Permissions: perms}
	if err := e.r.Roles.Create(ctx, &role); err != nil {
		e.t.Fatal(err)
	}
	return role
}

// holder stores an active person holding role, with a residency, and returns their session.
func (e *apiEnv) holder(phone string, role domain.Role) (domain.User, string) {
	e.t.Helper()
	u := e.mkResident(phone, e.apt(e.house, 2), func(u *domain.User) {
		u.Roles = []domain.RoleRef{{ID: role.ID, Key: role.Key, Name: role.Name}}
	})
	return u, e.login(u)
}

// goldenRoutes returns the route patterns of the golden file.
func goldenRoutes(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(routesGolden)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		pattern, _, ok := strings.Cut(l, " → ")
		if !ok {
			t.Fatalf("golden line %q has no →", l)
		}
		out = append(out, pattern)
	}
	return out
}

// TestEveryAdminRouteHasKnownPermission: every route names a catalog key or staff, and the routes the test env
// serves are exactly the golden file's: a route left out of the env (an optional part off) fails here, and so does
// a golden route the server does not answer (anonymous: 401, never 404 or 405).
func TestEveryAdminRouteHasKnownPermission(t *testing.T) {
	e := routeEnv(t)
	routes := httpapi.AdminRoutePermissions(e.api)
	golden := goldenRoutes(t)
	for _, pattern := range golden {
		if _, ok := routes[pattern]; !ok {
			t.Errorf("%s: in %s but not registered in the test env", pattern, routesGolden)
		}
		method, path := routeRequest(pattern)
		if r := e.do(method, path, nil, "", ""); r.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous = %d, want 401 (not served?)", pattern, r.Code)
		}
	}
	for pattern := range routes {
		if !slices.Contains(golden, pattern) {
			t.Errorf("%s: registered but not in %s", pattern, routesGolden)
		}
	}
	for pattern, p := range routes {
		if !strings.Contains(pattern, " /api/v1/admin/") {
			t.Errorf("%s: not an admin route", pattern)
		}
		if !domain.KnownPermission(p) || p == domain.PermAll {
			t.Errorf("%s: permission %q is not a catalog key or staff", pattern, p)
		}
	}
}

// TestAdminRoutePermissionsGolden: the access table of the admin panel. Every change of access shows in the diff of
// the golden file; go test -run AdminRoutePermissionsGolden -update rewrites it.
func TestAdminRoutePermissionsGolden(t *testing.T) {
	e := routeEnv(t)
	routes := httpapi.AdminRoutePermissions(e.api)
	var b strings.Builder
	for _, pattern := range sortedRoutes(e) {
		b.WriteString(pattern + " → " + string(routes[pattern]) + "\n")
	}
	if *update {
		if err := os.MkdirAll(filepath.Dir(routesGolden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(routesGolden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(routesGolden)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for _, l := range gotLines {
			if !slices.Contains(wantLines, l) {
				t.Errorf("+ %s", l)
			}
		}
		for _, l := range wantLines {
			if !slices.Contains(gotLines, l) {
				t.Errorf("- %s", l)
			}
		}
		t.Error("admin route permissions differ from " + routesGolden + " (run with -update after review)")
	}
}

// TestNoRoleGets403Everywhere: a resident without a role is refused every admin route, and nobody signed in gets 401.
func TestNoRoleGets403Everywhere(t *testing.T) {
	e := routeEnv(t)
	tok := e.login(e.mkResident("+380500000002", e.apt(e.house, 2)))
	for _, pattern := range sortedRoutes(e) {
		method, path := routeRequest(pattern)
		if r := e.do(method, path, nil, "", ""); r.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous = %d", pattern, r.Code)
		}
		if r := e.do(method, path, nil, tok, ""); !denied(r) {
			t.Errorf("%s without a role = %d %.120s", pattern, r.Code, r.Body)
		}
	}
}

// TestRoleSeesExactlyItsRoutes: a person holding one permission passes the check exactly on the routes of that
// permission, of what it implies and of staff, and is refused every other one.
func TestRoleSeesExactlyItsRoutes(t *testing.T) {
	for _, def := range domain.PermissionCatalog {
		t.Run(string(def.Key), func(t *testing.T) {
			t.Parallel()
			e := routeEnv(t)
			routes := httpapi.AdminRoutePermissions(e.api)
			_, tok := e.holder("+380500000002", e.withRole("r", def.Key))
			eff := domain.EffectivePerms([]domain.Permission{def.Key})
			for _, pattern := range sortedRoutes(e) {
				p := routes[pattern]
				allowed := p == domain.PermStaff || eff.Has(p)
				method, path := routeRequest(pattern)
				r := e.do(method, path, nil, tok, "")
				switch {
				case r.Code == http.StatusUnauthorized:
					t.Fatalf("%s = 401: the session ended", pattern)
				case allowed && denied(r):
					t.Errorf("%s (%s) refused", pattern, p)
				case !allowed && !denied(r):
					t.Errorf("%s (%s) = %d, want permission_denied", pattern, p, r.Code)
				}
			}
		})
	}
}

// TestAdministratorSeesAll: an Administrator passes the check on every admin route.
func TestAdministratorSeesAll(t *testing.T) {
	e := routeEnv(t)
	tok := e.login(e.mkUser("+380500000099", admin))
	for _, pattern := range sortedRoutes(e) {
		method, path := routeRequest(pattern)
		r := e.do(method, path, nil, tok, "")
		if r.Code == http.StatusUnauthorized {
			t.Fatalf("%s = 401: the session ended", pattern)
		}
		if denied(r) {
			t.Errorf("%s refused to an Administrator", pattern)
		}
	}
}

// TestRoleRemovedMidSession: a role taken away takes its routes at once; the person's next request has no access.
func TestRoleRemovedMidSession(t *testing.T) {
	e := newAPIEnv(t)
	adminTok := e.login(e.mkUser("+380500000099", admin))
	role := e.withRole("manager", domain.PermFeedPublish)
	mgr, tok := e.holder("+380500000002", role)
	if r := e.do("GET", "/api/v1/admin/feed/posts", nil, tok, ""); r.Code != http.StatusOK {
		t.Fatalf("manager before = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", "/api/v1/admin/users/"+itoa(mgr.ID)+"/roles/"+itoa(role.ID), nil, adminTok, ""); r.Code != http.StatusOK {
		t.Fatalf("unassign = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/feed/posts", nil, tok, ""); r.Code != http.StatusUnauthorized && r.Code != http.StatusForbidden {
		t.Errorf("manager after = %d, want 401 or 403", r.Code)
	}
}

// TestRoleEndpoints: the role list, and roles given and taken through the user card, under the role service's rules.
func TestRoleEndpoints(t *testing.T) {
	e := newAPIEnv(t)
	me := e.mkUser("+380500000099", admin)
	adminTok := e.login(me)
	role := e.withRole("manager", domain.PermFeedPublish)
	person := e.mkResident("+380500000002", e.apt(e.house, 2))

	r := e.do("GET", "/api/v1/admin/roles", nil, adminTok, "")
	var list []map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &list); r.Code != http.StatusOK || err != nil {
		t.Fatalf("roles = %d %s", r.Code, r.Body)
	}
	var keys []string
	for _, x := range list {
		keys = append(keys, x["key"].(string))
		if x["key"] == domain.RoleKeyAdmin && (x["system"] != true || len(x["permissions"].([]any)) != 1 || x["permissions"].([]any)[0] != "*") {
			t.Errorf("administrator = %v", x)
		}
		if x["key"] == "manager" && (x["system"] != false || x["name"] != "manager" || x["permissions"].([]any)[0] != "feed.publish") {
			t.Errorf("manager = %v", x)
		}
		for _, k := range []string{"id", "key", "name", "description", "system", "permissions"} {
			if _, ok := x[k]; !ok {
				t.Errorf("role %v has no %s", x["key"], k)
			}
		}
	}
	if !slices.Contains(keys, domain.RoleKeyAdmin) || !slices.Contains(keys, "manager") {
		t.Errorf("role keys = %v", keys)
	}

	path := "/api/v1/admin/users/" + itoa(person.ID) + "/roles"
	r = e.do("POST", path, map[string]any{"roleId": role.ID}, adminTok, "")
	if r.Code != http.StatusOK {
		t.Fatalf("assign = %d %s", r.Code, r.Body)
	}
	u := r.json()["user"].(map[string]any)
	roles, _ := u["roles"].([]any)
	if len(roles) != 1 || roles[0].(map[string]any)["key"] != "manager" || u["resident"] != true {
		t.Errorf("card after assign = %v", u)
	}
	if r := e.do("POST", path, map[string]any{}, adminTok, ""); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("assign without roleId = %d", r.Code)
	}
	if r := e.do("POST", path, map[string]any{"roleId": 9999}, adminTok, ""); r.Code != http.StatusNotFound {
		t.Errorf("assign unknown role = %d", r.Code)
	}
	// Nobody changes their own roles; the last Administrator keeps the role.
	admins, _ := e.r.Roles.GetByKey(ctx, domain.RoleKeyAdmin)
	if r := e.do("DELETE", "/api/v1/admin/users/"+itoa(me.ID)+"/roles/"+itoa(admins.ID), nil, adminTok, ""); r.Code != http.StatusForbidden || denied(r) {
		t.Errorf("own role = %d %s", r.Code, r.Body)
	}
	// A holder of the role (no roles.assign) may not give it.
	_, mgrTok := e.holder("+380500000003", role)
	if r := e.do("POST", path, map[string]any{"roleId": role.ID}, mgrTok, ""); !denied(r) {
		t.Errorf("assign without roles.assign = %d %s", r.Code, r.Body)
	}
	r = e.do("DELETE", path+"/"+itoa(role.ID), nil, adminTok, "")
	if r.Code != http.StatusOK || len(r.json()["user"].(map[string]any)["roles"].([]any)) != 0 {
		t.Errorf("unassign = %d %s", r.Code, r.Body)
	}
}

// TestMePermissions: /me carries the effective permissions (staff included; "*" for an Administrator), whether the
// person is a resident, and their roles; the old flags are gone.
func TestMePermissions(t *testing.T) {
	e := newAPIEnv(t)
	me := func(tok string) map[string]any {
		t.Helper()
		r := e.do("GET", "/api/v1/me", nil, tok, "")
		if r.Code != http.StatusOK {
			t.Fatalf("me = %d %s", r.Code, r.Body)
		}
		v := r.json()
		for _, gone := range []string{"isAdmin", "isResident", "isOperator"} {
			if _, ok := v[gone]; ok {
				t.Errorf("me still has %s: %v", gone, v)
			}
		}
		return v
	}
	adm := me(e.login(e.mkUser("+380500000099", admin)))
	if s, _ := json.Marshal(adm["permissions"]); string(s) != `["*"]` || adm["resident"] != false {
		t.Errorf("administrator = %v", adm)
	}
	if roles, _ := adm["roles"].([]any); len(roles) != 1 || roles[0].(map[string]any)["key"] != domain.RoleKeyAdmin ||
		roles[0].(map[string]any)["id"] == nil || roles[0].(map[string]any)["name"] == nil {
		t.Errorf("administrator roles = %v", adm["roles"])
	}
	_, mgrTok := e.holder("+380500000002", e.withRole("manager", domain.PermPollsManage))
	mgr := me(mgrTok)
	if s, _ := json.Marshal(mgr["permissions"]); string(s) != `["polls.manage","polls.results.view","staff"]` || mgr["resident"] != true {
		t.Errorf("manager = %v", mgr)
	}
	res := me(e.login(e.mkResident("+380500000003", e.apt(e.house, 3))))
	if s, _ := json.Marshal(res["permissions"]); string(s) != `[]` || res["resident"] != true {
		t.Errorf("resident = %v", res)
	}
	if s, _ := json.Marshal(res["roles"]); string(s) != `[]` {
		t.Errorf("resident roles = %s", s)
	}
}

// TestFirstAdminKeepsAdministrator: the bootstrap administrator's Administrator role cannot be taken away through
// the user card, even by another Administrator (409 first_admin).
func TestFirstAdminKeepsAdministrator(t *testing.T) {
	e := newAPIEnv(t)
	first := e.mkUser("+380500000001", admin, func(u *domain.User) { u.Source = domain.SourceBootstrap })
	adminTok := e.login(e.mkUser("+380500000099", admin))
	admins, err := e.r.Roles.GetByKey(ctx, domain.RoleKeyAdmin)
	if err != nil {
		t.Fatal(err)
	}
	r := e.do("DELETE", "/api/v1/admin/users/"+itoa(first.ID)+"/roles/"+itoa(admins.ID), nil, adminTok, "")
	if r.Code != http.StatusConflict || r.errCode() != "first_admin" {
		t.Errorf("remove from the first admin = %d %s", r.Code, r.Body)
	}
	if u, _ := e.r.Users.Get(ctx, first.ID); !u.IsAdministrator() {
		t.Error("the first admin lost Administrator")
	}
}

// TestFeedAssetsForPublishers: a news publisher uploads a post's photo through feed/assets without data.manage; the
// data space's own upload stays data.manage (R12).
func TestFeedAssetsForPublishers(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.holder("+380500000002", e.withRole("feed", domain.PermFeedPublish))
	r := uploadFile(e, tok, "/api/v1/admin/feed/assets", "file", pngBytes)
	if r.Code != http.StatusCreated || r.json()["url"] != "/api/v1/admin/assets/"+itoa(int64(r.json()["id"].(float64))) {
		t.Fatalf("feed upload = %d %s", r.Code, r.Body)
	}
	if r := uploadFile(e, tok, "/api/v1/admin/data/assets", "file", pngBytes); !denied(r) {
		t.Errorf("data upload by a publisher = %d %s", r.Code, r.Body)
	}
}
