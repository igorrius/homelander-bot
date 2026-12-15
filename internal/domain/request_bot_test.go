package domain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestRequestBot(t *testing.T) {
	r := newReqEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeMessenger{}
	r.svc.I18n, r.svc.Messengers = tr, domain.Messengers{"telegram": m}
	var next string
	r.svc.LoginLink = func(_ context.Context, _ int64, path string) (string, error) {
		next = path
		return "https://example.com/login/link#t=x", nil
	}
	r.link(r.a, "501")
	r.link(r.stranger, "502")

	if !r.svc.InMenuFor(ctx, r.a) || r.svc.InMenuFor(ctx, r.stranger) {
		t.Fatal("/request is for residents and staff filing for others")
	}
	if ok, err := r.svc.OnCommand(ctx, "telegram", "501", "501"); !ok || err != nil {
		t.Fatalf("/request = %v %v", ok, err)
	}
	if next != "/my/requests/new" || len(m.sends) != 1 || len(m.sends[0].Msg.Buttons) != 1 {
		t.Fatalf("link to %q, sent %+v", next, m.sends)
	}

	req := r.file(r.a, domain.NewRequest{})
	if _, err := r.svc.OnButton(ctx, "telegram", "502", "", "req:c:"+itoa(req.ID)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.svc.OnText(ctx, "telegram", "502", "not mine"); ok {
		t.Fatal("someone who can't comment got a dialog")
	}
	if _, err := r.svc.OnButton(ctx, "telegram", "501", "", "req:c:"+itoa(req.ID)); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.svc.OnText(ctx, "telegram", "501", "Буду вдома з 18:00"); !ok || err != nil {
		t.Fatalf("comment = %v %v", ok, err)
	}
	v := r.view(r.dispatcher, req.ID)
	last := v.Entries[len(v.Entries)-1]
	if last.Text != "Буду вдома з 18:00" || !last.Public {
		t.Fatalf("last entry = %+v", last)
	}
	if !strings.Contains(m.sends[len(m.sends)-1].Msg.Text, "додано") {
		t.Fatalf("answer = %q", m.sends[len(m.sends)-1].Msg.Text)
	}
	if ok, _ := r.svc.OnText(ctx, "telegram", "501", "again"); ok {
		t.Fatal("the dialog outlived its comment")
	}
}
