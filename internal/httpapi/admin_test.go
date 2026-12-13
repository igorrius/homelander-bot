package httpapi_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestAdminRoutesRequireAdmin(t *testing.T) {
	e := newAPIEnv(t)
	resident := e.login(e.mkUser("+380500000001"))
	routes := [][2]string{
		{"GET", "/api/v1/admin/summary"}, {"GET", "/api/v1/admin/community"}, {"GET", "/api/v1/admin/users"}, {"POST", "/api/v1/admin/users"},
		{"GET", "/api/v1/admin/users/1"}, {"PATCH", "/api/v1/admin/users/1"}, {"POST", "/api/v1/admin/users/1/approve"},
		{"POST", "/api/v1/admin/users/1/reject"}, {"POST", "/api/v1/admin/users/1/disable"}, {"POST", "/api/v1/admin/users/1/enable"},
		{"DELETE", "/api/v1/admin/users/1/channels/1"}, {"POST", "/api/v1/admin/users/1/residencies"},
		{"PATCH", "/api/v1/admin/residencies/1"}, {"DELETE", "/api/v1/admin/residencies/1"},
		{"GET", "/api/v1/admin/houses"}, {"POST", "/api/v1/admin/houses"}, {"GET", "/api/v1/admin/houses/1"},
		{"PATCH", "/api/v1/admin/houses/1"}, {"GET", "/api/v1/admin/stock/1"}, {"GET", "/api/v1/admin/premises"},
		{"POST", "/api/v1/admin/houses/1/premises/apply"}, {"DELETE", "/api/v1/admin/premises/1"},
		{"GET", "/api/v1/admin/statuses"}, {"POST", "/api/v1/admin/statuses"}, {"PATCH", "/api/v1/admin/statuses/1"},
		{"GET", "/api/v1/admin/site"}, {"PUT", "/api/v1/admin/site"},
		{"POST", "/api/v1/admin/site/icon"}, {"DELETE", "/api/v1/admin/site/icon"}, {"PUT", "/api/v1/admin/site/menu"},
		{"GET", "/api/v1/admin/audit"},
		{"GET", "/api/v1/admin/proposals"}, {"GET", "/api/v1/admin/proposals/1"}, {"POST", "/api/v1/admin/proposals/1/apply"},
		{"POST", "/api/v1/admin/proposals/1/reject"},
		{"GET", "/api/v1/admin/languages"}, {"POST", "/api/v1/admin/languages"}, {"GET", "/api/v1/admin/languages/pl/file"},
		{"PUT", "/api/v1/admin/languages/pl/file"}, {"DELETE", "/api/v1/admin/languages/pl"},
	}
	for _, rt := range routes {
		if r := e.do(rt[0], rt[1], "{}", "", ""); r.Code != 401 {
			t.Errorf("%s %s anonymous = %d", rt[0], rt[1], r.Code)
		}
		if r := e.do(rt[0], rt[1], "{}", resident, ""); r.Code != 403 {
			t.Errorf("%s %s resident = %d", rt[0], rt[1], r.Code)
		}
	}
}

func adminEnv(t *testing.T) (*apiEnv, string) {
	e := newAPIEnv(t)
	return e, e.login(e.mkUser("+380500000099", admin))
}

func items(t *testing.T, r resp) ([]any, float64) {
	t.Helper()
	v := r.json()
	list, _ := v["items"].([]any)
	total, _ := v["total"].(float64)
	return list, total
}

