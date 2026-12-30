package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The Pages module: simple Markdown pages in our own design at /p/<slug>.
const (
	PagesCode    = "pages"
	PagesListKey = "pages.list" // the module's data item: published public pages
)

// Limits of a simple page.
const (
	maxSimpleTitle = 120    // runes per locale
	maxSimpleBody  = 102400 // bytes per locale
	maxSimpleNote  = 200    // runes
)

// PagesOwner is the data owner of the module's items.
var PagesOwner = ModuleOwner(PagesCode)

// NewPageInput is what a new page starts with.
type NewPageInput struct {
	Slug       string
	Visibility Visibility
	Title      LocalizedText
}

// DraftInput changes a draft. Nil fields stay; the locales given in Title and
// Body replace those locales (an empty text removes one). UpdatedAt is the
// draft's updated_at the writer saw: required on update, a mismatch is a
// conflict.
type DraftInput struct {
	Title, Body *LocalizedText
	Note        *string
	UpdatedAt   *time.Time
}

// SimplePageSummary is a page in the admin list.
type SimplePageSummary struct {
	Page   SimplePage
	Title  string             // in the default locale (fallback order)
	Live   *SimplePageVersion // nil when nothing is published
	Drafts int
}

// SimplePageService runs the Pages module.
type SimplePageService struct {
	R        Repos
	Now      Clock
	Modules  *ModuleService
	Data     *DataService
	Notifier *Notifier
	I18n     Translator
	Locales  []string
	// AllLocales, when set, are the supported locales now (with language packs).
	AllLocales    func() []string
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	// OnRulesChanged is called after a change that may change what /rules
	// answers (the bot's command menu); may be nil.
	OnRulesChanged func()
}

// Def is the module's registry entry.
func (s *SimplePageService) Def() ModuleDef {
	return ModuleDef{Code: PagesCode, NameKey: "modules.pages.name", DescriptionKey: "modules.pages.description",
		DefaultEnabled: true, Ensure: s.ensure}
}

func (s *SimplePageService) defaultLocale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		if l := s.DefaultLocale(ctx); l != "" {
			return l
		}
	}
	if len(s.Locales) > 0 {
		return s.Locales[0]
	}
	return "uk"
}

func (s *SimplePageService) audit(ctx context.Context, a Actor, action string, pageID int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action, Target: SimplePageTarget(pageID),
		Details: a.AuditDetails(details), IP: a.IP})
}

// checkSlug returns why a slug cannot be used, "" when it can (taken is
// checked by the repository).
func checkSlug(slug string) string {
	switch {
	case !pageNameRe.MatchString(slug):
		return "invalid"
	case slices.Contains(ReservedPageNames, slug):
		return "reserved_page_name"
	}
	return ""
}

// merge applies the given locales of in to t and validates the result.
func (s *SimplePageService) merge(v validation, field string, t LocalizedText, in *LocalizedText, check func(string) string) LocalizedText {
	out := LocalizedText{}
	for k, val := range t {
		out[k] = val
	}
	if in == nil {
		return out
	}
	for loc, val := range *in {
		if !slices.Contains(knownLocales(s.Locales, s.AllLocales), loc) {
			v.add(field+"."+loc, "invalid")
			continue
		}
		if strings.TrimSpace(val) == "" {
			delete(out, loc)
			continue
		}
		if reason := check(val); reason != "" {
			v.add(field+"."+loc, reason)
		}
		out[loc] = val
	}
	return out
}

func checkTitle(t string) string {
	if utf8.RuneCountInString(t) > maxSimpleTitle {
		return "too_long"
	}
	return ""
}

func checkBody(b string) string {
	if len(b) > maxSimpleBody {
		return "too_long"
	}
	return ""
}

// apply writes in onto a version; it returns the changed field names.
func (s *SimplePageService) apply(ver *SimplePageVersion, in DraftInput) ([]string, error) {
	v := validation{}
	var changed []string
	if in.Title != nil {
		ver.Title = s.merge(v, "title", ver.Title, in.Title, checkTitle)
		changed = append(changed, "title")
	}
	if in.Body != nil {
		ver.Body = s.merge(v, "body", ver.Body, in.Body, checkBody)
		changed = append(changed, "body")
	}
	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(note) > maxSimpleNote {
			v.add("note", "too_long")
		}
		ver.Note = note
		changed = append(changed, "note")
	}
	return changed, v.err()
}

func (s *SimplePageService) via(a Actor) string {
	if a.Via == ViaMCP {
		return a.Client
	}
	return ""
}

