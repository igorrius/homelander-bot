package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

// TestMetricsDashboardAndRoutes: the dashboard answers admins only, and
// requests are measured by route pattern, never by raw path or secret.
func TestMetricsDashboardAndRoutes(t *testing.T) {
	e := newAPIEnv(t)
	tel, err := telemetry.New(telemetry.Options{Version: "test", Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Close(ctx) })
	e.api.Dashboard = tel.Dashboard()
	s := httpapi.New(e.cfg, httpapi.Deps{DB: e.db.DB, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	s.Instrument(tel.Meter("http"))
	s.WithSession(e.api.Auth)
	httpapi.RegisterPublic(s, e.api)
	httpapi.RegisterAdmin(s, e.api)
	s.Mount("/telegram/webhook/secret0123456789", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	e.h = s.Handler()

	resident := e.mkUser("+380500000011")
	admin := e.mkUser("+380500000012", func(u *domain.User) { u.IsAdmin = true })
	if r := e.do("GET", httpapi.MetricsDashboardPath, nil, "", ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("guest: %d", r.Code)
	}
	if r := e.do("GET", httpapi.MetricsDashboardPath, nil, e.login(resident), ""); r.Code != http.StatusForbidden {
		t.Fatalf("resident: %d", r.Code)
	}
	tok := e.login(admin)
	r := e.do("GET", httpapi.MetricsDashboardPath, nil, tok, "")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "<html") {
		t.Fatalf("admin: %d %.200s", r.Code, r.Body)
	}
	if r := e.do("GET", httpapi.MetricsDashboardPath+"app.js", nil, tok, ""); r.Code != http.StatusOK {
		t.Fatalf("dashboard asset: %d", r.Code)
	}
	e.do("GET", "/api/v1/admin/users/"+itoa(resident.ID), nil, tok, "")
	e.do("GET", "/api/v1/nope/42", nil, "", "")
	e.do("POST", "/telegram/webhook/secret0123456789", "{}", "", "")
	e.do("GET", "/some/page", nil, "", "")

	rec := httptest.NewRecorder()
	tel.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{
		`http_route="/api/v1/admin/users/{id}"`, `http_route="/api/ (no route)"`, `http_route="/telegram/"`,
		`http_route="app"`, `http_route="/api/v1/admin/metrics/"`, `http_response_status_code="403"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics lack %s", want)
		}
	}
	for _, leak := range []string{"secret0123456789", "/api/v1/nope/42", "/some/page"} {
		if strings.Contains(out, leak) {
			t.Errorf("a raw path became a label: %s", leak)
		}
	}
}
