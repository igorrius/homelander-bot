package mcpserver_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPSettings(t *testing.T) {
	e := newEnv(t)
	if names := e.toolNames(e.access); !slices.Contains(names, "site_get") || slices.Contains(names, "site_save") {
		t.Errorf("default tools = %v", names)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))

	site := ok(t, s, "site_save", map[string]any{"community_name": map[string]any{"uk": "ЖК Приклад", "en": "Example"},
		"welcome_text": map[string]any{"en": "Welcome"}})
	if site["community_name"].(map[string]any)["uk"] != "ЖК Приклад" || site["default_locale"] != "uk" {
		t.Fatalf("site = %v", site)
	}
	// Only the given language changes.
	site = ok(t, s, "site_save", map[string]any{"community_name": map[string]any{"en": "Example Court"}})
	if n := site["community_name"].(map[string]any); n["uk"] != "ЖК Приклад" || n["en"] != "Example Court" {
		t.Errorf("merged name = %v", n)
	}

	st := ok(t, s, "status_save", map[string]any{"code": "relative", "names": map[string]any{"uk": "Родич", "en": "Relative"}})
	st = ok(t, s, "status_save", map[string]any{"id": st["id"], "archived": true})
	if st["code"] != "relative" || st["archived"] != true || st["names"].(map[string]any)["uk"] != "Родич" {
		t.Errorf("status = %v", st)
	}
	if res := call(t, s, "status_save", map[string]any{"code": "Bad Code", "names": map[string]any{"uk": "x"}}); !res.IsError ||
		!strings.Contains(text(res), "code: invalid") {
		t.Errorf("bad code = %q", text(res))
	}

	mods := ok(t, s, "module_list", nil)["modules"].([]any)
	pages := mods[0].(map[string]any)
	if pages["code"] != "pages" || pages["about"] == "" {
		t.Fatalf("modules = %v", mods)
	}
	if out := ok(t, s, "module_enable", map[string]any{"code": "pages"}); out["module"].(map[string]any)["enabled"] != true {
		t.Fatalf("enable = %v", out)
	}
	prop := ok(t, s, "module_disable", map[string]any{"code": "pages", "note": "not used"})["proposal"].(map[string]any)
	if on, _ := e.deps.Modules.Enabled(ctx, "pages"); !on {
		t.Fatal("module_disable turned the module off before an admin applied it")
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if on, _ := e.deps.Modules.Enabled(ctx, "pages"); on {
		t.Error("module still on after the admin applied the proposal")
	}
	// Turning off a module that is off is refused.
	if res := call(t, s, "module_disable", map[string]any{"code": "pages"}); !res.IsError {
		t.Error("proposed to turn off a module that is off")
	}
}

func TestMCPLanguages(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	langs := func(out map[string]any) map[string]map[string]any {
		m := map[string]map[string]any{}
		for _, l := range out["languages"].([]any) {
			l := l.(map[string]any)
			m[l["code"].(string)] = l
		}
		return m
	}
	got := langs(ok(t, s, "language_list", nil))
	if got["uk"]["enabled"] != true || got["en"]["enabled"] != true || got["uk"]["default"] != true || got["en"]["name"] != "English" {
		t.Fatalf("languages = %v", got)
	}
	// The community's language stays on.
	if res := call(t, s, "language_disable", map[string]any{"code": "uk"}); !res.IsError || !strings.Contains(text(res), "code: default") {
		t.Errorf("disable default = %q", text(res))
	}
	if res := call(t, s, "language_enable", map[string]any{"code": "xx"}); !res.IsError || !strings.Contains(text(res), "code: invalid") {
		t.Errorf("enable unknown = %q", text(res))
	}
	ok(t, s, "site_save", map[string]any{"community_name": map[string]any{"en": "Example"}})
	if got = langs(ok(t, s, "language_disable", map[string]any{"code": "en"})); got["en"]["enabled"] != false {
		t.Fatalf("after disable = %v", got)
	}
	site := ok(t, s, "site_get", nil)
	if l := site["languages"].([]any); len(l) != 1 || l[0] != "uk" {
		t.Errorf("site languages = %v", l)
	}
	// Texts in the language turned off are kept.
	if site["community_name"].(map[string]any)["en"] != "Example" {
		t.Errorf("english name lost: %v", site["community_name"])
	}
	// The default can only be an enabled language.
	if res := call(t, s, "site_save", map[string]any{"default_locale": "en"}); !res.IsError || !strings.Contains(text(res), "defaultLocale: disabled") {
		t.Errorf("default to disabled = %q", text(res))
	}
	if got = langs(ok(t, s, "language_enable", map[string]any{"code": "en"})); got["en"]["enabled"] != true {
		t.Errorf("after enable = %v", got)
	}
	ok(t, s, "site_save", map[string]any{"default_locale": "en"})
	if got = langs(ok(t, s, "language_disable", map[string]any{"code": "uk"})); got["uk"]["enabled"] != false || got["en"]["default"] != true {
		t.Errorf("only english = %v", got)
	}
}

