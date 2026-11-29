# Simple pages module and house chat rules: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task by task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A built-in module `pages`. It holds Markdown pages with editions and lives at `/p/<slug>`. Admins edit pages in the panel, and agents write drafts through MCP. The bot can link to and pin the chat rules page.

**Architecture:**
- Pages live in two new SQLite tables, served by `domain.SimplePageService`.
- The Go package `internal/pagemd` (goldmark) renders Markdown to safe HTML and computes the anchor outline in one pass. Every reader uses this package: the public API, the admin preview, MCP, and `Resolve` for the penalties module.
- The web app only displays HTML the server rendered.
- The work ships as two PRs. PR 1 is the module, admin, public page and MCP (Tasks 1–9). PR 2 is the bot and "Send to chat" (Tasks 10–13).

**Tech stack:** Go 1.27, SQLite (STRICT tables), `github.com/yuin/goldmark` (new), MCP go-sdk, gotgbot, React + Mantine 9 + TanStack Query + react-router 8, vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-chat-rules-design.md`. Read it with this plan; § numbers below point into it.

## Global constraints

- Module code is `pages` and the data key prefix `pages.` is reserved. The owned item `pages.list` is `public`.
- Slug regex `^[a-z0-9][a-z0-9-]{0,62}$`. It must not be in `ReservedPageNames`, and `p` is added there and in `web/src/lib/reservedPages.ts`.
- Title is at most 120 runes per locale. Body is at most 100 KB (102400 bytes) per locale. Note is at most 200 runes. The "Send to chat" text is at most 1000 runes.
- Locales come from `config.SupportedLocales` (`uk`, `en`). Publishing needs a non-empty title and body in the community default locale (`siteLocale(ctx)` in `cmd/homelander/main.go`).
- Locale fallback order everywhere: requested → current default → `publish_locale` → any non-empty (§4).
- Raw HTML is never rendered (no `html.WithUnsafe()`). Images become links. Links are allowed only for `http`, `https`, `mailto`, `tel`, `/…` and `#…`.
- Anchor HTML ids use an `r-` prefix. URL fragments carry the bare anchor (`#3.2`).
- Audit actions are `pages.page_created`, `pages.page_updated`, `pages.page_deleted`, `pages.draft_created`, `pages.draft_updated`, `pages.draft_deleted`, `pages.published`, `pages.unpublished` and `pages.sent`. The target is `simple_page:<id>`.
- Agents (MCP) cannot publish, unpublish, roll back, delete, or change visibility after first publish.
- Admin API prefix is `/api/v1/admin/simple-pages`, because `/api/v1/admin/pages` already belongs to the site. Public API is `/api/v1/p/{slug}`.
- Migration file is `0012_simple_pages.sql`. If the penalties branch merges first with 0012, renumber this one.
- Every UI page is screenshotted at 1280 px and 375 px in the running app before its PR is ready.
- Locale parity: every new key goes into both `web/src/locales/en.json` and `uk.json`, and into the Go i18n bundle for bot texts.

## Review focus

1. **CRLF, BOM or trailing spaces in Markdown** (pasted from Word or Windows). Anchors and HTML must match the LF version. Owner: Task 2.
2. **Bad `?v=` values.** A non-numeric value, an edition of another page, a number that belongs to no published edition, or a draft id must all give 404, never another page's text or a draft. Owner: Task 5.
3. **Anchors with dots in the fragment** (`#3.2`). The page must find `r-3.2` with `getElementById`, not `querySelector`, which would read `.2` as a class. Owner: Task 8.
4. **A language switch on an old edition** must keep `?v` and the fragment. Owner: Task 8.
5. **`/rules` in a forum's General topic.** There is no thread id, so it must resolve to the chat-level override, not to "no topic match → nothing". Owner: Task 12.

---

## PR 1: module, admin, public page, MCP

### Task 1: Migration, domain types, repository

**Files:**
- Create: `internal/storage/sqlite/migrations/0012_simple_pages.sql` (the SQL in spec §4, with `publish_locale TEXT` as shown there)
- Create: `internal/domain/simple_page.go`
- Create: `internal/storage/sqlite/simple_pages.go`
- Create: `internal/storage/sqlite/simple_pages_test.go`
- Modify: `internal/domain/users_service.go` (`Repos.SimplePages SimplePageRepo`)
- Modify: `internal/storage/sqlite/repos.go`

**Interfaces (produces):**
```go
type SimplePage struct {
    ID int64; Slug string; Visibility Visibility
    CreatedBy *int64; CreatedAt, UpdatedAt time.Time; DeletedAt *time.Time
}
type SimplePageVersion struct {
    ID, PageID int64; Status PageStatus /* reuse PageDraft/PagePublished/PageArchived */
    Edition *int; Title, Body LocalizedText; Note string
    CreatedBy, UpdatedBy, PublishedBy *int64; CreatedVia string
    CreatedAt, UpdatedAt time.Time; PublishedAt *time.Time; PublishLocale string
}
type SimplePageRepo interface {
    CreatePage(ctx, *SimplePage) error            // ErrConflict on a taken slug (incl. deleted)
    UpdatePage(ctx, *SimplePage) error
    GetPage(ctx, id int64) (SimplePage, error)    // includes soft-deleted
    PageBySlug(ctx, slug string) (SimplePage, error) // includes soft-deleted
    ListPages(ctx) ([]SimplePage, error)          // not deleted, by slug
    CreateVersion(ctx, *SimplePageVersion) error
    UpdateVersion(ctx, *SimplePageVersion) error  // ErrConflict on a second published per page
    DeleteVersion(ctx, id int64) error
    GetVersion(ctx, id int64) (SimplePageVersion, error)
    Versions(ctx, pageID int64) ([]SimplePageVersion, error) // newest first
    Live(ctx, pageID int64) (SimplePageVersion, error)       // ErrNotFound when none
    ByEdition(ctx, pageID int64, edition int) (SimplePageVersion, error)
    MaxEdition(ctx, pageID int64) (int, error)    // 0 when none
}
```

