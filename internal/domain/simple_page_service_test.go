package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type pagesEnv struct {
	*chatEnv
	modules *domain.ModuleService
	pages   *domain.SimplePageService
	a       domain.Actor
	def     string // the community default locale
}

func newPagesEnv(t *testing.T) *pagesEnv {
	t.Helper()
	c := newChatEnv(t)
	p := &pagesEnv{chatEnv: c, a: actor(c.admin), def: "uk"}
	p.modules = &domain.ModuleService{R: c.r, Now: c.clock.Now}
	n := c.notifier()
	p.pages = &domain.SimplePageService{R: c.r, Now: c.clock.Now, Modules: p.modules, Data: c.data, Notifier: n, I18n: n.I18n,
		Locales: []string{"uk", "en"}, DefaultLocale: func(context.Context) string { return p.def }, PublicURL: "https://home.example"}
	p.modules.Defs = []domain.ModuleDef{p.pages.Def()}
	c.data.Modules = p.modules
	if err := p.modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	return p
}

func lt(kv ...string) *domain.LocalizedText {
	t := domain.LocalizedText{}
	for i := 0; i+1 < len(kv); i += 2 {
		t[kv[i]] = kv[i+1]
	}
	return &t
}

func (p *pagesEnv) tick() { p.clock.t = p.clock.t.Add(time.Second) }

// page creates a page and fills its first draft with uk text.
func (p *pagesEnv) page(slug string, vis domain.Visibility, body string) (domain.SimplePage, domain.SimplePageVersion) {
	p.t.Helper()
	pg, d, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: slug, Visibility: vis, Title: *lt("uk", "Правила")}, p.a)
	p.must(err)
	p.tick()
	d, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("uk", body), UpdatedAt: &d.UpdatedAt}, p.a)
	p.must(err)
	return pg, d
}

func (p *pagesEnv) publish(vid int64) domain.SimplePageVersion {
	p.t.Helper()
	p.tick()
	v, err := p.pages.Publish(ctx, vid, p.a)
	p.must(err)
	return v
}

func (p *pagesEnv) draft(pageID int64, body string) domain.SimplePageVersion {
	p.t.Helper()
	p.tick()
	v, err := p.pages.CreateDraft(ctx, pageID, nil, domain.DraftInput{Body: lt("uk", body)}, p.a)
	p.must(err)
	return v
}

func TestCreatePageMakesEmptyDraft(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: "rules", Visibility: domain.VisPublic, Title: *lt("uk", "Правила")}, p.a)
	p.must(err)
	if pg.Slug != "rules" || d.Status != domain.PageDraft || d.Edition != nil || d.Title["uk"] != "Правила" || len(d.Body) != 0 {
		t.Fatalf("page %+v draft %+v", pg, d)
	}
	if p.auditCount(domain.ActPagesPageCreated) != 1 {
		t.Fatal("no audit")
	}
}

func TestSlugRules(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	mk := func(slug string) error {
		_, _, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: slug, Visibility: domain.VisPublic, Title: *lt("uk", "x")}, p.a)
		return err
	}
	fieldErr(t, mk("Bad Slug"), "slug", "invalid")
	fieldErr(t, mk("admin"), "slug", "reserved_page_name")
	fieldErr(t, mk("p"), "slug", "reserved_page_name")
	p.must(mk("rules"))
	fieldErr(t, mk("rules"), "slug", "taken")
	_, _, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: "x", Visibility: "everyone", Title: *lt("uk", "x")}, p.a)
	fieldErr(t, err, "visibility", "invalid")
}

func TestSlugFrozenAfterPublish(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	s := "chat-rules"
	got, err := p.pages.UpdatePage(ctx, pg.ID, &s, nil, p.a)
	p.must(err)
	if got.Slug != "chat-rules" {
		t.Fatalf("slug = %s", got.Slug)
	}
	p.publish(d.ID)
	s2 := "other"
	_, err = p.pages.UpdatePage(ctx, pg.ID, &s2, nil, p.a)
	fieldErr(t, err, "slug", "frozen")
	vis := domain.VisResidents
	got, err = p.pages.UpdatePage(ctx, pg.ID, nil, &vis, p.a)
	if err != nil || got.Visibility != domain.VisResidents {
		t.Fatalf("visibility = %+v %v", got, err)
	}
}

