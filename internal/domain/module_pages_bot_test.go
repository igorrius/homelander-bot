package domain_test

import (
	"errors"
	"strconv"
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

	// Nested layout: crumbs over the title, a back key to the crumb's page, sections as headers, a table's row opens,
	// every local tab in turn, and ticking rows (not in a chat) gives a key that opens the page in full.
	lay, err := pages.OnButton(ctx, "telegram", "922", "1", find(r, "Layout").Data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<i>Board › Journal</i>", "<b>Question 12</b> ✅ <code>open</code>", "<b>Votes</b>",
		"1. Anna · ✅ <code>yes</code>", "<b>Text</b>", "Minutes here", "<b>Files</b> (0)", "No files"} {
		if !strings.Contains(lay.Text, want) {
			t.Errorf("layout lacks %q:\n%s", want, lay.Text)
		}
	}
	find(lay, "1 ›")
	find(lay, "◀ Journal")
	if b := find(lay, "Open in full"); !strings.HasPrefix(b.WebApp, "https://home.example/tg/page/") {
		t.Errorf("full page key = %+v", b)
	} else {
		id, _ := strconv.ParseInt(strings.TrimPrefix(b.WebApp, "https://home.example/tg/page/"), 10, 64)
		if _, k, err := bot.PageAppKey(ctx, "telegram", "922", id); err != nil || k.Module != "board" || k.Arg != "layout" {
			t.Errorf("app key = %+v, %v", k, err)
		}
		if _, _, err := bot.PageAppKey(ctx, "telegram", "921", id); err == nil {
			t.Error("another person opens the app key")
		}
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

// A bot page is a command of its own in the menu of the people who may open it, and the command opens it.
func TestModulePageCommands(t *testing.T) {
	t.Parallel()
	e, rt, reader, _, _, res := boardEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	rt.I18n, rt.DefaultLocale = tr, func(_ ctxT) string { return "en" }
	msgr := &fakeMessenger{}
	bot := &domain.ModuleActionsBot{RT: rt, Messengers: domain.Messengers{"telegram": msgr}}
	e.link(reader, "931")
	e.link(res, "933")

	if got := bot.MenuCommands(ctx, e.get(reader.ID)); len(got) != 1 || got[0].Name != "journal" || got[0].Description != "Journal" {
		t.Errorf("reader's commands = %+v", got)
	}
	if got := bot.MenuCommands(ctx, e.get(res.ID)); len(got) != 0 {
		t.Errorf("a resident without the role gets %+v", got)
	}
	if taken, err := bot.OnDynamicCommand(ctx, "telegram", "933", "933", "journal"); taken || err != nil {
		t.Errorf("resident's /journal = %v, %v", taken, err)
	}
	if taken, err := bot.OnDynamicCommand(ctx, "telegram", "931", "931", "nope"); taken || err != nil {
		t.Errorf("/nope = %v, %v", taken, err)
	}
	if taken, err := bot.OnDynamicCommand(ctx, "telegram", "931", "931", "journal"); !taken || err != nil {
		t.Fatalf("/journal = %v, %v", taken, err)
	}
	if len(msgr.sends) != 1 || !strings.Contains(msgr.sends[0].Msg.Text, "<b>Journal</b>") || msgr.sends[0].To.ChatID != "931" {
		t.Errorf("sent = %+v", msgr.sends)
	}

	// Another module cannot take the same command; its own name or a free one is fine.
	other := boardManifest()
	other.Code, other.Data.Own = "minutes", []string{"minutes.*"}
	if err := rt.Check(ctx, other, boardSource); !hasField(err, "pages.0.command", "taken") {
		t.Errorf("same command = %v", err)
	}
	other.Pages[0].Command = "minutes"
	if err := rt.Check(ctx, other, boardSource); err != nil {
		t.Errorf("own command = %v", err)
	}
}

func TestModulePageCommandRules(t *testing.T) {
	t.Parallel()
	for cmd, want := range map[string]string{"services": "reserved", "Board": "invalid", "board-x": "invalid"} {
		m := boardManifest()
		m.Pages[0].Command = cmd
		if err := m.Validate(nil); !hasField(err, "pages.0.command", want) {
			t.Errorf("%s: %v", cmd, err)
		}
	}
	m := boardManifest()
	m.Pages[0].Surfaces, m.Pages[0].Command = []string{"cabinet"}, "board"
	if err := m.Validate(nil); !hasField(err, "pages.0.command", "not_in_bot") {
		t.Errorf("not in bot: %v", err)
	}
	m = boardManifest()
	m.Pages = append(m.Pages, m.Pages[0])
	m.Pages[1].Name = "second"
	m.Pages[1].Command = "journal"
	if err := m.Validate(nil); !hasField(err, "pages.1.command", "duplicate") {
		t.Errorf("duplicate: %v", err)
	}
}

func hasField(err error, field, code string) bool {
	var v *domain.ValidationError
	return errors.As(err, &v) && v.Fields[field] == code
}
