package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestPremiseAreasPatchAndList(t *testing.T) {
	e, tok := adminEnv(t)
	id := e.apt(e.house, 2)
	path := fmt.Sprintf("/api/v1/admin/premises/%d", id)
	r := e.do("PATCH", path, map[string]any{"areaTotal": 4550, "areaLiving": 3000, "rooms": 2}, tok, "")
	p := r.json()["premise"].(map[string]any)
	if r.Code != 200 || p["areaTotal"] != float64(4550) || p["areaLiving"] != float64(3000) || p["rooms"] != float64(2) {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	r = e.do("PATCH", path, map[string]any{"areaLiving": nil, "notes": "x"}, tok, "")
	if p := r.json()["premise"].(map[string]any); p["areaLiving"] != nil || p["areaTotal"] != float64(4550) {
		t.Errorf("clear living = %s", r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"areaLiving": 5000}, tok, ""); r.Code != 422 || fieldOf(r, "areaLiving") != "more_than_total" {
		t.Errorf("living > total = %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"areaTotal": 45.5}, tok, ""); r.Code != 422 || fieldOf(r, "areaTotal") != "invalid" {
		t.Errorf("fractional hundredths = %d %s", r.Code, r.Body)
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/premises?area=known", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["areaTotal"] != float64(4550) {
		t.Errorf("area=known = %v", list)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/premises?area=missing", nil, tok, "")); total != 9 {
		t.Errorf("area=missing total = %v", total)
	}
	if r := e.do("GET", "/api/v1/admin/premises?area=maybe", nil, tok, ""); r.Code != 422 {
		t.Errorf("bad area filter = %d", r.Code)
	}
	a := e.do("GET", "/api/v1/admin/stock/areas", nil, tok, "").json()
	houses := a["houses"].([]any)
	h := houses[0].(map[string]any)
	tot := a["total"].(map[string]any)
	if len(houses) != 1 || h["houseName"] != "1" || h["areaTotal"] != float64(4550) || h["withArea"] != float64(1) ||
		h["apartmentAverage"] != float64(4550) || tot["premises"] != float64(10) {
		t.Errorf("areas = %v", a)
	}
}

func TestPremisesImportExport(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("GET", "/api/v1/admin/premises/export.csv?lang=uk", nil, tok, "")
	if r.Code != 200 || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/csv") ||
		!strings.Contains(r.Header().Get("Content-Disposition"), "attachment") ||
		!strings.HasPrefix(r.Body.String(), "\ufeffбудинок;під'їзд;номер;") || strings.Count(r.Body.String(), "\n") != 11 {
		t.Fatalf("export = %d %v %q", r.Code, r.Header(), r.Body.String())
	}
	file := []byte("house;number;area_total\n1;3;45,5\n1;Н-1;10\nX;1;10\n")
	r = uploadFile(e, tok, "/api/v1/admin/premises/import?dryRun=true", "file", file)
	v := r.json()
	if r.Code != 200 || v["dryRun"] != true || v["updated"] != float64(1) || v["skipped"] != float64(2) {
		t.Fatalf("dry run = %d %s", r.Code, r.Body)
	}
	lines := v["lines"].([]any)
	l0, l1 := lines[0].(map[string]any), lines[1].(map[string]any)
	if l0["outcome"] != "update" || l0["line"] != float64(2) || l0["before"] == nil || l0["after"].(map[string]any)["areaTotal"] != float64(4550) ||
		l1["errors"].(map[string]any)["type"] != "required" {
		t.Errorf("lines = %v", lines)
	}
	if p := e.do("GET", fmt.Sprintf("/api/v1/admin/premises/%d", e.apt(e.house, 3)), nil, tok, "").json()["premise"].(map[string]any); p["areaTotal"] != nil {
		t.Errorf("dry run wrote %v", p)
	}
	r = uploadFile(e, tok, "/api/v1/admin/premises/import", "file", file)
	if r.Code != 200 || r.json()["dryRun"] != false || r.json()["updated"] != float64(1) {
		t.Fatalf("apply = %d %s", r.Code, r.Body)
	}
	if p := e.do("GET", fmt.Sprintf("/api/v1/admin/premises/%d", e.apt(e.house, 3)), nil, tok, "").json()["premise"].(map[string]any); p["areaTotal"] != float64(4550) {
		t.Errorf("apply did not write: %v", p)
	}
	if r := uploadFile(e, tok, "/api/v1/admin/premises/import?dryRun=true", "file", []byte("house,floor\n1,2\n")); r.Code != 422 || fieldOf(r, "file") != "columns" {
		t.Errorf("no number column = %d %s", r.Code, r.Body)
	}
	resident := e.login(e.mkUser("+380500000003"))
	if r := uploadFile(e, resident, "/api/v1/admin/premises/import?dryRun=true", "file", file); r.Code != 403 {
		t.Errorf("resident import = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/premises/export.csv", nil, resident, ""); r.Code != 403 {
		t.Errorf("resident export = %d", r.Code)
	}
}

func TestPremisesStatsHaveArea(t *testing.T) {
	e, tok := adminEnv(t)
	e.do("PATCH", fmt.Sprintf("/api/v1/admin/premises/%d", e.apt(e.house, 1)), map[string]any{"areaTotal": 4550}, tok, "")
	r := e.do("GET", "/api/v1/public/data/premises.stats", nil, "", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"area_total":45.5`) {
		t.Errorf("premises.stats = %d %s", r.Code, r.Body)
	}
}