func TestMCPLanguagePacks(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		bot := fstest.MapFS{
			"en.json": {Data: []byte(`{"hello": "Hello, {{.Name}}", "flats": {"one": "{{.Count}} flat", "other": "{{.Count}} flats"}}`)},
			"uk.json": {Data: []byte(`{"hello": "Привіт, {{.Name}}", "flats": {"one": "{{.Count}} квартира", "few": "{{.Count}} квартири", "many": "{{.Count}} квартир", "other": "{{.Count}} квартири"}}`)},
		}
		site := fstest.MapFS{"en.json": {Data: []byte(`{"home": {"title": "Welcome"}}`)}, "uk.json": {Data: []byte(`{"home": {"title": "Вітаємо"}}`)}}
		src, err := domain.LoadLanguageSources(bot, site, []string{"uk", "en"}, "en")
		if err != nil {
			t.Fatal(err)
		}
		l := &domain.LanguageService{R: e.r, Now: e.deps.Now, Sources: src, Builtin: []string{"uk", "en"}, Reference: "en"}
		codes := []string{"uk", "en"}
		l.Changed = func(ctx context.Context) error {
			codes, _ = l.Codes(ctx)
			return nil
		}
		l.Enabled = func(ctx context.Context) ([]string, error) {
			st, err := e.deps.Catalog.Site(ctx)
			return st.Languages, err
		}
		e.deps.Catalog.AllLocales = func() []string { return codes }
		e.deps.Catalog.LanguageReady = l.Ready
		e.deps.Languages = l
		e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.LanguageProposalKinds(l, nil))
	})
	s := e.session(e.tokenWith(e.admin, "read settings", nil))

	pl := ok(t, s, "language_add", map[string]any{"code": "pl"})
	if pl["name"] != "polski" || pl["pack"] != true || pl["enabled"] != false || pl["complete"] != false {
		t.Fatalf("added = %v", pl)
	}
	got := ok(t, s, "language_strings_get", map[string]any{"code": "pl", "part": "bot"})
	if got["total"] != float64(2) {
		t.Fatalf("strings = %v", got)
	}
	flats := got["strings"].([]any)[0].(map[string]any)
	if flats["key"] != "flats" || len(flats["forms"].([]any)) != 4 {
		t.Errorf("plural = %v", flats)
	}
	// Incomplete: it cannot be turned on.
	if res := call(t, s, "language_enable", map[string]any{"code": "pl"}); !res.IsError || !strings.Contains(text(res), "languages: incomplete") {
		t.Errorf("enable incomplete = %q", text(res))
	}
	out := ok(t, s, "language_strings_save", map[string]any{"code": "pl", "part": "bot", "strings": map[string]any{
		"hello": "Cześć, {{.Name}}",
		"flats": map[string]any{"one": "{{.Count}} mieszkanie", "few": "{{.Count}} mieszkania", "many": "{{.Count}} mieszkań", "other": "{{.Count}} mieszkania"},
	}})
	if out["saved"] != float64(2) || len(out["problems"].([]any)) != 0 {
		t.Fatalf("save = %v", out)
	}
	out = ok(t, s, "language_strings_save", map[string]any{"code": "pl", "part": "web", "strings": map[string]any{"home.title": "Witamy {{name}}"}})
	if p := out["problems"].([]any); len(p) != 1 || p[0].(map[string]any)["reason"] != "placeholders" {
		t.Errorf("wrong placeholder = %v", out)
	}
	ok(t, s, "language_strings_save", map[string]any{"code": "pl", "part": "web", "strings": map[string]any{"home.title": "Witamy"}})
	v := ok(t, s, "language_validate", map[string]any{"code": "pl"})
	if v["language"].(map[string]any)["complete"] != true || len(v["problems"].([]any)) != 0 {
		t.Fatalf("validate = %v", v)
	}
	list := ok(t, s, "language_enable", map[string]any{"code": "pl"})["languages"].([]any)
	if l := list[2].(map[string]any); l["code"] != "pl" || l["enabled"] != true {
		t.Errorf("after enable = %v", list)
	}
	// Deleting a pack in use is refused; turned off, it becomes a proposal.
	if res := call(t, s, "language_delete", map[string]any{"code": "pl"}); !res.IsError || !strings.Contains(text(res), "code: enabled") {
		t.Errorf("delete enabled = %q", text(res))
	}
	ok(t, s, "language_disable", map[string]any{"code": "pl"})
	prop := ok(t, s, "language_delete", map[string]any{"code": "pl", "note": "not needed"})
	e.applyProposal(int64(prop["id"].(float64)))
	if list := ok(t, s, "language_list", nil)["languages"].([]any); len(list) != 2 {
		t.Errorf("after delete = %v", list)
	}
}

