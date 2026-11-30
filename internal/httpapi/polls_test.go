package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// pollUser makes a resident of flat apt of the env's house with a status.
func pollUser(t *testing.T, e *apiEnv, phone string, apt int, st domain.ResidencyStatus) (domain.User, string) {
	t.Helper()
	u := e.mkUser(phone)
	r := domain.Residency{UserID: u.ID, HouseID: e.house.ID, Apartment: apt, StatusID: st.ID, CreatedAt: e.now}
	if err := e.r.Residencies.Create(ctx, &r); err != nil {
		t.Fatal(err)
	}
	return u, e.login(u)
}

func statusByCode(t *testing.T, e *apiEnv, code string) domain.ResidencyStatus {
	t.Helper()
	sts, _ := e.r.Statuses.List(ctx, false)
	for _, s := range sts {
		if s.Code == code {
			return s
		}
	}
	t.Fatalf("no status %s", code)
	return domain.ResidencyStatus{}
}

func newPoll(t *testing.T, e *apiEnv, tok string, extra map[string]any) int64 {
	t.Helper()
	body := map[string]any{"question": "Cameras?", "statusIds": []int64{e.owner.ID},
		"endsAt": e.now.Add(72 * time.Hour).Format(time.RFC3339)}
	for k, v := range extra {
		body[k] = v
	}
	r := e.do("POST", "/api/v1/admin/polls", body, tok, "")
	if r.Code != 201 || r.json()["state"] != "draft" {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/polls/%d/publish", id), nil, tok, ""); r.Code != 200 || r.json()["state"] != "open" {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
	return id
}

func TestPollAdminFlow(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("POST", "/api/v1/admin/polls", map[string]any{"question": " ", "statusIds": []int64{e.owner.ID},
		"endsAt": e.now.Add(time.Hour).Format(time.RFC3339)}, tok, "")
	if r.Code != 422 || r.json()["error"].(map[string]any)["fields"].(map[string]any)["question"] != "required" {
		t.Fatalf("empty = %d %s", r.Code, r.Body)
	}
	id := newPoll(t, e, tok, nil)
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/polls/%d", id), map[string]any{"count": "person"}, tok, "")
	if r.Code != 422 || r.json()["error"].(map[string]any)["fields"].(map[string]any)["count"] != "frozen" {
		t.Fatalf("frozen = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", "/api/v1/admin/polls?tab=open", nil, tok, "")
	if list, total := items(t, r); r.Code != 200 || total != 1 || list[0].(map[string]any)["id"] != float64(id) {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/polls/%d/cancel", id), map[string]any{"reason": ""}, tok, ""); r.Code != 422 {
		t.Fatalf("cancel without reason = %d", r.Code)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/polls/%d/close", id), nil, tok, ""); r.Code != 200 || r.json()["state"] != "closed" {
		t.Fatalf("close = %d %s", r.Code, r.Body)
	}
	_, res := pollUser(t, e, "+380501110001", 2, e.owner)
	if r := e.do("GET", "/api/v1/admin/polls", nil, res, ""); r.Code != 403 {
		t.Fatalf("resident on admin route = %d", r.Code)
	}
}

func TestPollCabinetVisibilityAndVote(t *testing.T) {
	e, tok := adminEnv(t)
	a, aTok := pollUser(t, e, "+380501110001", 5, e.owner)
	_, bTok := pollUser(t, e, "+380501110002", 5, e.owner)
	_, tenTok := pollUser(t, e, "+380501110003", 6, statusByCode(t, e, "tenant"))
	id := newPoll(t, e, tok, map[string]any{"openVote": true})
	path := fmt.Sprintf("/api/v1/polls/%d", id)

	// A tenant may not vote in an owners' poll but sees it.
	r := e.do("GET", "/api/v1/polls?tab=open", nil, tenTok, "")
	if list, _ := r.json()["items"].([]any); r.Code != 200 || len(list) != 1 {
		t.Fatalf("tenant list = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", path, nil, tenTok, "")
	if r.Code != 200 || len(r.json()["mine"].([]any)) != 0 || r.json()["results"] != nil || r.json()["apartments"] != nil {
		t.Fatalf("tenant detail = %d %s", r.Code, r.Body)
	}
	unit := fmt.Sprintf("h%da5", e.house.ID)
	if r := e.do("POST", path+"/vote", map[string]any{"unit": unit, "options": []int{0}, "version": 0}, tenTok, ""); r.Code != 403 {
		t.Fatalf("tenant vote = %d %s", r.Code, r.Body)
	}

	r = e.do("POST", path+"/vote", map[string]any{"unit": unit, "options": []int{0}, "version": 0}, aTok, "")
	if r.Code != 200 || r.json()["version"] != float64(1) || fmt.Sprint(r.json()["options"]) != "[0]" {
		t.Fatalf("vote = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", path+"/vote", map[string]any{"unit": unit, "options": []int{1}, "version": 0}, bTok, "")
	c, _ := r.json()["conflict"].(map[string]any)
	if r.Code != 409 || c == nil || fmt.Sprint(c["options"]) != "[0]" || !strings.HasPrefix(c["castByName"].(string), "F") {
		t.Fatalf("conflict = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", path+"/vote", map[string]any{"unit": unit, "options": []int{1}, "version": 1}, bTok, ""); r.Code != 200 {
		t.Fatalf("change = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", path, nil, aTok, "")
	if mine := r.json()["mine"].([]any); len(mine) != 1 || mine[0].(map[string]any)["castByMe"] != false {
		t.Fatalf("A sees B's vote as own: %s", r.Body)
	}
	if r.Code != 200 || r.json()["voted"] != float64(1) || r.json()["results"] != nil || r.json()["apartments"] != nil {
		t.Fatalf("open, turnout only = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/polls/%d/close", id), nil, tok, ""); r.Code != 200 {
		t.Fatalf("close = %d", r.Code)
	}
	r = e.do("GET", path, nil, tenTok, "")
	apts, _ := r.json()["apartments"].([]any)
	if r.Code != 200 || r.json()["results"] == nil || len(apts) != 1 || strings.Contains(r.Body.String(), "+38050") {
		t.Fatalf("closed open vote = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", path+"/vote", map[string]any{"unit": unit, "options": []int{0}, "version": 2}, aTok, ""); r.Code != 409 ||
		r.errCode() != "poll_closed" {
		t.Fatalf("vote closed = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%d/ballots", id), nil, tok, "")
	bl, _ := r.json()["items"].([]any)
	if r.Code != 200 || len(bl) != 1 || len(bl[0].(map[string]any)["history"].([]any)) != 2 {
		t.Fatalf("ballots = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%d/export.csv", id), nil, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), "unit,vote,by,at") || !strings.Contains(r.Body.String(), "Проти") {
		t.Fatalf("csv = %d %s", r.Code, r.Body)
	}
	_ = a
}

func TestPollCabinetModuleOff(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501110001", 5, e.owner)
	if r := e.do("PUT", "/api/v1/admin/modules/polls", map[string]any{"enabled": false}, tok, ""); r.Code != 200 {
		t.Fatalf("off = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/polls", nil, res, ""); r.Code != 404 {
		t.Fatalf("list off = %d", r.Code)
	}
}

func TestPollCabinetAfterEndsAt(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501110001", 5, e.owner)
	id := newPoll(t, e, tok, map[string]any{"endsAt": e.now.Add(time.Hour).Format(time.RFC3339)})
	e.now = e.now.Add(2 * time.Hour) // past the end, sessions still alive
	r := e.do("GET", fmt.Sprintf("/api/v1/polls/%d", id), nil, res, "")
	if r.Code != 200 || len(r.json()["mine"].([]any)) != 0 || r.json()["myTurn"] != false {
		t.Fatalf("overdue poll offers voting: %s", r.Body)
	}
	unit := fmt.Sprintf("h%da5", e.house.ID)
	if r := e.do("POST", fmt.Sprintf("/api/v1/polls/%d/vote", id), map[string]any{"unit": unit, "options": []int{0}, "version": 0}, res, ""); r.Code != 409 ||
		r.errCode() != "poll_closed" {
		t.Fatalf("late vote = %d %s", r.Code, r.Body)
	}
}

func TestPollBallotsPagedAndFiltered(t *testing.T) {
	e, tok := adminEnv(t)
	other := domain.House{Name: "2", ApartmentFrom: 1, ApartmentTo: 10}
	if err := e.r.Houses.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	id := newPoll(t, e, tok, map[string]any{"houseIds": []int64{}})
	for apt := 1; apt <= 7; apt++ {
		house, phone := e.house, fmt.Sprintf("+38050222000%d", apt)
		if apt > 5 {
			house = other
		}
		u := e.mkUser(phone)
		if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, HouseID: house.ID, Apartment: apt, StatusID: e.owner.ID, CreatedAt: e.now}); err != nil {
			t.Fatal(err)
		}
		mask := uint16(1)
		if apt%2 == 0 {
			mask = 2
		}
		if _, err := e.api.Polls.Cast(ctx, id, u.ID, domain.PollUnit{HouseID: house.ID, Apartment: apt}, mask, 0, "cabinet"); err != nil {
			t.Fatal(err)
		}
	}
	base := fmt.Sprintf("/api/v1/admin/polls/%d/ballots", id)
	list, total := items(t, e.do("GET", base+"?pageSize=3&page=2", nil, tok, ""))
	if total != 7 || len(list) != 3 || list[0].(map[string]any)["apartment"] != float64(4) {
		t.Fatalf("page 2 = %v of %v", list, total)
	}
	list, total = items(t, e.do("GET", fmt.Sprintf("%s?house=%d", base, other.ID), nil, tok, ""))
	if total != 2 || len(list) != 2 {
		t.Fatalf("house filter = %v", list)
	}
	list, total = items(t, e.do("GET", base+"?option=1", nil, tok, ""))
	if total != 3 {
		t.Fatalf("option filter = %v of %v", list, total)
	}
	list, total = items(t, e.do("GET", base+"?q=6", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["apartment"] != float64(6) {
		t.Fatalf("search = %v", list)
	}
}

func TestPollAdminDetailListsOnlyFailedDeliveries(t *testing.T) {
	e, tok := adminEnv(t)
	for apt := 1; apt <= 3; apt++ {
		u, _ := pollUser(t, e, fmt.Sprintf("+38050333000%d", apt), apt, e.owner)
		_ = u
	}
	id := newPoll(t, e, tok, nil)
	r := e.do("GET", fmt.Sprintf("/api/v1/admin/polls/%d", id), nil, tok, "")
	d := r.json()
	if pending := d["delivery"].(map[string]any)["pending"]; pending != float64(3) {
		t.Fatalf("delivery = %v", d["delivery"])
	}
	if rows, _ := d["deliveries"].([]any); len(rows) != 0 {
		t.Fatalf("every delivery row sent: %d", len(rows))
	}
}

func TestPollCabinetListPages(t *testing.T) {
	e, tok := adminEnv(t)
	_, res := pollUser(t, e, "+380501110001", 5, e.owner)
	for range 3 {
		newPoll(t, e, tok, nil)
	}
	r := e.do("GET", "/api/v1/polls?tab=open&pageSize=2&page=2", nil, res, "")
	list, total := items(t, r)
	if r.Code != 200 || total != 3 || len(list) != 1 {
		t.Fatalf("page 2 = %d %s", r.Code, r.Body)
	}
}
