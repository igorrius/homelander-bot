package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// A module's bot page: listed in /services above the actions, drawn as one message whose buttons are stored keys,
// a call asks first when it says so, a form opens as a Mini App, and a person without the permission is refused.
func TestModulePagesBot(t *testing.T) {
	t.Parallel()
	e, rt, reader, _, chair, res := boardEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	rt.I18n, rt.DefaultLocale = tr, func(_ ctxT) string { return "en" }
	msgr := &fakeMessenger{}
	bot := &domain.ModuleActionsBot{RT: rt, Messengers: domain.Messengers{"telegram": msgr}, PublicURL: "https://home.example"}
	pages := bot.Pages()
	e.link(reader, "921")
	e.link(chair, "922")
	e.link(res, "923")

	if !bot.InMenuFor(ctx, e.get(reader.ID)) || bot.InMenuFor(ctx, e.get(res.ID)) {
		t.Error("/services is for the holders of a bot page's permission only")
	}
	if taken, err := bot.OnCommand(ctx, "telegram", "922", "922"); !taken || err != nil {
		t.Fatal(err)
	}
	menu := msgr.sends[0].Msg
	if !strings.Contains(menu.Text, "Pages:") || menu.Keyboard[0][0].Data != "mp:o:board:journal" || !strings.HasSuffix(menu.Keyboard[0][0].Text, "Journal") {
		t.Fatalf("menu = %+v", menu)
	}

	r, err := pages.OnButton(ctx, "telegram", "922", "1", "mp:o:board:journal")
	if err != nil || !strings.Contains(r.Text, "<b>Journal</b>") || !strings.Contains(r.Text, "Roof") {
		t.Fatalf("page = %+v, %v\n%s", r, err, logs(t, rt, "board"))
	}
	find := func(r domain.ButtonReply, label string) domain.LinkButton {
		t.Helper()
		for _, row := range r.Keyboard {
			for _, b := range row {
				if strings.Contains(b.Text, label) {
					return b
				}
			}
		}
		t.Fatalf("no %q in %+v", label, r.Keyboard)
		return domain.LinkButton{}
	}
	// The form button is a Mini App on the site's address; the call asks first.
	if b := find(r, "New"); !strings.HasPrefix(b.WebApp, "https://home.example/tg/form/") {
		t.Errorf("form button = %+v", b)
	}
	closeKey := find(r, "Close").Data
	if !strings.HasPrefix(closeKey, "mp:") {
		t.Fatalf("call key = %q", closeKey)
	}
	ask, err := pages.OnButton(ctx, "telegram", "922", "1", closeKey)
	if err != nil || !strings.Contains(ask.Text, "Sure?") {
		t.Fatalf("confirm = %+v, %v", ask, err)
	}
	done, err := pages.OnButton(ctx, "telegram", "922", "1", ask.Keyboard[0][0].Data)
	if err != nil || !strings.Contains(done.Text, "Closed 1") || !strings.Contains(done.Text, "<b>Journal</b>") {
		t.Fatalf("after the call = %+v, %v", done, err)
	}
	if f := eventFields(t, e, "board", "view:journal"); f["arg"] != `"2"` || f["surface"] != `"bot"` {
		t.Errorf("goto opened %v", f)
	}

	// A key belongs to the person it was shown to; someone else's press is a stale key.
	other, err := pages.OnButton(ctx, "telegram", "921", "1", closeKey)
	if err != nil || strings.Contains(other.Text, "Closed") {
		t.Errorf("another person's key = %+v, %v", other, err)
	}
	// Without the permission: refused, with the menu.
	if r, err := pages.OnButton(ctx, "telegram", "923", "1", "mp:o:board:journal"); err != nil || !strings.Contains(r.Text, "may not open") {
		t.Errorf("resident = %+v, %v", r, err)
	}
}