- [ ] **Step 1: Write the failing repo tests.** Use `sqlitetest.New(t)`, following `pages_test.go`. The tests:
  - `TestSimplePageSlugUnique`: a second `CreatePage` with the same slug returns `ErrConflict`, even after the first page is soft-deleted.
  - `TestSimplePageOnePublished`: a second published version of the same page gives `ErrConflict`, while published versions of two different pages are fine.
  - `TestSimplePageEditionUnique`: two versions with `Edition = 1` on one page give an error.
  - `TestSimplePageLocalizedRoundTrip`: a title and body stored as `{"uk":"…","en":"…"}` read back equal.
  - `TestSimplePageVersionsNewestFirst`.
- [ ] **Step 2:** `go test ./internal/storage/sqlite/ -run SimplePage`. Expected: FAIL (it does not compile).
- [ ] **Step 3:** Write the migration and implement the types and repo. Map the partial unique index violation to `ErrConflict`, as `Pages.Update` does.
- [ ] **Step 4:** `go test ./internal/storage/sqlite/ -run SimplePage` (PASS), then `go test ./internal/storage/sqlite/ -run Migrat` (PASS).
- [ ] **Step 5: Commit.** Message: `Simple pages: tables and repository`.

### Task 2: Markdown renderer and outline (`internal/pagemd`)

**Files:**
- Create: `internal/pagemd/pagemd.go`, `internal/pagemd/outline.go`, `internal/pagemd/pagemd_test.go`
- Modify: `go.mod`, `go.sum` (`go get github.com/yuin/goldmark@latest`)

**Interfaces (produces):**
```go
type Anchor struct { ID, Kind /* "item"|"heading" */ string; Level int; Text string /* ≤140 runes, plain */ }
type Warning struct { Code /* "duplicate_anchor" */ string; Anchor string }
type Result struct { HTML string; Outline []Anchor; Warnings []Warning }
func Render(src string) Result
func PlainText(src string, limit int) string // first `limit` runes as plain text (og:description)
```

Approach:
- Use goldmark with `extension.GFM` and `parser.WithAttribute()` (for `{#id}`). Normalise `\r\n`/`\r` to `\n` and strip a UTF-8 BOM first.
- An AST transformer walks headings and lists and assigns ids by the rules in spec §5.
- A custom `ListItem` renderer prints the full label, for example `<li id="r-3.1"><span class="pm-num">3.1</span> …`. Ordered lists get the `pm-ol` class so the web app can drop the native markers.
- The image node renders as `<a href=…>alt</a>`. The link renderer drops disallowed schemes to text and adds `target`/`rel` for absolute http(s) links.

- [ ] **Step 1: Write the failing tests.** Table-driven, asserting `Outline` ids, which `id=` attributes are in `HTML`, and the warnings:
  - `TestNestedItems`: `"1. a\n2. b\n   1. c"` gives ids `1`, `2`, `2.1`.
  - `TestListStart`: `"5. a\n6. b"` gives ids `5`, `6`.
  - `TestNumberedHeadingPrefix`: `"## 3. Parking\n1. a\n2. b\n## Other\n1. z"` gives `3`, `3.1`, `3.2`, `other`, `1`.
  - `TestNestedHeadingPrefix`: `"## 3 A\n### 3.2 B\n1. x"` gives `3`, `3.2`, `3.2.1`.
  - `TestUnorderedBetween`: `"1. a\n   - b\n     1. c"` gives `1`, `1.1`.
  - `TestCyrillicSlug`: `"## Паркування авто"` gives `паркування-авто`.
  - `TestCustomID`: `"## Title {#rules-top}"` gives `rules-top`.
  - `TestDuplicate`: two lists starting at 1 give the second list no anchor and `Warning{"duplicate_anchor","1"}`.
  - `TestFullLabelRendered`: the HTML contains `<span class="pm-num">3.1</span>`.
  - `TestRawHTMLEscaped`: `<script>x</script>` is not present raw.
  - `TestJavascriptLinkIsText`: `[x](javascript:alert(1))` has no `href`.
  - `TestImageBecomesLink`: `![a](https://e/i.png)` renders as `<a href="https://e/i.png"…>a</a>` with no `<img`.
  - `TestExternalLinkTarget`.
  - `TestCRLFAndBOMSameAsLF` (Review focus 1): `"﻿1. a\r\n2. b\r\n"` gives a `Result` equal to the one for `"1. a\n2. b\n"`.
  - `TestAnchorTextTruncated`: an item of 300 runes gives `Text` of 140 runes.
- [ ] **Step 2:** `go test ./internal/pagemd/`. Expected: FAIL.
- [ ] **Step 3:** Implement `Render` and `PlainText`.
- [ ] **Step 4:** `go test ./internal/pagemd/`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `pagemd: safe Markdown rendering with stable anchors`.

### Task 3: Service, part 1: pages and the draft and publish lifecycle

**Files:**
- Create: `internal/domain/simple_page_service.go`, `internal/domain/simple_page_service_test.go`
- Modify: `internal/domain/audit.go` (the `ActPages*` constants and `SimplePageTarget(id) string` returning `"simple_page:<id>"`)

