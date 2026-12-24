package domain

import (
	"context"
	"slices"
	"strings"
)

// MCP scopes: what one connected agent may do. Every tool needs one; read is
// always granted (an agent that can read nothing is of no use).
const (
	ScopeRead     = "read"     // every read tool and guide
	ScopeData     = "data"     // data space writes and image uploads
	ScopePages    = "pages"    // site, simple page, news post and questionnaire drafts
	ScopeStock    = "stock"    // housing stock: houses, entrances, premises and their rules
	ScopeSettings = "settings" // community settings: the site's texts, residency statuses, modules, projects' estimates and expenses
	ScopeModules  = "modules"  // build, test and propose modules (an admin installs them)
	// ScopeRoles lets an agent read roles, make and narrow them, and propose wider rights. It is never in the default
	// set and never granted because an agent asks (ParseScopes drops it): only an Administrator's tick on the consent
	// screen gives it (Approve).
	ScopeRoles = "roles"
	// ScopePersonal lets an agent see personal data unmasked: phone values and
	// phone columns of the data space. Without it they are masked.
	ScopePersonal = "personal"
)

// MCPScopes lists every scope in the order the consent screen shows them.
var MCPScopes = []string{ScopeRead, ScopeData, ScopePages, ScopeStock, ScopeSettings, ScopeModules, ScopeRoles, ScopePersonal}

// MCPDefaultScopes is what an agent gets when it asks for no scope: what every
// agent could do before scopes existed, so older clients keep working. Other
// scopes (stock, settings, modules, roles, personal) are granted only when the admin ticks them on the consent screen.
var MCPDefaultScopes = []string{ScopeRead, ScopeData, ScopePages}

// ActMCPScopesChanged is an admin narrowing an agent's scopes on a user card.
const ActMCPScopesChanged = "mcp.scopes_changed"

// ParseScopes reads an OAuth scope string (space-separated). Unknown scopes are
// dropped; read is always added; an empty or all-unknown string means the
// default set. roles counts as asked for but is dropped too: an agent never
// gets it by asking. The result is in MCPScopes order.
func ParseScopes(s string) []string {
	asked := strings.Fields(s)
	known := 0
	for _, a := range asked {
		if slices.Contains(MCPScopes, a) {
			known++
		}
	}
	if known == 0 {
		return slices.Clone(MCPDefaultScopes)
	}
	asked = slices.DeleteFunc(asked, func(a string) bool { return a == ScopeRoles })
	return NormalizeScopes(append(asked, ScopeRead))
}

// NormalizeScopes keeps the known scopes of in, once each, in MCPScopes order,
// always with read.
func NormalizeScopes(in []string) []string {
	out := []string{}
	for _, s := range MCPScopes {
		if s == ScopeRead || slices.Contains(in, s) {
			out = append(out, s)
		}
	}
	return out
}

// ScopeString is the OAuth form of scopes: space-separated.
func ScopeString(scopes []string) string { return strings.Join(scopes, " ") }

// subsetOf reports whether every scope of a is in b.
func subsetOf(a, b []string) bool {
	for _, s := range a {
		if !slices.Contains(b, s) {
			return false
		}
	}
	return true
}

// Has reports whether the grant allows scope.
func (g MCPGrant) Has(scope string) bool { return slices.Contains(g.Scopes, scope) }

// SetScopes narrows an agent's scopes from the user card. Widening needs a new
// consent, so scopes the grant does not have are refused (ErrForbidden); read
// stays whatever is asked. A revoked grant is ErrNotFound.
func (s *McpAuthService) SetScopes(ctx context.Context, grantID int64, scopes []string, a Actor) (MCPGrant, error) {
	scopes = NormalizeScopes(scopes)
	var g MCPGrant
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if g, err = s.R.MCP.GetGrant(ctx, grantID); err != nil {
			return err
		}
		if g.RevokedAt != nil {
			return ErrNotFound
		}
		if !subsetOf(scopes, g.Scopes) {
			return ErrForbidden
		}
		if slices.Equal(scopes, g.Scopes) {
			return nil
		}
		from := g.Scopes
		if err := s.R.MCP.SetGrantScopes(ctx, g.ID, scopes); err != nil {
			return err
		}
		g.Scopes = scopes
		return s.audit(ctx, a, ActMCPScopesChanged, g.UserID, map[string]any{"client": g.ClientName,
			"from": ScopeString(from), "to": ScopeString(scopes)})
	})
	return g, err
}
