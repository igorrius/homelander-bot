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

func qUpload(e *apiEnv, tok, path, question string, data []byte) resp {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("question", question)
	fw, _ := mw.CreateFormFile("file", "window.png")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	req.RemoteAddr = "10.8.0.2:1"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec, e.t}
}

func TestQuestionnaireCabinetFlow(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501000011", 3, e.owner)
	_, stranger := pollUser(t, e, "+380501000012", 4, e.owner)
	form := map[string]any{"pages": []any{
		map[string]any{"id": "p1", "title": "Windows", "questions": []any{
			map[string]any{"id": "premise", "type": "premise"},
			map[string]any{"id": "windows", "type": "yes_no", "title": "Damaged?", "required": true},
			map[string]any{"id": "photos", "type": "files", "title": "Photos", "max": 3},
		}},
	}}
	r := e.do("POST", "/api/v1/admin/questionnaires", map[string]any{"title": "Survey", "schema": form}, tok, "")
	id := int64(r.json()["id"].(float64))
	// A draft is not shown in the cabinet.
	if r := e.do("GET", fmt.Sprintf("/api/v1/questionnaires/%d", id), nil, res, ""); r.Code != 404 {
		t.Fatalf("draft shown: %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/questionnaires/%d/publish", id), nil, tok, ""); r.Code != 200 {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	}

	r = e.do("GET", "/api/v1/questionnaires", nil, res, "")
	items := r.json()["items"].([]any)
	if r.Code != 200 || len(items) != 1 {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	path := fmt.Sprintf("/api/v1/questionnaires/%d", id)
	r = e.do("GET", path, nil, res, "")
	units := r.json()["units"].([]any)
	if r.Code != 200 || len(units) != 1 || r.json()["schema"] == nil {
		t.Fatalf("get = %d %s", r.Code, r.Body)
	}
	unit := units[0].(map[string]any)
	if unit["number"] != "3" || unit["response"] != nil {
		t.Fatalf("unit = %v", unit)
	}
	key := unit["unit"].(string)

	up := qUpload(e, res, path+"/units/"+key+"/files", "photos", testPNG)
	if up.Code != 201 {
		t.Fatalf("upload = %d %s", up.Code, up.Body)
	}
	name := up.json()["name"].(string)
	if r := qUpload(e, stranger, path+"/units/"+key+"/files", "photos", testPNG); r.Code != 403 {
		t.Fatalf("stranger uploaded: %d %s", r.Code, r.Body)
	}

	if r := e.do("PUT", path+"/units/"+key, map[string]any{"submit": true, "answers": map[string]any{}}, res, ""); r.Code != 422 {
		t.Fatalf("empty submit = %d %s", r.Code, r.Body)
	}
	r = e.do("PUT", path+"/units/"+key, map[string]any{"submit": true, "answers": map[string]any{
		"windows": map[string]any{"choices": []string{"yes"}}, "photos": map[string]any{"files": []string{name}}}}, res, "")
	if r.Code != 200 {
		t.Fatalf("submit = %d %s", r.Code, r.Body)
	}
	got := r.json()["units"].([]any)[0].(map[string]any)
	if got["response"].(map[string]any)["state"] != "submitted" || len(got["files"].([]any)) != 1 {
		t.Fatalf("after submit = %v", got)
	}

	file := path + "/files/" + name
	if r := e.do("GET", file, nil, res, ""); r.Code != 200 || r.Header().Get("Cache-Control") != "private, no-store" || r.Body.String() != string(testPNG) {
		t.Fatalf("owner file = %d", r.Code)
	}
	if r := e.do("GET", file, nil, tok, ""); r.Code != 200 {
		t.Fatalf("admin file = %d", r.Code)
	}
	if r := e.do("GET", file, nil, stranger, ""); r.Code != 404 {
		t.Fatalf("stranger file = %d", r.Code)
	}
	if r := e.do("GET", file, nil, "", ""); r.Code != 401 {
		t.Fatalf("anonymous file = %d", r.Code)
	}
}

func TestQuestionnaireResultsAPI(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501000011", 3, e.owner)
	form := map[string]any{"pages": []any{map[string]any{"id": "p1", "questions": []any{
		map[string]any{"id": "windows", "type": "yes_no", "title": "Damaged?", "required": true},
		map[string]any{"id": "note", "type": "short_text", "title": "Note"},
	}}}}
	r := e.do("POST", "/api/v1/admin/questionnaires", map[string]any{"title": "Survey", "schema": form, "resultsVisible": true}, tok, "")
	id := int64(r.json()["id"].(float64))
	admin := fmt.Sprintf("/api/v1/admin/questionnaires/%d", id)
	e.do("POST", admin+"/publish", nil, tok, "")
	cab := fmt.Sprintf("/api/v1/questionnaires/%d", id)
	if r := e.do("PUT", cab+"/units/p"+fmt.Sprint(e.apt(e.house, 3)), map[string]any{"submit": true, "answers": map[string]any{
		"windows": map[string]any{"choices": []string{"yes"}}, "note": map[string]any{"text": "call +380501234567"}}}, res, ""); r.Code != 200 {
		t.Fatalf("answer = %d %s", r.Code, r.Body)
	}

	r = e.do("GET", admin+"/results", nil, tok, "")
	if r.Code != 200 || r.json()["submitted"] != 1.0 || len(r.json()["rows"].([]any)) != 1 {
		t.Fatalf("results = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", admin+"/results", nil, res, ""); r.Code != 403 {
		t.Fatalf("a resident read the results: %d", r.Code)
	}
	for format, ct := range map[string]string{"csv": "text/csv; charset=utf-8", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "files": "application/zip"} {
		if r := e.do("GET", admin+"/export/"+format+"?lang=uk", nil, tok, ""); r.Code != 200 || r.Header().Get("Content-Type") != ct {
			t.Fatalf("export %s = %d %s", format, r.Code, r.Header().Get("Content-Type"))
		}
	}
	if r := e.do("GET", admin+"/export/pdf", nil, tok, ""); r.Code != 404 {
		t.Fatalf("unknown format = %d", r.Code)
	}

	if r := e.do("GET", admin+"/remind", nil, tok, ""); r.Code != 200 || r.json()["people"] != 0.0 {
		t.Fatalf("remind count = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", admin+"/remind", nil, res, ""); r.Code != 403 {
		t.Fatalf("a resident read the remind count: %d", r.Code)
	}
	if r := e.do("POST", admin+"/remind", nil, tok, ""); r.Code != 200 || r.json()["people"] != 0.0 {
		t.Fatalf("remind = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", admin+"/remind", nil, tok, ""); r.Code != 422 {
		t.Fatalf("second remind = %d %s", r.Code, r.Body)
	}

	// Residents see the summary once it is closed, without texts.
	if r := e.do("GET", cab+"/summary", nil, res, ""); r.Code != 404 {
		t.Fatalf("summary while open = %d", r.Code)
	}
	e.do("POST", admin+"/close", nil, tok, "")
	r = e.do("GET", cab+"/summary", nil, res, "")
	if r.Code != 200 || strings.Contains(r.Body.String(), "380501234567") || len(r.json()["summary"].([]any)) != 1 {
		t.Fatalf("summary = %d %s", r.Code, r.Body)
	}
}