**Interfaces:**
- Consumes: `SimplePageRepo` (Task 1), `pagemd.Render` (Task 2), `ModuleService.Require`, `Actor.AuditDetails`.
- Produces:
```go
const PagesCode = "pages"; const PagesListKey = "pages.list"
type SimplePageService struct {
    R Repos; Now Clock; Modules *ModuleService; Data *DataService
    Notifier *Notifier; I18n Translator
    Locales []string; DefaultLocale func(ctx context.Context) string; PublicURL string
}
type NewPageInput struct { Slug string; Visibility Visibility; Title LocalizedText }
type DraftInput struct { Title, Body *LocalizedText /* nil = keep; given locales replace */; Note *string; UpdatedAt *time.Time /* required on update */ }
func (s *SimplePageService) CreatePage(ctx, in NewPageInput, a Actor) (SimplePage, SimplePageVersion, error) // + empty first draft
func (s *SimplePageService) UpdatePage(ctx, id int64, slug *string, vis *Visibility, a Actor) (SimplePage, error)
func (s *SimplePageService) DeletePage(ctx, id int64, a Actor) error
func (s *SimplePageService) CreateDraft(ctx, pageID int64, fromEdition *int, in DraftInput, a Actor) (SimplePageVersion, error)
func (s *SimplePageService) UpdateDraft(ctx, versionID int64, in DraftInput, a Actor) (SimplePageVersion, error)
func (s *SimplePageService) DeleteDraft(ctx, versionID int64, a Actor) error
func (s *SimplePageService) Publish(ctx, versionID int64, a Actor) (SimplePageVersion, error) // draft or archived
func (s *SimplePageService) Unpublish(ctx, pageID int64, a Actor) error
func (s *SimplePageService) Pages(ctx) ([]SimplePageSummary, error) // admin list: page + live edition + open draft count
func (s *SimplePageService) Page(ctx, id int64) (SimplePage, []SimplePageVersion, error)
func (s *SimplePageService) Version(ctx, id int64) (SimplePageVersion, error)
```
- Every method starts with `Modules.Require(ctx, PagesCode)`. Writes run in `R.Tx.InTx` and add one audit entry. MCP marks come from `a.AuditDetails`, and `CreatedVia = a.Client` when `a.Via == ViaMCP`.

Error codes are `ValidationError` fields:
- `slug`: `invalid`, `reserved_page_name`, `taken`, `frozen` (after first publish);
- `title.<loc>`: `too_long`;
- `body.<loc>`: `too_long`;
- `note`: `too_long`;
- on publish, `title.<default>` and `body.<default>`: `required`.

A stale `UpdatedAt` gives `ErrConflict`. Editing a non-draft gives `ErrConflict`. An unknown locale key gives `invalid`.

- [ ] **Step 1: Write the failing tests.** Use a test env with the `pages` module registered, as in `feed_service_test.go`. The tests:
  - `TestCreatePageMakesEmptyDraft`.
  - `TestSlugRules`: invalid, `admin` reserved, `p` reserved, taken.
  - `TestSlugFrozenAfterPublish`.
  - `TestUpdateDraftConflictOnStaleUpdatedAt`.
  - `TestUpdateDraftReplacesOnlyGivenLocales`.
  - `TestPublishNeedsDefaultLocale`.
  - `TestPublishAssignsEditionAndLocale`: the first publish gives edition 1 with `PublishLocale "uk"`. A second draft published gives edition 2, and edition 1 becomes `archived`.
  - `TestRepublishArchivedKeepsEditionAndDate`: edition 1 published again still has edition 1 and its original `PublishedAt`, and audit details hold `rollback: true`.
  - `TestNonDraftImmutable`.
  - `TestCreateDraftFromEdition`: the copy has the edition's title and body, and the default source is the live edition.
  - `TestUnpublishArchivesLive`.
  - `TestDeletePageSoft`: `DeletedAt` is set and the slug stays taken.
  - `TestModuleOff`: every method returns `ErrModuleOff`.
  - `TestAuditViaMCP`: `CreatedVia == "Claude"` and the details hold `via: mcp`.
  - `TestTooLong`: a 121-rune title, a body of 102401 bytes, a 201-rune note.
- [ ] **Step 2:** `go test ./internal/domain/ -run 'SimplePage|Slug|Publish|Draft'`. Expected: FAIL.
- [ ] **Step 3:** Implement. Validate the slug with the existing `checkPageName` logic: reuse `pageNameRe` and `ReservedPageNames`, and add `"p"` to `ReservedPageNames`.
- [ ] **Step 4:** Run the same tests. Expected: PASS. Then run `go test ./internal/domain/` with no filter: nothing else breaks after the reserved-name change.
- [ ] **Step 5: Commit.** Message: `Simple pages: service lifecycle`.

### Task 4: Service, part 2: reading, citations, module registration, `pages.list`, settings

**Files:**
- Create: `internal/domain/simple_page_read.go`, `internal/domain/simple_page_read_test.go`
- Modify: `internal/domain/simple_page_service.go` (`Def`, `ensure`, `refreshList` called from every write that changes what is live)
- Modify: `cmd/homelander/main.go` (construct `SimplePageService`, add `pages.Def()` to `modules.Defs`)
- Modify: `internal/domain/testenv_test.go` if needed

