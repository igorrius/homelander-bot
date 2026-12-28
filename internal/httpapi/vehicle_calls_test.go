package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestVehicleCallsHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	owner := e.mkResident("+380500000001", e.apt(e.house, 1), func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Koval" })
	o := e.login(owner)
	c := e.login(e.mkResident("+380500000002", e.apt(e.house, 2), func(u *domain.User) { u.FirstName, u.LastName = "Ivan", "Bondar" }))

	call := map[string]any{"plate": "AA1234BB", "reason": "blocking"}
	if r := e.do("POST", "/api/v1/me/vehicle-calls", call, c, ""); r.Code != 404 || r.errCode() != "module_disabled" {
		t.Fatalf("off = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/modules/vehicles", map[string]any{"enabled": true}, tok, ""); r.Code != 200 {
		t.Fatalf("turn on = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/vehicle-calls", call, c, ""); r.Code != 422 || fieldOf(r, "plate") != "not_registered" {
		t.Fatalf("unknown plate = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/vehicles", map[string]any{"plate": "aa 1234 bb"}, o, ""); r.Code != 201 {
		t.Fatalf("add = %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/v1/me/vehicle-calls", call, c, "")
	if r.Code != 201 || r.json()["owners"].(float64) != 1 || r.json()["state"] != "open" {
		t.Fatalf("call = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	if r := e.do("POST", "/api/v1/me/vehicle-calls", call, c, ""); r.Code != 429 {
		t.Fatalf("again at once = %d %s", r.Code, r.Body)
	}

	r = e.do("GET", "/api/v1/me/vehicle-calls", nil, o, "")
	in := r.json()["incoming"].([]any)
	if r.Code != 200 || len(in) != 1 {
		t.Fatalf("incoming = %d %s", r.Code, r.Body)
	}
	got := in[0].(map[string]any)
	if got["caller"].(map[string]any)["name"] != "Ivan Bondar" || len(got["answers"].([]any)) != 4 || got["carPlate"] != "AA1234BB" {
		t.Fatalf("incoming call = %v", got)
	}

	answer := fmt.Sprintf("/api/v1/me/vehicle-calls/%d/answer", id)
	if r := e.do("POST", answer, map[string]any{"answer": "coming"}, c, ""); r.Code != 404 {
		t.Fatalf("caller answers own call = %d", r.Code)
	}
	if r := e.do("POST", answer, map[string]any{"answer": "maybe"}, o, ""); r.Code != 422 {
		t.Fatalf("bad answer = %d", r.Code)
	}
	if r := e.do("POST", answer, map[string]any{"answer": "phone"}, o, ""); r.Code != 204 {
		t.Fatalf("phone = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", answer, map[string]any{"answer": "coming"}, o, ""); r.Code != 409 || r.errCode() != "call_closed" {
		t.Fatalf("after phone = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", "/api/v1/me/vehicle-calls", nil, c, "")
	out := r.json()["outgoing"].([]any)[0].(map[string]any)
	if by := out["answeredBy"].(map[string]any); by["name"] != "Olena Koval" || by["phone"] != owner.Phone || out["answer"] != "phone" {
		t.Fatalf("outgoing = %v", out)
	}

	// The admins' log and settings.
	if r := e.do("GET", "/api/v1/admin/vehicle-calls", nil, o, ""); r.Code != 403 {
		t.Fatalf("resident log = %d", r.Code)
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/vehicle-calls", nil, tok, ""))
	if total != 1 {
		t.Fatalf("log total = %v", total)
	}
	logged := list[0].(map[string]any)
	if logged["caller"].(map[string]any)["name"] != "Ivan Bondar" || logged["owners"].([]any)[0].(map[string]any)["answer"] != "phone" {
		t.Fatalf("log = %v", logged)
	}
	r = e.do("GET", "/api/v1/admin/vehicles/settings", nil, tok, "")
	if r.Code != 200 || r.json()["callMinutes"].(float64) != 60 || r.json()["escalateTo"] != "admins" {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	set := r.json()
	set["escalateTo"] = "label"
	if r := e.do("PUT", "/api/v1/admin/vehicles/settings", set, tok, ""); r.Code != 422 || fieldOf(r, "escalateLabelId") != "invalid" {
		t.Fatalf("label without id = %d %s", r.Code, r.Body)
	}
	set["escalateTo"], set["callsPerHour"] = "none", 3
	if r := e.do("PUT", "/api/v1/admin/vehicles/settings", set, tok, ""); r.Code != 200 || r.json()["callsPerHour"].(float64) != 3 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}

	// The register as CSV: admins only, no phones, audited.
	if r := e.do("GET", "/api/v1/admin/vehicles/export.csv", nil, o, ""); r.Code != 403 {
		t.Fatalf("resident export = %d", r.Code)
	}
	r = e.do("GET", "/api/v1/admin/vehicles/export.csv?lang=en", nil, tok, "")
	if body := r.Body.String(); r.Code != 200 || !strings.Contains(body, "AA1234BB,,Olena Koval") || strings.Contains(body, owner.Phone) {
		t.Fatalf("export = %d %q", r.Code, body)
	}
}

func TestVehicleQRHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	o := e.login(e.mkResident("+380500000001", e.apt(e.house, 1)))
	other := e.login(e.mkResident("+380500000002", e.apt(e.house, 2)))
	if r := e.do("PUT", "/api/v1/admin/modules/vehicles", map[string]any{"enabled": true}, tok, ""); r.Code != 200 {
		t.Fatalf("turn on = %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/v1/me/vehicles", map[string]any{"plate": "AA1234BB"}, o, "")
	qr := fmt.Sprintf("/api/v1/me/vehicles/%d/qr", int64(r.json()["id"].(float64)))
	if r := e.do("POST", qr, map[string]any{}, o, ""); r.Code != 403 {
		t.Fatalf("while off = %d %s", r.Code, r.Body)
	}
	set := e.do("GET", "/api/v1/admin/vehicles/settings", nil, tok, "").json()
	if set["qrCalls"] != false || set["qrCallerPerDay"].(float64) != 3 || set["qrCarPerDay"].(float64) != 10 {
		t.Fatalf("defaults = %v", set)
	}
	set["qrCalls"] = true
	if r := e.do("PUT", "/api/v1/admin/vehicles/settings", set, tok, ""); r.Code != 200 {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", qr, map[string]any{}, other, ""); r.Code != 404 {
		t.Fatalf("another's car = %d", r.Code)
	}
	r = e.do("POST", qr, map[string]any{}, o, "")
	link, _ := r.json()["qrLink"].(string)
	_, code, ok := strings.Cut(link, domain.VehicleQRPath)
	if r.Code != 200 || !ok || r.json()["qrOn"] != true {
		t.Fatalf("make = %d %s", r.Code, r.Body)
	}
	for _, layout := range []string{"card", "sticker", "sheet"} {
		if r := e.do("GET", qr+"/"+layout+"?lang=uk", nil, o, ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "%PDF") {
			t.Fatalf("print %s = %d", layout, r.Code)
		}
	}
	if r := e.do("GET", qr+"/poster", nil, o, ""); r.Code != 422 {
		t.Fatalf("unknown layout = %d", r.Code)
	}
	if r := e.do("GET", qr+"/card", nil, other, ""); r.Code != 404 {
		t.Fatalf("another's print = %d", r.Code)
	}
	pub := "/api/v1/public/car-qr/"
	r = e.do("GET", pub+code, nil, "", "")
	if r.Code != 200 || r.json()["botLink"] != "https://t.me/test_bot?start=car_"+code || strings.Contains(r.Body.String(), "1234") {
		t.Fatalf("page = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", qr, nil, o, ""); r.Code != 204 {
		t.Fatalf("turn off = %d %s", r.Code, r.Body)
	}
	for _, c := range []string{code, "nosuchcode"} {
		if r := e.do("GET", pub+c, nil, "", ""); r.Code != 404 {
			t.Fatalf("dead %q = %d", c, r.Code)
		}
	}
}
