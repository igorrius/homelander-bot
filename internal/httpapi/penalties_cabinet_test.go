package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMyPenaltiesAPI(t *testing.T) {
	p := newPenEnv(t)
	_, tok := p.resident()
	pen := p.issue(domain.PenaltyMute, 0)
	r := p.do("GET", "/api/v1/me/penalties", nil, tok, "")
	list, _ := items(t, r)
	if r.Code != 200 || len(list) != 1 {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	it := list[0].(map[string]any)
	chats, _ := it["chats"].([]any)
	if it["kind"] != "mute" || it["state"] != "active" || it["appealable"] != true || it["appealUntil"] != nil ||
		it["appeal"] != nil || it["rule"] != nil || len(chats) != 1 || chats[0].(map[string]any)["title"] != "Our yard" {
		t.Fatalf("item = %v", it)
	}
	for _, leak := range []string{"issuedBy", "evidence", "liftedBy", "person", "externalId", "rude words"} {
		if strings.Contains(r.Body.String(), leak) {
			t.Errorf("response has %q: %s", leak, r.Body)
		}
	}
	path := fmt.Sprintf("/api/v1/me/penalties/%d/appeal", pen.ID)
	if r := p.do("POST", path, map[string]any{"text": ""}, tok, ""); r.Code != 422 || fields(r)["text"] != "required" {
		t.Fatalf("empty = %d %s", r.Code, r.Body)
	}
	r = p.do("POST", path, map[string]any{"text": "unfair"}, tok, "")
	if ap, _ := r.json()["appeal"].(map[string]any); r.Code != 201 || ap["state"] != "open" || r.json()["appealable"] != false {
		t.Fatalf("appeal = %d %s", r.Code, r.Body)
	}
	if r := p.do("POST", path, map[string]any{"text": "again"}, tok, ""); r.Code != 409 || !strings.Contains(r.Body.String(), "not_appealable") {
		t.Fatalf("again = %d %s", r.Code, r.Body)
	}
	_, other := p.resident2()
	if r := p.do("POST", path, map[string]any{"text": "mine?"}, other, ""); r.Code != 404 {
		t.Fatalf("someone else's = %d", r.Code)
	}
	if list, _ := items(t, p.do("GET", "/api/v1/me/penalties", nil, other, "")); len(list) != 0 {
		t.Fatalf("someone else's list = %v", list)
	}
	if r := p.do("GET", "/api/v1/me/penalties", nil, "", ""); r.Code != 401 {
		t.Fatalf("guest = %d", r.Code)
	}
	if _, err := p.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, false, domain.Actor{UserID: &p.admin.ID}); err != nil {
		t.Fatal(err)
	}
	if r := p.do("GET", "/api/v1/me/penalties", nil, tok, ""); r.Code != 404 {
		t.Fatalf("module off = %d", r.Code)
	}
}