// livePage returns a page that is not deleted.
func (s *SimplePageService) livePage(ctx context.Context, id int64) (SimplePage, error) {
	p, err := s.R.SimplePages.GetPage(ctx, id)
	if err == nil && p.DeletedAt != nil {
		err = ErrNotFound
	}
	return p, err
}

// CreatePage adds a page with an empty first draft. Nothing is served until
// an admin publishes it.
func (s *SimplePageService) CreatePage(ctx context.Context, in NewPageInput, a Actor) (SimplePage, SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePage{}, SimplePageVersion{}, err
	}
	v := validation{}
	in.Slug = strings.TrimSpace(in.Slug)
	if reason := checkSlug(in.Slug); reason != "" {
		v.add("slug", reason)
	}
	if !in.Visibility.Valid() {
		v.add("visibility", "invalid")
	}
	draft := SimplePageVersion{Status: PageDraft, Title: s.merge(v, "title", nil, &in.Title, checkTitle), Body: LocalizedText{}}
	if err := v.err(); err != nil {
		return SimplePage{}, SimplePageVersion{}, err
	}
	now := s.Now()
	p := SimplePage{Slug: in.Slug, Visibility: in.Visibility, CreatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.SimplePages.CreatePage(ctx, &p); errors.Is(err, ErrConflict) {
			return &ValidationError{Fields: map[string]string{"slug": "taken"}}
		} else if err != nil {
			return err
		}
		draft.PageID, draft.CreatedBy, draft.UpdatedBy, draft.CreatedVia = p.ID, a.UserID, a.UserID, s.via(a)
		draft.CreatedAt, draft.UpdatedAt = now, now
		if err := s.R.SimplePages.CreateVersion(ctx, &draft); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPagesPageCreated, p.ID, map[string]any{"slug": p.Slug, "visibility": string(p.Visibility), "draftId": draft.ID})
	})
	return p, draft, err
}

// UpdatePage changes a page's slug (only until its first publication) or
// visibility.
func (s *SimplePageService) UpdatePage(ctx context.Context, id int64, slug *string, vis *Visibility, a Actor) (SimplePage, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePage{}, err
	}
	var p SimplePage
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.livePage(ctx, id); err != nil {
			return err
		}
		v := validation{}
		details := map[string]any{}
		if slug != nil && strings.TrimSpace(*slug) != p.Slug {
			next := strings.TrimSpace(*slug)
			if n, err := s.R.SimplePages.MaxEdition(ctx, id); err != nil {
				return err
			} else if n > 0 {
				v.add("slug", "frozen")
			} else if reason := checkSlug(next); reason != "" {
				v.add("slug", reason)
			}
			details["slug"] = map[string]any{"from": p.Slug, "to": next}
			p.Slug = next
		}
		if vis != nil && *vis != p.Visibility {
			if !vis.Valid() {
				v.add("visibility", "invalid")
			}
			details["visibility"] = map[string]any{"from": string(p.Visibility), "to": string(*vis)}
			p.Visibility = *vis
		}
		if err := v.err(); err != nil {
			return err
		}
		if len(details) == 0 {
			return nil
		}
		p.UpdatedAt = s.Now()
		if err := s.R.SimplePages.UpdatePage(ctx, &p); errors.Is(err, ErrConflict) {
			return &ValidationError{Fields: map[string]string{"slug": "taken"}}
		} else if err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPagesPageUpdated, id, details); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return p, err
}

// DeletePage soft-deletes a page: it leaves lists, the bot and /p/<slug>;
// its editions stay readable by their ?v= links (citations).
func (s *SimplePageService) DeletePage(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.livePage(ctx, id)
		if err != nil {
			return err
		}
		now := s.Now()
		p.DeletedAt, p.UpdatedAt = &now, now
		if err := s.R.SimplePages.UpdatePage(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPagesPageDeleted, id, map[string]any{"slug": p.Slug}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
}

// CreateDraft adds a draft copied from an edition (by default the live one,
// or empty when nothing is published), with in applied.
func (s *SimplePageService) CreateDraft(ctx context.Context, pageID int64, fromEdition *int, in DraftInput, a Actor) (SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePageVersion{}, err
	}
	var d SimplePageVersion
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.livePage(ctx, pageID); err != nil {
			return err
		}
		var src SimplePageVersion
		var err error
		switch {
		case fromEdition != nil:
			src, err = s.R.SimplePages.ByEdition(ctx, pageID, *fromEdition)
		default:
			src, err = s.R.SimplePages.Live(ctx, pageID)
			if errors.Is(err, ErrNotFound) {
				src, err = SimplePageVersion{Title: LocalizedText{}, Body: LocalizedText{}}, nil
			}
		}
		if err != nil {
			return err
		}
		now := s.Now()
		d = SimplePageVersion{PageID: pageID, Status: PageDraft, Title: src.Title, Body: src.Body, CreatedBy: a.UserID,
			UpdatedBy: a.UserID, CreatedVia: s.via(a), CreatedAt: now, UpdatedAt: now}
		if _, err := s.apply(&d, in); err != nil {
			return err
		}
		if err := s.R.SimplePages.CreateVersion(ctx, &d); err != nil {
			return err
		}
		details := map[string]any{"versionId": d.ID}
		if src.Edition != nil {
			details["fromEdition"] = *src.Edition
		}
		return s.audit(ctx, a, ActPagesDraftCreated, pageID, details)
	})
	return d, err
}

