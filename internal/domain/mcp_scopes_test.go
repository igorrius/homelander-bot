package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestParseScopes(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][]string{
		"":                      {"read", "data", "pages"},
		"bogus other":           {"read", "data", "pages"},
		"pages":                 {"read", "pages"},
		"pages data read pages": {"read", "data", "pages"},
		"read":                  {"read"},
		"data bogus":            {"read", "data"},
		// roles is never granted because an agent asks: only an Administrator's tick gives it.
		"read roles":       {"read"},
		"roles":            {"read"},
		"pages roles data": {"read", "data", "pages"},
	} {
		if got := domain.ParseScopes(in); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseScopes(%q) = %v, want %v", in, got, want)
		}
	}
}

// grantOf is the admin's grant for the test client.
func (m *mcpEnv) grantOf() domain.MCPGrant {
	m.t.Helper()
	gs, err := m.auth.Grants(ctx, m.admin.ID)
	if err != nil || len(gs) != 1 {
		m.t.Fatalf("Grants = %+v, %v", gs, err)
	}
	return gs[0]
}

func TestMCPScopesConsent(t *testing.T) {
	t.Parallel()
	m := newMCPEnv(t)

	// No scope asked: the default set, as every agent had before scopes.
	tk := m.tokens()
	if tk.Scope != "read data pages" {
		t.Errorf("token scope = %q", tk.Scope)
	}
	p, err := m.auth.Verify(ctx, tk.Access)
	if err != nil || !reflect.DeepEqual(p.Grant.Scopes, []string{"read", "data", "pages"}) {
		t.Fatalf("Verify = %+v, %v", p.Grant, err)
	}
	if n := m.auditCount(domain.ActMCPScopesChanged); n != 0 {
		t.Errorf("first consent audited a scope change %d times", n)
	}

	// A new consent where the admin unticks data narrows the grant, and is audited.
	r := m.req()
	r.Granted = []string{"pages"}
	code, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin))
	if err != nil {
		t.Fatal(err)
	}
	tk, err = m.auth.Exchange(ctx, code, m.client.ID, claudeCB, verifier)
	if err != nil || tk.Scope != "read pages" {
		t.Fatalf("narrowed token = %q, %v", tk.Scope, err)
	}
	if g := m.grantOf(); !reflect.DeepEqual(g.Scopes, []string{"read", "pages"}) || !g.Has("pages") || g.Has("data") {
		t.Errorf("grant scopes = %v", g.Scopes)
	}
	if n := m.auditCount(domain.ActMCPScopesChanged); n != 1 {
		t.Errorf("scope change audited %d times", n)
	}
	// A refresh keeps the grant's scopes.
	tk, err = m.auth.Refresh(ctx, tk.Refresh, m.client.ID)
	if err != nil || tk.Scope != "read pages" {
		t.Errorf("refreshed token = %q, %v", tk.Scope, err)
	}

	// The admin may tick a scope the agent did not ask for (stock is never in the default set)…
	r = m.req()
	r.Scope = "read pages"
	r.Granted = []string{"pages", "stock"}
	if _, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin)); err != nil {
		t.Fatal(err)
	}
	if g := m.grantOf(); !reflect.DeepEqual(g.Scopes, []string{"read", "pages", "stock"}) {
		t.Errorf("ticked stock = %v", g.Scopes)
	}
	// …but not an unknown one.
	r.Granted = []string{"pages", "everything"}
	if _, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin)); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Errorf("unknown scope = %v", err)
	}
	// Read is always granted, even when unticked.
	r.Granted = []string{}
	if _, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin)); err != nil {
		t.Fatal(err)
	}
	if g := m.grantOf(); !reflect.DeepEqual(g.Scopes, []string{"read"}) {
		t.Errorf("read-only grant = %v", g.Scopes)
	}

	// roles: asked for, it is not granted…
	r = m.req()
	r.Scope = "read roles"
	if _, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin)); err != nil {
		t.Fatal(err)
	}
	if g := m.grantOf(); g.Has(domain.ScopeRoles) {
		t.Errorf("roles granted because the agent asked: %v", g.Scopes)
	}
	// …an Administrator ticking it grants it…
	r.Granted = []string{"pages", "roles"}
	if _, err := m.auth.Approve(ctx, m.admin, r, actor(m.admin)); err != nil {
		t.Fatal(err)
	}
	if g := m.grantOf(); !reflect.DeepEqual(g.Scopes, []string{"read", "pages", "roles"}) {
		t.Errorf("ticked roles = %v", g.Scopes)
	}
	// …and nobody without Administrator may tick it.
	notAdmin := m.admin
	notAdmin.Roles = nil
	if _, err := m.auth.Approve(ctx, notAdmin, r, actor(m.admin)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("roles ticked without Administrator = %v", err)
	}
}

func TestMCPSetScopes(t *testing.T) {
	t.Parallel()
	m := newMCPEnv(t)
	tk := m.tokens()
	g := m.grantOf()

	got, err := m.auth.SetScopes(ctx, g.ID, []string{"pages"}, actor(m.admin))
	if err != nil || !reflect.DeepEqual(got.Scopes, []string{"read", "pages"}) {
		t.Fatalf("SetScopes = %v, %v", got.Scopes, err)
	}
	// The live token sees the narrower scopes at once.
	if p, err := m.auth.Verify(ctx, tk.Access); err != nil || p.Grant.Has("data") {
		t.Errorf("after narrowing, Verify = %v, %v", p.Grant.Scopes, err)
	}
	if n := m.auditCount(domain.ActMCPScopesChanged); n != 1 {
		t.Errorf("audited %d times", n)
	}
	// Widening needs a new consent.
	if _, err := m.auth.SetScopes(ctx, g.ID, []string{"pages", "data"}, actor(m.admin)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("widening = %v", err)
	}
	// The same scopes again change nothing and are not audited.
	if _, err := m.auth.SetScopes(ctx, g.ID, []string{"read", "pages"}, actor(m.admin)); err != nil || m.auditCount(domain.ActMCPScopesChanged) != 1 {
		t.Errorf("no-op = %v, audits %d", err, m.auditCount(domain.ActMCPScopesChanged))
	}
	if err := m.auth.Revoke(ctx, g.ID, actor(m.admin)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.auth.SetScopes(ctx, g.ID, []string{"read"}, actor(m.admin)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("revoked grant = %v", err)
	}
}
