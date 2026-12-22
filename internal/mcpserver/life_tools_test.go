package mcpserver_test

import "testing"

func TestMCPCommunityLife(t *testing.T) {
	e := newEnvWith(t, nil)
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	v := ok(t, e.session(e.tokenWith(e.admin, "read", nil)), "community_life", map[string]any{})
	if _, has := v["registration"]; !has || v["vehicles"] != nil || v["requests"] != nil || v["chats"] != nil {
		t.Fatalf("life = %v", v)
	}
}