**Interfaces (produces):**
```go
type Viewer struct { User *User } // nil = guest
type ReadResult struct {
    Page SimplePage; Version SimplePageVersion; Lang string; Fallback bool
    Title string; Render pagemd.Result
    CurrentEdition int; CurrentPublishedAt *time.Time // 0/nil when no live edition
    Withdrawn bool // page unpublished or deleted (only reachable with an edition)
}
var ErrNeedsLogin = errors.New("needs_login")      // residents page, guest
var ErrResidentsOnly = errors.New("residents_only") // residents page, signed-in non-resident
func (s *SimplePageService) Read(ctx, slug string, edition *int, lang string, v Viewer) (ReadResult, error)
func (s *SimplePageService) PickLocale(ctx context.Context, t LocalizedText, requested, publishLocale string) (text, lang string, fallback bool)
func (s *SimplePageService) Visible(ctx, v Viewer) ([]SimplePageLink, error) // cabinet card: live, not deleted, readable
type SimplePageLink struct { Slug, Title, URL string }
type PageRef struct { PageID int64; Edition int; Anchor string }
type ResolvedRef struct { /* exactly the fields in spec §7 */ }
func (s *SimplePageService) Resolve(ctx, ref PageRef) (ResolvedRef, error)
type PagesSettings struct {
    DefaultRulesPageID *int64 `json:"defaultRulesPageId"`
    RulesOverrides []RulesOverride `json:"rulesOverrides"`
}
type RulesOverride struct { ChatID int64 `json:"chatId"`; TopicID *int64 `json:"topicId"`; PageID int64 `json:"pageId"` }
func (s *SimplePageService) Settings(ctx) (PagesSettings, error)
func (s *SimplePageService) SaveSettings(ctx, st PagesSettings, a Actor) (PagesSettings, error)
func (s *SimplePageService) RulesFor(ctx, chatID int64, topicID *int64) (SimplePage, bool, error)
func (s *SimplePageService) PageURL(slug string, edition *int, anchor string) string // absolute; "" without a valid PUBLIC_URL
```

The rules for `Read`, from spec §6:
- No edition: only the live edition of a page that is not deleted. Otherwise `ErrNotFound`.
- With an edition: `ByEdition` of that page, and only a published or archived version with that number. Otherwise `ErrNotFound`. It works even when the page is unpublished or deleted, and sets `Withdrawn`.
- Visibility follows `CanReadResidents` and `is_admin`. An `admins` page for a non-admin gives `ErrNotFound`.
- Module off gives `ErrNotFound`, not `ErrModuleOff`: the public side just says "not found".

`RulesFor` order: an override with the same chat and topic, then an override with the same chat and `topicID == nil`, then the default. It returns false when the page is missing, deleted or has no live edition.

`SaveSettings` drops overrides whose chat, topic or page no longer exists, and refuses an unknown page id with `ValidationError{"defaultRulesPageId":"invalid"}`.

`Def()`:
- `ModuleDef{Code: "pages", NameKey: "modules.pages.name", DescriptionKey: "modules.pages.description", DefaultEnabled: true, Ensure: s.ensure}`, with no cabinet nav.
- `ensure` runs `EnsureOwnedTable(ModuleOwner("pages"), "pages.list", …, []DataColumn{{"slug","Slug",DataText},{"title","Title",DataText},{"url","Link",DataURL},{"edition","Edition",DataNumber}}, VisPublic)` and then `refreshList`.

- [ ] **Step 1: Write the failing tests.**
  - `TestReadVisibilityMatrix`: a guest, an active resident, an active non-resident and an admin each read a public, a residents and an admins page. The expected results are ok, ok, ok, ok for public; `ErrNeedsLogin`, ok, `ErrResidentsOnly`, ok for residents; and `ErrNotFound`, `ErrNotFound`, `ErrNotFound`, ok for admins.
  - `TestReadOldEditionBanner`: `CurrentEdition` is 2 while reading edition 1.
  - `TestReadWithdrawn`: after `Unpublish`, a read without an edition is `ErrNotFound` and a read of edition 1 is ok with `Withdrawn`. The same holds after `DeletePage`.
  - `TestReadDraftNeverServed`: an edition number not yet given, and a draft's id passed as an edition, are both `ErrNotFound`.
  - `TestReadModuleOff`: `ErrNotFound`.
  - `TestLocaleFallbackOrder`: an edition published under `uk` with only `uk` text, the default switched to `en`, and a request for `en` give `uk` with `Fallback: true`.
  - `TestResolve`: a valid anchor returns `AnchorText` and a URL ending in `?v=1#3.2`. An unknown anchor gives a `ValidationError` on `anchor`. An archived edition gives `IsCurrent=false` and `CurrentEdition=2`. A deleted page gives `PageGone=true` and the URL is still present.
  - `TestRulesForOrder`: a topic override, then a chat override, then the default; a General topic (`nil`) matches the chat override (Review focus 5, domain side); an unpublished page gives false.
  - `TestSaveSettingsDropsStaleOverrides`.
  - `TestPagesListPublicOnly`: after publishing a public page and a residents page, `pages.list` has one row. The row goes away on unpublish.
  - `TestKeyPrefixReserved`: a data item `pages.x` created by an admin gives `key_reserved`.
- [ ] **Step 2:** `go test ./internal/domain/ -run 'Read|Resolve|RulesFor|PagesList|Settings'`. Expected: FAIL.
- [ ] **Step 3:** Implement. Wire `main.go`: `pagesSvc := &domain.SimplePageService{R: repos, Now: now, Modules: modules, Data: data, Notifier: notifier, I18n: tr, Locales: config.SupportedLocales, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}` and `modules.Defs = []domain.ModuleDef{feed.Def(), pagesSvc.Def()}`.
- [ ] **Step 4:** `go test ./internal/domain/ && go build ./...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: reading, citations, module registration`.

### Task 5: HTTP API

**Files:**
- Create: `internal/httpapi/simple_pages.go`, `internal/httpapi/simple_pages_test.go`
- Modify: `internal/httpapi/public.go` (`API.SimplePages *domain.SimplePageService`)
- Modify: `internal/httpapi/modules.go` (call `registerSimplePagesAdmin`)
- Modify: `internal/httpapi/cabinet.go` or `public.go` (public and cabinet routes)
- Modify: `internal/httpapi/errors.go` (map `ErrNeedsLogin` → 401 `needs_login`, and `ErrResidentsOnly` → 403 `residents_only`)
- Modify: `internal/httpapi/spa.go` (og meta for `/p/<slug>`)
- Modify: `internal/httpapi/apitest_test.go` (register the module in the test API)
- Modify: `cmd/homelander/main.go` (`SimplePages: pagesSvc` in `httpapi.API`)

