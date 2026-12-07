package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestQuestionnaireAdminFlow(t *testing.T) {
	e, tok := adminEnv(t)
	pollUser(t, e, "+380501000011", 3, e.owner)
	form := map[string]any{"pages": []any{
		map[string]any{"id": "p1", "title": "Windows", "questions": []any{
			map[string]any{"id": "premise", "type": "premise"},
			map[string]any{"id": "windows", "type": "yes_no", "title": "Damaged?", "required": true},
			map[string]any{"id": "photos", "type": "files", "title": "Photos", "max": 3,
				"show": map[string]any{"question": "windows", "op": "equals", "values": []string{"yes"}}},
		}},
	}}
	r := e.do("POST", "/api/v1/admin/questionnaires", map[string]any{"title": " "}, tok, "")
	if r.Code != 422 || r.json()["error"].(map[string]any)["fields"].(map[string]any)["title"] != "required" {
		t.Fatalf("empty = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", "/api/v1/admin/questionnaires", map[string]any{"title": "Survey", "schema": form}, tok, "")
	if r.Code != 201 || r.json()["state"] != "draft" || r.json()["audience"] != "premise" {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	path := fmt.Sprintf("/api/v1/admin/questionnaires/%d", id)
	if r := e.do("POST", path+"/validate", nil, tok, ""); r.Code != 200 {
		t.Fatalf("validate = %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"allowEdit": false}, tok, ""); r.Code != 200 || r.json()["allowEdit"] != false {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", path+"/publish", nil, tok, "")
	if r.Code != 200 || r.json()["state"] != "open" {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
	if st := r.json()["stats"].(map[string]any); st["audience"] != 1.0 || st["submitted"] != 0.0 {
		t.Fatalf("stats = %v", st)
	}
	if r := e.do("PATCH", path, map[string]any{"audience": "person"}, tok, ""); r.Code != 422 {
		t.Fatalf("frozen audience changed: %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/questionnaires?tab=open", nil, tok, ""); r.Code != 200 || r.json()["total"] != 1.0 {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", path+"/duplicate", nil, tok, ""); r.Code != 201 || r.json()["state"] != "draft" {
		t.Fatalf("duplicate = %d %s", r.Code, r.Body)
	}
	// The report: drawn at both levels; a closed-level download is audited.
	for _, c := range []struct{ path, start string }{{"svg", "<svg"}, {"pdf?level=closed", "%PDF"}, {"csv?level=closed", "\ufeff"}} {
		if r := e.do("GET", path+"/report/"+c.path, nil, tok, ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), c.start) {
			t.Fatalf("report %s = %d %.40q", c.path, r.Code, r.Body.String())
		}
	}
	if r := e.do("GET", path+"/report/csv?level=open", nil, tok, ""); r.Code != 409 {
		t.Fatalf("open csv = %d %s", r.Code, r.Body)
	}
	if got, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.QuestionnaireTarget(id), Actions: []string{domain.ActReportExported}, Limit: 50}); err != nil || len(got) != 2 {
		t.Fatalf("report audits = %v %v", got, err)
	}
	if r := e.do("POST", path+"/close", nil, tok, ""); r.Code != 200 || r.json()["state"] != "closed" {
		t.Fatalf("close = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", path, nil, tok, ""); r.Code != 409 {
		t.Fatalf("closed deleted: %d %s", r.Code, r.Body)
	}
}
