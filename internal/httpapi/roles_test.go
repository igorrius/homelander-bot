package httpapi_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/httpapi"
)

func TestOperatorRoute(t *testing.T) {
	t.Parallel()
	for pattern, want := range map[string]bool{
		"GET /api/v1/admin/users":                              true,
		"POST /api/v1/admin/users/{id}/approve":                true,
		"POST /api/v1/admin/users/{id}/move-out":               true,
		"GET /api/v1/admin/users/erase-requests":               true,
		"POST /api/v1/admin/users/{id}/erase":                  false,
		"POST /api/v1/admin/users/{id}/erase/decline":          false,
		"PATCH /api/v1/admin/users/{id}":                       true,
		"POST /api/v1/admin/penalties":                         true,
		"POST /api/v1/admin/feed/posts/{id}/publish":           true,
		"POST /api/v1/admin/polls/{id}/publish":                true,
		"POST /api/v1/admin/chats/{id}/accept":                 true,
		"GET /api/v1/admin/houses":                             true,
		"POST /api/v1/admin/premises/{id}/documents":           true,
		"PATCH /api/v1/admin/houses/{id}":                      false,
		"DELETE /api/v1/admin/users/{id}/mcp-grants/{grantId}": false,
		"GET /api/v1/admin/service-accounts":                   false,
		"PUT /api/v1/admin/installed-modules/{code}":           false,
		"GET /api/v1/admin/backup":                             false,
		"GET /api/v1/admin/audit":                              false,
		"PUT /api/v1/admin/site":                               false,
		"GET /api/v1/admin/data":                               false,
		"POST /api/v1/admin/labels":                            false,
		"PUT /api/v1/admin/penalties/settings":                 false,
		"POST /api/v1/admin/projects/{id}/delete":              false,
		"GET /api/v1/admin/property/export.zip":                false,
		"GET /api/v1/admin/premises/export.csv":                false,
		"GET /api/v1/admin/vehicles/export.csv":                false,
		"GET /api/v1/admin/something-new":                      false,
	} {
		if got := httpapi.OperatorRoute(pattern); got != want {
			t.Errorf("%s: operator = %v, want %v", pattern, got, want)
		}
	}
}