**Admin routes** (admin session; JSON with camelCase fields, following `feed.go`):

| Route | Body → Response |
|---|---|
| `GET /api/v1/admin/simple-pages` | → `[{id, slug, visibility, title, live:{edition, publishedAt}\|null, drafts, updatedAt}]` |
| `POST /api/v1/admin/simple-pages` | `{slug, visibility, title:{…}}` → `{page, draftId}` |
| `GET /api/v1/admin/simple-pages/{id}` | → `{page, versions:[{id, status, edition, note, createdBy, createdVia, publishedBy, publishedAt, updatedAt}]}` |
| `PATCH /api/v1/admin/simple-pages/{id}` | `{slug?, visibility?}` |
| `DELETE /api/v1/admin/simple-pages/{id}` | → 204 |
| `POST /api/v1/admin/simple-pages/{id}/drafts` | `{fromEdition?}` → version |
| `POST /api/v1/admin/simple-pages/{id}/unpublish` | → 204 |
| `GET /api/v1/admin/simple-pages/versions/{vid}` | → `{…version, title, body, render:{<loc>:{html, outline, warnings}}}` |
| `PATCH /api/v1/admin/simple-pages/versions/{vid}` | `{title?, body?, note?, updatedAt}` → same as GET |
| `DELETE /api/v1/admin/simple-pages/versions/{vid}` | → 204 |
| `POST /api/v1/admin/simple-pages/versions/{vid}/publish` | → version |
| `POST /api/v1/admin/simple-pages/render` | `{markdown}` → `{html, outline, warnings}`. Rejects bodies over 102400 bytes. |
| `GET` and `PUT /api/v1/admin/simple-pages/settings` | `PagesSettings` |

**Public and cabinet routes:**
- `GET /api/v1/p/{slug}?v=&lang=` (no session needed; it reads the session when present). It returns `{slug, title, edition, publishedAt, current:{edition, publishedAt}|null, withdrawn, lang, fallback, html, outline}`.
  - Cache: `public, max-age=30` for public pages, otherwise `private, no-store`.
  - It is rate-limited like `/public/data`. Reuse that limiter key scheme with prefix `p:`.
  - A `v` that is not a positive integer gives 404.
- `GET /api/v1/simple-pages/visible` (`RequireUser`) → `[{slug, title, url}]`.

**SPA meta:** in `newSPA`, when the path matches `^/p/[a-z0-9-]+$` and a `SPAMeta` func is configured, replace `<title>…</title>` and add `og:title`/`og:description` (escaped with `html.EscapeString`) before `</head>`. The func is `func(ctx, slug) (title, desc string, ok bool)`. It is backed by `Read(ctx, slug, nil, defaultLocale, guest)` and returns ok only for public pages. The description is `pagemd.PlainText(body, 160)`. On error, serve the index unchanged.

- [ ] **Step 1: Write the failing tests.** Use the `e.do`/`e.get` helpers from `pages_test.go`:
  - `TestSimplePagesAdminCRUD`: create, then GET, PATCH the draft, publish, and list shows live edition 1.
  - `TestSimplePagesNonAdmin403`.
  - `TestDraftPatchConflict409`.
  - `TestRenderEndpoint`: returns the outline ids.
  - `TestPublicReadGuest`: public gives 200 with `Cache-Control: public, max-age=30`, residents gives 401 `needs_login`, admins gives 404.
  - `TestPublicReadBadV` (Review focus 2): `?v=abc`, `?v=0`, `?v=99`, and a `v` equal to an edition of a different page all give 404.
  - `TestPublicReadWithdrawn`: `withdrawn: true` with `v`, 404 without.
  - `TestVisibleForResident`.
  - `TestModuleOffRoutes404`.
  - `TestSPAMetaForPublicPage`: `GET /p/rules` HTML contains `<meta property="og:title" content="Правила чату">`, and a residents page gives the generic title.
  - `TestSPAMetaEscapes`: the title `"<b>&"` is escaped.
- [ ] **Step 2:** `go test ./internal/httpapi/ -run 'SimplePage|PublicRead|SPAMeta|Visible|Render'`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/httpapi/`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: admin, public and cabinet API`.

### Task 6: MCP tools

**Files:**
- Create: `internal/mcpserver/simple_page_tools.go`, `internal/mcpserver/simple_page_guide.md`
- Modify: `internal/mcpserver/server.go` (`Deps.SimplePages`, `t.addSimplePages(s)`, and one line in `instructions` about simple pages)
- Modify: `internal/mcpserver/server_test.go`
- Modify: `cmd/homelander/main.go` (pass the deps)
- Modify: `docs/mcp.md`

**Tools** (names, inputs and outputs as in spec §9):
- `simple_page_guide` is also the resource `homelander://guide/simple-page`.
- `simple_page_get` input: `{slug?, edition?, version_id?}`. It needs exactly one of `slug` or `version_id`.
- The draft tools return `{version_id, updated_at, admin_url: <PUBLIC_URL>/admin/modules/pages/<pageId>/versions/<vid>, outline, warnings}`.
- `ErrModuleOff` maps to the tool error text `module_off: the Pages module is turned off`.
- There are no publish, unpublish, delete or visibility tools. `simple_page_create` accepts `visibility`, with default `residents`.

The guide covers:
- the Markdown subset;
- numbering and anchors with examples, including the `## 3. Parking` prefix;
- full numbers shown to readers;
- languages and the required default locale;
- limits;
- "an admin publishes".

