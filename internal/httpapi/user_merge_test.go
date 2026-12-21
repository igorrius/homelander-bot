package httpapi_test

import (
	"fmt"
	"testing"
)

func TestMergeUsersAPI(t *testing.T) {
	e, tok := adminEnv(t)
	prim := e.mkUser("+380500000101")
	dup := e.mkUser("+380500000102")
	base := fmt.Sprintf("/api/v1/admin/users/%d/merge", dup.ID)

	if r := e.do("GET", base+"?into=x", nil, tok, ""); r.Code != 422 {
		t.Errorf("bad into = %d", r.Code)
	}
	r := e.do("GET", fmt.Sprintf("%s?into=%d", base, prim.ID), nil, tok, "")
	if r.Code != 200 {
		t.Fatalf("preview = %d %s", r.Code, r.Body)
	}
	if from := r.json()["from"].(map[string]any); from["phone"] != "+380500000102" {
		t.Errorf("preview from = %v", from)
	}
	person := func() map[string]any {
		card := e.do("GET", fmt.Sprintf("/api/v1/admin/users/%d", dup.ID), nil, tok, "").json()
		if u, ok := card["user"].(map[string]any); ok {
			return u
		}
		return card
	}
	if u := person(); u["status"] != "active" {
		t.Errorf("preview changed the duplicate: %v", u["status"])
	}
	if r := e.do("POST", base, map[string]any{"into": prim.ID}, tok, ""); r.Code != 200 {
		t.Fatalf("merge = %d %s", r.Code, r.Body)
	}
	if u := person(); u["mergedInto"] != float64(prim.ID) || u["status"] != "disabled" {
		t.Errorf("merged card = %v", u)
	}
	// The duplicate leaves the list and its search unless asked for.
	if _, total := items(t, e.do("GET", "/api/v1/admin/users?q=%2B380500000102", nil, tok, "")); total != 0 {
		t.Errorf("search finds the merged duplicate: %v", total)
	}
	if r := e.do("POST", base, map[string]any{"into": prim.ID}, tok, ""); r.Code != 422 {
		t.Errorf("merge again = %d", r.Code)
	}
}
