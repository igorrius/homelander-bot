package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPAuditList(t *testing.T) {
	e := newEnv(t)
	one := e.session(e.tokenWith(e.admin, "read settings", nil))
	two := e.session(e.tokenWith(e.admin, "read settings", nil))
	// Labels by status would add their own entries.
	sts, _ := e.r.Statuses.List(ctx, true)
	for _, st := range sts {
		st.AutoLabel = false
		if err := e.r.Statuses.Update(ctx, &st); err != nil {
			t.Fatal(err)
		}
	}
	ok(t, one, "site_save", map[string]any{"community_name": map[string]any{"uk": "Двір"}})
	ok(t, two, "status_save", map[string]any{"code": "guest", "names": map[string]any{"uk": "Гість"}, "auto_label": false})
	other := e.mkUser("+380500000097", func(u *domain.User) { u.Roles = adminRole() })
	if _, err := e.deps.Catalog.CreateStatus(ctx, domain.ResidencyStatus{Code: "lodger", Names: domain.LocalizedText{"uk": "Квартирант"}},
		domain.Actor{UserID: &other.ID}); err != nil {
		t.Fatal(err)
	}
	// A person's record never shows.
	if err := e.r.Audit.Add(ctx, domain.AuditEntry{ActorUserID: &other.ID, Action: domain.ActUserCreated, Target: "user:1",
		Details: map[string]any{"phone": "+380500000001"}}); err != nil {
		t.Fatal(err)
	}

	mine := ok(t, one, "audit_list", map[string]any{"this_agent": true})["entries"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["action"] != "site.updated" || mine[0].(map[string]any)["this_agent"] != true ||
		mine[0].(map[string]any)["actor"] != "you" {
		t.Fatalf("this agent = %v", mine)
	}
	all := ok(t, one, "audit_list", nil)
	body := text(call(t, one, "audit_list", nil))
	if all["total"].(float64) != 3 || strings.Contains(body, "user.created") || strings.Contains(body, "+380") {
		t.Errorf("all = %s", body)
	}
	if !strings.Contains(body, `"another_admin"`) || strings.Contains(body, `"grant"`) {
		t.Errorf("actors = %s", body)
	}
	viaMCP := ok(t, one, "audit_list", map[string]any{"via_mcp": true, "action": "status."})["entries"].([]any)
	if len(viaMCP) != 1 || viaMCP[0].(map[string]any)["this_agent"] != false || viaMCP[0].(map[string]any)["agent"] != "Scoped" {
		t.Errorf("via MCP statuses = %v", viaMCP)
	}
	if res := call(t, one, "audit_list", map[string]any{"action": "user."}); !res.IsError {
		t.Error("read people's records")
	}
	if res := call(t, one, "audit_list", map[string]any{"since": "yesterday"}); !res.IsError {
		t.Error("accepted a bad time")
	}
	if n := ok(t, one, "audit_list", map[string]any{"until": "2000-01-01T00:00:00Z"})["total"].(float64); n != 0 {
		t.Errorf("until 2000 = %v", n)
	}
}
