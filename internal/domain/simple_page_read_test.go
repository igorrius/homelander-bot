package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (p *pagesEnv) published(slug string, vis domain.Visibility, body string) domain.SimplePage {
	p.t.Helper()
	pg, d := p.page(slug, vis, body)
	p.publish(d.ID)
	return pg
}

func viewer(u domain.User) domain.Viewer { return domain.Viewer{User: &u} }

func TestReadVisibilityMatrix(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	p.published("pub", domain.VisPublic, "1. a")
	p.published("res", domain.VisResidents, "1. a")
	p.published("adm", domain.VisAdmins, "1. a")
	resident := p.mkResident("+380500000002", p.apt(p.house, 2))
	outsider := p.mkUser("+380500000003", func(u *domain.User) { u.IsResident = false })
	viewers := []domain.Viewer{{}, viewer(resident), viewer(outsider), viewer(p.admin)}
	want := map[string][]error{
		"pub": {nil, nil, nil, nil},
		"res": {domain.ErrNeedsLogin, nil, domain.ErrResidentsOnly, nil},
		"adm": {domain.ErrNotFound, domain.ErrNotFound, domain.ErrNotFound, nil},
	}
	for slug, errs := range want {
		for i, v := range viewers {
			_, err := p.pages.Read(ctx, slug, nil, "uk", v)
			if (errs[i] == nil) != (err == nil) || (errs[i] != nil && !errors.Is(err, errs[i])) {
				t.Errorf("%s viewer %d = %v, want %v", slug, i, err, errs[i])
			}
			one := 1
			if _, err := p.pages.Read(ctx, slug, &one, "uk", v); (errs[i] == nil) != (err == nil) {
				t.Errorf("%s edition 1 viewer %d = %v", slug, i, err)
			}
		}
	}
}

func TestReadOldEditionBanner(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "1. old")
	p.publish(p.draft(pg.ID, "1. new").ID)
	one := 1
	r, err := p.pages.Read(ctx, "rules", &one, "uk", domain.Viewer{})
	p.must(err)
	if *r.Version.Edition != 1 || r.CurrentEdition != 2 || r.CurrentPublishedAt == nil || r.Withdrawn || !strings.Contains(r.Render.HTML, "old") {
		t.Fatalf("read = %+v", r)
	}
	cur, err := p.pages.Read(ctx, "rules", nil, "uk", domain.Viewer{})
	p.must(err)
	if *cur.Version.Edition != 2 || cur.Title != "Правила" || cur.Render.Outline[0].ID != "1" {
		t.Fatalf("current = %+v", cur)
	}
}

func TestReadWithdrawn(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "1. a")
	one := 1
	p.must(p.pages.Unpublish(ctx, pg.ID, p.a))
	if _, err := p.pages.Read(ctx, "rules", nil, "uk", domain.Viewer{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unpublished current = %v", err)
	}
	r, err := p.pages.Read(ctx, "rules", &one, "uk", domain.Viewer{})
	if err != nil || !r.Withdrawn || r.CurrentEdition != 0 {
		t.Fatalf("unpublished edition = %+v %v", r, err)
	}
	p.must(p.pages.DeletePage(ctx, pg.ID, p.a))
	if r, err := p.pages.Read(ctx, "rules", &one, "uk", domain.Viewer{}); err != nil || !r.Withdrawn {
		t.Fatalf("deleted edition = %+v %v", r, err)
	}
}

func TestReadDraftNeverServed(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "1. a")
	d := p.draft(pg.ID, "1. secret")
	for _, n := range []int{2, int(d.ID), 0, -1} {
		if _, err := p.pages.Read(ctx, "rules", &n, "uk", viewer(p.admin)); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("edition %d = %v", n, err)
		}
	}
	if _, err := p.pages.Read(ctx, "nope", nil, "uk", domain.Viewer{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing = %v", err)
	}
}

