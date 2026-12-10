package httpapi_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/httpapi"
)

var testPNG = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 32)...)

// form sends a multipart form with fields and "files".
func (rg *moneyRig) form(method, path string, fields map[string]string, tok string, files ...[]byte) resp {
	rg.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for i, f := range files {
		name := fmt.Sprintf("receipt-%d.pdf", i+1)
		if bytes.HasPrefix(f, []byte("\x89PNG")) {
			name = fmt.Sprintf("photo-%d.png", i+1)
		}
		fw, _ := mw.CreateFormFile("files", name)
		_, _ = fw.Write(f)
	}
	_ = mw.Close()
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	if tok != "" {
		req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	}
	req.RemoteAddr = "10.8.0.4:1"
	rec := httptest.NewRecorder()
	rg.h.ServeHTTP(rec, req)
	return resp{rec, rg.t}
}

// newExpenseRig is the money rig with expenses on.
func newExpenseRig(t *testing.T) *moneyRig {
	rg := newMoneyRig(t)
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"expensesOn": true}, rg.lead, ""); r.Code != 200 || r.json()["spent"].(float64) != 0 {
		t.Fatalf("expenses on = %d %s", r.Code, r.Body)
	}
	return rg
}

func (rg *moneyRig) get(path, tok string) resp { return rg.do("GET", path, nil, tok, "") }

