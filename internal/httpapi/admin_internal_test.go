package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestHandleAdminRefusesUnknownPermissions: a route naming a key outside the catalog, or the Administrator's "*",
// stops the server at start instead of being served.
func TestHandleAdminRefusesUnknownPermissions(t *testing.T) {
	ok := func(http.ResponseWriter, *http.Request) {}
	for _, p := range []domain.Permission{"nope", domain.PermAll, ""} {
		t.Run(string(p), func(t *testing.T) {
			s, _ := newTestServer(t, testStatic())
			defer func() {
				r := recover()
				if r == nil {
					t.Fatalf("permission %q registered without a panic", p)
				}
				if msg, _ := r.(string); !strings.Contains(msg, "GET /api/v1/admin/x") {
					t.Errorf("panic = %v, want the route named", r)
				}
			}()
			handleAdmin(s, map[string]adminRoute{"GET /api/v1/admin/x": {p, ok}})
		})
	}
	// A known key and staff register.
	s, _ := newTestServer(t, testStatic())
	handleAdmin(s, map[string]adminRoute{
		"GET /api/v1/admin/a": {domain.PermFeedPublish, ok},
		"GET /api/v1/admin/b": {domain.PermStaff, ok},
	})
}
