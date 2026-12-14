package domain_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// TestHealthBot: /metrics sends an admin the dashboard picture with the
// panel link; a resident and a stranger get nothing.
func TestHealthBot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	h, draws := healthBot(t, e)
	link := func(u domain.User, ext string) {
		ch := domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: ext, ChatID: ext}
		e.must(e.r.Channels.Create(ctx, &ch))
	}
	boss := e.mkUser("+380500000001", admin)
	link(boss, "100")
	link(e.mkUser("+380500000002"), "200")

	for _, ext := range []string{"200", "300"} {
		if ok, err := h.OnCommand(ctx, "telegram", ext, ext); ok || err != nil {
			t.Fatalf("%s: %v %v", ext, ok, err)
		}
	}
	if *draws != 0 {
		t.Fatal("drew for a non-admin")
	}
	if ok, err := h.OnCommand(ctx, "telegram", "100", "100"); !ok || err != nil {
		t.Fatalf("admin: %v %v", ok, err)
	}
	items, err := e.r.Outbox.ListByOrigin(ctx, domain.HealthOrigin(boss.ID))
	e.must(err)
	if len(items) != 1 || items[0].To.ChatID != "100" || items[0].Msg.ImageFileID == 0 ||
		!strings.Contains(items[0].Msg.Text, "https://home.example/api/v1/admin/metrics/") {
		t.Fatalf("queued %+v", items)
	}
	f, err := e.r.Outbox.File(ctx, items[0].Msg.ImageFileID)
	if err != nil || string(f.Data) != "\x89PNG fake" || f.ContentType != "image/png" {
		t.Fatalf("file %+v %v", f, err)
	}
	if !h.InMenuFor(ctx, e.get(boss.ID)) {
		t.Fatal("/metrics not in an admin's menu")
	}

	h.Draw = func(context.Context, io.Writer) error { return errors.New("boom") }
	if _, err := h.OnCommand(ctx, "telegram", "100", "100"); err == nil {
		t.Fatal("a drawing failure was swallowed")
	}
}

// TestHealthNeedsAuditView (roles spec §5.3): /metrics answers whoever holds audit.view, not any role.
func TestHealthNeedsAuditView(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	h, draws := healthBot(t, e)
	auditor := e.mkUser("+380500000011", holding(e.mkRole("auditor", domain.PermAuditView).Key))
	editor := e.mkUser("+380500000012", holding(e.mkRole("editor", domain.PermFeedPublish).Key))
	for _, l := range []struct {
		u   domain.User
		ext string
	}{{auditor, "110"}, {editor, "120"}} {
		ch := domain.Channel{UserID: l.u.ID, Type: "telegram", ExternalID: l.ext, ChatID: l.ext}
		e.must(e.r.Channels.Create(ctx, &ch))
	}
	if ok, err := h.OnCommand(ctx, "telegram", "120", "120"); ok || err != nil || *draws != 0 {
		t.Fatalf("feed.publish: %v %v, draws %d", ok, err, *draws)
	}
	if ok, err := h.OnCommand(ctx, "telegram", "110", "110"); !ok || err != nil || *draws != 1 {
		t.Fatalf("audit.view: %v %v, draws %d", ok, err, *draws)
	}
}

// healthBot is the /metrics command over e, with a drawer that counts its pictures.
func healthBot(t *testing.T, e *env) (*domain.HealthBot, *int) {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	draws := 0
	h := &domain.HealthBot{R: e.r, Now: e.clock.Now, I18n: tr,
		Notifier:      &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr},
		DefaultLocale: func(context.Context) string { return "en" },
		Draw: func(_ context.Context, w io.Writer) error {
			draws++
			_, err := w.Write([]byte("\x89PNG fake"))
			return err
		},
		DashboardURL: "https://home.example/api/v1/admin/metrics/"}
	return h, &draws
}
