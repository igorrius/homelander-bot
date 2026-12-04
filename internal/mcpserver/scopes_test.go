package mcpserver_test

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/mcpserver"
)

// tokenWith connects a new agent for u that asks for scope and is granted
// granted (nil: all it asked for).
func (e *env) tokenWith(u domain.User, scope string, granted []string) string {
	e.t.Helper()
	c, err := e.deps.Auth.Register(ctx, "Scoped", []string{cb})
	if err != nil {
		e.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(verifier))
	code, err := e.deps.Auth.Approve(ctx, u, domain.MCPAuthRequest{ClientID: c.ID, RedirectURI: cb,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]), Method: "S256", Scope: scope, Granted: granted}, domain.Actor{UserID: &u.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	tk, err := e.deps.Auth.Exchange(ctx, code, c.ID, cb, verifier)
	if err != nil {
		e.t.Fatal(err)
	}
	if tk.Scope == "" {
		e.t.Fatal("token answer has no scope")
	}
	return tk.Access
}

func (e *env) toolNames(token string) []string {
	e.t.Helper()
	res, err := e.session(token).ListTools(ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	sort.Strings(names)
	return names
}

// TestMCPEveryToolHasAScope: a tool missing from toolScopes would never be
// offered, so every tool of a full-scope server must be listed there.
func TestMCPEveryToolHasAScope(t *testing.T) {
	re := newReportEnv(t)
	e := re.env
	all := e.toolNames(e.tokenWith(e.admin, domain.ScopeString(domain.MCPScopes), nil))
	for _, want := range []string{"data_catalog", "page_update_draft", "simple_page_update_draft", "report_file", "asset_upload"} {
		if !slices.Contains(all, want) {
			t.Fatalf("full-scope tools/list lacks %s: %v", want, all)
		}
	}
	for _, name := range all {
		if _, ok := mcpserver.ToolScopes[name]; !ok {
			t.Errorf("tool %s has no scope in toolScopes", name)
		}
	}
	for name := range mcpserver.ToolScopes {
		if !slices.Contains(all, name) {
			t.Errorf("toolScopes names %s, which no server registers", name)
		}
	}
}

func TestMCPScopes(t *testing.T) {
	e := newPagesEnv(t)

	// A read-only agent lists only read tools.
	ro := e.tokenWith(e.admin, "read", nil)
	names := e.toolNames(ro)
	for _, n := range names {
		if mcpserver.ToolScopes[n] != domain.ScopeRead {
			t.Errorf("read-only agent lists %s (%s)", n, mcpserver.ToolScopes[n])
		}
	}
	if !slices.Contains(names, "data_catalog") || !slices.Contains(names, "page_guide") {
		t.Errorf("read-only tools = %v", names)
	}
	// A write call anyway is a readable tool error naming the scope, and changes nothing.
	s := e.session(ro)
	res := call(t, s, "data_set_value", map[string]any{"key": "house.note", "value_type": "text", "value": "x"})
	if !res.IsError || !strings.Contains(text(res), "insufficient_scope") || !strings.Contains(text(res), `"data"`) {
		t.Errorf("write with read scope = %v %q", res.IsError, text(res))
	}
	if _, err := e.deps.Data.Get(ctx, "house.note"); err == nil {
		t.Error("a read-only agent created a data item")
	}

	// The admin unticks pages on the consent screen: data tools, no page drafts.
	dataOnly := e.tokenWith(e.admin, "read data pages", []string{"data"})
	names = e.toolNames(dataOnly)
	if !slices.Contains(names, "data_set_value") || slices.Contains(names, "page_create_draft") || slices.Contains(names, "simple_page_create") {
		t.Errorf("data-only tools = %v", names)
	}
	res = call(t, e.session(dataOnly), "page_create_draft", map[string]any{"files": []map[string]any{{"path": "index.html", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "insufficient_scope") {
		t.Errorf("page draft with data scope = %v %q", res.IsError, text(res))
	}

	// The default agent (no scope asked) keeps every tool it had before scopes.
	full := e.toolNames(e.access)
	if !slices.Contains(full, "data_set_value") || !slices.Contains(full, "page_create_draft") {
		t.Errorf("default tools = %v", full)
	}

	// Narrowing on the user card takes effect on the next request of a live token.
	if _, err := e.deps.Auth.SetScopes(ctx, e.grant.ID, []string{"read"}, domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	if names := e.toolNames(e.access); slices.Contains(names, "data_set_value") {
		t.Errorf("after narrowing, tools = %v", names)
	}
}