func TestMCPLabelsAndChats(t *testing.T) {
	e := newEnv(t)
	ch := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: domain.ChatKindSupergroup, Title: "House chat", IsForum: true,
		State: domain.ChatNew, BotStatus: domain.BotAdministrator, AddedByExternalID: "42"}
	if err := e.r.Chats.Create(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	tp := domain.Topic{ChatID: ch.ID, ExternalID: "7", Title: "Parking"}
	if err := e.r.Topics.Create(ctx, &tp); err != nil {
		t.Fatal(err)
	}
	if names := e.toolNames(e.access); !slices.Contains(names, "chat_list") || slices.Contains(names, "chat_accept") {
		t.Errorf("default tools = %v", names)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))

	l := ok(t, s, "label_save", map[string]any{"name": "Neighbours", "description": "all house chats"})
	id := l["id"]
	l = ok(t, s, "label_save", map[string]any{"id": id, "name": "Everyone"})
	if l["name"] != "Everyone" || l["description"] != "all house chats" {
		t.Errorf("renamed label = %v", l)
	}

	c := ok(t, s, "chat_accept", map[string]any{"id": ch.ID})["chat"].(map[string]any)
	if c["state"] != "accepted" || c["title"] != "House chat" {
		t.Fatalf("accepted = %v", c)
	}
	if _, leak := c["added_by"]; leak || strings.Contains(text(call(t, s, "chat_list", nil)), "42") {
		t.Error("chat_list shows who added the bot")
	}
	ok(t, s, "chat_set_labels", map[string]any{"chat_id": ch.ID, "label_ids": []any{id}})
	c = ok(t, s, "chat_set_labels", map[string]any{"chat_id": ch.ID, "topic_id": tp.ID, "label_ids": []any{id}})["chat"].(map[string]any)
	if c["topics"].([]any)[0].(map[string]any)["label_ids"].([]any)[0] != id {
		t.Errorf("topic labels = %v", c["topics"])
	}
	c = ok(t, s, "chat_mute", map[string]any{"id": ch.ID, "muted": true})["chat"].(map[string]any)
	if c["muted"] != true {
		t.Errorf("muted = %v", c)
	}

	labels := ok(t, s, "notifications_save", map[string]any{"notice": "applications", "to": "labels", "label_ids": []any{id}})
	first := labels["labels"].([]any)[0].(map[string]any)
	apps := labels["notices"].(map[string]any)["applications"].(map[string]any)
	if apps["to"] != "labels" || apps["label_ids"].([]any)[0] != id || first["used_by_notices"].([]any)[0] != "applications" ||
		labels["notices"].(map[string]any)["consent"].(map[string]any)["to"] != "admins" || len(first["chat_ids"].([]any)) != 1 ||
		len(first["topic_ids"].([]any)) != 1 {
		t.Errorf("labels = %v", labels)
	}

	// Deleting a label and leaving a chat wait for an admin.
	prop := ok(t, s, "label_delete", map[string]any{"id": id})["proposal"].(map[string]any)
	if _, err := e.r.Labels.Get(ctx, int64(id.(float64))); err != nil {
		t.Fatal("label_delete deleted the label before an admin applied it")
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if _, err := e.r.Labels.Get(ctx, int64(id.(float64))); err == nil {
		t.Error("label still there after the admin applied the proposal")
	}
	ok(t, s, "chat_leave", map[string]any{"id": ch.ID, "note": "an old chat"})
	if got, _ := e.r.Chats.Get(ctx, ch.ID); got.State != domain.ChatAccepted {
		t.Errorf("chat_leave changed the chat at once: %v", got.State)
	}
}