func TestExpenseEndpointsPermissions(t *testing.T) {
	rg := newExpenseRig(t)
	add := map[string]string{"what": "Camera", "amount": "250000"}
	r := rg.form("POST", rg.cab("/expenses"), add, rg.money, testPDF)
	if r.Code != 201 || len(r.json()["files"].([]any)) != 1 || r.json()["createdBy"] == "" {
		t.Fatalf("money adds = %d %s", r.Code, r.Body)
	}
	eid := int64(r.json()["id"].(float64))
	fileURL := r.json()["files"].([]any)[0].(map[string]any)["url"].(string)
	if !strings.HasPrefix(fileURL, rg.cab("/files/")) {
		t.Fatalf("file url = %s", fileURL)
	}
	// An admin outside the team adds in the admin panel; in the cabinet they are a resident.
	r = rg.form("POST", rg.path("/expenses"), map[string]string{"what": "Cable", "amount": "5000"}, rg.admin)
	if r.Code != 201 {
		t.Fatalf("admin adds = %d %s", r.Code, r.Body)
	}
	for name, tok := range map[string]string{"work": rg.work, "resident": rg.home, "outsider": rg.outsider, "admin in the cabinet": rg.admin} {
		if r := rg.form("POST", rg.cab("/expenses"), add, tok, testPDF); r.Code != 403 {
			t.Errorf("%s adds = %d %s", name, r.Code, r.Body)
		}
		if r := rg.form("PATCH", rg.cab(fmt.Sprintf("/expenses/%d", eid)), map[string]string{"what": "x", "amount": "1", "reason": "r"}, tok); r.Code != 403 {
			t.Errorf("%s edits = %d", name, r.Code)
		}
		if r := rg.do("POST", rg.cab(fmt.Sprintf("/expenses/%d/delete", eid)), map[string]any{"reason": "r"}, tok, ""); r.Code != 403 {
			t.Errorf("%s deletes = %d", name, r.Code)
		}
		if r := rg.get(rg.cab(fmt.Sprintf("/expenses/%d", eid)), tok); r.Code != 403 {
			t.Errorf("%s reads history = %d", name, r.Code)
		}
		// Show expense lines is off: lines and receipts are the team's.
		if r := rg.get(rg.cab("/expenses"), tok); r.Code != 403 {
			t.Errorf("%s lists = %d", name, r.Code)
		}
		if r := rg.get(fileURL, tok); r.Code != 404 {
			t.Errorf("%s opens the receipt = %d", name, r.Code)
		}
	}
	for _, path := range []string{rg.cab("/expenses"), fileURL, rg.cab("/expenses.csv")} {
		if r := rg.get(path, ""); r.Code != 401 {
			t.Errorf("anonymous %s = %d", path, r.Code)
		}
	}
	// Residents and the site see the total.
	if r := rg.get(rg.cab(""), rg.home); r.json()["spent"].(float64) != 255000 || r.json()["balance"] != nil {
		t.Errorf("resident's project: spent %v balance %v", r.json()["spent"], r.json()["balance"])
	}
	if r := rg.get(rg.cab(""), rg.lead); r.json()["balance"].(float64) != -255000 || r.json()["can"].(map[string]any)["expenses"] != true {
		t.Errorf("lead's project: %v %v", r.json()["balance"], r.json()["can"])
	}

	// The team: an edit needs a reason, history keeps both versions.
	edit := map[string]string{"what": "Camera, outdoor", "amount": "260000"}
	if r := rg.form("PATCH", rg.cab(fmt.Sprintf("/expenses/%d", eid)), edit, rg.money); r.Code != 422 || !strings.Contains(r.Body.String(), "reason") {
		t.Errorf("edit without a reason = %d %s", r.Code, r.Body)
	}
	edit["reason"] = "price"
	if r := rg.form("PATCH", rg.cab(fmt.Sprintf("/expenses/%d", eid)), edit, rg.money, testPNG); r.Code != 200 || len(r.json()["files"].([]any)) != 2 {
		t.Errorf("edit = %d %s", r.Code, r.Body)
	}
	r = rg.get(rg.path(fmt.Sprintf("/expenses/%d", eid)), rg.admin)
	if h := r.json()["history"].([]any); r.Code != 200 || len(h) != 2 || h[1].(map[string]any)["reason"] != "price" {
		t.Errorf("history = %d %s", r.Code, r.Body)
	}
	if r := rg.get(fileURL, rg.lead); r.Code != 200 || r.Header().Get("Cache-Control") != "private, no-store" ||
		r.Header().Get("X-Content-Type-Options") != "nosniff" || r.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("receipt = %d %v", r.Code, r.Header())
	}
	if r := rg.get(strings.Replace(fileURL, "/api/v1/projects/", "/api/v1/admin/projects/", 1), rg.admin); r.Code != 200 {
		t.Errorf("admin's receipt = %d", r.Code)
	}

	// Show expense lines on: residents and Work see live lines with receipts, never who recorded them.
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"showExpenses": true}, rg.lead, ""); r.Code != 200 {
		t.Fatal(r.Body)
	}
	if r := rg.do("POST", rg.cab(fmt.Sprintf("/expenses/%d/delete", eid)), map[string]any{"reason": ""}, rg.money, ""); r.Code != 422 {
		t.Errorf("delete without reason = %d", r.Code)
	}
	for name, tok := range map[string]string{"work": rg.work, "resident": rg.home} {
		r := rg.get(rg.cab("/expenses"), tok)
		if r.Code != 200 || r.json()["full"] != false || len(r.json()["items"].([]any)) != 2 || strings.Contains(r.Body.String(), "createdBy") {
			t.Errorf("%s lists = %d %s", name, r.Code, r.Body)
		}
		if r := rg.get(fileURL, tok); r.Code != 200 {
			t.Errorf("%s opens the receipt = %d", name, r.Code)
		}
	}
	if r := rg.do("POST", rg.cab(fmt.Sprintf("/expenses/%d/delete", eid)), map[string]any{"reason": "twice"}, rg.money, ""); r.Code != 200 {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}
	if r := rg.get(fileURL, rg.home); r.Code != 404 {
		t.Errorf("resident opens a deleted expense's receipt = %d", r.Code)
	}
	if r := rg.get(fileURL, rg.money); r.Code != 200 {
		t.Errorf("money opens a deleted expense's receipt = %d", r.Code)
	}
	if r := rg.get(rg.cab("/expenses"), rg.home); len(r.json()["items"].([]any)) != 1 {
		t.Errorf("resident sees deleted: %s", r.Body)
	}
	// Expenses off: every expense route answers expenses_off.
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"expensesOn": false}, rg.lead, ""); r.Code != 200 || r.json()["spent"] != nil {
		t.Fatal(r.Body)
	}
	if r := rg.form("POST", rg.cab("/expenses"), add, rg.money); r.Code != 409 || !strings.Contains(r.Body.String(), "expenses_off") {
		t.Errorf("off = %d %s", r.Code, r.Body)
	}
}