func TestUsersListSearchAndPaging(t *testing.T) {
	e, tok := adminEnv(t)
	for i := range 30 {
		e.mkUser(fmt.Sprintf("+3805000001%02d", i), func(u *domain.User) { u.LastName = fmt.Sprintf("Петренко%02d", i) })
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/users?q=петренко&page=2&pageSize=25", nil, tok, ""))
	if total != 30 || len(list) != 5 {
		t.Errorf("page 2: %d items, total %v", len(list), total)
	}
	list, total = items(t, e.do("GET", "/api/v1/admin/users?isAdmin=true", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["hasTelegram"] != true || list[0].(map[string]any)["status"] != "active" {
		t.Errorf("admins = %v", list)
	}
	if r := e.do("GET", "/api/v1/admin/users?pageSize=1000", nil, tok, ""); r.Code != 200 {
		t.Errorf("oversized page = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/users?status=bogus", nil, tok, ""); r.Code != 422 {
		t.Errorf("bad status filter = %d", r.Code)
	}
}

func TestUsersListNewestFirst(t *testing.T) {
	e, tok := adminEnv(t)
	e.mkUser("+380500000101", func(u *domain.User) { u.LastName = "Abel" })
	e.mkUser("+380500000102", func(u *domain.User) { u.LastName = "Zed" })
	list, _ := items(t, e.do("GET", "/api/v1/admin/users?sort=newest&isAdmin=false", nil, tok, ""))
	if len(list) != 2 || list[0].(map[string]any)["lastName"] != "Zed" {
		t.Errorf("newest first = %v", list)
	}
	if r := e.do("GET", "/api/v1/admin/users?sort=bogus", nil, tok, ""); r.Code != 422 {
		t.Errorf("bad sort = %d", r.Code)
	}
}

func TestApproveFlow(t *testing.T) {
	e, tok := adminEnv(t)
	e.do("POST", "/api/v1/register", e.registration("+380500000001"), "", "")
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pendingApplications"] != float64(1) {
		t.Fatalf("summary = %v", v)
	}
	list, _ := items(t, e.do("GET", "/api/v1/admin/users?status=pending_approval", nil, tok, ""))
	id := int64(list[0].(map[string]any)["id"].(float64))
	r := e.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(id, 10)+"/approve", nil, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["status"] != "awaiting_activation" {
		t.Errorf("approve = %d %s", r.Code, r.Body)
	}
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pendingApplications"] != float64(0) ||
		v["awaitingActivation"] != float64(1) || v["activeUsers"] != float64(1) {
		t.Errorf("summary after = %v", v)
	}
	if r := e.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(id, 10)+"/approve", nil, tok, ""); r.Code != 409 {
		t.Errorf("approve twice = %d", r.Code)
	}
}

func TestAddUserAndCard(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("POST", "/api/v1/admin/users", map[string]any{"phone": "0500000005", "firstName": "Ада", "lastName": "Лав", "isResident": false, "isAdmin": true}, tok, "")
	if r.Code != 201 {
		t.Fatalf("add = %d %s", r.Code, r.Body)
	}
	card := r.json()
	u := card["user"].(map[string]any)
	// The old role switch is accepted and not read: roles are given through the role endpoints.
	if u["phone"] != "+380500000005" || u["status"] != "awaiting_activation" || u["isAdmin"] != false {
		t.Errorf("user = %v", u)
	}
	id := strconv.Itoa(int(u["id"].(float64)))
	got := e.do("GET", "/api/v1/admin/users/"+id, nil, tok, "").json()
	if _, ok := got["channels"].([]any); !ok {
		t.Errorf("channels = %#v", got["channels"])
	}
	audit := got["audit"].([]any)
	if len(audit) != 1 || audit[0].(map[string]any)["action"] != "user.created" {
		t.Errorf("audit = %v", audit)
	}
	if r := e.do("GET", "/api/v1/admin/users/9999", nil, tok, ""); r.Code != 404 {
		t.Errorf("missing user = %d", r.Code)
	}
}

// TestPatchUserIgnoresRoleFlags: the old role switches are accepted and not read; roles are given through the role
// endpoints (roles Task 5).
func TestPatchUserIgnoresRoleFlags(t *testing.T) {
	e, tok := adminEnv(t)
	me, _ := e.r.Users.GetByPhone(ctx, "+380500000099")
	r := e.do("PATCH", "/api/v1/admin/users/"+strconv.FormatInt(me.ID, 10), map[string]any{"isAdmin": false}, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["isAdmin"] != true {
		t.Errorf("isAdmin false on self = %d %s", r.Code, r.Body)
	}
	other := e.mkUser("+380500000001")
	r = e.do("PATCH", "/api/v1/admin/users/"+strconv.FormatInt(other.ID, 10), map[string]any{"isAdmin": true, "isOperator": true,
		"isResident": true, "firstName": "Нове"}, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["isAdmin"] != false || r.json()["user"].(map[string]any)["firstName"] != "Нове" {
		t.Errorf("isAdmin true = %d %s", r.Code, r.Body)
	}
}

// TestDisableLastAdmin: the only Administrator can't disable themselves: 409 last_admin, and nothing changes.
func TestDisableLastAdmin(t *testing.T) {
	e, tok := adminEnv(t)
	me, _ := e.r.Users.GetByPhone(ctx, "+380500000099")
	r := e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/disable", me.ID), nil, tok, "")
	if r.Code != 409 || r.errCode() != "last_admin" {
		t.Errorf("disable the last admin = %d %s", r.Code, r.Body)
	}
	if got, _ := e.r.Users.Get(ctx, me.ID); got.Status != domain.StatusActive || !got.IsAdministrator() {
		t.Errorf("the last admin changed: %+v", got)
	}
}

func TestUnlinkChannel(t *testing.T) {
	e, tok := adminEnv(t)
	u := e.mkUser("+380500000001")
	ch := domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: "77", ChatID: "77"}
	_ = e.r.Channels.Create(ctx, &ch)
	r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/users/%d/channels/%d", u.ID, ch.ID), nil, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["status"] != "awaiting_activation" || len(r.json()["channels"].([]any)) != 0 {
		t.Errorf("unlink = %d %s", r.Code, r.Body)
	}
}

func TestActivateManually(t *testing.T) {
	e, tok := adminEnv(t)
	u := e.mkUser("+447911000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	r := e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/activate", u.ID), nil, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["status"] != "active" {
		t.Errorf("activate = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/activate", u.ID), nil, tok, "")
	if r.Code != 409 {
		t.Errorf("activate twice = %d %s", r.Code, r.Body)
	}
}

func TestResidencyCRUD(t *testing.T) {
	e, tok := adminEnv(t)
	u := e.mkUser("+380500000001")
	r := e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/residencies", u.ID), map[string]any{"premiseId": e.apt(e.house, 4), "statusId": e.owner.ID}, tok, "")
	if r.Code != 201 {
		t.Fatalf("add residency = %d %s", r.Code, r.Body)
	}
	res := r.json()["residencies"].([]any)[0].(map[string]any)
	rid := int64(res["id"].(float64))
	if res["houseName"] != "1" || res["number"] != "4" || res["type"] != "apartment" || res["houseId"] != float64(e.house.ID) {
		t.Errorf("residency = %v", res)
	}
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/residencies/%d", rid), map[string]any{"premiseId": e.apt(e.house, 5), "statusId": e.owner.ID}, tok, "")
	if r.Code != 200 || r.json()["residencies"].([]any)[0].(map[string]any)["number"] != "5" {
		t.Errorf("patch residency = %d %s", r.Code, r.Body)
	}
	r = e.do("DELETE", fmt.Sprintf("/api/v1/admin/residencies/%d", rid), nil, tok, "")
	if r.Code != 200 || len(r.json()["residencies"].([]any)) != 0 {
		t.Errorf("delete residency = %d %s", r.Code, r.Body)
	}
}

func TestHouseDetailStats(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("POST", "/api/v1/admin/houses", map[string]any{"name": "24", "address": "Test st. 24", "latitude": 50.4, "longitude": 30.5,
		"kind": "residential", "sortOrder": 2, "archived": false}, tok, "")
	if r.Code != 201 || r.json()["kind"] != "residential" {
		t.Fatalf("create house = %d %s", r.Code, r.Body)
	}
	hid := int64(r.json()["id"].(float64))
	r = e.do("POST", fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", hid), map[string]any{"rules": []map[string]any{
		{"floorFrom": 1, "floorTo": 2, "perFloor": 4, "type": "apartment", "start": 121},
		{"floorFrom": -1, "floorTo": -1, "perFloor": 2, "type": "parking", "prefix": "П-", "start": 1}}}, tok, "")
	if r.Code != 200 || len(r.json()["create"].([]any)) != 10 {
		t.Fatalf("apply = %d %s", r.Code, r.Body)
	}
	pid := e.apt(domain.House{ID: hid, Name: "24"}, 125)
	e.do("POST", "/api/v1/register", map[string]any{"phone": "+380500000001", "firstName": "A", "lastName": "B", "premiseId": pid,
		"statusId": e.owner.ID, "consent": true, "locale": "uk"}, "", "")
	v := e.do("GET", fmt.Sprintf("/api/v1/admin/houses/%d", hid), nil, tok, "").json()
	st := v["stats"].(map[string]any)
	apts := st["byType"].(map[string]any)["apartment"].(map[string]any)
	if apts["total"] != float64(8) || apts["withResidents"] != float64(1) ||
		st["byType"].(map[string]any)["parking"].(map[string]any)["total"] != float64(2) || st["people"] != float64(1) ||
		st["byUserStatus"].(map[string]any)["pending_approval"] != float64(1) ||
		st["byResidencyStatus"].(map[string]any)[strconv.FormatInt(e.owner.ID, 10)] != float64(1) {
		t.Errorf("house detail = %v", v)
	}
	list := e.do("GET", "/api/v1/admin/houses", nil, tok, "")
	var hs []map[string]any
	_ = jsonUnmarshal(list.Body.Bytes(), &hs)
	if len(hs) != 2 || hs[1]["premises"] != float64(10) {
		t.Errorf("houses = %v", hs)
	}
}