// draft returns a draft of a page that is not deleted; ErrConflict when the
// version is not a draft.
func (s *SimplePageService) draft(ctx context.Context, id int64) (SimplePageVersion, error) {
	v, err := s.R.SimplePages.GetVersion(ctx, id)
	if err != nil {
		return v, err
	}
	if _, err := s.livePage(ctx, v.PageID); err != nil {
		return v, err
	}
	if v.Status != PageDraft {
		return v, ErrConflict
	}
	return v, nil
}

// CheckDraft applies in to a copy of draft draftID (0: an empty new draft)
// and validates it without saving. missing lists what publishing would still
// need ("title.uk", "body.uk").
func (s *SimplePageService) CheckDraft(ctx context.Context, draftID int64, in DraftInput) (v SimplePageVersion, missing []string, err error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return v, nil, err
	}
	v = SimplePageVersion{Status: PageDraft, Title: LocalizedText{}, Body: LocalizedText{}}
	if draftID != 0 {
		if v, err = s.draft(ctx, draftID); err != nil {
			return v, nil, err
		}
	}
	if _, err := s.apply(&v, in); err != nil {
		return v, nil, err
	}
	def := s.defaultLocale(ctx)
	if strings.TrimSpace(v.Title[def]) == "" {
		missing = append(missing, "title."+def)
	}
	if strings.TrimSpace(v.Body[def]) == "" {
		missing = append(missing, "body."+def)
	}
	return v, missing, nil
}

// UpdateDraft changes a draft. A stale or missing in.UpdatedAt is ErrConflict.
func (s *SimplePageService) UpdateDraft(ctx context.Context, id int64, in DraftInput, a Actor) (SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePageVersion{}, err
	}
	var d SimplePageVersion
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if d, err = s.draft(ctx, id); err != nil {
			return err
		}
		if in.UpdatedAt == nil || !in.UpdatedAt.Equal(d.UpdatedAt) {
			return ErrConflict
		}
		changed, err := s.apply(&d, in)
		if err != nil {
			return err
		}
		if len(changed) == 0 {
			return nil
		}
		d.UpdatedBy, d.UpdatedAt = a.UserID, s.Now()
		if via := s.via(a); via != "" {
			d.CreatedVia = via
		}
		if err := s.R.SimplePages.UpdateVersion(ctx, &d); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPagesDraftUpdated, d.PageID, map[string]any{"versionId": d.ID, "fields": changed})
	})
	return d, err
}

// DeleteDraft removes a draft.
func (s *SimplePageService) DeleteDraft(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.draft(ctx, id)
		if err != nil {
			return err
		}
		if err := s.R.SimplePages.DeleteVersion(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPagesDraftDeleted, d.PageID, map[string]any{"versionId": id})
	})
}