func TestReadModuleOff(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	p.published("rules", domain.VisPublic, "1. a")
	_, err := p.modules.SetEnabled(ctx, domain.PagesCode, false, p.a)
	p.must(err)
	if _, err := p.pages.Read(ctx, "rules", nil, "uk", domain.Viewer{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("off = %v", err)
	}
}

func TestLocaleFallbackOrder(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	p.published("rules", domain.VisPublic, "1. а")
	p.def = "en"
	r, err := p.pages.Read(ctx, "rules", nil, "en", domain.Viewer{})
	p.must(err)
	if r.Lang != "uk" || !r.Fallback || r.Title != "Правила" || !strings.Contains(r.Render.HTML, "а") {
		t.Fatalf("read = %+v", r)
	}
	pg, _, err := p.pages.Page(ctx, 1)
	p.must(err)
	d, err := p.pages.CreateDraft(ctx, pg.ID, nil, domain.DraftInput{}, p.a)
	p.must(err)
	p.tick()
	_, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Title: lt("en", "Rules"), Body: lt("en", "1. a"), UpdatedAt: &d.UpdatedAt}, p.a)
	p.must(err)
	p.publish(d.ID)
	r, err = p.pages.Read(ctx, "rules", nil, "uk", domain.Viewer{})
	p.must(err)
	if r.Lang != "uk" || r.Fallback {
		t.Fatalf("uk read = %+v", r)
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "## 3. Parking\n1. Cars\n2. Bikes")
	got, err := p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 1, Anchor: "3.2"})
	p.must(err)
	if got.AnchorText != "Bikes" || got.URL != "https://home.example/p/rules?v=1#3.2" || !got.IsCurrent || got.CurrentEdition != 1 ||
		got.Slug != "rules" || got.Title != "Правила" || got.Edition != 1 || got.PageGone || got.Visibility != domain.VisPublic {
		t.Fatalf("resolve = %+v", got)
	}
	whole, err := p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 1})
	p.must(err)
	if whole.URL != "https://home.example/p/rules?v=1" || whole.AnchorText != "" {
		t.Fatalf("whole = %+v", whole)
	}
	_, err = p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 1, Anchor: "9"})
	fieldErr(t, err, "anchor", "invalid")
	if _, err := p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 5}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing edition = %v", err)
	}
	p.publish(p.draft(pg.ID, "1. new").ID)
	old, err := p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 1, Anchor: "3.2"})
	p.must(err)
	if old.IsCurrent || old.CurrentEdition != 2 || old.AnchorText != "Bikes" {
		t.Fatalf("old = %+v", old)
	}
	p.must(p.pages.DeletePage(ctx, pg.ID, p.a))
	gone, err := p.pages.Resolve(ctx, domain.PageRef{PageID: pg.ID, Edition: 1, Anchor: "3.2"})
	p.must(err)
	if !gone.PageGone || gone.URL == "" || gone.CurrentEdition != 0 {
		t.Fatalf("gone = %+v", gone)
	}
}

func TestRulesForOrder(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	def := p.published("rules", domain.VisPublic, "1. a")
	chatPage := p.published("chat", domain.VisPublic, "1. a")
	topicPage := p.published("topic", domain.VisPublic, "1. a")
	ch, tp := p.acceptedForum("-100", "7")
	_, err := p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &def.ID, RulesOverrides: []domain.RulesOverride{
		{ChatID: ch.ID, PageID: chatPage.ID}, {ChatID: ch.ID, TopicID: &tp.ID, PageID: topicPage.ID},
	}}, p.a)
	p.must(err)
	check := func(chatID int64, topic *int64, want string) {
		t.Helper()
		got, ok, err := p.pages.RulesFor(ctx, chatID, topic)
		p.must(err)
		if want == "" && ok || want != "" && (!ok || got.Slug != want) {
			t.Fatalf("rules for %d/%v = %+v %v, want %q", chatID, topic, got, ok, want)
		}
	}
	check(ch.ID, &tp.ID, "topic")
	check(ch.ID, nil, "chat")
	other := tp.ID + 100
	check(ch.ID, &other, "chat")
	check(ch.ID+100, nil, "rules")
	p.must(p.pages.Unpublish(ctx, chatPage.ID, p.a))
	check(ch.ID, nil, "")
}

