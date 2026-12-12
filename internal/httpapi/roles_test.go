package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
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

func TestOperatorAPI(t *testing.T) {
	t.Parallel()
	e := newAPIEnv(t)
	boss := e.mkUser("+380500000301", admin)
	op := e.mkUser("+380500000302", func(u *domain.User) { u.IsOperator = true })
	res := e.mkUser("+380500000303")
	tok := e.login(op)

	if r := e.do("GET", "/api/v1/me", nil, tok, ""); r.Code != http.StatusOK || r.json()["isOperator"] != true || r.json()["isAdmin"] != false {
		t.Fatalf("me = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/users", nil, tok, ""); r.Code != http.StatusOK {
		t.Errorf("users = %d", r.Code)
	}
	for _, path := range []string{"/api/v1/admin/data", "/api/v1/admin/audit", "/api/v1/admin/backup", "/api/v1/admin/site"} {
		if r := e.do("GET", path, nil, tok, ""); r.Code != http.StatusForbidden {
			t.Errorf("%s = %d", path, r.Code)
		}
	}
	if r := e.do("PATCH", "/api/v1/admin/users/"+itoa(res.ID), map[string]any{"isAdmin": true}, tok, ""); r.Code != http.StatusForbidden {
		t.Errorf("operator grants admin = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/admin/users/"+itoa(boss.ID)+"/disable", nil, tok, ""); r.Code != http.StatusForbidden {
		t.Errorf("operator disables admin = %d %s", r.Code, r.Body)
	}
	// An admin makes someone an operator through the card.
	r := e.do("PATCH", "/api/v1/admin/users/"+itoa(res.ID), map[string]any{"isOperator": true}, e.login(boss), "")
	if r.Code != http.StatusOK {
		t.Fatalf("make operator = %d %s", r.Code, r.Body)
	}
	if u := r.json()["user"].(map[string]any); u["isOperator"] != true {
		t.Errorf("card user = %v", u)
	}
	// A resident is not staff.
	if r := e.do("GET", "/api/v1/admin/users", nil, e.login(e.mkUser("+380500000304")), ""); r.Code != http.StatusForbidden {
		t.Errorf("resident users = %d", r.Code)
	}
}
