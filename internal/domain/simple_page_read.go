package domain

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// Errors of reading a page that is not for this viewer.
var (
	ErrNeedsLogin    = errors.New("needs_login")    // a residents page, read by a guest
	ErrResidentsOnly = errors.New("residents_only") // a residents page, read by a signed-in non-resident
)

// Viewer is who reads a page; a nil User is a guest.
type Viewer struct{ User *User }

// admin reports whether v manages pages (pages.manage): they read the admins-only pages too.
func (v Viewer) admin() bool { return v.User != nil && v.User.Can(PermPagesManage) }

// may reports whether v reads pages of a visibility, with the error to give
// otherwise.
func (v Viewer) may(vis Visibility) error {
	switch {
	case vis == VisPublic:
		return nil
	case vis == VisResidents && v.User == nil:
		return ErrNeedsLogin
	case vis == VisResidents && CanReadResidents(*v.User):
		return nil
	case vis == VisResidents:
		return ErrResidentsOnly
	case v.admin():
		return nil
	}
	return ErrNotFound
}

// ReadResult is a page as a reader gets it.
type ReadResult struct {
	Page     SimplePage
	Version  SimplePageVersion
	Lang     string
	Fallback bool // Lang is not the requested locale
	Title    string
	Render   pagemd.Result
	// CurrentEdition is the live edition, 0 when the page has none.
	CurrentEdition     int
	CurrentPublishedAt *time.Time
	// Withdrawn: the page was unpublished or deleted; only reachable with an edition.
	Withdrawn bool
}

// SimplePageLink is a page in a list for readers.
type SimplePageLink struct{ Slug, Title, URL string }

// PageRef is a citation of an edition of a page, or of one of its anchors.
type PageRef struct {
	PageID  int64
	Edition int
	Anchor  string // "" = the whole page
}

// ResolvedRef is what a citation points at.
type ResolvedRef struct {
	Slug, Title    string // title in the default locale
	Edition        int
	PublishedAt    time.Time
	AnchorText     string // the anchor's text; "" for a whole-page citation
	URL            string // absolute: <PUBLIC_URL>/p/<slug>?v=<edition>#<anchor>
	IsCurrent      bool   // the edition is the page's live one
	CurrentEdition int    // 0 when the page has no live edition
	Visibility     Visibility
	// PageGone: the page is unpublished or deleted. The URL still opens the
	// edition, with a "withdrawn" banner.
	PageGone bool
}

// PagesSettings are the module's settings: the rules page /rules answers with.
type PagesSettings struct {
	DefaultRulesPageID *int64          `json:"defaultRulesPageId"`
	RulesOverrides     []RulesOverride `json:"rulesOverrides"`
}

// RulesOverride gives a chat (TopicID nil) or one forum topic its own rules page.
type RulesOverride struct {
	ChatID  int64  `json:"chatId"`
	TopicID *int64 `json:"topicId"`
	PageID  int64  `json:"pageId"`
}

// Read returns a page for a viewer: the live edition, or the given one
// (published or archived) even when the page is withdrawn. A turned-off
// module, a missing page or edition, and an admins page for others are all
// ErrNotFound.
func (s *SimplePageService) Read(ctx context.Context, slug string, edition *int, lang string, v Viewer) (ReadResult, error) {
	if on, err := s.Modules.Enabled(ctx, PagesCode); err != nil || !on {
		return ReadResult{}, errors.Join(ErrNotFound, err)
	}
	p, err := s.R.SimplePages.PageBySlug(ctx, slug)
	if err != nil {
		return ReadResult{}, err
	}
	live, err := s.R.SimplePages.Live(ctx, p.ID)
	hasLive := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return ReadResult{}, err
	}
	withdrawn := p.DeletedAt != nil || !hasLive
	var ver SimplePageVersion
	switch {
	case edition == nil && withdrawn:
		return ReadResult{}, ErrNotFound
	case edition == nil:
		ver = live
	case *edition <= 0:
		return ReadResult{}, ErrNotFound
	default:
		if ver, err = s.R.SimplePages.ByEdition(ctx, p.ID, *edition); err != nil {
			return ReadResult{}, err
		}
		if ver.Status == PageDraft {
			return ReadResult{}, ErrNotFound
		}
	}
	if err := v.may(p.Visibility); err != nil {
		return ReadResult{}, err
	}
	if lang == "" || !slices.Contains(knownLocales(s.Locales, s.AllLocales), lang) {
		lang = s.defaultLocale(ctx)
	}
	body, l, fallback := s.PickLocale(ctx, ver.Body, lang, ver.PublishLocale)
	title, _, _ := s.PickLocale(ctx, ver.Title, l, ver.PublishLocale)
	r := ReadResult{Page: p, Version: ver, Lang: l, Fallback: fallback, Title: title, Render: pagemd.Render(body), Withdrawn: withdrawn}
	if hasLive && p.DeletedAt == nil {
		r.CurrentEdition, r.CurrentPublishedAt = *live.Edition, live.PublishedAt
	}
	return r, nil
}