func TestUpdateDraftConflictOnStaleUpdatedAt(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	_, d := p.page("rules", domain.VisPublic, "1. a")
	stale := d.UpdatedAt
	p.tick()
	_, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("uk", "1. b"), UpdatedAt: &stale}, p.a)
	p.must(err)
	p.tick()
	if _, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("uk", "1. c"), UpdatedAt: &stale}, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale save = %v", err)
	}
	if _, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("uk", "1. c")}, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("save without updatedAt = %v", err)
	}
}

func TestUpdateDraftReplacesOnlyGivenLocales(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	_, d := p.page("rules", domain.VisPublic, "1. а")
	p.tick()
	d, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("en", "1. a"), Title: lt("en", "Rules"), UpdatedAt: &d.UpdatedAt}, p.a)
	p.must(err)
	if d.Body["uk"] != "1. а" || d.Body["en"] != "1. a" || d.Title["uk"] != "Правила" || d.Title["en"] != "Rules" {
		t.Fatalf("draft = %+v", d)
	}
	p.tick()
	d, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("en", ""), UpdatedAt: &d.UpdatedAt}, p.a)
	p.must(err)
	if _, ok := d.Body["en"]; ok {
		t.Fatalf("empty locale kept: %+v", d.Body)
	}
	p.tick()
	_, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("de", "x"), UpdatedAt: &d.UpdatedAt}, p.a)
	fieldErr(t, err, "body.de", "invalid")
}

func TestPublishNeedsDefaultLocale(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, _, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: "rules", Visibility: domain.VisPublic, Title: *lt("en", "Rules")}, p.a)
	p.must(err)
	_, vs, err := p.pages.Page(ctx, pg.ID)
	p.must(err)
	_, err = p.pages.Publish(ctx, vs[0].ID, p.a)
	fieldErr(t, err, "title.uk", "required")
}

func TestPublishAssignsEditionAndLocale(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	v1 := p.publish(d.ID)
	if v1.Status != domain.PagePublished || *v1.Edition != 1 || v1.PublishLocale != "uk" || v1.PublishedAt == nil || *v1.PublishedBy != p.admin.ID {
		t.Fatalf("v1 = %+v", v1)
	}
	v2 := p.publish(p.draft(pg.ID, "1. b").ID)
	if *v2.Edition != 2 {
		t.Fatalf("v2 = %+v", v2)
	}
	old, err := p.pages.Version(ctx, v1.ID)
	p.must(err)
	if old.Status != domain.PageArchived {
		t.Fatalf("v1 after = %+v", old)
	}
}

