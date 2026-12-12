package httpapi_test

import (
	"strings"
	"testing"
)

func TestResidentListHTTP(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	resident := e.login(e.mkUser("+380500000091"))
	for _, path := range []string{"/api/v1/admin/resident-list", "/api/v1/admin/applications/settings"} {
		if r := e.do("GET", path, nil, resident, ""); r.Code != 403 {
			t.Errorf("resident GET %s = %d", path, r.Code)
		}
	}
	file := []byte("phone;premise;note\n+380501112233;3;a\n12;3;b\n")
	r := uploadFile(e, tok, "/api/v1/admin/resident-list/import?dryRun=true", "file", file)
	if r.Code != 200 || r.json()["added"].(float64) != 1 || r.json()["errors"].(float64) != 1 {
		t.Fatalf("dry run = %d %s", r.Code, r.Body)
	}
	if r := uploadFile(e, tok, "/api/v1/admin/resident-list/import", "file", file); r.Code != 200 || r.json()["added"].(float64) != 1 {
		t.Fatalf("import = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", "/api/v1/admin/resident-list", nil, tok, "")
	items, _ := r.json()["items"].([]any)
	if r.Code != 200 || len(items) != 1 {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	row := items[0].(map[string]any)
	if row["phone"] != "+380 50 ••• ••33" || row["state"] != "waiting" || row["premise"].(map[string]any)["number"] != "3" {
		t.Errorf("row = %v", row)
	}
	if strings.Contains(r.Body.String(), "1112233") {
		t.Error("the list must not show the number whole")
	}
	if r := e.do("PUT", "/api/v1/admin/applications/settings", map[string]any{"pendingCap": 500}, tok, ""); r.Code != 200 ||
		r.json()["pendingCap"].(float64) != 500 {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/applications/settings", map[string]any{"pendingCap": 1}, tok, ""); r.Code != 422 {
		t.Errorf("tiny cap = %d", r.Code)
	}
	// The hours a stranger has to send the form: 1 by default, kept when left out, 0..72.
	if r := e.do("GET", "/api/v1/admin/applications/settings", nil, tok, ""); r.json()["joinFormHours"].(float64) != 1 {
		t.Errorf("default hours = %s", r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/applications/settings", map[string]any{"pendingCap": 500, "joinFormHours": 3}, tok, ""); r.Code != 200 ||
		r.json()["joinFormHours"].(float64) != 3 {
		t.Fatalf("hours = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/applications/settings", map[string]any{"pendingCap": 400}, tok, ""); r.Code != 200 ||
		r.json()["joinFormHours"].(float64) != 3 {
		t.Errorf("hours kept = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/applications/settings", map[string]any{"pendingCap": 400, "joinFormHours": 73}, tok, ""); r.Code != 422 {
		t.Errorf("too many hours = %d", r.Code)
	}
	if r := e.do("POST", "/api/v1/admin/resident-list/delete", map[string]any{"all": true}, tok, ""); r.Code != 200 ||
		r.json()["deleted"].(float64) != 1 {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/admin/applications/approve", map[string]any{"ids": []int64{}}, tok, ""); r.Code != 422 {
		t.Errorf("approve none = %d", r.Code)
	}
}
