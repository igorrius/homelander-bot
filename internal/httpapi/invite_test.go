package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestInvitePostHTTP(t *testing.T) {
	rg, label := announceRig(t)
	path := "/api/v1/admin/invite/post"

	r := rg.do("GET", path+fmt.Sprintf("?labels=%d", label), nil, rg.admin, "")
	if r.Code != 200 || r.json()["text"] == "" || len(r.json()["places"].([]any)) != 1 ||
		r.json()["places"].([]any)[0].(map[string]any)["title"] != "Our yard" {
		t.Fatalf("preview = %d %s", r.Code, r.Body)
	}
	for name, tok := range map[string]string{"lead": rg.lead, "resident": rg.resident} {
		if r := rg.do("POST", path, map[string]any{"labelIds": []int64{label}, "text": "Join"}, tok, ""); r.Code != 403 {
			t.Errorf("%s posts = %d", name, r.Code)
		}
	}
	if r := rg.do("POST", path, map[string]any{"labelIds": []int64{label}, "text": " "}, rg.admin, ""); r.Code != 422 {
		t.Fatalf("empty text = %d %s", r.Code, r.Body)
	}
	r = rg.do("POST", path, map[string]any{"labelIds": []int64{label}, "text": "Join", "pin": true}, rg.admin, "")
	if r.Code != 200 || r.json()["chats"].(float64) != 1 {
		t.Fatalf("post = %d %s", r.Code, r.Body)
	}
	got, _, err := rg.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActInvitePosted}, Limit: 10})
	if err != nil || len(got) != 1 || got[0].Details["chats"] != 1.0 {
		t.Fatalf("audit = %+v %v", got, err)
	}
}
