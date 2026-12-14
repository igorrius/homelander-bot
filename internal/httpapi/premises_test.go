package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestRegisterPremiseSearch(t *testing.T) {
	e := newAPIEnv(t)
	big := e.mkHouse("Big", 100, 130)
	tech := domain.Premise{HouseID: big.ID, Number: "1Т", Type: domain.PremiseTechnical, SortKey: "1Т", Origin: domain.OriginManual}
	if err := e.r.Premises.Create(ctx, &tech); err != nil {
		t.Fatal(err)
	}
	r := e.do("GET", "/api/v1/register/premises?q=1", nil, "", "")
	list, _ := r.json()["items"].([]any)
	if r.Code != 200 || len(list) != 20 {
		t.Fatalf("search = %d, %d items", r.Code, len(list))
	}
	first := list[0].(map[string]any)
	if first["number"] != "1" || first["houseName"] != "1" || first["type"] != "apartment" {
		t.Errorf("first = %v", first)
	}
	for _, key := range []string{"residents", "occupied", "floor", "notes"} {
		if _, ok := first[key]; ok {
			t.Errorf("the public search shows %q", key)
		}
	}
	if strings.Contains(r.Body.String(), "1Т") {
		t.Error("technical premise offered")
	}
	if r := e.do("GET", "/api/v1/register/premises?q=", nil, "", ""); len(r.json()["items"].([]any)) != 0 {
		t.Errorf("empty query = %s", r.Body)
	}
	for range 70 {
		r = e.do("GET", "/api/v1/register/premises?q=2", nil, "", "203.0.113.9")
	}
	if r.Code != 429 {
		t.Errorf("after 70 searches = %d", r.Code)
	}
}

func TestStockApplyAndPremiseCRUD(t *testing.T) {
	e, tok := adminEnv(t)
	rules := map[string]any{"rules": []map[string]any{{"floorFrom": 1, "floorTo": 2, "perFloor": 5, "type": "apartment", "start": 1}}, "dryRun": true}
	path := fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", e.house.ID)
	r := e.do("POST", path, rules, tok, "")
	if r.Code != 200 || len(r.json()["update"].([]any)) != 10 || r.json()["dryRun"] != true {
		t.Fatalf("dry run = %d %s", r.Code, r.Body)
	}
	if v := e.do("GET", fmt.Sprintf("/api/v1/admin/stock/%d", e.house.ID), nil, tok, "").json(); len(v["rules"].([]any)) != 0 {
		t.Fatalf("dry run saved rules: %v", v["rules"])
	}
	rules["dryRun"] = false
	if r := e.do("POST", path, rules, tok, ""); r.Code != 200 {
		t.Fatalf("apply = %d %s", r.Code, r.Body)
	}
	v := e.do("GET", fmt.Sprintf("/api/v1/admin/stock/%d", e.house.ID), nil, tok, "").json()
	ps := v["premises"].([]any)
	if len(v["rules"].([]any)) != 1 || len(ps) != 10 || ps[0].(map[string]any)["floor"] != float64(1) || ps[0].(map[string]any)["origin"] != "rule" {
		t.Fatalf("stock = %v", v)
	}
	bad := map[string]any{"rules": []map[string]any{{"floorFrom": 1, "floorTo": 1, "perFloor": 5, "type": "apartment", "start": 1},
		{"floorFrom": 2, "floorTo": 2, "perFloor": 5, "type": "apartment", "start": 3}}}
	if r := e.do("POST", path, bad, tok, ""); r.Code != 422 || r.json()["error"].(map[string]any)["details"].(map[string]any)["number"] != "3" {
		t.Errorf("overlap = %d %s", r.Code, r.Body)
	}

	r = e.do("POST", "/api/v1/admin/premises", map[string]any{"number": "K-1", "type": "technical", "floor": -1}, tok, "")
	if r.Code != 201 || r.json()["premise"].(map[string]any)["houseId"] != nil {
		t.Fatalf("create community premise = %d %s", r.Code, r.Body)
	}
	cid := int64(r.json()["premise"].(map[string]any)["id"].(float64))
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/premises/%d", cid), map[string]any{"floor": nil, "notes": "boiler room"}, tok, "")
	if p := r.json()["premise"].(map[string]any); r.Code != 200 || p["floor"] != nil || p["notes"] != "boiler room" {
		t.Errorf("patch = %d %s", r.Code, r.Body)
	}
	if v := e.do("GET", "/api/v1/admin/stock/common", nil, tok, "").json(); v["house"] != nil || len(v["premises"].([]any)) != 1 {
		t.Errorf("common stock = %v", v)
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/premises?house=common", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["number"] != "K-1" {
		t.Errorf("list common = %v", list)
	}
	_, total = items(t, e.do("GET", fmt.Sprintf("/api/v1/admin/premises?house=%d&floor=2", e.house.ID), nil, tok, ""))
	if total != 5 {
		t.Errorf("floor 2 = %v", total)
	}

	// A premise someone lives in cannot be removed; an empty one can.
	e.do("POST", "/api/v1/register", e.registration("+380500000001"), "", "")
	busy := e.apt(e.house, 3)
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/premises/%d", busy), nil, tok, ""); r.Code != 422 {
		t.Errorf("delete in use = %d %s", r.Code, r.Body)
	}
	card := e.do("GET", fmt.Sprintf("/api/v1/admin/premises/%d", busy), nil, tok, "").json()
	if res := card["residents"].([]any); len(res) != 1 || res[0].(map[string]any)["user"].(map[string]any)["phone"] != "+380500000001" {
		t.Errorf("card = %v", card)
	}
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/premises/%d", cid), nil, tok, ""); r.Code != 204 {
		t.Errorf("delete = %d %s", r.Code, r.Body)
	}
}