func TestSaveSettingsDropsStaleOverrides(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "1. a")
	ch, _ := p.acceptedForum("-100", "7")
	gone := int64(999)
	st, err := p.pages.SaveSettings(ctx, domain.PagesSettings{RulesOverrides: []domain.RulesOverride{
		{ChatID: ch.ID, PageID: pg.ID}, {ChatID: 999, PageID: pg.ID}, {ChatID: ch.ID, TopicID: &gone, PageID: pg.ID}, {ChatID: ch.ID, PageID: 999},
	}}, p.a)
	p.must(err)
	if len(st.RulesOverrides) != 1 {
		t.Fatalf("overrides = %+v", st.RulesOverrides)
	}
	bad := int64(999)
	_, err = p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &bad}, p.a)
	fieldErr(t, err, "defaultRulesPageId", "invalid")
	got, err := p.pages.Settings(ctx)
	p.must(err)
	if len(got.RulesOverrides) != 1 || got.DefaultRulesPageID != nil {
		t.Fatalf("settings = %+v", got)
	}
}

func TestPagesListPublicOnly(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pub := p.published("rules", domain.VisPublic, "1. a")
	p.published("res", domain.VisResidents, "1. a")
	v, err := p.data.Get(ctx, domain.PagesListKey)
	p.must(err)
	if v.Item.Visibility != domain.VisPublic || len(v.Rows) != 1 || !strings.Contains(string(v.Rows[0].Cells["url"]), "https://home.example/p/rules") {
		t.Fatalf("pages.list = %+v", v)
	}
	p.must(p.pages.Unpublish(ctx, pub.ID, p.a))
	v, err = p.data.Get(ctx, domain.PagesListKey)
	p.must(err)
	if len(v.Rows) != 0 {
		t.Fatalf("after unpublish = %+v", v.Rows)
	}
}

func TestPagesKeyPrefixReserved(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	if !p.modules.Reserved("pages.x") {
		t.Fatal("pages. not reserved")
	}
}

func TestVisibleForViewer(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	p.published("rules", domain.VisPublic, "1. a")
	p.published("res", domain.VisResidents, "1. a")
	p.published("adm", domain.VisAdmins, "1. a")
	resident := p.mkResident("+380500000002", p.apt(p.house, 2))
	got, err := p.pages.Visible(ctx, viewer(resident))
	p.must(err)
	if len(got) != 2 || got[0].Slug != "res" || got[1].URL != "https://home.example/p/rules" {
		t.Fatalf("visible = %+v", got)
	}
}

func TestRulesForSkipsDeletedOverride(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	def := p.published("rules", domain.VisPublic, "1. a")
	chatPage := p.published("chat", domain.VisPublic, "1. a")
	topicPage := p.published("topic", domain.VisPublic, "1. a")
	ch, tp := p.acceptedForum("-100", "7")
	_, err := p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &def.ID, RulesOverrides: []domain.RulesOverride{
		{ChatID: ch.ID, PageID: chatPage.ID}, {ChatID: ch.ID, TopicID: &tp.ID, PageID: topicPage.ID},
	}}, p.a)
	p.must(err)
	p.must(p.pages.DeletePage(ctx, topicPage.ID, p.a))
	got, ok, err := p.pages.RulesFor(ctx, ch.ID, &tp.ID)
	if err != nil || !ok || got.Slug != "chat" {
		t.Fatalf("deleted topic page: %+v %v %v, want the chat's rules", got, ok, err)
	}
	p.must(p.pages.DeletePage(ctx, chatPage.ID, p.a))
	if got, ok, _ := p.pages.RulesFor(ctx, ch.ID, &tp.ID); !ok || got.Slug != "rules" {
		t.Fatalf("deleted chat page: %+v %v, want the default", got, ok)
	}
}