- [ ] **Step 1: Write the failing tests**, following `server_test.go`:
  - `TestSimplePageToolsListed`: the seven names are listed, and no tool name contains `publish`, `delete` or `visibility`.
  - `TestSimplePageCreateAndDraft`: `create` then `update_draft` returns `admin_url` and outline `["1"]`, and the audit has `via: mcp`.
  - `TestSimplePageUpdateConflict`.
  - `TestSimplePageModuleOff`.
  - `TestSimplePageGetByEdition`.
- [ ] **Step 2:** `go test ./internal/mcpserver/ -run SimplePage`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/mcpserver/`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: MCP tools and guide`.

### Task 7: Admin UI: list, new page, page tabs, settings

**Files:**
- Create: `web/src/api/simplePages.ts` (query keys `['admin','simplePages',…]` and `['cabinet','simplePages']`; hooks below)
- Create: `web/src/pages/admin/SimplePagesPage.tsx`, `SimplePageNewModal.tsx`, `SimplePagePage.tsx`, `SimplePagesSettings.tsx`, and their `*.test.tsx`
- Modify: `web/src/api/types.ts`, `web/src/App.tsx`, `web/src/pages/admin/AdminLayout.tsx` (show "Pages" when `useModuleEnabled('pages')`, next to Feed), `web/src/lib/reservedPages.ts` (`p`), `web/src/lib/audit.ts` (labels for `pages.*`), `web/src/locales/{en,uk}.json` (`admin.simplePages.*`, `modules.pages.*`)

**Hooks (produce):**
- `useSimplePages()`, `useSimplePage(id)`, `useCreateSimplePage()`, `useUpdateSimplePage(id)`, `useDeleteSimplePage(id)`
- `useCreateSimpleDraft(id)`, `useUnpublishSimplePage(id)`
- `useSimpleVersion(vid)`, `useSaveSimpleVersion(vid)`, `usePublishSimpleVersion(vid)`, `useDeleteSimpleVersion(vid)`
- `useRenderMarkdown()` (a mutation)
- `usePagesSettings()`, `useSavePagesSettings()`
- `useVisibleSimplePages()`, `useSimplePageRead(slug, v, lang)`

**Routes:**
- `/admin/modules/pages`: list.
- `/admin/modules/pages/settings`: settings.
- `/admin/modules/pages/:id`: tabs `live|drafts|history|settings` via `?tab=`, like `SiteSection`.
- `/admin/modules/pages/:id/versions/:vid`: the editor (Task 8).

**Layout:**
- Follow spec §8 and reuse `PageHeader`, `ConfirmButton`, `ModuleOff`, `VisibilityControl` and `ChatsTabs` patterns. The settings override table lists accepted chats and their topics from the existing chats API.
- The new-page modal suggests a slug from the title: transliterate the Ukrainian title to Latin, lowercase it, use `-` between words, and limit it to 63 chars. The user can edit it.

- [ ] **Step 1: Write the failing tests** with `renderApp` and `mockApi`:
  - `SimplePagesPage.test`: rows show the edition badge "Edition 3" and "+1 draft", and an empty state when there are no pages.
  - `SimplePageNewModal.test`: the slug is suggested from «Правила чату» as `pravyla-chatu`, and a `reserved_page_name` error shows under the slug field.
  - `SimplePagePage.test`: History has "Publish again" on archived editions and asks for confirmation. The slug field is read-only after the first publish. The Live tab shows "Not published" when there is no live edition.
  - `SimplePagesSettings.test`: saves `defaultRulesPageId` and one topic override.
  - `ModuleOff`: the list shows the module-off view.
  - The locale parity test passes.
- [ ] **Step 2:** `cd web && npx vitest run src/pages/admin/SimplePage`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `cd web && npm test && npm run typecheck && npm run lint`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: admin list, page and settings`.

### Task 8: Editor, public page `/p/:slug`, cabinet card

**Files:**
- Create: `web/src/pages/admin/SimplePageEditor.tsx` and its test
- Create: `web/src/pages/SimplePageRoute.tsx` and its test
- Create: `web/src/components/RenderedPage.tsx`: shows server HTML inside Mantine `Typography`, adds the `#` copy buttons and highlight-on-hash, and CSS for `.pm-ol`/`.pm-num`. Used by both the editor preview and the public page.
- Create: `web/src/pages/cabinet/SimplePagesCard.tsx`
- Modify: `web/src/App.tsx` (`<Route path="/p/:slug">` before `/:page`), `web/src/cabinet/homeCards.ts` (add `{ key: 'pages', Component: SimplePagesCard }` after `feed`), the locales

**Editor** (spec §8 sketch):
- Locale tabs: the default locale first, marked required.
- Title input, and a monospace `Textarea` with `autosize`.
- The preview comes from `useRenderMarkdown`, debounced by 500 ms.
- The outline chips show ids, with warnings in a yellow `Alert`.
- The note field.
- Save sends `updatedAt`. On 409 it shows "Changed elsewhere — reload" with a reload button.
- Publish uses `ConfirmButton` with the message "Publish edition N? Readers will see it at once.", where N is `max(edition) + 1`, or the version's own edition for an archived one.
- The "?" popover holds the cheat sheet.
- Below 48em, the source and the preview are tabs.
- Read-only mode for non-drafts, with "Copy to new draft".

