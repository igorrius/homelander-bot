package httpapi_test

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestStockEntrancesAPI(t *testing.T) {
	e, tok := adminEnv(t)
	path := fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", e.house.ID)
	rule := map[string]any{"floorFrom": 1, "floorTo": 5, "perFloor": 2, "type": "apartment", "start": 1, "entranceFrom": 1, "entranceTo": 4,
		"exceptions": []map[string]any{{"entrance": 2, "floor": 1, "count": 1}}}
	r := e.do("POST", path, map[string]any{"rules": []any{rule}, "dryRun": true}, tok, "")
	if r.Code != 200 || fmt.Sprint(r.json()["newEntrances"]) != "[1 2 3 4]" {
		t.Fatalf("dry run = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", path, map[string]any{"rules": []any{rule}}, tok, ""); r.Code != 200 {
		t.Fatalf("apply = %d %s", r.Code, r.Body)
	}
	v := e.do("GET", fmt.Sprintf("/api/v1/admin/stock/%d", e.house.ID), nil, tok, "").json()
	es := v["entrances"].([]any)
	if len(es) != 4 || es[1].(map[string]any)["number"] != float64(2) || es[1].(map[string]any)["premises"] != float64(9) {
		t.Fatalf("entrances = %v", es)
	}
	saved := v["rules"].([]any)[0].(map[string]any)
	if saved["entranceFrom"] != float64(1) || saved["entranceTo"] != float64(4) || len(saved["exceptions"].([]any)) != 1 {
		t.Errorf("rule = %v", saved)
	}
	var eleven map[string]any
	for _, p := range v["premises"].([]any) {
		if p.(map[string]any)["number"] == "11" {
			eleven = p.(map[string]any)
		}
	}
	if eleven["entranceNumber"] != float64(2) || eleven["entranceName"] != "" || eleven["entranceId"] != es[1].(map[string]any)["id"] {
		t.Fatalf("premise 11 = %v", eleven)
	}
	hits := e.do("GET", "/api/v1/register/premises?q=11", nil, "", "").json()["items"].([]any)
	if hit := hits[0].(map[string]any); hit["number"] != "11" || hit["entranceNumber"] != float64(2) {
		t.Errorf("registration search hit = %v", hit)
	}
	id := int64(eleven["id"].(float64))
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/premises/%d", id), map[string]any{"entranceId": nil}, tok, "")
	if p := r.json()["premise"].(map[string]any); r.Code != 200 || p["entranceId"] != nil || p["origin"] != "manual" {
		t.Errorf("clear entrance = %d %s", r.Code, r.Body)
	}
	list, total := items(t, e.do("GET", fmt.Sprintf("/api/v1/admin/premises?house=%d&entrance=none", e.house.ID), nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["number"] != "11" {
		t.Errorf("without entrance = %v %v", total, list)
	}
	_, total = items(t, e.do("GET", fmt.Sprintf("/api/v1/admin/premises?entrance=%v", es[2].(map[string]any)["id"]), nil, tok, ""))
	if total != 10 {
		t.Errorf("entrance 3 = %v", total)
	}
	stats := e.do("GET", fmt.Sprintf("/api/v1/admin/houses/%d", e.house.ID), nil, tok, "").json()["stats"].(map[string]any)
	if by := stats["byEntrance"].([]any); len(by) != 4 || by[0].(map[string]any)["apartments"].(map[string]any)["total"] != float64(10) {
		t.Errorf("stats by entrance = %v", stats["byEntrance"])
	}
}

func TestEntranceRenameDelete(t *testing.T) {
	e, tok := adminEnv(t)
	rule := map[string]any{"floorFrom": 1, "floorTo": 1, "perFloor": 1, "type": "apartment", "start": 1, "entranceFrom": 1, "entranceTo": 2}
	e.do("POST", fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", e.house.ID), map[string]any{"rules": []any{rule}}, tok, "")
	all := e.do("GET", "/api/v1/admin/entrances", nil, tok, "")
	var es []map[string]any
	if err := json.Unmarshal(all.Body.Bytes(), &es); err != nil {
		t.Fatal(err)
	}
	if all.Code != 200 || len(es) != 2 || es[0]["houseName"] != e.house.Name {
		t.Fatalf("entrances = %d %s", all.Code, all.Body)
	}
	first := fmt.Sprintf("/api/v1/admin/entrances/%v", es[0]["id"])
	if r := e.do("PATCH", first, map[string]any{"name": "Секція А"}, tok, ""); r.Code != 200 || r.json()["name"] != "Секція А" {
		t.Errorf("rename = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", first, nil, tok, ""); r.Code != 422 {
		t.Errorf("delete in use = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", first, nil, "", ""); r.Code != 401 && r.Code != 403 {
		t.Errorf("delete without a session = %d", r.Code)
	}
	rule["entranceTo"] = 1
	e.do("POST", fmt.Sprintf("/api/v1/admin/houses/%d/premises/apply", e.house.ID), map[string]any{"rules": []any{rule}}, tok, "")
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/entrances/%v", es[1]["id"]), nil, tok, ""); r.Code != 204 {
		t.Errorf("delete empty = %d %s", r.Code, r.Body)
	}
}
