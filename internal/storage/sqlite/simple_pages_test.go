package sqlite_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func newSimplePage(t *testing.T, r sqlite.SimplePages, slug string) domain.SimplePage {
	t.Helper()
	p := domain.SimplePage{Slug: slug, Visibility: domain.VisPublic, CreatedAt: t0, UpdatedAt: t0}
	if err := r.CreatePage(ctx, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func newSimpleVersion(t *testing.T, r sqlite.SimplePages, pageID int64, st domain.PageStatus, edition *int) domain.SimplePageVersion {
	t.Helper()
	v := domain.SimplePageVersion{PageID: pageID, Status: st, Edition: edition,
		Title: domain.LocalizedText{"uk": "Правила"}, Body: domain.LocalizedText{"uk": "1. a"}, CreatedAt: t0, UpdatedAt: t0}
	if err := r.CreateVersion(ctx, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func ed(n int) *int { return &n }

func TestSimplePageSlugUnique(t *testing.T) {
	r := sqlite.SimplePages{DB: sqlitetest.New(t)}
	p := newSimplePage(t, r, "rules")
	dup := domain.SimplePage{Slug: "rules", Visibility: domain.VisPublic, CreatedAt: t0, UpdatedAt: t0}
	if err := r.CreatePage(ctx, &dup); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("dup = %v", err)
	}
	p.DeletedAt = &t0
	if err := r.UpdatePage(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if err := r.CreatePage(ctx, &dup); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("dup after delete = %v", err)
	}
	got, err := r.PageBySlug(ctx, "rules")
	if err != nil || got.DeletedAt == nil {
		t.Fatalf("by slug = %+v %v", got, err)
	}
	list, err := r.ListPages(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("list = %v %v", list, err)
	}
}

func TestSimplePageOnePublished(t *testing.T) {
	r := sqlite.SimplePages{DB: sqlitetest.New(t)}
	a, b := newSimplePage(t, r, "a"), newSimplePage(t, r, "b")
	newSimpleVersion(t, r, a.ID, domain.PagePublished, ed(1))
	newSimpleVersion(t, r, b.ID, domain.PagePublished, ed(1))
	v := newSimpleVersion(t, r, a.ID, domain.PageDraft, nil)
	v.Status, v.Edition = domain.PagePublished, ed(2)
	if err := r.UpdateVersion(ctx, &v); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second published = %v", err)
	}
	live, err := r.Live(ctx, a.ID)
	if err != nil || *live.Edition != 1 {
		t.Fatalf("live = %+v %v", live, err)
	}
}

func TestSimplePageEditionUnique(t *testing.T) {
	r := sqlite.SimplePages{DB: sqlitetest.New(t)}
	p := newSimplePage(t, r, "a")
	newSimpleVersion(t, r, p.ID, domain.PageArchived, ed(1))
	v := domain.SimplePageVersion{PageID: p.ID, Status: domain.PageArchived, Edition: ed(1),
		Title: domain.LocalizedText{}, Body: domain.LocalizedText{}, CreatedAt: t0, UpdatedAt: t0}
	if err := r.CreateVersion(ctx, &v); err == nil {
		t.Fatal("duplicate edition accepted")
	}
	if n, err := r.MaxEdition(ctx, p.ID); err != nil || n != 1 {
		t.Fatalf("max = %d %v", n, err)
	}
	got, err := r.ByEdition(ctx, p.ID, 1)
	if err != nil || got.Status != domain.PageArchived {
		t.Fatalf("by edition = %+v %v", got, err)
	}
	if _, err := r.ByEdition(ctx, p.ID, 2); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing edition = %v", err)
	}
}

func TestSimplePageLocalizedRoundTrip(t *testing.T) {
	r := sqlite.SimplePages{DB: sqlitetest.New(t)}
	p := newSimplePage(t, r, "a")
	v := newSimpleVersion(t, r, p.ID, domain.PageDraft, nil)
	v.Title = domain.LocalizedText{"uk": "Правила", "en": "Rules"}
	v.Body = domain.LocalizedText{"uk": "1. а", "en": "1. a"}
	v.Note, v.CreatedVia, v.PublishLocale = "n", "Claude", "uk"
	if err := r.UpdateVersion(ctx, &v); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetVersion(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Title, v.Title) || !reflect.DeepEqual(got.Body, v.Body) || got.Note != "n" || got.PublishLocale != "uk" {
		t.Fatalf("got %+v", got)
	}
	if !got.CreatedAt.Equal(t0) {
		t.Fatalf("created = %v", got.CreatedAt)
	}
}

func TestSimplePageVersionsNewestFirst(t *testing.T) {
	r := sqlite.SimplePages{DB: sqlitetest.New(t)}
	p := newSimplePage(t, r, "a")
	v1 := newSimpleVersion(t, r, p.ID, domain.PageDraft, nil)
	v2 := newSimpleVersion(t, r, p.ID, domain.PageDraft, nil)
	list, err := r.Versions(ctx, p.ID)
	if err != nil || len(list) != 2 || list[0].ID != v2.ID || list[1].ID != v1.ID {
		t.Fatalf("versions = %+v %v", list, err)
	}
	if err := r.DeleteVersion(ctx, v1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetVersion(ctx, v1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted = %v", err)
	}
}