func TestMCPModuleSettings(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	ok(t, s, "module_enable", map[string]any{"code": "pages"})
	got := ok(t, s, "module_settings_get", map[string]any{"code": "pages"})
	if got["about"] == "" || got["settings"].(map[string]any)["rulesOverrides"] == nil {
		t.Fatalf("settings = %v", got)
	}
	if res := call(t, s, "module_settings_save", map[string]any{"code": "pages", "settings": map[string]any{"nope": 1}}); !res.IsError {
		t.Error("saved an unknown setting")
	}
	if res := call(t, s, "module_settings_save", map[string]any{"code": "pages", "settings": map[string]any{"defaultRulesPageId": 999}}); !res.IsError ||
		!strings.Contains(text(res), "defaultRulesPageId") {
		t.Errorf("unknown page = %q", text(res))
	}
	if res := call(t, s, "module_settings_get", map[string]any{"code": "polls"}); !res.IsError {
		t.Error("polls have no settings")
	}
}

func TestMCPStatusLabels(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	st := ok(t, s, "status_save", map[string]any{"code": "family", "names": map[string]any{"uk": "Родина"}})
	if st["auto_label"] != true {
		t.Fatalf("new status = %v", st)
	}
	var label map[string]any
	for _, l := range ok(t, s, "label_list", nil)["labels"].([]any) {
		if m := l.(map[string]any); m["status_id"] == st["id"] {
			label = m
		}
	}
	if label == nil || label["name"] != "Родина" {
		t.Fatalf("no label for the new status: %v", label)
	}
	if res := call(t, s, "label_delete", map[string]any{"id": label["id"]}); !res.IsError {
		t.Error("proposed to delete a label kept by the system")
	}
	if res := call(t, s, "label_save", map[string]any{"id": label["id"], "name": "Other"}); !res.IsError {
		t.Error("renamed a label kept by the system")
	}
	ok(t, s, "status_save", map[string]any{"id": st["id"], "auto_label": false})
	for _, l := range ok(t, s, "label_list", nil)["labels"].([]any) {
		if m := l.(map[string]any); m["id"] == label["id"] && m["status_id"] != nil {
			t.Errorf("still kept by the system: %v", m)
		}
	}
}

func TestMCPInstalledModuleSettings(t *testing.T) {
	e := newEnv(t)
	raw, _ := json.Marshal(map[string]any{
		"code": "board", "version": "1.0.0", "api": "homelander/v1", "name": map[string]any{"en": "Board"}, "events": []any{"install"},
		"settings": map[string]any{"fields": []any{
			map[string]any{"key": "work_chats", "type": "destinations", "label": map[string]any{"en": "Work chats"}, "help": map[string]any{"en": "Where the command works"}},
			map[string]any{"key": "days", "type": "number", "label": map[string]any{"en": "Days to vote"}, "default": 3},
			map[string]any{"key": "token", "type": "secret", "label": map[string]any{"en": "Token"}}}},
	})
	var m domain.ModuleManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Runtime.Install(ctx, m, `export function on_event() {}`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Runtime.SaveSettings(ctx, "board", json.RawMessage(`{"token": "s3cret", "days": 5}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))

	got := ok(t, s, "module_settings_get", map[string]any{"code": "board"})
	about := got["about"].(string)
	if !strings.Contains(about, "work_chats (destinations") || !strings.Contains(about, "Where the command works") || strings.Contains(about, "s3cret") ||
		got["settings"].(map[string]any)["token"] != "••••" {
		t.Errorf("settings = %v", got)
	}

	// Only the settings given change; the secret stays, and is never shown.
	saved := ok(t, s, "module_settings_save", map[string]any{"code": "board", "settings": map[string]any{"work_chats": []any{"chat:2", "chat:3:7"}}})
	set := saved["settings"].(map[string]any)
	if len(set["work_chats"].([]any)) != 2 || set["days"] != float64(5) || set["token"] != "••••" {
		t.Errorf("saved = %v", saved)
	}
	im, err := e.deps.Runtime.Get(ctx, "board")
	if err != nil || !strings.Contains(string(im.Settings), "s3cret") || !strings.Contains(string(im.Settings), "chat:3:7") {
		t.Errorf("stored = %s, %v", im.Settings, err)
	}

	for name, bad := range map[string]map[string]any{
		"nope": {"nope": 1}, "work_chats": {"work_chats": []any{"everyone"}}, "token": {"token": "other"},
	} {
		if res := call(t, s, "module_settings_save", map[string]any{"code": "board", "settings": bad}); !res.IsError || !strings.Contains(text(res), name) {
			t.Errorf("%s = %q", name, text(res))
		}
	}
	if im, _ := e.deps.Runtime.Get(ctx, "board"); !strings.Contains(string(im.Settings), "s3cret") {
		t.Error("an agent changed a secret")
	}
	if res := call(t, s, "module_settings_get", map[string]any{"code": "missing"}); !res.IsError {
		t.Error("read the settings of a module that is not there")
	}
}