// published returns the pages that are not deleted with their live edition.
func (s *SimplePageService) published(ctx context.Context) ([]SimplePage, []SimplePageVersion, error) {
	pages, err := s.R.SimplePages.ListPages(ctx)
	if err != nil {
		return nil, nil, err
	}
	var ps []SimplePage
	var vs []SimplePageVersion
	for _, p := range pages {
		live, err := s.R.SimplePages.Live(ctx, p.ID)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		ps, vs = append(ps, p), append(vs, live)
	}
	return ps, vs, nil
}

// Visible returns the published pages a viewer may read, by slug.
func (s *SimplePageService) Visible(ctx context.Context, v Viewer) ([]SimplePageLink, error) {
	if on, err := s.Modules.Enabled(ctx, PagesCode); err != nil || !on {
		return []SimplePageLink{}, err
	}
	ps, vs, err := s.published(ctx)
	if err != nil {
		return nil, err
	}
	def := s.defaultLocale(ctx)
	out := []SimplePageLink{}
	for i, p := range ps {
		if v.may(p.Visibility) != nil {
			continue
		}
		title, _, _ := s.PickLocale(ctx, vs[i].Title, def, vs[i].PublishLocale)
		out = append(out, SimplePageLink{Slug: p.Slug, Title: title, URL: s.PageURL(p.Slug, nil, "")})
	}
	return out, nil
}

// PageURL is the absolute address of a page, an edition and an anchor; ""
// without a usable public URL.
func (s *SimplePageService) PageURL(slug string, edition *int, anchor string) string {
	base := strings.TrimRight(s.PublicURL, "/")
	if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	out := base + "/p/" + slug
	if edition != nil {
		out += "?v=" + strconv.Itoa(*edition)
	}
	if anchor != "" {
		out += "#" + anchor
	}
	return out
}

// Resolve returns what a citation points at: ErrNotFound for an edition that
// does not exist, a validation error on "anchor" for an anchor not in it.
func (s *SimplePageService) Resolve(ctx context.Context, ref PageRef) (ResolvedRef, error) {
	p, err := s.R.SimplePages.GetPage(ctx, ref.PageID)
	if err != nil {
		return ResolvedRef{}, err
	}
	ver, err := s.R.SimplePages.ByEdition(ctx, p.ID, ref.Edition)
	if err != nil {
		return ResolvedRef{}, err
	}
	if ver.Status == PageDraft || ver.PublishedAt == nil {
		return ResolvedRef{}, ErrNotFound
	}
	def := s.defaultLocale(ctx)
	out := ResolvedRef{Slug: p.Slug, Edition: ref.Edition, PublishedAt: *ver.PublishedAt, Visibility: p.Visibility,
		IsCurrent: ver.Status == PagePublished && p.DeletedAt == nil}
	out.Title, _, _ = s.PickLocale(ctx, ver.Title, def, ver.PublishLocale)
	if ref.Anchor != "" {
		body, _, _ := s.PickLocale(ctx, ver.Body, def, ver.PublishLocale)
		i := slices.IndexFunc(pagemd.Render(body).Outline, func(a pagemd.Anchor) bool { return a.ID == ref.Anchor })
		if i < 0 {
			return ResolvedRef{}, &ValidationError{Fields: map[string]string{"anchor": "invalid"}}
		}
		out.AnchorText = pagemd.Render(body).Outline[i].Text
	}
	if live, err := s.R.SimplePages.Live(ctx, p.ID); err == nil && p.DeletedAt == nil {
		out.CurrentEdition = *live.Edition
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return ResolvedRef{}, err
	}
	out.PageGone = out.CurrentEdition == 0
	ed := ref.Edition
	out.URL = s.PageURL(p.Slug, &ed, ref.Anchor)
	return out, nil
}

// Settings returns the module's settings.
func (s *SimplePageService) Settings(ctx context.Context) (PagesSettings, error) {
	v, err := s.Modules.Get(ctx, PagesCode)
	if err != nil {
		return PagesSettings{}, err
	}
	var st PagesSettings
	_ = json.Unmarshal(v.Settings, &st)
	if st.RulesOverrides == nil {
		st.RulesOverrides = []RulesOverride{}
	}
	return st, nil
}

