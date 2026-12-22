package mcpserver_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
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
	// roles is granted only when ticked, so every scope is ticked here.
	all := e.toolNames(e.tokenWith(e.admin, domain.ScopeString(domain.MCPScopes), domain.MCPScopes))
	for _, want := range []string{"data_catalog", "page_update_draft", "simple_page_update_draft", "report_file", "asset_upload", "role_assign"} {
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

// TestMCPProposals: an agent widens an item's visibility and changes its value
// in one data_set_value; the value changes at once, the visibility waits. The
// agent sees its proposals, not another agent's.
func TestMCPProposals(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	ok(t, s, "data_set_value", map[string]any{"key": "house.note", "value_type": "text", "value": "a"})
	out := ok(t, s, "data_set_value", map[string]any{"key": "house.note", "value": "b", "visibility": "public", "note": "home page"})
	prop, _ := out["proposal"].(map[string]any)
	if out["value"] != "b" || out["visibility"] != "admins" || prop == nil || prop["status"] != "pending" {
		t.Fatalf("data_set_value = %v", out)
	}
	// Narrowing and keeping stay direct.
	if out := ok(t, s, "data_set_value", map[string]any{"key": "house.note", "value": "c", "visibility": "admins"}); out["proposal"] != nil {
		t.Errorf("same visibility made a proposal: %v", out)
	}
	list := ok(t, s, "proposal_list", map[string]any{"status": "pending"})
	if list["total"] != float64(1) {
		t.Fatalf("proposal_list = %v", list)
	}
	got := ok(t, s, "proposal_get", map[string]any{"id": prop["id"]})
	if got["kind"] != domain.ProposalDataVisibility || got["note"] != "home page" || got["preview"].(map[string]any)["to"] != "public" {
		t.Errorf("proposal_get = %v", got)
	}
	// Another agent of the same admin does not see it.
	other := e.session(e.token(e.admin))
	if l := ok(t, other, "proposal_list", nil); l["total"] != float64(0) {
		t.Errorf("other agent's list = %v", l)
	}
	if res := call(t, other, "proposal_get", map[string]any{"id": prop["id"]}); !res.IsError {
		t.Error("other agent read the proposal")
	}
	// Rejected: the agent reads the comment.
	if _, err := e.deps.Proposals.Reject(ctx, int64(prop["id"].(float64)), "not yet", domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	if got := ok(t, s, "proposal_get", map[string]any{"id": prop["id"]}); got["status"] != "rejected" || got["comment"] != "not yet" {
		t.Errorf("after reject = %v", got)
	}
}

// TestMCPSchemasHaveNoBytes: a json.RawMessage in a tool's input or output is declared as an array of bytes, so the
// server refuses the real value (an object, a text). Such a field must be any instead.
func TestMCPSchemasHaveNoBytes(t *testing.T) {
	e := newReportEnv(t).env
	res, err := e.session(e.tokenWith(e.admin, domain.ScopeString(domain.MCPScopes), domain.MCPScopes)).ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if x["type"] == "integer" && x["minimum"] == float64(0) && x["maximum"] == float64(255) {
				t.Errorf("%s is declared as bytes", path)
			}
			for k, c := range x {
				walk(path+"."+k, c)
			}
		case []any:
			for i, c := range x {
				walk(fmt.Sprintf("%s[%d]", path, i), c)
			}
		}
	}
	for _, tl := range res.Tools {
		for side, schema := range map[string]any{"input": tl.InputSchema, "output": tl.OutputSchema} {
			raw, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			var v any
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatal(err)
			}
			walk(tl.Name+" "+side, v)
		}
	}
	if len(res.Tools) < 50 {
		t.Errorf("only %d tools checked", len(res.Tools))
	}
}
