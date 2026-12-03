package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

func errCode(r resp) any {
	e, _ := r.json()["error"].(map[string]any)
	return e["code"]
}

func TestReportPostHTTP(t *testing.T) {
	rg, label := announceRig(t)
	cab := rg.cab("/report/post")
	adm := fmt.Sprintf("/api/v1/admin/reports/project/%d/post", rg.id)

	// The preview: where the card goes.
	r := rg.do("GET", cab, nil, rg.lead, "")
	if r.Code != 200 || r.json()["cards"].(float64) != 0 || len(r.json()["places"].([]any)) != 1 ||
		r.json()["places"].([]any)[0].(map[string]any)["title"] != "Our yard" || len(r.json()["labelIds"].([]any)) != 1 {
		t.Fatalf("preview = %d %s", r.Code, r.Body)
	}
	// Who may post: the Project tick in the cabinet, admins in the admin panel; nobody else, an admin in the cabinet
	// neither (there they are a resident).
	for name, tok := range map[string]string{"money": rg.money, "work": rg.work, "resident": rg.resident, "admin in the cabinet": rg.admin,
		"outsider": rg.outsider} {
		if r := rg.do("POST", cab, map[string]any{"pin": false}, tok, ""); r.Code != 403 && r.Code != 404 {
			t.Errorf("%s posts in the cabinet = %d %s", name, r.Code, r.Body)
		}
		if r := rg.do("GET", cab, nil, tok, ""); r.Code != 403 && r.Code != 404 {
			t.Errorf("%s previews = %d", name, r.Code)
		}
	}
	for name, tok := range map[string]string{"lead": rg.lead, "money": rg.money, "resident": rg.resident} {
		if r := rg.do("POST", adm, map[string]any{}, tok, ""); r.Code != 403 {
			t.Errorf("%s in the admin panel = %d", name, r.Code)
		}
	}
	if r := rg.do("POST", cab, map[string]any{}, "", ""); r.Code != 401 {
		t.Errorf("anonymous = %d", r.Code)
	}
	r = rg.do("POST", cab, map[string]any{"pin": true}, rg.lead, "")
	if r.Code != 200 || r.json()["chats"].(float64) != 1 || r.json()["replaced"].(float64) != 0 {
		t.Fatalf("lead posts = %d %s", r.Code, r.Body)
	}
	r = rg.do("POST", adm, map[string]any{"pin": false}, rg.admin, "")
	if r.Code != 200 || r.json()["chats"].(float64) != 1 || r.json()["replaced"].(float64) != 1 {
		t.Fatalf("admin posts = %d %s", r.Code, r.Body)
	}
	got, _, err := rg.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ProjectTarget(rg.id), Actions: []string{domain.ActReportPosted}, Limit: 10})
	if err != nil || len(got) != 2 || got[0].Details["chats"] != 1.0 || got[0].Details["kind"] != "project" {
		t.Fatalf("audit = %+v %v", got, err)
	}

	// Coverage: the admin picks the labels; none, unknown and empty ones are refused.
	cov := "/api/v1/admin/reports/coverage/0/post"
	r = rg.do("GET", cov+fmt.Sprintf("?labels=%d", label), nil, rg.admin, "")
	if r.Code != 200 || len(r.json()["places"].([]any)) != 1 {
		t.Fatalf("coverage preview = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", cov, nil, rg.admin, ""); r.Code != 200 || len(r.json()["places"].([]any)) != 0 {
		t.Fatalf("coverage preview without labels = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", cov, map[string]any{"labelIds": []int64{}}, rg.admin, ""); r.Code != 422 ||
		!strings.Contains(r.Body.String(), `"labelIds":"required"`) {
		t.Fatalf("no labels = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", cov, map[string]any{"labelIds": []int64{label}}, rg.admin, ""); r.Code != 200 || r.json()["chats"].(float64) != 1 {
		t.Fatalf("coverage = %d %s", r.Code, r.Body)
	}
	for _, path := range []string{"/api/v1/admin/reports/coverage/3/post", "/api/v1/admin/reports/demo/0/post", "/api/v1/admin/reports/poll/999/post"} {
		if r := rg.do("POST", path, map[string]any{"labelIds": []int64{label}}, rg.admin, ""); r.Code != 404 {
			t.Errorf("%s = %d", path, r.Code)
		}
	}
	if r := rg.do("POST", cov, map[string]any{"labelIds": []int64{label}}, rg.resident, ""); r.Code != 403 {
		t.Errorf("resident posts coverage = %d", r.Code)
	}

	// No public route, and the renderer being busy is a 503 the panel explains.
	if r := rg.do("POST", fmt.Sprintf("/api/v1/public/reports/project/%d/post", rg.id), map[string]any{}, "", ""); r.Code != 404 && r.Code != 405 {
		t.Errorf("public = %d", r.Code)
	}
	rg.api.ReportCards.Draw = busyRenderer{report.ErrBusy}
	rg.rebuild()
	if r := rg.do("POST", adm, map[string]any{}, rg.admin, ""); r.Code != 503 || errCode(r) != "report_busy" {
		t.Errorf("busy = %d %s", r.Code, r.Body)
	}
}