func TestPremisesStatsArePublic(t *testing.T) {
	e := newAPIEnv(t)
	r := e.do("GET", "/api/v1/public/data/premises.stats", nil, "", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"apartment":10`) || strings.Contains(r.Body.String(), "residents") {
		t.Errorf("premises.stats = %d %s", r.Code, r.Body)
	}
}

// TestPremiseCardResidentsNeedPeopleView: every role opens a premise card, but who lives there (names, phones, roles,
// status) is shown only with people.view; without it the residents list is empty (R12). Phones stay masked without
// people.contacts.
func TestPremiseCardResidentsNeedPeopleView(t *testing.T) {
	e := newAPIEnv(t)
	busy := e.apt(e.house, 3)
	e.mkResident("+380500000001", busy)
	path := fmt.Sprintf("/api/v1/admin/premises/%d", busy)
	card := func(who, tok string) map[string]any {
		t.Helper()
		r := e.do("GET", path, nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("%s card = %d %s", who, r.Code, r.Body)
		}
		v := r.json()
		if v["premise"].(map[string]any)["number"] != "3" {
			t.Errorf("%s premise = %v", who, v["premise"])
		}
		return v
	}
	_, feedTok := e.holder("+380500000002", e.withRole("feed", domain.PermFeedPublish))
	if v := card("feed", feedTok); v["residents"] == nil || len(v["residents"].([]any)) != 0 || strings.Contains(fmt.Sprint(v), "+380500000001") {
		t.Errorf("feed sees residents: %v", v)
	}
	_, viewTok := e.holder("+380500000003", e.withRole("viewer", domain.PermPeopleView))
	_, propTok := e.holder("+380500000004", e.withRole("property", domain.PermPropertyManage)) // implies people.view (R13)
	adminTok := e.login(e.mkUser("+380500000099", admin))
	// Their phone is whole only with people.contacts (spec §5.4).
	masked := domain.MaskPhone("+380500000001")
	for who, tok := range map[string]string{"people.view": viewTok, "property.manage": propTok, "administrator": adminTok} {
		want := masked
		if who == "administrator" {
			want = "+380500000001"
		}
		res := card(who, tok)["residents"].([]any)
		if len(res) != 1 || res[0].(map[string]any)["user"].(map[string]any)["phone"] != want {
			t.Errorf("%s residents = %v", who, res)
		}
	}
}
