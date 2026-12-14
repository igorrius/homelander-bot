package domain

import (
	"fmt"
	"strings"
	"testing"
)

func TestModuleLineDiff(t *testing.T) {
	t.Parallel()
	var a []string
	for i := range 20 {
		a = append(a, fmt.Sprintf("line %d", i))
	}
	b := append([]string{}, a...)
	b[10] = "changed"
	b = append(b[:15], append([]string{"inserted"}, b[15:]...)...)
	got := lineDiff(strings.Join(a, "\n"), strings.Join(b, "\n"))
	var s []string
	for _, l := range got {
		if l.Op == "~" {
			s = append(s, fmt.Sprintf("~%d", l.Skipped))
			continue
		}
		s = append(s, l.Op+l.Text)
	}
	want := "~7| line 7| line 8| line 9|-line 10|+changed| line 11| line 12| line 13| line 14|+inserted| line 15| line 16| line 17|~2"
	if strings.Join(s, "|") != want {
		t.Errorf("diff =\n%s\nwant\n%s", strings.Join(s, "|"), want)
	}
	if d := lineDiff("same", "same"); len(d) != 1 || d[0].Op != "~" {
		t.Errorf("no change = %+v", d)
	}
}

func TestModulePermissionsAdded(t *testing.T) {
	t.Parallel()
	prev := ModuleManifest{Events: []string{"install"}, Data: ModuleData{Own: []string{"power.*"}, Read: []string{"house.*"}}}
	next := ModuleManifest{Events: []string{"install", "group.message"}, HTTP: []string{"api.grid.ua"},
		Data: ModuleData{Own: []string{"power.state"}, Read: []string{"house.address", "feed.posts"}}}
	a := permissionsOf(next).added(permissionsOf(prev))
	if fmt.Sprint(a.Events, a.Own, a.Read, a.HTTP) != "[group.message] [] [feed.posts] [api.grid.ua]" {
		t.Errorf("added = %+v", a)
	}
	stock := prev
	stock.Stock.Read = true
	if a := permissionsOf(stock).added(permissionsOf(prev)); fmt.Sprint(a.Messages) != "[stock_read]" || a.Empty() {
		t.Errorf("stock.read added = %+v", a)
	}
	act := prev
	act.Actions = []ModuleAction{{Name: "open", Permission: "open"}}
	if a := permissionsOf(act).added(permissionsOf(prev)); fmt.Sprint(a.Actions) != "[open (permission: open)]" || a.Empty() {
		t.Errorf("an action added = %+v", a)
	}
	if !permissionsOf(prev).added(permissionsOf(prev)).Empty() {
		t.Error("the same manifest adds nothing")
	}
}

func TestDiffRolePermissions(t *testing.T) {
	t.Parallel()
	name := map[string]string{"en": "x"}
	prev := ModuleManifest{Permissions: []ModuleRolePermission{{Key: "open", Name: name}},
		Actions: []ModuleAction{{Name: "open", Permission: "open"}}}
	next := prev
	next.Permissions = append(append([]ModuleRolePermission{}, prev.Permissions...), ModuleRolePermission{Key: "cameras.view", Name: name, Risk: true})
	p := permissionsOf(next)
	if fmt.Sprint(p.RolePermissions) != "[open cameras.view (risk)]" || fmt.Sprint(p.Actions) != "[open (permission: open)]" {
		t.Errorf("permissionsOf = %+v", p)
	}
	a := p.added(permissionsOf(prev))
	if fmt.Sprint(a.RolePermissions) != "[cameras.view (risk)]" || len(a.Actions) != 0 || a.Empty() {
		t.Errorf("added = %+v", a)
	}
	if r := permissionsOf(ModuleManifest{}).RolePermissions; r == nil || len(r) != 0 {
		t.Errorf("no permissions = %#v, want an empty list", r)
	}
}