// Publish makes a draft or an archived edition the page's live one. A draft
// gets the next edition number; an archived edition (a rollback) keeps its
// number and date. The default locale's title and body are required.
func (s *SimplePageService) Publish(ctx context.Context, id int64, a Actor) (SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePageVersion{}, err
	}
	var v SimplePageVersion
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if v, err = s.R.SimplePages.GetVersion(ctx, id); err != nil {
			return err
		}
		if _, err := s.livePage(ctx, v.PageID); err != nil {
			return err
		}
		if v.Status == PagePublished {
			return ErrConflict
		}
		def := s.defaultLocale(ctx)
		val := validation{}
		if strings.TrimSpace(v.Title[def]) == "" {
			val.add("title."+def, "required")
		}
		if strings.TrimSpace(v.Body[def]) == "" {
			val.add("body."+def, "required")
		}
		if err := val.err(); err != nil {
			return err
		}
		now := s.Now()
		if live, err := s.R.SimplePages.Live(ctx, v.PageID); err == nil {
			live.Status, live.UpdatedAt = PageArchived, now
			if err := s.R.SimplePages.UpdateVersion(ctx, &live); err != nil {
				return err
			}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		rollback := v.Edition != nil
		if !rollback {
			n, err := s.R.SimplePages.MaxEdition(ctx, v.PageID)
			if err != nil {
				return err
			}
			n++
			v.Edition, v.PublishedAt, v.PublishedBy, v.PublishLocale = &n, &now, a.UserID, def
		}
		v.Status, v.UpdatedAt = PagePublished, now
		if err := s.R.SimplePages.UpdateVersion(ctx, &v); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPagesPublished, v.PageID, map[string]any{"edition": *v.Edition, "versionId": v.ID, "rollback": rollback}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return v, err
}

// Unpublish archives the live edition; a no-op when nothing is published.
func (s *SimplePageService) Unpublish(ctx context.Context, pageID int64, a Actor) error {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.livePage(ctx, pageID); err != nil {
			return err
		}
		live, err := s.R.SimplePages.Live(ctx, pageID)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		live.Status, live.UpdatedAt = PageArchived, s.Now()
		if err := s.R.SimplePages.UpdateVersion(ctx, &live); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPagesUnpublished, pageID, map[string]any{"edition": *live.Edition}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
}

// Pages returns the admin list: pages that are not deleted, by slug.
func (s *SimplePageService) Pages(ctx context.Context) ([]SimplePageSummary, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return nil, err
	}
	pages, err := s.R.SimplePages.ListPages(ctx)
	if err != nil {
		return nil, err
	}
	def := s.defaultLocale(ctx)
	out := make([]SimplePageSummary, 0, len(pages))
	for _, p := range pages {
		vs, err := s.R.SimplePages.Versions(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		sum := SimplePageSummary{Page: p}
		for i := range vs {
			switch vs[i].Status {
			case PagePublished:
				sum.Live = &vs[i]
			case PageDraft:
				sum.Drafts++
			}
		}
		titled := sum.Live
		if titled == nil && len(vs) > 0 {
			titled = &vs[0]
		}
		if titled != nil {
			sum.Title, _, _ = s.PickLocale(ctx, titled.Title, def, titled.PublishLocale)
		}
		out = append(out, sum)
	}
	return out, nil
}

// AgentDrafts counts the drafts of pages that are not deleted that an AI agent wrote through MCP: they wait for an
// admin to publish or delete them. 0 while the module is off.
func (s *SimplePageService) AgentDrafts(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, PagesCode); err != nil || !on {
		return 0, err
	}
	pages, err := s.R.SimplePages.ListPages(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range pages {
		vs, err := s.R.SimplePages.Versions(ctx, p.ID)
		if err != nil {
			return 0, err
		}
		for _, v := range vs {
			if v.Status == PageDraft && v.CreatedVia != "" {
				n++
			}
		}
	}
	return n, nil
}

// Page returns a page that is not deleted with its versions, newest first.
func (s *SimplePageService) Page(ctx context.Context, id int64) (SimplePage, []SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePage{}, nil, err
	}
	p, err := s.livePage(ctx, id)
	if err != nil {
		return p, nil, err
	}
	vs, err := s.R.SimplePages.Versions(ctx, id)
	return p, vs, err
}

// Version returns one version of a page that is not deleted.
func (s *SimplePageService) Version(ctx context.Context, id int64) (SimplePageVersion, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return SimplePageVersion{}, err
	}
	v, err := s.R.SimplePages.GetVersion(ctx, id)
	if err != nil {
		return v, err
	}
	_, err = s.livePage(ctx, v.PageID)
	return v, err
}

// PickLocale returns the text to show: the requested locale, then the
// current default, then the locale the edition was published under, then any
// non-empty one (in the module's locale order). fallback reports whether it
// is not the requested locale.
func (s *SimplePageService) PickLocale(ctx context.Context, t LocalizedText, requested, publishLocale string) (text, lang string, fallback bool) {
	order := append([]string{requested, s.defaultLocale(ctx), publishLocale}, knownLocales(s.Locales, s.AllLocales)...)
	for _, l := range order {
		if l != "" && strings.TrimSpace(t[l]) != "" {
			return t[l], l, l != requested
		}
	}
	return "", requested, false
}