// pageExists reports whether a page is there and not deleted.
func (s *SimplePageService) pageExists(ctx context.Context, id int64) (bool, error) {
	_, err := s.livePage(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// SaveSettings stores the rules pages. Overrides whose chat, topic or page
// is gone are dropped; an unknown default page is a validation error.
func (s *SimplePageService) SaveSettings(ctx context.Context, st PagesSettings, a Actor) (PagesSettings, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return PagesSettings{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if st.DefaultRulesPageID != nil {
			if ok, err := s.pageExists(ctx, *st.DefaultRulesPageID); err != nil {
				return err
			} else if !ok {
				return &ValidationError{Fields: map[string]string{"defaultRulesPageId": "invalid"}}
			}
		}
		keep := []RulesOverride{}
		for _, o := range st.RulesOverrides {
			ok, err := s.overrideValid(ctx, o)
			if err != nil {
				return err
			}
			dup := slices.ContainsFunc(keep, func(k RulesOverride) bool { return k.ChatID == o.ChatID && equalPtr(k.TopicID, o.TopicID) })
			if ok && !dup {
				keep = append(keep, o)
			}
		}
		st.RulesOverrides = keep
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		return s.Modules.SaveSettings(ctx, PagesCode, raw, a)
	})
	if err == nil {
		s.rulesChanged()
	}
	return st, err
}

func (s *SimplePageService) overrideValid(ctx context.Context, o RulesOverride) (bool, error) {
	if _, err := s.R.Chats.Get(ctx, o.ChatID); errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if o.TopicID != nil {
		t, err := s.R.Topics.Get(ctx, *o.TopicID)
		if errors.Is(err, ErrNotFound) || (err == nil && t.ChatID != o.ChatID) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	return s.pageExists(ctx, o.PageID)
}

// RulesFor returns the rules page of a chat or topic: the topic's override,
// then the chat's, then the default. False when that page is deleted or has
// no live edition.
func (s *SimplePageService) RulesFor(ctx context.Context, chatID int64, topicID *int64) (SimplePage, bool, error) {
	if on, err := s.Modules.Enabled(ctx, PagesCode); err != nil || !on {
		return SimplePage{}, false, err
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return SimplePage{}, false, err
	}
	// Overrides whose page is gone are ignored when read (spec §8); a page
	// that exists but is not published still makes /rules silent.
	usable := func(o RulesOverride) bool {
		ok, err := s.pageExists(ctx, o.PageID)
		return err == nil && ok
	}
	var pageID *int64
	if topicID != nil {
		if i := slices.IndexFunc(st.RulesOverrides, func(o RulesOverride) bool {
			return o.ChatID == chatID && o.TopicID != nil && *o.TopicID == *topicID && usable(o)
		}); i >= 0 {
			pageID = &st.RulesOverrides[i].PageID
		}
	}
	if pageID == nil {
		if i := slices.IndexFunc(st.RulesOverrides, func(o RulesOverride) bool {
			return o.ChatID == chatID && o.TopicID == nil && usable(o)
		}); i >= 0 {
			pageID = &st.RulesOverrides[i].PageID
		}
	}
	if pageID == nil {
		pageID = st.DefaultRulesPageID
	}
	if pageID == nil {
		return SimplePage{}, false, nil
	}
	p, err := s.livePage(ctx, *pageID)
	if errors.Is(err, ErrNotFound) {
		return SimplePage{}, false, nil
	} else if err != nil {
		return SimplePage{}, false, err
	}
	if _, err := s.R.SimplePages.Live(ctx, p.ID); errors.Is(err, ErrNotFound) {
		return SimplePage{}, false, nil
	} else if err != nil {
		return SimplePage{}, false, err
	}
	return p, true, nil
}

var pagesListColumns = []DataColumn{
	{Name: "slug", Label: "Slug", Type: DataText},
	{Name: "title", Label: "Title", Type: DataText},
	{Name: "url", Label: "Link", Type: DataURL},
	{Name: "edition", Label: "Edition", Type: DataNumber},
}

const pagesListDescription = "Published public pages of the Pages module (/p/<slug>). Kept by the module."

// ensure creates pages.list when it is missing and fills it.
func (s *SimplePageService) ensure(ctx context.Context) error {
	if _, err := s.Data.EnsureOwnedTable(ctx, PagesOwner, PagesListKey, pagesListDescription, slices.Clone(pagesListColumns), VisPublic); err != nil {
		return err
	}
	return s.refreshList(ctx)
}

// refreshList rewrites pages.list from the published public pages.
func (s *SimplePageService) refreshList(ctx context.Context) error {
	ps, vs, err := s.published(ctx)
	if err != nil {
		return err
	}
	def := s.defaultLocale(ctx)
	rows := []DataRow{}
	for i, p := range ps {
		if p.Visibility != VisPublic {
			continue
		}
		title, _, _ := s.PickLocale(ctx, vs[i].Title, def, vs[i].PublishLocale)
		cells := map[string]json.RawMessage{
			"slug":    jsonString(p.Slug),
			"title":   jsonString(title),
			"edition": json.RawMessage(strconv.Itoa(*vs[i].Edition)),
		}
		if u := s.PageURL(p.Slug, nil, ""); u != "" {
			cells["url"] = jsonString(u)
		}
		rows = append(rows, DataRow{Cells: cells})
	}
	return s.Data.ReplaceOwnedRows(ctx, PagesOwner, PagesListKey, rows)
}

// changed runs after a change to what is live.
func (s *SimplePageService) changed(ctx context.Context) error {
	if err := s.refreshList(ctx); err != nil {
		return err
	}
	s.rulesChanged()
	return nil
}

func (s *SimplePageService) rulesChanged() {
	if s.OnRulesChanged != nil {
		s.OnRulesChanged()
	}
}

// RulesLink is what /rules answers with: the page title in the community
// default locale (fallback order), that locale and the page's address.
type RulesLink struct{ Title, URL, Locale string }

// RulesLink returns the rules link for a messenger chat (external ids; "" for
// a private chat) and forum topic ("" for the chat itself, the General topic
// included). False when there is no published rules page readers may see, the
// page is for admins only, or the site has no public address.
func (s *SimplePageService) RulesLink(ctx context.Context, messenger, chatID, threadID string) (RulesLink, bool, error) {
	var chat int64
	var topic *int64
	if chatID != "" {
		c, err := s.R.Chats.GetByExternal(ctx, messenger, chatID)
		switch {
		case err == nil:
			chat = c.ID
			if threadID != "" {
				if t, err := s.R.Topics.GetByExternal(ctx, c.ID, threadID); err == nil {
					topic = &t.ID
				} else if !errors.Is(err, ErrNotFound) {
					return RulesLink{}, false, err
				}
			}
		case !errors.Is(err, ErrNotFound):
			return RulesLink{}, false, err
		}
	}
	p, ok, err := s.RulesFor(ctx, chat, topic)
	if err != nil || !ok || p.Visibility == VisAdmins {
		return RulesLink{}, false, err
	}
	live, err := s.R.SimplePages.Live(ctx, p.ID)
	if err != nil {
		return RulesLink{}, false, err
	}
	u := s.PageURL(p.Slug, nil, "")
	if u == "" {
		return RulesLink{}, false, nil
	}
	def := s.defaultLocale(ctx)
	title, _, _ := s.PickLocale(ctx, live.Title, def, live.PublishLocale)
	return RulesLink{Title: title, URL: u, Locale: def}, true, nil
}

// HasDefault reports whether /rules has a page to answer with outside chat overrides.
func (s *SimplePageService) HasDefault(ctx context.Context) (bool, error) {
	_, ok, err := s.RulesLink(ctx, "", "", "")
	return ok, err
}

// ChatRulePages returns the pages that serve as rules in a chat: its own
// (RulesFor without a topic) and its topics' overrides, each live and not
// deleted, without repeats, the chat's own first.
func (s *SimplePageService) ChatRulePages(ctx context.Context, chatID int64) ([]SimplePage, error) {
	own, ok, err := s.RulesFor(ctx, chatID, nil)
	if err != nil {
		return nil, err
	}
	var out []SimplePage
	seen := map[int64]bool{}
	if ok {
		out, seen[own.ID] = append(out, own), true
	}
	if on, err := s.Modules.Enabled(ctx, PagesCode); err != nil || !on {
		return out, err
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range st.RulesOverrides {
		if o.ChatID != chatID || o.TopicID == nil || seen[o.PageID] {
			continue
		}
		p, err := s.livePage(ctx, o.PageID)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if _, err := s.R.SimplePages.Live(ctx, p.ID); errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		out, seen[p.ID] = append(out, p), true
	}
	return out, nil
}

// LiveOutline returns a page's live edition number, its title and its
// rendered outline (anchors and warnings, such as numbers used twice), in the
// community default locale; ErrNotFound when the page is deleted or has no
// live edition.
func (s *SimplePageService) LiveOutline(ctx context.Context, pageID int64) (edition int, title string, r pagemd.Result, err error) {
	if _, err := s.livePage(ctx, pageID); err != nil {
		return 0, "", pagemd.Result{}, err
	}
	live, err := s.R.SimplePages.Live(ctx, pageID)
	if err != nil {
		return 0, "", pagemd.Result{}, err
	}
	def := s.defaultLocale(ctx)
	title, _, _ = s.PickLocale(ctx, live.Title, def, live.PublishLocale)
	body, _, _ := s.PickLocale(ctx, live.Body, def, live.PublishLocale)
	return *live.Edition, title, pagemd.Render(body), nil
}