**Public page** (spec §6 sketch):
- `SiteHeader` and the footer of the public page.
- Title and "Edition N · date".
- `Alert` banners: one for an old edition (with a link to the current one), one for a withdrawn page.
- A sticky "Contents" sidebar of headings from 62em up, and a collapsed `Accordion` above the body below that.
- `401 needs_login` redirects to `/login?next=/p/<slug>` (keep `?v` and the hash). `403` shows "Only for residents" and 404 shows `NotFoundPage`.
- The hash scroll uses `document.getElementById('r-' + decodeURIComponent(hash.slice(1)))` (Review focus 3).
- The language switch re-fetches with `lang` and keeps `?v` and the hash (Review focus 4).
- `fallback` shows a small dimmed note.

**Cabinet card:** lists `useVisibleSimplePages()`, with title links to `/p/<slug>`. It renders null when the list is empty.

- [ ] **Step 1: Write the failing tests:**
  - `SimplePageEditor.test`: typing debounces one render call; a 409 on save shows the reload alert; the publish confirm text names edition 1 for a first publish.
  - `SimplePageRoute.test`: renders title, edition and HTML; `?v=1` with `current.edition=2` shows the old-edition banner linking to `/p/rules`; `withdrawn` shows the withdrawn banner; 401 navigates to `/login?next=%2Fp%2Frules%3Fv%3D1`; the hash `#3.2` scrolls the element with id `r-3.2` (spy on `scrollIntoView`); switching to EN keeps `?v=1#3.2`.
  - `RenderedPage`: the copy button copies `<origin>/p/rules#3.2`.
  - `Cabinet.test`: the card is hidden when empty and lists the pages otherwise.
- [ ] **Step 2:** `cd web && npx vitest run src/pages/SimplePageRoute src/pages/admin/SimplePageEditor src/pages/cabinet`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `cd web && npm test && npm run typecheck && npm run lint`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: editor, public page and cabinet card`.

### Task 9: PR 1 verification and PR

- [ ] **Step 1:** `make test && make lint`. Expected: all pass.
- [ ] **Step 2:** Run the app (the `run` skill or the project's dev setup) and test it by hand:
  1. Create a page «Правила чату» (slug `rules`, public).
  2. Write `## 1. Загальне\n1. …\n2. …\n## 2. Шум\n1. …`.
  3. Publish it, then edit and publish edition 2.
  4. Open `/p/rules`, then `/p/rules?v=1#1.2` as a guest, and check the banner, the highlight and the full numbers.
  5. Unpublish and check that `?v=1` still opens with the withdrawn banner.
- [ ] **Step 3:** Screenshot at 1280 and 375 px: the public page (current edition, old edition, withdrawn), the admin list, the page tabs, the editor and the settings. Compare them with the Feed and Site pages for alignment.
- [ ] **Step 4:** Push the branch and open the PR "Simple pages module: Markdown pages with editions, public /p/<slug>, MCP". The body lists the spec, the screenshots, the 0012 migration note, and `p` as a new reserved name. If a published site already has `p.html`, the app route wins.

---

## PR 2: bot and "Send to chat"

### Task 10: Pinning in the outbox and the Telegram adapter

**Files:**
- Modify: `internal/domain/outbox.go` (`OutMessage.Pin bool`), `internal/domain/messenger.go` (new kind `SendSentWarning SendErrorKind = "sent_warning"`, which means "delivered, but a follow-up step failed")
- Modify: `internal/domain/outbox_worker.go` (on `SendSentWarning`: `State = OutboxSent`, `SentAt = now`, and `LastError` keeps the warning)
- Modify: `internal/storage/sqlite/outbox.go` (payload `Pin bool \`json:"pin,omitempty"\``)
- Modify: `internal/messenger/telegram/telegram.go` (`API` gains `PinChatMessage(chatID, messageID int64, opts *gotgbot.PinChatMessageOpts) (bool, error)`), `internal/messenger/telegram/send.go`
- Tests: `internal/domain/outbox_worker_test.go`, `internal/storage/sqlite/outbox_test.go`, `internal/messenger/telegram/telegram_test.go` (the fake API)

Approach: after a successful `SendMessage` or `SendPhoto` with `m.Pin`, call `PinChatMessage(chatID, msg.MessageId, {DisableNotification: true})`. On error, return `&SendError{Kind: SendSentWarning, Err: fmt.Errorf("pin: %w", err)}`. No other kind is changed.

- [ ] **Step 1: Write the failing tests:**
  - `TestSendPins`: the fake records a pin of the sent message id with `DisableNotification`.
  - `TestSendPinFailsIsWarning`.
  - `TestWorkerSentWarning`: the row is `sent`, has `SentAt`, and `LastError` contains `pin:`.
  - `TestPayloadPinRoundTrip`.
