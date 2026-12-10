package mcpserver_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestMCPSiteMobileMenu(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read settings data", nil))
	site := ok(t, s, "site_get", nil)
	if got := fmt.Sprint(site["mobile_menu"]); got != "map[center:cabinet order:[]]" {
		t.Fatalf("default mobile_menu = %s", got)
	}
	items, _ := site["mobile_menu_items"].([]any)
	if len(items) < 2 || items[0] != "cabinet" || items[len(items)-1] != "site" {
		t.Fatalf("mobile_menu_items = %v", items)
	}
	site = ok(t, s, "site_save", map[string]any{"mobile_menu": map[string]any{"center": "site", "order": []string{"feed", "cabinet"}}})
	if got := fmt.Sprint(site["mobile_menu"]); got != "map[center:site order:[feed cabinet]]" {
		t.Fatalf("saved mobile_menu = %s", got)
	}
	if res := call(t, s, "site_save", map[string]any{"mobile_menu": map[string]any{"center": "Not An Item"}}); !res.IsError || !strings.Contains(text(res), "center") {
		t.Fatalf("bad center = %s", text(res))
	}
}
