package httpapi_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// invitationsList reads GET /api/v1/admin/invitations as tok.
func invitationsList(t *testing.T, e *apiEnv, tok string) []map[string]any {
	t.Helper()
	r := e.do("GET", "/api/v1/admin/invitations", nil, tok, "")
	if r.Code != http.StatusOK {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	var list []map[string]any
	if err := jsonUnmarshal(r.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// listed returns the invitation id of the list, nil when absent.
func listed(list []map[string]any, id float64) map[string]any {
	for _, x := range list {
		if x["id"] == id {
			return x
		}
	}
	return nil
}

// TestInvitationEndpoints: an Administrator invites a person with a role and gets the one-time link; the list shows
// the invitation without its code or link; a revoked one shows revoked. "Activate without Telegram" refuses an
// invitation that gives a role (422 roles) and makes the account of one with a phone and a premise.
func TestInvitationEndpoints(t *testing.T) {
	e := newAPIEnv(t)
	adm := e.mkUser("+380500000099", admin)
	tok := e.login(adm)
	news := e.withRole("news", domain.PermFeedPublish)

	r := e.do("POST", "/api/v1/admin/invitations", map[string]any{"firstName": "Olena", "lastName": "Koval",
		"phone": "+380500000123", "roleIds": []int64{news.ID}, "premises": []any{}, "days": 0}, tok, "")
	if r.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	link, _ := r.json()["link"].(string)
	const prefix = "https://t.me/test_bot?start=inv_"
	if code, ok := strings.CutPrefix(link, prefix); !ok || len(code) != 22 {
		t.Errorf("link = %q", link)
	}
	inv, _ := r.json()["invitation"].(map[string]any)
	id, _ := inv["id"].(float64)
	if id == 0 || inv["status"] != "open" || inv["firstName"] != "Olena" || inv["phone"] != "+380500000123" {
		t.Errorf("created = %v", inv)
	}

	list := invitationsList(t, e, tok)
	got := listed(list, id)
	if got == nil {
		t.Fatalf("not listed: %v", list)
	}
	for _, k := range []string{"code", "link", "codeHash", "CodeHash"} {
		if _, ok := got[k]; ok {
			t.Errorf("the list carries %s: %v", k, got)
		}
	}
	code := strings.TrimPrefix(link, prefix)
	if body := e.do("GET", "/api/v1/admin/invitations", nil, tok, "").Body.String(); strings.Contains(body, code) {
		t.Errorf("the list shows the code: %s", body)
	}
	roles, _ := got["roles"].([]any)
	createdBy, _ := got["createdBy"].(map[string]any)
	if len(roles) != 1 || roles[0].(map[string]any)["key"] != "news" || createdBy["id"] != float64(adm.ID) ||
		createdBy["name"] == "" || got["acceptedUser"] != nil || got["expiresAt"] == nil || got["createdAt"] == nil {
		t.Errorf("listed = %v", got)
	}

	// An invitation that gives a role can't be activated without the messenger.
	path := "/api/v1/admin/invitations/" + strconv.Itoa(int(id))
	r = e.do("POST", path+"/activate", nil, tok, "")
	fields, _ := r.json()["error"].(map[string]any)["fields"].(map[string]any)
	if r.Code != http.StatusUnprocessableEntity || fields["roles"] == nil {
		t.Errorf("activate with a role = %d %s", r.Code, r.Body)
	}

	if r = e.do("DELETE", path, nil, tok, ""); r.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", r.Code, r.Body)
	}
	if got := listed(invitationsList(t, e, tok), id); got == nil || got["status"] != "revoked" {
		t.Errorf("after revoke = %v", got)
	}

	// A resident without Telegram: the phone and a premise, no role.
	r = e.do("POST", "/api/v1/admin/invitations", map[string]any{"firstName": "Taras", "phone": "0500000124",
		"premises": []map[string]any{{"premiseId": e.apt(e.house, 4), "statusId": e.owner.ID}}}, tok, "")
	if r.Code != http.StatusCreated {
		t.Fatalf("create a resident = %d %s", r.Code, r.Body)
	}
	pid := int(r.json()["invitation"].(map[string]any)["id"].(float64))
	r = e.do("POST", "/api/v1/admin/invitations/"+strconv.Itoa(pid)+"/activate", nil, tok, "")
	if r.Code != http.StatusOK {
		t.Fatalf("activate = %d %s", r.Code, r.Body)
	}
	u, _ := r.json()["user"].(map[string]any)
	if u["status"] != "active" || u["phone"] != "+380500000124" || u["resident"] != true {
		t.Errorf("activated = %v", u)
	}
	acc := listed(invitationsList(t, e, tok), float64(pid))
	if by, _ := acc["acceptedUser"].(map[string]any); acc["status"] != "accepted" || by["id"] != u["id"] || by["name"] != "Taras" {
		t.Errorf("accepted = %v", acc)
	}

	// An open invitation whose lifetime is over shows expired before the sweep closes it.
	r = e.do("POST", "/api/v1/admin/invitations", map[string]any{"firstName": "Late", "roleIds": []int64{news.ID}, "days": 1}, tok, "")
	if r.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	late, _ := r.json()["invitation"].(map[string]any)["id"].(float64)
	e.now = e.now.Add(25 * time.Hour)
	tok = e.login(adm) // the session idled out meanwhile
	if got := listed(invitationsList(t, e, tok), late); got == nil || got["status"] != "expired" {
		t.Errorf("past its lifetime = %v", got)
	}

	// Validation names the field.
	r = e.do("POST", "/api/v1/admin/invitations", map[string]any{"firstName": "", "days": 31}, tok, "")
	if fields, _ := r.json()["error"].(map[string]any)["fields"].(map[string]any); r.Code != http.StatusUnprocessableEntity ||
		fields["firstName"] != "required" || fields["days"] != "too_long" || fields["access"] != "required" {
		t.Errorf("invalid = %d %s", r.Code, r.Body)
	}
}

// TestInvitationPhoneMasked: a people.manage holder without people.contacts sees the invitation's phone masked.
func TestInvitationPhoneMasked(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000099", admin))
	if r := e.do("POST", "/api/v1/admin/invitations", map[string]any{"firstName": "Olena", "phone": "+380501112233",
		"premises": []map[string]any{{"premiseId": e.apt(e.house, 4), "statusId": e.owner.ID}}}, tok, ""); r.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	_, mgr := e.holder("+380500000098", e.withRole("manager", domain.PermPeopleManage))
	list := invitationsList(t, e, mgr)
	if len(list) != 1 || list[0]["phone"] != domain.MaskPhone("+380501112233") {
		t.Errorf("list without people.contacts = %v", list)
	}
}

// TestAddUserRouteGone: adding a person by phone is gone; invitations replace it (spec §6).
func TestAddUserRouteGone(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000099", admin))
	r := e.do("POST", "/api/v1/admin/users", map[string]any{"phone": "0500000005", "firstName": "A", "lastName": "B"}, tok, "")
	if r.Code != http.StatusNotFound && r.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/v1/admin/users = %d %s", r.Code, r.Body)
	}
	if _, err := e.r.Users.GetByPhone(ctx, "+380500000005"); err == nil {
		t.Error("a person was added")
	}
}
