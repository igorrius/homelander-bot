package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeAuth map[string]domain.User

func (f fakeAuth) Authenticate(_ context.Context, raw string) (domain.User, domain.Session, error) {
	if u, ok := f[raw]; ok {
		return u, domain.Session{UserID: u.ID}, nil
	}
	return domain.User{}, domain.Session{}, domain.ErrUnauthorized
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.9:5555"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	if got := ClientIP(r, false); got != "10.0.0.9" {
		t.Errorf("untrusted = %q", got)
	}
	if got := ClientIP(r, true); got != "2.2.2.2" {
		t.Errorf("trusted = %q", got)
	}
	r.Header.Del("X-Forwarded-For")
	if got := ClientIP(r, true); got != "10.0.0.9" {
		t.Errorf("trusted without header = %q", got)
	}
}

func authServer(t *testing.T) *Server {
	s, _ := newTestServer(t, testStatic())
	s.WithSession(fakeAuth{
		"resident": {ID: 1, HasResidency: true, Status: domain.StatusActive},
		"admin": {ID: 2, Status: domain.StatusActive, Roles: []domain.RoleRef{{ID: 1, Key: domain.RoleKeyAdmin}},
			Perms: domain.EffectivePerms([]domain.Permission{domain.PermAll})},
		"manager": {ID: 3, Status: domain.StatusActive, Roles: []domain.RoleRef{{ID: 2, Key: "manager"}},
			Perms: domain.EffectivePerms([]domain.Permission{domain.PermPollsManage})},
		// A disabled holder (a session Authenticate would have refused): no rights at all.
		"disabled": {ID: 4, Status: domain.StatusDisabled, Roles: []domain.RoleRef{{ID: 2, Key: "manager"}},
			Perms: domain.EffectivePerms([]domain.Permission{domain.PermPollsManage})},
	})
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := CurrentUser(r)
		WriteJSON(w, 200, map[string]int64{"id": u.ID})
	})
	s.API().Handle("POST /api/v1/thing", ok)
	s.API().Handle("GET /api/v1/me-test", RequireUser(ok))
	s.API().Handle("GET /api/v1/results-test", RequirePermission(domain.PermPollsResultsView, ok))
	s.API().Handle("GET /api/v1/staff-test", RequirePermission(domain.PermStaff, ok))
	s.API().Handle("GET /api/v1/backups-test", RequirePermission(domain.PermBackupsManage, ok))
	return s
}

func call(t *testing.T, s *Server, method, path, token string, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	if token != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookie, Value: token})
	}
	if csrf {
		r.Header.Set("X-Requested-With", "homelander")
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	return rec
}

func TestCSRFHeaderRequired(t *testing.T) {
	s := authServer(t)
	if rec := call(t, s, "POST", "/api/v1/thing", "", false); rec.Code != 403 || !strings.Contains(rec.Body.String(), `"csrf"`) {
		t.Errorf("POST without header: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, "POST", "/api/v1/thing", "", true); rec.Code != 200 {
		t.Errorf("POST with header: %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/v1/me-test", "resident", false); rec.Code != 200 {
		t.Errorf("GET without header: %d", rec.Code)
	}
}

func TestRequireUser(t *testing.T) {
	s := authServer(t)
	if rec := call(t, s, "GET", "/api/v1/me-test", "", false); rec.Code != 401 || !strings.Contains(rec.Body.String(), "unauthorized") {
		t.Errorf("no session: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, "GET", "/api/v1/me-test", "bogus", false); rec.Code != 401 {
		t.Errorf("bad session: %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/v1/me-test", "resident", false); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"id":1`) {
		t.Errorf("resident: %d %s", rec.Code, rec.Body)
	}
}

// TestRequirePermission: 401 to nobody signed in, 403 permission_denied to anyone without the permission (implied
// ones count; staff is "holds any role"), and an Administrator passes everywhere.
func TestRequirePermission(t *testing.T) {
	s := authServer(t)
	for _, c := range []struct {
		path, token string
		want        int
	}{
		{"/api/v1/results-test", "", 401},
		{"/api/v1/results-test", "bogus", 401},
		{"/api/v1/results-test", "resident", 403},
		{"/api/v1/results-test", "manager", 200}, // implied by polls.manage
		{"/api/v1/results-test", "disabled", 403},
		{"/api/v1/results-test", "admin", 200},
		{"/api/v1/staff-test", "", 401},
		{"/api/v1/staff-test", "resident", 403},
		{"/api/v1/staff-test", "manager", 200},
		{"/api/v1/staff-test", "disabled", 403},
		{"/api/v1/staff-test", "admin", 200},
		{"/api/v1/backups-test", "manager", 403},
		{"/api/v1/backups-test", "admin", 200},
	} {
		rec := call(t, s, "GET", c.path, c.token, false)
		if rec.Code != c.want {
			t.Errorf("%s as %q = %d %s, want %d", c.path, c.token, rec.Code, rec.Body, c.want)
		}
		if c.want == 403 && !strings.Contains(rec.Body.String(), `"permission_denied"`) {
			t.Errorf("%s as %q: %s, want permission_denied", c.path, c.token, rec.Body)
		}
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	rec := httptest.NewRecorder()
	SetSessionCookie(rec, "tok", 168*time.Hour)
	c := rec.Result().Cookies()[0]
	if c.Name != "__Host-session" || c.Value != "tok" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 168*3600 {
		t.Errorf("cookie = %+v", c)
	}
	rec = httptest.NewRecorder()
	ClearSessionCookie(rec)
	if c := rec.Result().Cookies()[0]; c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("cleared cookie = %+v", c)
	}
}
