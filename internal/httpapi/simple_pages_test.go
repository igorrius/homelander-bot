package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// simplePage creates a page through the API, writes body into its draft and
// publishes it; it returns the page id.
func (e *apiEnv) simplePage(tok, slug, vis, body string) string {
	e.t.Helper()
	r := e.do("POST", "/api/v1/admin/simple-pages", map[string]any{"slug": slug, "visibility": vis, "title": map[string]string{"uk": "Правила чату"}}, tok, "")
	if r.Code != 201 {
		e.t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	j := r.json()
	page := j["page"].(map[string]any)
	draft := fmt.Sprint(j["draftId"])
	v := e.do("GET", "/api/v1/admin/simple-pages/versions/"+draft, nil, tok, "").json()
	if r := e.do("PATCH", "/api/v1/admin/simple-pages/versions/"+draft, map[string]any{"body": map[string]string{"uk": body}, "updatedAt": v["updatedAt"]}, tok, ""); r.Code != 200 {
		e.t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/admin/simple-pages/versions/"+draft+"/publish", nil, tok, ""); r.Code != 200 {
		e.t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
	return fmt.Sprint(page["id"])
}

func TestSimplePagesAdminCRUD(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	id := e.simplePage(tok, "rules", "public", "## 1. Загальне\n1. Будьте ввічливі")
	list := e.do("GET", "/api/v1/admin/simple-pages", nil, tok, "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"edition":1`) || !strings.Contains(list.Body.String(), `"title":"Правила чату"`) {
		t.Fatalf("list = %d %s", list.Code, list.Body)
	}
	pg := e.do("GET", "/api/v1/admin/simple-pages/"+id, nil, tok, "")
	if pg.Code != 200 || !strings.Contains(pg.Body.String(), `"status":"published"`) {
		t.Fatalf("page = %d %s", pg.Code, pg.Body)
	}
	if r := e.do("PATCH", "/api/v1/admin/simple-pages/"+id, map[string]any{"slug": "other"}, tok, ""); r.Code != 422 || !strings.Contains(r.Body.String(), "frozen") {
		t.Fatalf("frozen slug = %d %s", r.Code, r.Body)
	}
	d := e.do("POST", "/api/v1/admin/simple-pages/"+id+"/drafts", map[string]any{}, tok, "")
	if d.Code != 201 || !strings.Contains(d.Body.String(), "Будьте ввічливі") || !strings.Contains(d.Body.String(), `"outline"`) {
		t.Fatalf("new draft = %d %s", d.Code, d.Body)
	}
	vid := fmt.Sprint(d.json()["id"])
	if r := e.do("DELETE", "/api/v1/admin/simple-pages/versions/"+vid, nil, tok, ""); r.Code != 204 {
		t.Fatalf("delete draft = %d", r.Code)
	}
	if r := e.do("POST", "/api/v1/admin/simple-pages/"+id+"/unpublish", nil, tok, ""); r.Code != 204 {
		t.Fatalf("unpublish = %d", r.Code)
	}
	if r := e.do("DELETE", "/api/v1/admin/simple-pages/"+id, nil, tok, ""); r.Code != 204 {
		t.Fatalf("delete = %d", r.Code)
	}
}

func TestSimplePagesNonAdmin403(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000002"))
	if r := e.do("GET", "/api/v1/admin/simple-pages", nil, tok, ""); r.Code != 403 {
		t.Fatalf("resident = %d", r.Code)
	}
}

func TestDraftPatchConflict409(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	r := e.do("POST", "/api/v1/admin/simple-pages", map[string]any{"slug": "rules", "visibility": "public", "title": map[string]string{"uk": "П"}}, tok, "")
	draft := fmt.Sprint(r.json()["draftId"])
	if r := e.do("PATCH", "/api/v1/admin/simple-pages/versions/"+draft, map[string]any{"body": map[string]string{"uk": "x"}, "updatedAt": "2020-01-01T00:00:00Z"}, tok, ""); r.Code != 409 {
		t.Fatalf("stale = %d %s", r.Code, r.Body)
	}
}

func TestRenderEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	r := e.do("POST", "/api/v1/admin/simple-pages/render", map[string]any{"markdown": "## 3. A\n1. x\n\ntext\n\n1. y"}, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"id":"3.1"`) || !strings.Contains(r.Body.String(), `"duplicate_anchor"`) || !strings.Contains(r.Body.String(), `pm-num`) {
		t.Fatalf("render = %d %s", r.Code, r.Body)
	}
	big := strings.Repeat("a", 102401)
	if r := e.do("POST", "/api/v1/admin/simple-pages/render", map[string]any{"markdown": big}, tok, ""); r.Code != 422 {
		t.Fatalf("too big = %d", r.Code)
	}
}

func TestPublicReadGuest(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	e.simplePage(tok, "rules", "public", "1. a")
	e.simplePage(tok, "res", "residents", "1. a")
	e.simplePage(tok, "adm", "admins", "1. a")
	r := e.do("GET", "/api/v1/p/rules", nil, "", "")
	if r.Code != 200 || r.Header().Get("Cache-Control") != "public, max-age=30" {
		t.Fatalf("public = %d %q %s", r.Code, r.Header().Get("Cache-Control"), r.Body)
	}
	j := r.json()
	if j["edition"].(float64) != 1 || j["title"] != "Правила чату" || j["withdrawn"] != false || !strings.Contains(j["html"].(string), `id="r-1"`) {
		t.Fatalf("public body = %v", j)
	}
	if r := e.do("GET", "/api/v1/p/res", nil, "", ""); r.Code != 401 || r.errCode() != "needs_login" {
		t.Fatalf("residents guest = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/p/adm", nil, "", ""); r.Code != 404 {
		t.Fatalf("admins guest = %d", r.Code)
	}
	outsider := e.login(e.mkUser("+380500000003", func(u *domain.User) { u.IsResident = false }))
	if r := e.do("GET", "/api/v1/p/res", nil, outsider, ""); r.Code != 403 || r.errCode() != "residents_only" {
		t.Fatalf("residents outsider = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/p/res", nil, tok, ""); r.Code != 200 || r.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("residents admin = %d %q", r.Code, r.Header().Get("Cache-Control"))
	}
}

func TestPublicReadBadV(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	e.simplePage(tok, "rules", "public", "1. a")
	other := e.simplePage(tok, "other", "public", "1. b")
	// a second edition of "other", so v=2 exists there but not on "rules"
	d := e.do("POST", "/api/v1/admin/simple-pages/"+other+"/drafts", map[string]any{}, tok, "").json()
	e.do("POST", "/api/v1/admin/simple-pages/versions/"+fmt.Sprint(d["id"])+"/publish", nil, tok, "")
	for _, v := range []string{"abc", "0", "-1", "99", "2", "1.5"} {
		if r := e.do("GET", "/api/v1/p/rules?v="+v, nil, "", ""); r.Code != 404 {
			t.Fatalf("v=%s = %d %s", v, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/api/v1/p/rules?v=1", nil, "", ""); r.Code != 200 {
		t.Fatalf("v=1 = %d", r.Code)
	}
}

func TestPublicReadWithdrawn(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	id := e.simplePage(tok, "rules", "public", "1. a")
	e.do("POST", "/api/v1/admin/simple-pages/"+id+"/unpublish", nil, tok, "")
	if r := e.do("GET", "/api/v1/p/rules", nil, "", ""); r.Code != 404 {
		t.Fatalf("current = %d", r.Code)
	}
	r := e.do("GET", "/api/v1/p/rules?v=1", nil, "", "")
	if r.Code != 200 || r.json()["withdrawn"] != true || r.json()["current"] != nil {
		t.Fatalf("v=1 = %d %s", r.Code, r.Body)
	}
}

func TestVisibleForResident(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	e.simplePage(tok, "rules", "public", "1. a")
	e.simplePage(tok, "adm", "admins", "1. a")
	res := e.login(e.mkResident("+380500000002", e.apt(e.house, 2)))
	r := e.do("GET", "/api/v1/simple-pages/visible", nil, res, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"slug":"rules"`) || strings.Contains(r.Body.String(), "adm") {
		t.Fatalf("visible = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/simple-pages/visible", nil, "", ""); r.Code != 401 {
		t.Fatalf("guest = %d", r.Code)
	}
}

func TestSimplePagesModuleOffRoutes404(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	e.simplePage(tok, "rules", "public", "1. a")
	if r := e.do("PUT", "/api/v1/admin/modules/pages", map[string]any{"enabled": false}, tok, ""); r.Code != 200 {
		t.Fatalf("off = %d %s", r.Code, r.Body)
	}
	for _, p := range []string{"/api/v1/p/rules", "/api/v1/admin/simple-pages"} {
		if r := e.do("GET", p, nil, tok, ""); r.Code != 404 {
			t.Fatalf("%s = %d", p, r.Code)
		}
	}
}

func TestPagesSettingsAPI(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	id := e.simplePage(tok, "rules", "public", "1. a")
	r := e.do("PUT", "/api/v1/admin/simple-pages/settings", map[string]any{"defaultRulesPageId": id, "rulesOverrides": []any{}}, tok, "")
	if r.Code != 422 { // id is a string here: the body is not the expected JSON
		if r.Code != 400 {
			t.Fatalf("string id = %d", r.Code)
		}
	}
	var n int64
	_, _ = fmt.Sscan(id, &n)
	r = e.do("PUT", "/api/v1/admin/simple-pages/settings", map[string]any{"defaultRulesPageId": n, "rulesOverrides": []any{}}, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"defaultRulesPageId":`+id) {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	if g := e.do("GET", "/api/v1/admin/simple-pages/settings", nil, tok, ""); !strings.Contains(g.Body.String(), `"defaultRulesPageId":`+id) {
		t.Fatalf("get = %s", g.Body)
	}
}

func TestSimplePageSendAPI(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	id := e.simplePage(tok, "rules", "public", "1. a")
	l, err := e.api.Labels.Create(ctx, "residents", "", domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	r := e.do("POST", "/api/v1/admin/simple-pages/"+id+"/send", map[string]any{"labelIds": []int64{l.ID}, "text": "Правила", "pin": true}, tok, "")
	if r.Code != 200 || r.json()["destinations"].(float64) != 0 {
		t.Fatalf("send = %d %s", r.Code, r.Body)
	}
	if s := e.do("GET", "/api/v1/admin/simple-pages/"+id+"/send/history", nil, tok, ""); s.Code != 200 || !strings.HasPrefix(s.Body.String(), "[") {
		t.Fatalf("sends = %d %s", s.Code, s.Body)
	}
	e.do("POST", "/api/v1/admin/simple-pages/"+id+"/unpublish", nil, tok, "")
	if r := e.do("POST", "/api/v1/admin/simple-pages/"+id+"/send", map[string]any{"labelIds": []int64{l.ID}, "text": "x"}, tok, ""); r.Code != 409 {
		t.Fatalf("unpublished send = %d", r.Code)
	}
}