func TestStageClosingEndpoint(t *testing.T) {
	rg := newExpenseRig(t)
	stage := fmt.Sprintf("/stages/%d/close", rg.stage)
	for name, tok := range map[string]string{"money": rg.money, "resident": rg.home, "admin in the cabinet": rg.admin} {
		if r := rg.form("POST", rg.cab(stage), map[string]string{"note": "x"}, tok, testPNG); r.Code != 403 {
			t.Errorf("%s closes = %d", name, r.Code)
		}
	}
	r := rg.form("POST", rg.cab(stage), map[string]string{"note": "Poles are up"}, rg.work, testPNG, testPDF)
	if r.Code != 200 {
		t.Fatalf("work closes = %d %s", r.Code, r.Body)
	}
	st := r.json()["stages"].([]any)[0].(map[string]any)
	closing := st["closing"].(map[string]any)
	if st["status"] != "done" || closing["note"] != "Poles are up" || closing["closedBy"] != "Petro Workenko" || len(closing["files"].([]any)) != 2 {
		t.Fatalf("stage = %v", st)
	}
	photo := closing["files"].([]any)[0].(map[string]any)
	// Residents see the closing and its photos; nobody signed out does.
	r = rg.get(rg.cab(""), rg.home)
	if c := r.json()["stages"].([]any)[0].(map[string]any)["closing"]; c == nil {
		t.Errorf("resident's closing = %v", c)
	}
	if r := rg.get(photo["url"].(string), rg.home); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" {
		t.Errorf("resident's photo = %d", r.Code)
	}
	if r := rg.get(photo["url"].(string), ""); r.Code != 401 {
		t.Errorf("anonymous photo = %d", r.Code)
	}
	// The admin panel closes and edits too, from its own routes.
	r = rg.form("POST", rg.path(stage), map[string]string{"note": "Accepted"}, rg.admin, testPNG)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "/api/v1/admin/projects/") {
		t.Errorf("admin closes = %d %s", r.Code, r.Body)
	}
	del := fmt.Sprintf("/files/%d/delete", int64(photo["id"].(float64)))
	if r := rg.do("POST", rg.cab(del), map[string]any{}, rg.home, ""); r.Code != 403 {
		t.Errorf("resident deletes a photo = %d", r.Code)
	}
	if r := rg.do("POST", rg.cab(del), map[string]any{"reason": "blurry"}, rg.work, ""); r.Code != 200 {
		t.Errorf("work deletes a photo = %d %s", r.Code, r.Body)
	}
	if r := rg.get(photo["url"].(string), rg.lead); r.Code != 404 {
		t.Errorf("deleted photo = %d", r.Code)
	}
}

func TestProjectCSVEndpoints(t *testing.T) {
	rg := newExpenseRig(t)
	if r := rg.do("POST", rg.adminContrib(""), map[string]any{"otherName": "Sponsor", "amount": 125050, "way": "account"}, rg.admin, ""); r.Code != 201 {
		t.Fatal(r.Body)
	}
	if r := rg.form("POST", rg.cab("/expenses"), map[string]string{"what": "Camera", "amount": "99900"}, rg.money, testPDF); r.Code != 201 {
		t.Fatal(r.Body)
	}
	r := rg.get(rg.cab("/contributions.csv?lang=uk"), rg.money)
	if r.Code != 200 || r.Header().Get("Content-Type") != "text/csv; charset=utf-8" || !strings.HasPrefix(r.Body.String(), "\ufeffЗбір;") ||
		!strings.Contains(r.Body.String(), "1250,50") || !strings.Contains(r.Header().Get("Content-Disposition"), "contributions.csv") {
		t.Errorf("contributions.csv = %d %v %s", r.Code, r.Header(), r.Body)
	}
	r = rg.get(rg.path("/expenses.csv?lang=en"), rg.admin)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "Camera,999.00") || !strings.Contains(r.Body.String(), "receipt-1.pdf") {
		t.Errorf("expenses.csv = %d %s", r.Code, r.Body)
	}
	for name, tok := range map[string]string{"work": rg.work, "resident": rg.home, "admin in the cabinet": rg.admin} {
		for _, kind := range []string{"contributions", "expenses"} {
			if r := rg.get(rg.cab("/"+kind+".csv"), tok); r.Code != 403 {
				t.Errorf("%s %s.csv = %d", name, kind, r.Code)
			}
		}
	}
}

// The balance reaches residents only when the module's settings allow it and the project's switch is on.
func TestProjectBalanceSwitchEndpoints(t *testing.T) {
	rg := newExpenseRig(t)
	if r := rg.form("POST", rg.cab("/expenses"), map[string]string{"what": "Repair", "amount": "30000"}, rg.money); r.Code != 201 {
		t.Fatalf("expense = %d %s", r.Code, r.Body)
	}
	if r := rg.get(rg.cab(""), rg.lead); r.json()["balanceAllowed"] != false || r.json()["showBalance"] != false {
		t.Fatalf("defaults: %s", r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"showBalance": true}, rg.lead, ""); r.Code != 422 ||
		!strings.Contains(r.Body.String(), `"showBalance":"balance_off"`) {
		t.Fatalf("switch while not allowed = %d %s", r.Code, r.Body)
	}
	r := rg.do("PUT", "/api/v1/admin/projects/settings", map[string]any{"currency": "EUR", "balanceAllowed": true}, rg.admin, "")
	if r.Code != 200 || r.json()["balanceAllowed"] != true {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	if r := rg.get(rg.cab(""), rg.home); r.json()["balance"] != nil || r.json()["balanceAllowed"] != true {
		t.Fatalf("resident before the switch: %s", r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"showBalance": true}, rg.lead, ""); r.Code != 200 || r.json()["showBalance"] != true {
		t.Fatalf("switch = %d %s", r.Code, r.Body)
	}
	if r := rg.get(rg.cab(""), rg.home); r.json()["balance"] == nil || r.json()["balance"].(float64) != -30000 {
		t.Fatalf("resident's balance: %v", r.json()["balance"])
	}
}