func TestStatusCRUD(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("POST", "/api/v1/admin/statuses", map[string]any{"code": "relative", "names": map[string]string{"uk": "Родич", "en": "Relative"}, "sortOrder": 3}, tok, "")
	if r.Code != 201 {
		t.Fatalf("create status = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/statuses/%d", id), map[string]any{"code": "relative", "names": map[string]string{"uk": "Член родини"}, "archived": true}, tok, "")
	if r.Code != 200 || r.json()["archived"] != true {
		t.Errorf("patch status = %d %s", r.Code, r.Body)
	}
	var all []any
	_ = jsonUnmarshal(e.do("GET", "/api/v1/admin/statuses", nil, tok, "").Body.Bytes(), &all)
	if len(all) != 4 {
		t.Errorf("statuses incl. archived = %d", len(all))
	}
}

func TestAuditList(t *testing.T) {
	e, tok := adminEnv(t)
	u := e.mkUser("+380500000001")
	e.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/disable", u.ID), nil, tok, "")
	list, total := items(t, e.do("GET", fmt.Sprintf("/api/v1/admin/audit?userId=%d", u.ID), nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["action"] != "user.disabled" || list[0].(map[string]any)["actorUserId"] == nil {
		t.Errorf("audit = %v", list)
	}
	_, all := items(t, e.do("GET", "/api/v1/admin/audit", nil, tok, ""))
	if all < 3 {
		t.Errorf("all audit total = %v", all)
	}
}

func TestAuditNames(t *testing.T) {
	e, tok := adminEnv(t)
	e.do("POST", "/api/v1/register", e.registration("+380500000001"), "", "")
	list, _ := items(t, e.do("GET", "/api/v1/admin/users?status=pending_approval", nil, tok, ""))
	id := int64(list[0].(map[string]any)["id"].(float64))
	e.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(id, 10)+"/approve", nil, tok, "")
	e.do("POST", "/api/v1/admin/houses", map[string]any{"name": "House Z"}, tok, "")
	e.do("PATCH", "/api/v1/admin/statuses/"+strconv.FormatInt(e.owner.ID, 10), map[string]any{"code": e.owner.Code, "names": map[string]string{"uk": "Власник", "en": "Owner"}, "sortOrder": 1}, tok, "")
	if err := e.r.Audit.Add(ctx, domain.AuditEntry{At: e.now, Action: domain.ActUserApproved, Target: domain.UserTarget(9999)}); err != nil {
		t.Fatal(err)
	}
	r := e.do("GET", "/api/v1/admin/audit?pageSize=100", nil, tok, "")
	if r.Code != 200 {
		t.Fatalf("audit = %d %s", r.Code, r.Body)
	}
	entries, _ := items(t, r)
	find := func(action, target string) map[string]any {
		for _, x := range entries {
			m := x.(map[string]any)
			if m["action"] == action && m["target"] == target {
				return m
			}
		}
		t.Fatalf("no %s %s in %v", action, target, entries)
		return nil
	}
	approved := find(domain.ActUserApproved, domain.UserTarget(id))
	if approved["targetName"] != "Тест Мешканець" || approved["actorName"] != "F L" {
		t.Errorf("approved names = %v / %v", approved["targetName"], approved["actorName"])
	}
	for _, x := range entries {
		m := x.(map[string]any)
		if m["action"] == domain.ActHouseCreated && m["targetName"] != "House Z" && m["targetName"] != e.house.Name {
			t.Errorf("house name = %v", m["targetName"])
		}
	}
	status := find(domain.ActStatusUpdated, domain.StatusTarget(e.owner.ID))
	if names, _ := status["targetNames"].(map[string]any); names["uk"] != "Власник" {
		t.Errorf("status names = %v", status["targetNames"])
	}
	gone := find(domain.ActUserApproved, domain.UserTarget(9999))
	if gone["targetName"] != "" {
		t.Errorf("missing user name = %v", gone["targetName"])
	}
	v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json()
	if _, ok := v["disabledUsers"]; !ok {
		t.Errorf("summary = %v", v)
	}
	if _, ok := v["rejectedUsers"]; !ok {
		t.Errorf("summary = %v", v)
	}
}

func TestAuditNamesForChatsTopicsLabels(t *testing.T) {
	e, tok := adminEnv(t)
	chat := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "Test chat", State: domain.ChatNew, BotStatus: "member", FirstSeenAt: e.now, LastSeenAt: e.now}
	if err := e.r.Chats.Create(ctx, &chat); err != nil {
		t.Fatal(err)
	}
	topic := domain.Topic{ChatID: chat.ID, ExternalID: "7", Title: "Parking", FirstSeenAt: e.now, LastSeenAt: e.now}
	if err := e.r.Topics.Create(ctx, &topic); err != nil {
		t.Fatal(err)
	}
	label := domain.Label{Name: "news", CreatedAt: e.now, UpdatedAt: e.now}
	if err := e.r.Labels.Create(ctx, &label); err != nil {
		t.Fatal(err)
	}
	person := e.mkUser("+380500000005", func(u *domain.User) { u.FirstName, u.LastName = "Ann", "Lee" })
	if err := e.r.Audit.Add(ctx, domain.AuditEntry{At: e.now, Action: domain.ActLabelBound, Target: domain.UserTarget(person.ID), Details: map[string]any{"labelId": label.ID}}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{domain.ChatTarget(chat.ID), domain.TopicTarget(topic.ID), domain.LabelAuditTarget(label.ID), domain.LabelAuditTarget(999)} {
		if err := e.r.Audit.Add(ctx, domain.AuditEntry{At: e.now, Action: "x", Target: target}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := items(t, e.do("GET", "/api/v1/admin/audit?pageSize=100", nil, tok, ""))
	got := map[string]any{}
	for _, x := range entries {
		m := x.(map[string]any)
		got[m["target"].(string)] = m["targetName"]
	}
	want := map[string]string{
		domain.ChatTarget(chat.ID):        "Test chat",
		domain.TopicTarget(topic.ID):      "Test chat › Parking",
		domain.LabelAuditTarget(label.ID): "news",
		domain.LabelAuditTarget(999):      "",
		domain.UserTarget(person.ID):      "Ann Lee",
	}
	for target, name := range want {
		if got[target] != name {
			t.Errorf("%s name = %v, want %q", target, got[target], name)
		}
	}
}

func TestAdminPatchMCP(t *testing.T) {
	e, tok := adminEnv(t)
	me, _ := e.r.Users.GetByPhone(ctx, "+380500000099")
	r := e.do("PATCH", "/api/v1/admin/users/"+strconv.FormatInt(me.ID, 10), map[string]any{"isMcp": true}, tok, "")
	if r.Code != 200 || r.json()["user"].(map[string]any)["isMcp"] != true {
		t.Errorf("patch isMcp = %d %s", r.Code, r.Body)
	}
	other := e.mkUser("+380500000001")
	r = e.do("PATCH", "/api/v1/admin/users/"+strconv.FormatInt(other.ID, 10), map[string]any{"isMcp": true}, tok, "")
	if r.Code != 422 {
		t.Errorf("isMcp on a resident = %d %s", r.Code, r.Body)
	}
}

func TestSiteHomeItemsAPI(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("PUT", "/api/v1/admin/site", map[string]any{"defaultLocale": "uk", "homeItems": []map[string]any{
		{"key": "contacts", "title": map[string]string{"uk": "Контакти"}}, {"key": "house.address"}}}, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	want := `"homeItems":[{"key":"contacts","title":{"uk":"Контакти"}},{"key":"house.address","title":{}}]`
	for _, got := range []resp{r, e.do("GET", "/api/v1/site", nil, "", "")} {
		if !strings.Contains(got.Body.String(), want) {
			t.Fatalf("body = %s", got.Body)
		}
	}
	r = e.do("PUT", "/api/v1/admin/site", map[string]any{"defaultLocale": "uk", "homeItems": []map[string]any{{"key": "Bad Key"}}}, tok, "")
	if r.Code != 422 || r.json()["error"].(map[string]any)["fields"].(map[string]any)["homeItems"] != "invalid" {
		t.Fatalf("bad key = %d %s", r.Code, r.Body)
	}
	if !strings.Contains(e.do("GET", "/api/v1/site", nil, "", "").Body.String(), `"homeItems":[{"key":"contacts"`) {
		t.Fatal("refused save changed the items")
	}
}

func TestSiteMobileMenuAPI(t *testing.T) {
	e, tok := adminEnv(t)
	// The default: the cabinet in the middle, the system's order.
	if !strings.Contains(e.do("GET", "/api/v1/site", nil, "", "").Body.String(), `"mobileMenu":{"center":"cabinet","order":[]}`) {
		t.Fatal("default menu missing")
	}
	r := e.do("PUT", "/api/v1/admin/site/menu", map[string]any{"center": "site", "order": []string{"cabinet", "feed", "polls"}}, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	want := `"mobileMenu":{"center":"site","order":["cabinet","feed","polls"]}`
	for _, got := range []resp{r, e.do("GET", "/api/v1/site", nil, "", "")} {
		if !strings.Contains(got.Body.String(), want) {
			t.Fatalf("body = %s", got.Body)
		}
	}
	// A module's resident action may sit in the middle.
	if r := e.do("PUT", "/api/v1/admin/site/menu", map[string]any{"center": "action:gate:open", "order": []string{}}, tok, ""); r.Code != 200 {
		t.Fatalf("action center = %d %s", r.Code, r.Body)
	}
	for _, c := range []struct {
		body  map[string]any
		field string
		code  string
	}{
		{map[string]any{"center": "Bad Item"}, "center", "invalid"},
		{map[string]any{"center": "site", "order": []string{"feed", "feed"}}, "order", "duplicate"},
		{map[string]any{"center": "site", "order": []string{"action:gate:open"}}, "order", "invalid"},
	} {
		if r := e.do("PUT", "/api/v1/admin/site/menu", c.body, tok, ""); r.Code != 422 || fieldOf(r, c.field) != c.code {
			t.Errorf("%v = %d %s", c.body, r.Code, r.Body)
		}
	}
	if !strings.Contains(e.do("GET", "/api/v1/site", nil, "", "").Body.String(), `"mobileMenu":{"center":"action:gate:open","order":[]}`) {
		t.Fatal("refused saves changed the menu")
	}
}

func TestSitePictureGone(t *testing.T) {
	e, tok := adminEnv(t)
	for _, m := range []string{"PUT", "DELETE"} {
		if r := e.do(m, "/api/v1/admin/site/picture", nil, tok, ""); r.Code != 404 {
			t.Errorf("%s picture = %d %s", m, r.Code, r.Body)
		}
	}
	for _, path := range []string{"/api/v1/site", "/api/v1/admin/site"} {
		if _, ok := e.do("GET", path, nil, tok, "").json()["pictureUrl"]; ok {
			t.Errorf("%s still has pictureUrl", path)
		}
	}
}

func TestAuditModuleActor(t *testing.T) {
	e, tok := adminEnv(t)
	if err := e.r.Audit.Add(context.Background(), domain.AuditEntry{At: time.Now(), ActorService: "penalties", Action: "penalty.expired", Target: "penalty:1"}); err != nil {
		t.Fatal(err)
	}
	list, _ := items(t, e.do("GET", "/api/v1/admin/audit", nil, tok, ""))
	if got := list[0].(map[string]any); got["actorService"] != "penalties" || got["actorUserId"] != nil {
		t.Errorf("audit[0] = %v", got)
	}
}
