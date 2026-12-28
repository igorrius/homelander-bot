package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/samples"
)

const testSign = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 170"><text data-fit="90">{{number}}</text>` +
	`<rect data-qr="" x="10" y="10" width="50" height="50" fill="#111111"/></svg>`

func TestDoorbellHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	flat := e.apt(e.house, 1)
	o := e.login(e.mkResident("+380500000001", flat))
	other := e.login(e.mkResident("+380500000002", e.apt(e.house, 2)))
	const admin, me, pub = "/api/v1/admin/doorbell", "/api/v1/me/doorbell", "/api/v1/public/car-qr/"
	want := func(code int, method, path string, body any, who string) map[string]any {
		t.Helper()
		r := e.do(method, path, body, who, "")
		if r.Code != code {
			t.Fatalf("%s %s = %d %s, want %d", method, path, r.Code, r.Body, code)
		}
		if code == 204 || strings.HasPrefix(r.Body.String(), "[") {
			return nil
		}
		return r.json()
	}
	if r := e.do("GET", me, nil, o, ""); r.Code < 400 {
		t.Fatalf("while off = %d", r.Code)
	}
	want(200, "PUT", "/api/v1/admin/modules/doorbell", map[string]any{"enabled": true}, tok)
	want(403, "GET", admin, nil, o)

	page := want(200, "GET", admin, nil, tok)
	if len(page["points"].([]any)) != 0 || len(page["free"].([]any)) == 0 {
		t.Fatalf("page = %v", page)
	}
	id := want(201, "POST", admin+"/points", map[string]any{"houseId": e.house.ID}, tok)["id"]
	want(409, "POST", admin+"/points", map[string]any{"houseId": e.house.ID}, tok)
	want(422, "POST", admin+"/points", map[string]any{}, tok)
	point := fmt.Sprintf("%s/points/%v", admin, id)
	want(422, "PATCH", point, map[string]any{"name": "Gate"}, tok) // a house is named by the housing stock
	sign := want(200, "GET", point+"/sign?lang=en", nil, tok)
	_, code, _ := strings.Cut(sign["link"].(string), domain.VehicleQRPath)
	if len(sign["templates"].([]any)) != 4 || len(sign["modules"].([]any)) < 21 {
		t.Fatalf("sign = %v", sign["values"])
	}
	if p := want(200, "GET", pub+code+"?lang=en", nil, ""); p["kind"] != "door" || p["place"] == "" || p["botLink"] != "https://t.me/test_bot?start=door_"+code {
		t.Fatalf("public page = %v", p)
	}
	want(204, "POST", point+"/replace", nil, tok)
	want(404, "GET", pub+code, nil, "")

	mine := fmt.Sprintf("%s/%d", me, flat)
	want(404, "GET", mine+"/sign", nil, o)
	want(404, "POST", mine+"/qr", map[string]any{}, other)
	want(204, "POST", mine+"/qr", map[string]any{}, o)
	want(404, "GET", mine+"/sign", nil, other)
	if s := want(200, "GET", mine+"/sign?lang=en", nil, o); s["values"].(map[string]any)["number"] != "1" {
		t.Fatalf("flat's sign = %v", s["values"])
	}
	want(204, "PUT", mine+"/ring", map[string]any{"ring": false}, o)
	d := want(200, "GET", me, nil, o)["doors"].([]any)[0].(map[string]any)
	if d["rings"] != false || d["choice"] != false || d["qrLink"] == "" {
		t.Fatalf("door = %v", d)
	}
	want(204, "PUT", mine+"/ring", map[string]any{"ring": nil}, o)
	want(204, "POST", mine+"/mute", map[string]any{}, o)
	want(204, "DELETE", mine+"/qr", nil, o)
	want(404, "POST", "/api/v1/me/door-calls/99/answer", map[string]any{"answer": "coming"}, o)

	want(200, "PUT", admin+"/settings", map[string]any{"callsPerDay": 5}, tok)
	want(422, "PUT", admin+"/settings", map[string]any{"callsPerDay": 0}, tok)

	const signs = "/api/v1/admin/signs"
	in := map[string]any{"name": "Ours", "kind": "flat", "houseId": 0, "enabled": true, "svg": strings.Replace(testSign, "<text", "<script/><text", 1)}
	if bad := want(422, "POST", signs, in, tok); !strings.Contains(fmt.Sprint(bad), "script") {
		t.Fatalf("why = %v", bad)
	}
	in["svg"] = testSign
	own := want(200, "POST", signs, in, tok)
	in["enabled"] = false
	want(200, "PUT", fmt.Sprintf("%s/%v", signs, own["id"]), in, tok)
	list := want(200, "GET", signs+"?lang=en", nil, tok)
	if n := len(list["items"].([]any)); n != 9 || len(list["samples"].(map[string]any)) != 2 {
		t.Fatalf("designs = %d", n)
	}
	want(204, "DELETE", fmt.Sprintf("%s/%v", signs, own["id"]), nil, tok)
	want(204, "DELETE", point, nil, tok)
}

// Actions at a point: an admin offers them, a resident offers them at their own flat, and only what a module declares.
func TestDoorbellActionsHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	flat := e.apt(e.house, 1)
	o := e.login(e.mkResident("+380500000001", flat))
	other := e.login(e.mkResident("+380500000002", e.apt(e.house, 2)))
	const admin, me = "/api/v1/admin/doorbell", "/api/v1/me/doorbell"
	want := func(code int, method, path string, body any, who string) string {
		t.Helper()
		r := e.do(method, path, body, who, "")
		if r.Code != code {
			t.Fatalf("%s %s = %d %s, want %d", method, path, r.Code, r.Body, code)
		}
		return r.Body.String()
	}
	want(200, "PUT", "/api/v1/admin/modules/doorbell", map[string]any{"enabled": true}, tok)
	var m domain.ModuleManifest
	if err := json.Unmarshal(samples.GateManifest, &m); err != nil {
		t.Fatal(err)
	}
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	e.api.Runtime = &domain.ModuleRuntime{R: e.r, Now: func() time.Time { return e.now }, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Doors.Runtime = e.api.Runtime
	e.rebuild()
	if _, err := e.api.Runtime.Install(ctx, m, samples.GateSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if page := want(200, "GET", admin, nil, tok); !strings.Contains(page, `"offered":[{`) {
		t.Fatalf("nothing offered: %s", page)
	}
	want(201, "POST", admin+"/points", map[string]any{"name": "Barrier"}, tok)
	open := []map[string]any{{"module": "gate", "action": "open", "opens": true}}
	want(204, "PUT", admin+"/points/1/use", map[string]any{"rings": false, "actions": open}, tok)
	if page := want(200, "GET", admin, nil, tok); !strings.Contains(page, `"rings":false`) || !strings.Contains(page, `"opens":true`) {
		t.Fatalf("page = %s", page)
	}
	want(422, "PUT", admin+"/points/1/use", map[string]any{"rings": false, "actions": []any{}}, tok)
	want(422, "PUT", admin+"/points/1/use", map[string]any{"rings": true, "actions": []map[string]any{{"module": "gate", "action": "close"}}}, tok)
	want(403, "PUT", admin+"/points/1/use", map[string]any{"rings": false, "actions": open}, o)

	mine := fmt.Sprintf("%s/%d", me, flat)
	want(204, "POST", mine+"/qr", map[string]any{}, o)
	want(404, "PUT", mine+"/actions", map[string]any{"actions": open}, other)
	want(404, "POST", "/api/v1/me/door-calls/99/open", map[string]any{"key": "gate.open"}, o)
}