func TestRulesLinkGeneralTopic(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	def := p.published("rules", domain.VisPublic, "1. a")
	chatPage := p.published("chat", domain.VisPublic, "1. a")
	topicPage := p.published("topic", domain.VisResidents, "1. a")
	ch, tp := p.acceptedForum("-100", "7")
	_, err := p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &def.ID, RulesOverrides: []domain.RulesOverride{
		{ChatID: ch.ID, PageID: chatPage.ID}, {ChatID: ch.ID, TopicID: &tp.ID, PageID: topicPage.ID},
	}}, p.a)
	p.must(err)
	check := func(chat, thread, wantURL string) {
		t.Helper()
		l, ok, err := p.pages.RulesLink(ctx, "telegram", chat, thread)
		p.must(err)
		if wantURL == "" && ok || wantURL != "" && (!ok || l.URL != wantURL || l.Title != "Правила" || l.Locale != "uk") {
			t.Fatalf("%s/%s = %+v %v, want %s", chat, thread, l, ok, wantURL)
		}
	}
	check("-100", "", "https://home.example/p/chat")    // the General topic: the chat's own rules
	check("-100", "7", "https://home.example/p/topic")  // a topic with its own page
	check("-100", "999", "https://home.example/p/chat") // an unknown topic
	check("-555", "", "https://home.example/p/rules")   // a chat without an override
	check("", "", "https://home.example/p/rules")       // private chat
	if ok, err := p.pages.HasDefault(ctx); err != nil || !ok {
		t.Fatalf("HasDefault = %v %v", ok, err)
	}
	p.must(p.pages.Unpublish(ctx, def.ID, p.a))
	check("", "", "")
	if ok, _ := p.pages.HasDefault(ctx); ok {
		t.Fatal("HasDefault with an unpublished default")
	}
	adm := p.published("adm", domain.VisAdmins, "1. a")
	_, err = p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &adm.ID}, p.a)
	p.must(err)
	check("", "", "")
}

func TestChatRulePages(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	def := p.published("rules", domain.VisPublic, "1. a")
	chatPage := p.published("chat", domain.VisPublic, "1. a")
	topicPage := p.published("topic", domain.VisPublic, "1. a")
	ch, tp := p.acceptedForum("-100", "7")
	other, _ := p.acceptedForum("-200", "8")
	_, err := p.pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &def.ID, RulesOverrides: []domain.RulesOverride{
		{ChatID: ch.ID, PageID: chatPage.ID}, {ChatID: ch.ID, TopicID: &tp.ID, PageID: topicPage.ID},
	}}, p.a)
	p.must(err)
	slugs := func(chatID int64) []string {
		t.Helper()
		ps, err := p.pages.ChatRulePages(ctx, chatID)
		p.must(err)
		out := []string{}
		for _, pg := range ps {
			out = append(out, pg.Slug)
		}
		return out
	}
	if got := slugs(ch.ID); len(got) != 2 || got[0] != "chat" || got[1] != "topic" {
		t.Fatalf("chat with overrides = %v", got)
	}
	if got := slugs(other.ID); len(got) != 1 || got[0] != "rules" {
		t.Fatalf("plain chat = %v", got)
	}
	p.must(p.pages.DeletePage(ctx, topicPage.ID, p.a))
	if got := slugs(ch.ID); len(got) != 1 || got[0] != "chat" {
		t.Fatalf("after deleting the topic page = %v", got)
	}
	_, err = p.modules.SetEnabled(ctx, domain.PagesCode, false, p.a)
	p.must(err)
	if got := slugs(ch.ID); len(got) != 0 {
		t.Fatalf("module off = %v", got)
	}
}

func TestLiveOutline(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg := p.published("rules", domain.VisPublic, "## 3. Parking\n1. Cars\n2. Bikes")
	p.publish(p.draft(pg.ID, "## 3. Parking\n1. Cars\n2. Bikes\n3. Scooters").ID)
	ed, title, r, err := p.pages.LiveOutline(ctx, pg.ID)
	p.must(err)
	outline := r.Outline
	if ed != 2 || title != "Правила" || len(outline) != 4 || outline[3].ID != "3.3" {
		t.Fatalf("live outline = %d %q %+v", ed, title, outline)
	}
	draftOnly, _ := p.page("draft", domain.VisPublic, "1. a")
	if _, _, _, err := p.pages.LiveOutline(ctx, draftOnly.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("draft only = %v", err)
	}
}
