package httpapi_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func zipNames(t *testing.T, body []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	var out []string
	for _, f := range zr.File {
		out = append(out, f.Name)
	}
	return out
}

func TestExportRoutesAdminOnly(t *testing.T) {
	e, admTok := adminEnv(t)
	ownedFlat(t, e, admTok)
	r := e.do("POST", "/api/v1/admin/property/exports", map[string]any{"lang": "en"}, admTok, "")
	if r.Code != 202 {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	e.api.Property.WaitExports()
	token := r.json()["token"].(string)
	resident := e.login(e.mkUser("+380500000077"))
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/property/export/estimate"},
		{"GET", "/api/v1/admin/property/export.zip"},
		{"POST", "/api/v1/admin/property/exports"},
		{"GET", "/api/v1/admin/property/exports"},
		{"GET", "/api/v1/admin/property/exports/" + token + "/file"},
		{"DELETE", "/api/v1/admin/property/exports/" + token},
	} {
		if r := e.do(rt.method, rt.path, nil, resident, ""); r.Code != 403 || bytes.HasPrefix(r.Body.Bytes(), []byte("PK")) {
			t.Errorf("%s %s as a resident = %d", rt.method, rt.path, r.Code)
		}
		if r := e.do(rt.method, rt.path, nil, "", ""); r.Code != 401 {
			t.Errorf("%s %s signed out = %d", rt.method, rt.path, r.Code)
		}
	}
	// The export is still there for the admin: nothing above touched it.
	if r := e.do("GET", "/api/v1/admin/property/exports/"+token+"/file", nil, admTok, ""); r.Code != 200 {
		t.Errorf("admin download = %d", r.Code)
	}
}

func TestExportDownloadHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	ownedFlat(t, e, tok)
	est := e.do("GET", fmt.Sprintf("/api/v1/admin/property/export/estimate?house=%d&date=2026-01-01", e.house.ID), nil, tok, "")
	if est.Code != 200 || est.json()["documents"] != float64(1) || est.json()["background"] != false || est.json()["date"] != "2026-01-01" ||
		est.json()["limit"] != float64(25<<20) {
		t.Fatalf("estimate = %d %s", est.Code, est.Body)
	}
	r := e.do("GET", fmt.Sprintf("/api/v1/admin/property/export.zip?house=%d&date=2026-01-01&lang=uk", e.house.ID), nil, tok, "")
	if r.Code != 200 || r.Header().Get("Content-Type") != "application/zip" || r.Header().Get("Cache-Control") != "private, no-store" ||
		!strings.Contains(r.Header().Get("Content-Disposition"), "register-") {
		t.Fatalf("download = %d %v", r.Code, r.Header())
	}
	names := zipNames(t, r.Body.Bytes())
	if len(names) != 3 || names[1] != "register.csv" || names[2] != "history.csv" || !strings.HasPrefix(names[0], "documents/") {
		t.Errorf("entries = %q", names)
	}
	if !strings.Contains(e.lastAudit(t, "register.exported"), `"mode":"download"`) {
		t.Error("download not audited")
	}
	for _, q := range []string{"house=abc", "house=999", "date=2026-02-30"} {
		if r := e.do("GET", "/api/v1/admin/property/export.zip?"+q, nil, tok, ""); r.Code != 422 || r.Header().Get("Content-Type") == "application/zip" {
			t.Errorf("%s = %d %s", q, r.Code, r.Body)
		}
	}
	e.api.Property.ExportLimit = 10
	if r := e.do("GET", "/api/v1/admin/property/export.zip", nil, tok, ""); r.Code != 422 || fieldOf(r, "size") != "too_large" {
		t.Errorf("too large = %d %s", r.Code, r.Body)
	}
}

func TestExportBackgroundHTTP(t *testing.T) {
	e := newAPIEnv(t)
	adm := e.mkUser("+380500000099", admin)
	tok := e.login(adm)
	ownedFlat(t, e, tok)
	r := e.do("POST", "/api/v1/admin/property/exports", map[string]any{"house": "common", "date": "2026-01-01", "lang": "en"}, tok, "")
	if r.Code != 202 || r.json()["status"] != "building" || r.json()["scope"] != "common" {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	e.api.Property.WaitExports()
	r = e.do("POST", "/api/v1/admin/property/exports", map[string]any{"house": fmt.Sprint(e.house.ID)}, tok, "")
	if r.Code != 202 {
		t.Fatalf("second start = %d %s", r.Code, r.Body)
	}
	e.api.Property.WaitExports()
	list := e.do("GET", "/api/v1/admin/property/exports", nil, tok, "")
	items, _ := list.json()["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("list = %s", list.Body)
	}
	newest := items[0].(map[string]any)
	if newest["status"] != "ready" || newest["houseName"] != e.house.Name || newest["counts"].(map[string]any)["documents"] != float64(1) ||
		newest["createdBy"] == nil || newest["size"].(float64) <= 0 {
		t.Errorf("newest = %v", newest)
	}
	token := newest["token"].(string)
	f := e.do("GET", "/api/v1/admin/property/exports/"+token+"/file", nil, tok, "")
	if f.Code != 200 || f.Header().Get("Content-Type") != "application/zip" || len(zipNames(t, f.Body.Bytes())) != 3 ||
		!strings.Contains(f.Header().Get("Content-Disposition"), fmt.Sprintf("register-%s-", e.house.Name)) {
		t.Fatalf("file = %d %v", f.Code, f.Header())
	}
	if r := e.do("GET", "/api/v1/admin/property/exports/"+strings.Repeat("0", 64)+"/file", nil, tok, ""); r.Code != 404 {
		t.Errorf("wrong token = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/property/exports/../file", nil, tok, ""); r.Code == 200 {
		t.Errorf("odd token = %d", r.Code)
	}
	common := items[1].(map[string]any)["token"].(string)
	if r := e.do("DELETE", "/api/v1/admin/property/exports/"+common, nil, tok, ""); r.Code != 204 {
		t.Errorf("delete = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/property/exports/"+common+"/file", nil, tok, ""); r.Code != 404 {
		t.Errorf("after delete = %d", r.Code)
	}
	// A day later the link is dead.
	e.now = e.now.Add(24*time.Hour + time.Second)
	tok = e.login(adm)
	if r := e.do("GET", "/api/v1/admin/property/exports/"+token+"/file", nil, tok, ""); r.Code != 404 {
		t.Errorf("expired = %d", r.Code)
	}
	if items, _ := e.do("GET", "/api/v1/admin/property/exports", nil, tok, "").json()["items"].([]any); len(items) != 0 {
		t.Errorf("expired listed: %v", items)
	}
}

func TestExportModuleOffHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	if r := e.do("PUT", "/api/v1/admin/modules/property", map[string]any{"enabled": false}, tok, ""); r.Code != 200 {
		t.Fatalf("turn off = %d", r.Code)
	}
	for _, path := range []string{"/api/v1/admin/property/export/estimate", "/api/v1/admin/property/export.zip", "/api/v1/admin/property/exports"} {
		if r := e.do("GET", path, nil, tok, ""); r.Code != 404 || !strings.Contains(r.Body.String(), "module_disabled") {
			t.Errorf("%s off = %d %s", path, r.Code, r.Body)
		}
	}
}

// lastAudit returns the details of the newest audit entry with the action ("" when none).
func (e *apiEnv) lastAudit(t *testing.T, action string) string {
	t.Helper()
	var d string
	_ = e.db.QueryRow(`SELECT details FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, action).Scan(&d)
	return d
}