func TestRepublishArchivedKeepsEditionAndDate(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	v1 := p.publish(d.ID)
	p.publish(p.draft(pg.ID, "1. b").ID)
	again := p.publish(v1.ID)
	if *again.Edition != 1 || !again.PublishedAt.Equal(*v1.PublishedAt) || again.Status != domain.PagePublished {
		t.Fatalf("again = %+v", again)
	}
	var details string
	_ = p.db.QueryRow(`SELECT details FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, domain.ActPagesPublished).Scan(&details)
	if !strings.Contains(details, `"rollback":true`) {
		t.Fatalf("details = %s", details)
	}
}

func TestNonDraftImmutable(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	_, d := p.page("rules", domain.VisPublic, "1. a")
	v := p.publish(d.ID)
	if _, err := p.pages.UpdateDraft(ctx, v.ID, domain.DraftInput{Body: lt("uk", "x"), UpdatedAt: &v.UpdatedAt}, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("edit published = %v", err)
	}
	if err := p.pages.DeleteDraft(ctx, v.ID, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("delete published = %v", err)
	}
	if _, err := p.pages.Publish(ctx, v.ID, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("publish live = %v", err)
	}
}

func TestCreateDraftFromEdition(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. first")
	p.publish(d.ID)
	p.publish(p.draft(pg.ID, "1. second").ID)
	fromLive, err := p.pages.CreateDraft(ctx, pg.ID, nil, domain.DraftInput{}, p.a)
	p.must(err)
	if fromLive.Body["uk"] != "1. second" || fromLive.Title["uk"] != "Правила" || fromLive.Status != domain.PageDraft {
		t.Fatalf("from live = %+v", fromLive)
	}
	one := 1
	fromOne, err := p.pages.CreateDraft(ctx, pg.ID, &one, domain.DraftInput{}, p.a)
	p.must(err)
	if fromOne.Body["uk"] != "1. first" {
		t.Fatalf("from 1 = %+v", fromOne)
	}
	nine := 9
	if _, err := p.pages.CreateDraft(ctx, pg.ID, &nine, domain.DraftInput{}, p.a); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("from 9 = %v", err)
	}
}

func TestUnpublishArchivesLive(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	v := p.publish(d.ID)
	p.must(p.pages.Unpublish(ctx, pg.ID, p.a))
	got, err := p.pages.Version(ctx, v.ID)
	p.must(err)
	if got.Status != domain.PageArchived {
		t.Fatalf("after = %+v", got)
	}
	p.must(p.pages.Unpublish(ctx, pg.ID, p.a)) // nothing live: no-op
	if p.auditCount(domain.ActPagesUnpublished) != 1 {
		t.Fatal("audit")
	}
}

func TestDeletePageSoft(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, _ := p.page("rules", domain.VisPublic, "1. a")
	p.must(p.pages.DeletePage(ctx, pg.ID, p.a))
	if _, _, err := p.pages.Page(ctx, pg.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted page = %v", err)
	}
	list, err := p.pages.Pages(ctx)
	p.must(err)
	if len(list) != 0 {
		t.Fatalf("list = %+v", list)
	}
	_, _, err = p.pages.CreatePage(ctx, domain.NewPageInput{Slug: "rules", Visibility: domain.VisPublic, Title: *lt("uk", "x")}, p.a)
	fieldErr(t, err, "slug", "taken")
}

func TestPagesSummary(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	p.publish(d.ID)
	p.draft(pg.ID, "1. b")
	list, err := p.pages.Pages(ctx)
	p.must(err)
	if len(list) != 1 || list[0].Live == nil || *list[0].Live.Edition != 1 || list[0].Drafts != 1 || list[0].Title != "Правила" {
		t.Fatalf("list = %+v", list)
	}
}

func TestPagesModuleOff(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, d := p.page("rules", domain.VisPublic, "1. a")
	_, err := p.modules.SetEnabled(ctx, domain.PagesCode, false, p.a)
	p.must(err)
	checks := []error{
		func() error { _, _, err := p.pages.CreatePage(ctx, domain.NewPageInput{Slug: "x"}, p.a); return err }(),
		func() error { _, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{}, p.a); return err }(),
		func() error { _, err := p.pages.Publish(ctx, d.ID, p.a); return err }(),
		p.pages.Unpublish(ctx, pg.ID, p.a),
		p.pages.DeletePage(ctx, pg.ID, p.a),
		func() error { _, err := p.pages.Pages(ctx); return err }(),
	}
	for i, err := range checks {
		if !errors.Is(err, domain.ErrModuleOff) {
			t.Fatalf("check %d = %v", i, err)
		}
	}
}

func TestSimplePageAuditViaMCP(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	pg, _ := p.page("rules", domain.VisPublic, "1. a")
	a := p.a
	a.Via, a.Client = domain.ViaMCP, "Claude"
	v, err := p.pages.CreateDraft(ctx, pg.ID, nil, domain.DraftInput{Body: lt("uk", "1. x")}, a)
	p.must(err)
	if v.CreatedVia != "Claude" {
		t.Fatalf("via = %q", v.CreatedVia)
	}
	var details string
	_ = p.db.QueryRow(`SELECT details FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, domain.ActPagesDraftCreated).Scan(&details)
	if !strings.Contains(details, `"via":"mcp"`) {
		t.Fatalf("details = %s", details)
	}
}

func TestTooLong(t *testing.T) {
	t.Parallel()
	p := newPagesEnv(t)
	_, d := p.page("rules", domain.VisPublic, "1. a")
	p.tick()
	_, err := p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Title: lt("uk", strings.Repeat("я", 121)), UpdatedAt: &d.UpdatedAt}, p.a)
	fieldErr(t, err, "title.uk", "too_long")
	_, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: lt("uk", strings.Repeat("a", 102401)), UpdatedAt: &d.UpdatedAt}, p.a)
	fieldErr(t, err, "body.uk", "too_long")
	note := strings.Repeat("n", 201)
	_, err = p.pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Note: &note, UpdatedAt: &d.UpdatedAt}, p.a)
	fieldErr(t, err, "note", "too_long")
}
