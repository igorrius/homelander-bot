package mcpserver_test

import (
	"slices"
	"strings"
	"testing"
)

func TestMCPStock(t *testing.T) {
	e := newEnv(t)
	// The default agent reads the stock but may not change it: stock needs its own consent.
	if names := e.toolNames(e.access); !slices.Contains(names, "stock_house_get") || slices.Contains(names, "stock_rules_apply") {
		t.Errorf("default tools = %v", names)
	}
	s := e.session(e.tokenWith(e.admin, "read stock", nil))
	if g := text(call(t, s, "stock_guide", nil)); !strings.Contains(g, "Numbers by entrance") && !strings.Contains(g, "byEntrance") {
		t.Errorf("guide = %.80q", g)
	}

	h := ok(t, s, "stock_house_save", map[string]any{"name": "Block 7", "address": "7 Example Street", "floors": 5})
	hid := h["id"]
	rules := []map[string]any{{"floor_from": 1, "floor_to": 5, "per_floor": 2, "type": "apartment", "start": 1,
		"entrance_from": 1, "entrance_to": 4, "exceptions": []map[string]any{{"entrance": 2, "floor": 1, "count": 1}}}}
	prev := ok(t, s, "stock_rules_preview", map[string]any{"house_id": hid, "rules": rules})
	by := prev["byEntrance"].(map[string]any)
	if prev["createCount"] != float64(39) || by["2"].([]any)[0] != "11–19" || by["4"].([]any)[0] != "30–39" {
		t.Fatalf("preview = %v", prev)
	}
	if got := ok(t, s, "stock_house_get", map[string]any{"house_id": hid}); len(got["premises"].([]any)) != 0 {
		t.Fatal("preview changed the stock")
	}
	// Only creates: applied at once, entrances made.
	if out := ok(t, s, "stock_rules_apply", map[string]any{"house_id": hid, "rules": rules}); out["applied"] != true || out["proposal"] != nil {
		t.Fatalf("apply = %v", out)
	}
	got := ok(t, s, "stock_house_get", map[string]any{"house_id": hid})
	house := got["house"].(map[string]any)
	if len(got["premises"].([]any)) != 39 || len(house["entrances"].([]any)) != 4 || len(got["rules"].([]any)) != 1 {
		t.Fatalf("house = %v, %d premises", house, len(got["premises"].([]any)))
	}
	ent := house["entrances"].([]any)[1].(map[string]any)
	if out := ok(t, s, "stock_entrance_rename", map[string]any{"entrance_id": ent["id"], "name": "Section B"}); out["name"] != "Section B" {
		t.Errorf("rename = %v", out)
	}

	// Areas: a single premise, then an import.
	first := got["premises"].([]any)[0].(map[string]any)
	p := ok(t, s, "stock_premise_save", map[string]any{"id": first["id"], "area_total": 45.5, "rooms": 2})
	if p["area_total"] != 45.5 || p["origin"] != "rule" || p["entrance"] != float64(1) {
		t.Errorf("premise = %v", p)
	}
	csv := "house,number,area_total\nBlock 7,2,50.25\nBlock 7,X-1,\nNowhere,3,1\n"
	imp := ok(t, s, "stock_import", map[string]any{"csv": csv})
	if imp["dry_run"] != true || imp["updated"] != float64(1) || imp["skipped"] != float64(2) {
		t.Fatalf("import dry run = %v", imp)
	}
	if imp := ok(t, s, "stock_import", map[string]any{"csv": csv, "dry_run": false}); imp["updated"] != float64(1) {
		t.Fatalf("import = %v", imp)
	}

	// Fewer floors would remove premises: a proposal, nothing changes.
	rules[0]["id"] = got["rules"].([]any)[0].(map[string]any)["id"]
	rules[0]["floor_to"] = 4
	out := ok(t, s, "stock_rules_apply", map[string]any{"house_id": hid, "rules": rules, "note": "the top floor is an attic"})
	prop, _ := out["proposal"].(map[string]any)
	if out["applied"] != false || prop == nil || out["removeCount"] != float64(8) {
		t.Fatalf("removing apply = %v", out)
	}
	if got := ok(t, s, "stock_house_get", map[string]any{"house_id": hid}); len(got["premises"].([]any)) != 39 {
		t.Fatal("a removing apply changed the stock before an admin applied it")
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if got := ok(t, s, "stock_house_get", map[string]any{"house_id": hid}); len(got["premises"].([]any)) != 31 {
		t.Errorf("after the admin applied: %d premises", len(got["premises"].([]any)))
	}

	// Deleting a premise and an empty entrance are proposals too.
	del := ok(t, s, "stock_premise_delete", map[string]any{"premise_id": first["id"]})["proposal"].(map[string]any)
	e.applyProposal(int64(del["id"].(float64)))
	if _, _, err := e.deps.Stock.Premise(ctx, int64(first["id"].(float64))); err == nil {
		t.Error("premise not deleted after apply")
	}
	if g := ok(t, s, "stock_house_save", map[string]any{"name": "Garage", "kind": "other"}); g["kind"] != "other" {
		t.Errorf("garage = %v", g)
	}
	res := call(t, s, "stock_entrance_delete", map[string]any{"entrance_id": ent["id"]})
	if !res.IsError || !strings.Contains(text(res), "in_use") {
		t.Errorf("delete an entrance with premises = %v %q", res.IsError, text(res))
	}

	// Writing without the stock permission is refused.
	if res := call(t, e.session(e.access), "stock_house_save", map[string]any{"name": "X"}); !res.IsError || !strings.Contains(text(res), "insufficient_scope") {
		t.Errorf("default agent wrote the stock: %q", text(res))
	}
}