- [ ] **Step 2:** `go test ./internal/... -run 'Pin|SentWarning'`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Outbox: optional pin after send`.

### Task 11: "Send to chat": service, API and modal

**Files:**
- Modify: `internal/domain/simple_page_service.go`:
  - `func (s *SimplePageService) Send(ctx, pageID int64, labelIDs []int64, text string, pin bool, a Actor) ([]int64, error)`;
  - `func (s *SimplePageService) Sends(ctx, pageID int64) ([]PageSend, error)`.
- Modify: `internal/httpapi/simple_pages.go`:
  - `POST /api/v1/admin/simple-pages/{id}/send` with body `{labelIds, text, pin}`, returning `{destinations}`;
  - `GET /api/v1/admin/simple-pages/{id}/sends`.
- Create: `web/src/pages/admin/SimplePageSendModal.tsx` and its test. Reuse the feed editor's label multi-select and its delivery-status block.
- Tests: `simple_page_service_test.go`, `simple_pages_test.go`

Rules:
- The page must have a live edition. Otherwise return `ErrConflict`.
- `text` is trimmed and must be 1–1000 runes.
- Labels are validated as `FeedService.checkLabels` does. Move that function to a shared helper `checkLabelIDs(ctx, r Repos, field string, ids []int64)` and have feed call it.
- The origin is `"pages:<pageID>:<unixnano>"`. `Sends` groups `ListByOrigin`-style rows by origin prefix `pages:<pageID>:`. Add `OutboxRepo.ListByOriginPrefix(ctx, prefix string)` if `ListByOrigin` cannot serve this.
- The message is `OutMessage{Text: text, Pin: pin}`. When `PageURL` is https, it gets the button `{I18n.T(default, "pages.openRules"), PageURL(slug, nil, "")}`. Otherwise `"\n" + url` is appended to the text.
- It goes through `Notifier.SendToLabels`, which already deduplicates destinations, with audit `pages.sent {labels, pin, destinations}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestSendDedupes`: two labels that reach the same topic give one outbox row.
  - `TestSendNeedsLive`.
  - `TestSendHTTPPublicURLPutsLinkInText`.
  - `TestSendAudit`.
  - The API's 200 and 409 cases.
  - The modal test: prefilled text «Правила чату: <title>», pin on by default, and per-destination status showing the pin warning.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/... && cd web && npm test`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Simple pages: send a page link to chats, optionally pinned`.

### Task 12: `/rules` in groups and private chat, and the command menus

**Files:**
- Modify: `internal/messenger/telegram/telegram.go`:
  - add the field `rules RulesProvider` and the setter `func (b *Bot) SetRules(r RulesProvider)`;
  - in `handlePrivate`, add the `case b.isCommand(m.Text, "rules")`;
  - make `SetCommands` add `rules` to the private menu and set the group menu (`BotCommandScopeAllGroupChats`) when `rules.HasDefault(ctx)`.
- Modify: `internal/messenger/telegram/chats.go`: in `handleGroup`, after the accepted check and **before** `b.sink.OnGroupMessage`, add `if b.isCommand(m.Text, "rules") { b.handleRules(ctx, m); return }`. The penalties work may also change `handleGroup`: rebase carefully and keep both.
- Create: `internal/messenger/telegram/rules.go`, `internal/messenger/telegram/rules_test.go`
- Modify: `internal/domain/simple_page_read.go`. Add `RulesLink(ctx, messenger, chatExternalID, threadExternalID string) (RulesLink, bool, error)` and `HasDefault(ctx) (bool, error)`. `RulesLink` maps external ids to internal chat and topic ids through `R.Chats.GetByExternal` and `R.Topics.GetByExternal`. An unknown topic means `nil`, which is the General or chat level. It then calls `RulesFor` and returns false for pages that are not public or residents, or when the module is off.
- Modify: `internal/domain/simple_page_service.go`. `SaveSettings`, publish, unpublish and delete, and `ModuleService.SetEnabled` for `pages`, call an optional `OnRulesChanged func()` hook. `main.go` sets it to a goroutine that runs `bot.SetCommands`.
- Modify: the Go i18n bundle (`pages.rules.message` = «Правила чату: {{.Title}}» / "Chat rules: {{.Title}}", `pages.openRules`, `bot.commands.rules`)
- Modify: `cmd/homelander/main.go` (`bot.SetRules(pagesSvc)`)

**Interface:**
```go
type RulesProvider interface {
    RulesLink(ctx context.Context, messenger, chatID, threadID string) (domain.RulesLink, bool, error)
    HasDefault(ctx context.Context) (bool, error)
}
// domain
type RulesLink struct { Title, URL string } // title in the community default locale (fallback order)
```

`handleRules`:
- It replies with `SendMessage(chat, T(default, "pages.rules.message"), {MessageThreadId: thread, ReplyMarkup: URL button "pages.openRules"})` when the URL is https. Otherwise the text gets the URL appended.
- It does not reply when there is no link or the provider is nil.
- Rate limit: an in-memory `map[string]time.Time` keyed by `chatID+":"+threadID`, behind a mutex. A key answered less than 60 s ago is ignored. Use the bot's clock (add `now func() time.Time` to `Bot`, defaulting to `time.Now`, so tests can move it).
- In private chat it uses `RulesLink(ctx, Type, "", "")`, which resolves to the default page. With no link, the usual help is shown.

- [ ] **Step 1: Write the failing tests** (fake API and fake provider):
  - `TestRulesInAcceptedGroup`: the reply goes to the same thread with the button.
  - `TestRulesAtBotUsername`.
  - `TestRulesNotAcceptedIgnored`.
  - `TestRulesNoLinkSilent`.
  - `TestRulesRateLimited`: the second call within 59 s gets no reply, and a call at 61 s gets one.
  - `TestRulesNotPassedToSink`.
  - `TestRulesPrivateDefault`.
  - `TestRulesHTTPURLInText`.
  - `TestSetCommandsGroupMenuWhenDefault`.
  - Domain `TestRulesLinkGeneralTopic` (Review focus 5): a message without a thread in a forum chat with a chat-level override returns that override's page.
- [ ] **Step 2:** `go test ./internal/messenger/telegram/ ./internal/domain/ -run Rules`. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `Bot: /rules in groups and private chat`.

### Task 13: PR 2 verification and PR

- [ ] **Step 1:** `make test && make lint`. Expected: all pass.
- [ ] **Step 2:** Manual check with a test bot in a test group, a forum with a topic, and a label:
  - `/rules` in General and in the topic, with the override taking effect;
  - a second `/rules` within a minute gets no answer;
  - "Send to chat" with pin, where the message is pinned without a notification;
  - the bot without the pin right, where the status shows a warning and the message counts as sent.
- [ ] **Step 3:** Screenshot the Send modal and the delivery status at 1280 and 375 px.
- [ ] **Step 4:** Push and open the PR "Bot: /rules and 'Send to chat' for simple pages", based on PR 1's branch, or on main after PR 1 merges.
