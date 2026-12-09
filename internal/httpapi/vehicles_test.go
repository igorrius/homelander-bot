package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestVehiclesHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	resA := e.mkUser("+380500000001", func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Koval" })
	a := e.login(resA)
	b := e.login(e.mkUser("+380500000002"))

	// Off in a new community.
	if r := e.do("GET", "/api/v1/me/vehicles", nil, a, ""); r.Code != 404 || r.errCode() != "module_disabled" {
		t.Fatalf("off = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/modules/vehicles", map[string]any{"enabled": true}, tok, ""); r.Code != 200 {
		t.Fatalf("turn on = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/vehicles", nil, "", ""); r.Code != 401 {
		t.Fatalf("guest = %d", r.Code)
	}
	r := e.do("POST", "/api/v1/me/vehicles", map[string]any{"name": "Skoda", "plate": "аа 1234 вв"}, a, "")
	if r.Code != 201 || r.json()["plateNorm"] != "AA1234BB" || r.json()["plate"] != "аа 1234 вв" {
		t.Fatalf("add = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	if r := e.do("POST", "/api/v1/me/vehicles", map[string]any{"plate": "AA-1234-BB"}, a, ""); r.Code != 422 {
		t.Fatalf("duplicate = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/vehicles", nil, a, ""); r.Code != 200 || len(r.jsonList()) != 1 {
		t.Fatalf("mine = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/vehicles", nil, b, ""); r.Code != 200 || len(r.jsonList()) != 0 {
		t.Fatalf("someone else's list = %d %s", r.Code, r.Body)
	}
	path := fmt.Sprintf("/api/v1/me/vehicles/%d", id)
	if r := e.do("PATCH", path, map[string]any{"plate": "XX0000XX"}, b, ""); r.Code != 404 {
		t.Fatalf("someone else's patch = %d", r.Code)
	}
	if r := e.do("DELETE", path, nil, b, ""); r.Code != 404 {
		t.Fatalf("someone else's delete = %d", r.Code)
	}
	if r := e.do("PATCH", path, map[string]any{"name": "Octavia", "plate": "AA 1234 BB"}, a, ""); r.Code != 200 || r.json()["name"] != "Octavia" {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}

	// Admins only, searching by plate or by name.
	if r := e.do("GET", "/api/v1/admin/vehicles", nil, a, ""); r.Code != 403 {
		t.Fatalf("resident lists all = %d", r.Code)
	}
	r = e.do("GET", "/api/v1/admin/vehicles?q=1234", nil, tok, "")
	list, total := items(t, r)
	if r.Code != 200 || total != 1 {
		t.Fatalf("admin search = %d %s", r.Code, r.Body)
	}
	if owner := list[0].(map[string]any)["owner"].(map[string]any); owner["firstName"] != "Olena" || int64(owner["id"].(float64)) != resA.ID {
		t.Fatalf("owner = %v", owner)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/vehicles?q=nobody", nil, tok, "")); total != 0 {
		t.Fatalf("no match = %v", total)
	}
	if r := e.do("GET", "/api/v1/admin/vehicles?limit=x", nil, tok, ""); r.Code != 422 {
		t.Fatalf("bad limit = %d", r.Code)
	}
	if r := e.do("PATCH", fmt.Sprintf("/api/v1/admin/vehicles/%d", id), map[string]any{"plate": ""}, tok, ""); r.Code != 422 {
		t.Fatalf("admin empty plate = %d", r.Code)
	}
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/vehicles/%d", id), nil, tok, ""); r.Code != 204 {
		t.Fatalf("admin delete = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", path, nil, a, ""); r.Code != 404 {
		t.Fatalf("delete gone = %d", r.Code)
	}
}
