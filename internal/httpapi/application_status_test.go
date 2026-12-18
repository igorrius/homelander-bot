package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestApplicationStatus: a reviewer with only applications.review changes the status a pending applicant claimed
// (approve with a correction); an unknown status is 422, and once the person is approved the route answers 409.
func TestApplicationStatus(t *testing.T) {
	e, tok := adminEnv(t)
	e.do("POST", "/api/v1/register", e.registration("+380500000001"), "", "")
	list, _ := items(t, e.do("GET", "/api/v1/admin/users?status=pending_approval", nil, tok, ""))
	u := list[0].(map[string]any)
	res := u["residencies"].([]any)[0].(map[string]any)
	path := fmt.Sprintf("/api/v1/admin/applications/residencies/%d/status", int64(res["id"].(float64)))
	sts, err := e.r.Statuses.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	var tenant domain.ResidencyStatus
	for _, s := range sts {
		if s.ID != e.owner.ID {
			tenant = s
			break
		}
	}
	_, reviewer := e.holder("+380500000077", e.withRole("reviewer", domain.PermApplicationsReview, domain.PermPeopleView))

	if r := e.do("PUT", path, map[string]any{"statusId": 9999}, reviewer, ""); r.Code != 422 {
		t.Errorf("unknown status = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path, map[string]any{"statusId": tenant.ID}, reviewer, ""); r.Code != 200 {
		t.Fatalf("set status = %d %s", r.Code, r.Body)
	}
	list, _ = items(t, e.do("GET", "/api/v1/admin/users?status=pending_approval", nil, tok, ""))
	if got := list[0].(map[string]any)["residencies"].([]any)[0].(map[string]any)["statusId"]; got != float64(tenant.ID) {
		t.Errorf("status after = %v, want %d", got, tenant.ID)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/approve", int64(u["id"].(float64))), nil, reviewer, ""); r.Code != 200 {
		t.Fatalf("approve = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path, map[string]any{"statusId": e.owner.ID}, reviewer, ""); r.Code != 409 {
		t.Errorf("after approval = %d", r.Code)
	}
}
