# Simple pages module and house chat rules: design

- **Date:** 2026-11-29
- **Status:** Direction agreed with the owner in a brainstorm on 2026-11-29, including the two
  follow-up questions from the builder check. This document waits for the owner's approval
- **Owner:** Igor Artasevych
- **Builds on:** [resident cabinet, data visibility, base modules and feed](2026-11-28-resident-cabinet-and-feed-design.md),
  [site data, pages and MCP](2026-11-27-site-data-pages-and-mcp-design.md),
  [M2 chats, labels and bot registration](2026-11-27-m2-chats-labels-and-bot-registration-design.md)
- **Related:** the penalties/moderation module, which is being designed in parallel. It cites rules through
  the reference described in §7.

## 1. Intent

The house's Telegram chats need **rules**. An admin pins a message in the group, and that message
links to a rules page that anyone can open, including people who are not signed in.

The owner widened this in the brainstorm. Rules are the first use of a general **"Simple pages"
module**: plain pages in our standard design, such as "Chat rules", "Useful contacts" or "How to
apply". An admin manages them in the admin panel, and an AI agent can also manage them through MCP.
They are written in **Markdown**, which we render to HTML. They can be in several languages, and
each page has its own drafts, editions, history and rollback.

How this differs from the AI-built site: the site has free-form design, is written only by an agent,
and is published as one bundle of files. Simple pages are text in our own design. Each page is
published on its own, and they work without any AI agent. This follows the agreed rule that the
system must be configurable without an agent.

## 2. Goals, non-goals, anti-goals

### Goals

1. **A built-in module `pages`.** It can be turned on and off, and it has its own admin section.
2. **Many pages.** Each page has an address `/p/<slug>` and a visibility of everyone, residents or
   admins. The visibility levels are the same as in the data space.
3. **Versioned content.** Drafts lead to a published **edition**, and older editions are archived.
   Any archived edition can be published again, which is the rollback. One edition holds every
   language.
4. **Two equal ways to write.** An admin writes manually in the admin panel, and an agent writes
   through MCP. Both create and edit drafts. **Only an admin publishes.**
5. **Markdown to safe HTML** in our design, with **stable anchors** for numbered items and headings.
   A link can point at "item 3.2", and other modules can cite it.
6. **Citable editions for the penalties module (option B).** A citation stores page, edition and
   anchor. It opens exactly that edition, with a banner that points to the current one.
7. **The bot helps:**
   - `/rules` in a group replies with a link to that chat's rules page.
   - "Send to chat" in the admin panel posts a link to chosen labels and pins it when the bot is
     allowed to.

### Non-goals (now)

- A greeting for new members with the rules link. It may come later as a module setting.
- Images, embedded HTML, scripts or custom styling in pages.
- Showing simple pages inside the AI site's frame. The site can link to them (§8).
- Collaborative live editing, comments on drafts, or approval workflows beyond "an admin
  publishes".
- Machine translation between languages.
- Editing or deleting Telegram messages that were already sent when a page changes. The link
  always opens the current edition.
- The penalties module itself.

### Anti-goals

- **A second website builder.** No layouts, themes or widgets. Text only.
- **Unsafe content.** Raw HTML or scripts must never reach a reader, whoever wrote the Markdown.
- **Broken citations.** A citation that silently points at different text after an edit is a failure,
  even if everything else works.
- **Dead links.** A pinned Telegram link must not break because a page was renamed. Slugs are frozen
  after the first publication.

## 3. Approaches considered

| | Approach | Trade-off | Verdict |
|---|---|---|---|
| **A** | New module `pages` with its own tables, Go-side Markdown rendering and its own MCP tools | The most new code. It keeps concerns separate and gives the penalties module one Go source of truth for anchors. | **Chosen by the owner** |
| B | Extend the site's `page_versions` with a "simple page" kind | A site version is a bundle of files, and only one version is published for the whole site. That model would have to break, and two different things would be mixed together. | Rejected |
| C | Store pages as `localized_text` items in the data space | The data space has no drafts, versions or rollback. Adding them would rework the data space for one feature. | Rejected |

## 4. Model

### Tables (migration `0012_simple_pages.sql`)

The number must not collide with the penalties module's migration. Whichever branch merges second
renumbers its migration.

```sql
CREATE TABLE simple_pages (
    id           INTEGER PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,      -- ^[a-z0-9][a-z0-9-]{0,62}$, frozen after first publish
    visibility   TEXT NOT NULL CHECK (visibility IN ('public', 'residents', 'admins')),
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT                       -- soft delete; the slug stays taken
) STRICT;

CREATE TABLE simple_page_versions (
    id           INTEGER PRIMARY KEY,
    page_id      INTEGER NOT NULL REFERENCES simple_pages(id),
    status       TEXT NOT NULL CHECK (status IN ('draft', 'published', 'archived')),
    edition      INTEGER,                   -- 1, 2, 3… per page, given on first publish, kept on republish
    title        TEXT NOT NULL,             -- JSON LocalizedText {"uk": "...", "en": "..."}
    body         TEXT NOT NULL,             -- JSON LocalizedText of Markdown sources
    note         TEXT NOT NULL DEFAULT '',  -- what changed, ≤ 200 chars
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_via  TEXT NOT NULL DEFAULT '',  -- the agent's client name when written through MCP
    updated_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    published_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    published_at TEXT,                      -- first publication; the date readers see
    publish_locale TEXT,                    -- the default locale at first publication (fallback)
    UNIQUE (page_id, edition)
) STRICT;
CREATE UNIQUE INDEX simple_page_versions_one_published
    ON simple_page_versions(page_id) WHERE status = 'published';
```

- **Page-level fields** are slug and visibility. Neither is versioned, and changes to them are
  audited. **Version-level fields** are title, body and note.
- **Editions.** A draft has no edition. The first time a version is published it gets the next
  number for its page, and that number never changes. Publishing an archived version again (a
  rollback) keeps its old number and date, so "edition 2 of 12.03" always means the same text.
- A non-draft version is immutable. To change it, an admin uses "Copy to new draft".
- Several drafts may exist at once, as on the site. Saving a draft sends its `updated_at`. If the
  stored value differs, the save fails with `conflict` and the UI asks the admin to reload. This
  avoids lost edits between two admins, or between an admin and an agent.
- **Languages.** The locales are those the app has (`uk`, `en`). The **community's default
  locale** must have a non-empty title and body before a version can be published. Other locales
  are optional. A reader whose language has no text sees the default language with a small note,
  "No translation, shown in Ukrainian".
- **Locale fallback (builder's call).** The community's default locale can change after an edition
  was published. Each version therefore stores `publish_locale`: the default locale at the moment
  it was first published. Everything that needs one text picks in this order: the requested
  locale, then the current default, then `publish_locale`, then any non-empty locale. Readers,
  `ResolvedRef.Title`, `pages.list`, og meta and the bot's message text all use that order.
  Changing the default locale is not blocked.
- **Limits.** A title is at most 120 characters per locale. A body is at most 100 KB per locale.

### Lifecycle

```
create page (slug, visibility) ──► draft(s) ──publish──► published (edition N)
                                      ▲                     │ publish another version
            copy to new draft ────────┘                     ▼
                                                       archived ──publish again──► published (keeps N)
unpublish: published → archived (no live edition: /p/<slug> is 404, old editions stay readable via ?v=N)
delete page: soft delete; allowed any time; gone from lists, bot and /p/<slug>; ?v=N editions stay readable
```

- **Slug:** it can be changed until the page is first published, and is frozen after that. It
  must not be a reserved name. Add `p` to `ReservedPageNames` and `web/src/lib/reservedPages.ts`.
- **Visibility change on a page that has a published edition** takes effect immediately, so only
  an admin may do it, in the panel. The agent may set visibility only when it creates a page (§9).

## 5. Markdown and anchors

### Rendering (Go, `github.com/yuin/goldmark`, a new dependency)

- Use CommonMark plus GFM tables, strikethrough, autolinks and task lists. **Raw HTML is off**:
  this is goldmark's default, and `WithUnsafe` is never used. Images are not rendered: an image
  becomes a link with the image's alt text.
- **Links** may only be `http`, `https`, `mailto` and `tel`, site-relative paths (`/…`) and
  `#anchor`. Anything else renders as plain text. External links get
  `target="_blank" rel="noopener noreferrer"`.
- The server renders **once per version and locale**, when the version is saved, and caches the
  result in memory or computes it again on demand (builder's call). The API returns both `html`
  and `outline`. The web app inserts the HTML into a Mantine `TypographyStylesProvider`. The HTML
  is ours and already safe, but the web app still never renders Markdown itself.

### Anchors

Anchors are computed in Go by one function, `domain.PageOutline(markdown) ([]Anchor, []Warning)`.
The HTML ids come from the same pass.

1. **Ordered list items** get their full number path, including a list's `start`, and **the reader
   sees that full number** (owner's decision). The renderer prints the label itself ("3.1", "3.2")
   instead of relying on `<ol>` numbering, so the page, the link and a penalty always show the same
   number. A nested
   ordered list adds a dot: item 2 of a list inside item 3 is `3.2`. Unordered lists add no
   numbers, and their ordered children continue the parent's path.
2. **Headings that start with a number**, such as `## 3. Parking` or `### 3.2 Guests`, get that
   number (`3`, `3.2`). That number becomes the **prefix for ordered lists below the heading**,
   until the next heading of the same or a higher level. So the first item of a list under
   `## 3. Parking` is `3.1`.
3. **Other headings** get a slug of their text: lowercase, Unicode letters and digits kept, spaces
   become `-`. Ukrainian text keeps Cyrillic, for example `#паркування`. Goldmark's
   `{#custom-id}` attribute syntax overrides the slug.
4. HTML ids are the anchor with an `r-` prefix (`id="r-3.2"`), because ids that start with a digit
   are awkward in CSS. URLs use the bare anchor (`#3.2`). The page script maps one to the other.
5. **Duplicates.** The first occurrence keeps the anchor and later ones get none. The outline
   returns a **warning** such as "item 1 appears twice; links go to the first one". The editor
   preview and the MCP draft tools show warnings. Warnings never block publishing.

An `Anchor` is `{ id, kind: "item" | "heading", level, text }`, where `text` is the first 140
characters of the item or heading as plain text. The penalties picker shows `text`.

## 6. Reading pages

### Public route `/p/:slug`, with an edition selected by `?v=<edition>`

```
┌───────────────────────────────────────────────────────┐
│ [Community name]                 [UK|EN]  [Sign in]   │  SiteHeader (as on the public page)
├───────────────────────────────────────────────────────┤
│  Chat rules                                           │
│  Edition 3 · 12.03.2027                               │
│ ┌───────────────────────────────────────────────────┐ │  only for ?v=<old>:
│ │ ⚠ This is an old edition (2 of 01.02). Current →  │ │  yellow Alert
│ └───────────────────────────────────────────────────┘ │
│                                         ┌───────────┐ │
│  ## 1. General                          │ Contents  │ │  desktop: sticky side
│  1.1 Be polite …                    #   │ 1. General│ │  outline of headings;
│  1.2 No ads …                           │ 2. Noise  │ │  mobile: collapsed
│  ## 2. Noise                            │ 3. Parking│ │  "Contents" above body
│  …                                      └───────────┘ │
│                                                       │
│  Powered by Homelander                                │  existing footer
└───────────────────────────────────────────────────────┘
```

- **Visibility:**
  - `public`: anyone can read the page.
  - `residents`: active residents and admins. A guest is sent to `/login?next=/p/<slug>`. A
    signed-in user who is not a resident sees "Only for residents".
  - `admins`: admins only, and everyone else gets 404.
  - Old editions have the **same visibility as the page**. Drafts are never served on this route.
- **Linking to an item:** hovering over (or tapping) a numbered item or heading shows a `#`
  button that copies the link. Opening a link with `#3.2` scrolls to that item and briefly
  highlights it.
- **Withdrawn pages keep their citations (owner's decision).** When a page has no live edition or
  is soft-deleted, `/p/<slug>` without `?v` returns "Page not found" (404). But `/p/<slug>?v=<edition>`
  still serves any archived edition, to the page's last visibility, with a banner "This page has
  been withdrawn" in place of the "current edition" link. Such pages are left out of lists, the
  cabinet card, `pages.list` and the bot. Only a turned-off module makes every edition 404.
- **Link previews.** Telegram shows a preview of a pinned link. For `public` pages the server puts
  `<title>` and `og:title`/`og:description` into the SPA's `index.html` for `/p/<slug>`. The
  description is the first 160 characters of the body as plain text, in the default locale.
  Non-public pages get the generic title.
- **API:**
  - `GET /api/v1/p/{slug}?v=<edition>&lang=<locale>` returns
    `{ slug, title, edition, publishedAt, current: {edition, publishedAt}, lang, fallback, html, outline }`.
  - It sends `Cache-Control: public, max-age=30` for public pages and `private, no-store` for the
    others.
  - Public requests are rate-limited, like `/public/data`.

### The cabinet

The cabinet home gets a **"Pages" card**. It lists the published pages the current user may read
(title plus link) and is hidden when there are none. This lets residents find pages that only
residents can read.

## 7. Citing rules (for the penalties module)

The domain service exposes:

```go
// PageRef is a citation of a published or archived edition, optionally one item.
type PageRef struct {
    PageID  int64
    Edition int
    Anchor  string // "" = the whole page
}

// Resolve returns what a citation points at, for showing it and for checking it at write time.
func (s *SimplePageService) Resolve(ctx context.Context, ref PageRef) (ResolvedRef, error)

type ResolvedRef struct {
    Slug, Title         string // title in the default locale
    Edition             int
    PublishedAt         time.Time
    AnchorText          string // the item's text (Anchor.text); "" for a whole-page ref
    URL                 string // absolute: <PUBLIC_URL>/p/<slug>?v=<edition>#<anchor>
    IsCurrent           bool   // the edition is the page's live one
    CurrentEdition      int    // 0 when the page has no live edition
    Visibility          Visibility
    PageGone            bool   // soft-deleted or unpublished; the URL still opens the edition, with a "withdrawn" banner
}

// RulesFor returns the rules page for a chat or topic: topic override → chat override → default.
func (s *SimplePageService) RulesFor(ctx context.Context, chatID int64, topicID *int64) (SimplePage, bool, error)
```

- `Resolve` returns `ErrNotFound` when the edition does not exist, and `invalid` when the anchor is
  not in that edition's outline. The penalties module validates citations with it when a penalty is
  written. It stores `(page_id, edition, anchor)`, never the item text alone.
- A citation of an archived edition stays valid forever, because editions are immutable.
- The penalties module can let an admin pick an item from `outline` of the chat's current rules
  (`RulesFor` plus the live edition).

## 8. Module, admin panel and data space

### Module registration

- The code is `pages`. The name is "Pages" in English and «Сторінки» in Ukrainian. It is **on by
  default**: nothing shows until an admin publishes a page, so this has no side effect on existing
  deployments, the same as the feed.
- The key prefix `pages.` is reserved, under the existing reserved-prefix rule.
- `Ensure` creates the owned table item **`pages.list`** with visibility `public` and the columns
  `slug`, `title` (default locale), `url` (absolute) and `edition`. Its rows are the published
  pages whose visibility is `public`. The item is rewritten on publish, unpublish, delete, and
  visibility or slug change. It lets the AI site link to the rules. Pages that only residents can
  read are not listed there.
- **Module off:**
  - `/p/*` and its API return 404, and the cabinet card is hidden.
  - `/rules` is ignored.
  - The MCP `simple_page_*` tools fail with `module_off`.
  - The admin section shows `ModuleOff`, as the feed does.
  - Nothing is deleted.

### Admin navigation and pages

- The admin sidebar shows `Pages` (`/admin/modules/pages`) while the module is on, next to `Feed`.
- **List** (`/admin/modules/pages`):
  - `PageHeader` with the actions "New page" and a settings icon.
  - A table with these columns:
    - title;
    - address `/p/slug` (copy button);
    - visibility badge;
    - state: "Edition 3, 12.03", "Draft only" or "Not published", plus "+1 draft" when a draft is
      open;
    - updated.
- **New page** is a modal with slug (suggested from the title), title in the default locale, and
  visibility (segmented control: Everyone / Residents / Admins). Creating the page also creates
  its first empty draft and opens the editor.
- **Page** (`/admin/modules/pages/:id`) has tabs, like the Site page:
  - **Live:** the current edition in a card, with "Open", "Copy link", "Send to chat" (§10) and
    "Unpublish".
  - **Drafts:** the list of drafts, with author and "via <agent>" when written through MCP.
  - **History:** the editions, with date, who published, note, and the actions "View", "Publish
    again" (rollback, with confirmation) and "Copy to new draft".
  - **Settings:** slug (read-only after first publish), visibility (with the same help text as the
    data space), and "Delete page" (with confirmation).
- **Editor** (`/admin/modules/pages/:id/versions/:vid`):

```
┌─────────────────────────────────────────────────────────────────────┐
│ ← Chat rules · Draft #14 (via Claude)      [Delete] [Save] [Publish]│
├─────────────────────────────────────────────────────────────────────┤
│ [ Українська | English ]                  Note: [what changed…    ] │
│ Title: [Правила чату                     ]                          │
│ ┌───────────────────────────┐ ┌───────────────────────────────────┐ │
│ │ ## 1. Загальне            │ │ 1. Загальне                       │ │
│ │ 1. Будьте ввічливі        │ │  1.1 Будьте ввічливі              │ │
│ │ 2. Без реклами            │ │  1.2 Без реклами                  │ │
│ │ …  (Markdown textarea,    │ │ … (rendered by the server,        │ │
│ │     monospace)            │ │    debounced ~500 ms)             │ │
│ └───────────────────────────┘ └───────────────────────────────────┘ │
│ Items: 1 · 1.1 · 1.2 · 2 · 2.1 …   ⚠ item 1 appears twice           │
└─────────────────────────────────────────────────────────────────────┘
```

  - On a phone the source and the preview are tabs ("Text | Preview"), not side by side.
  - The preview calls `POST /api/v1/admin/pages-module/render` with `{markdown}` and gets back
    `{html, outline, warnings}`. It uses the same renderer, so what the admin sees is what readers
    get.
  - Publish confirms with "Publish edition N? Readers will see it at once."
  - A short Markdown cheat sheet, with numbering examples, sits behind a "?" icon.
- **Settings** (`/admin/modules/pages/settings`, or a drawer from the list): the
  **default rules page** (select from pages), plus **per-chat overrides**. The overrides are a
  table of accepted chats and their topics. For each, the admin chooses "Default" or a page.

These settings are stored in the module's `settings` JSON:

```json
{ "defaultRulesPageId": 3,
  "rulesOverrides": [ { "chatId": 5, "topicId": null, "pageId": 7 } ] }
```

  Overrides that point at a deleted chat, topic or page are ignored when read and dropped when
  saved.

## 9. MCP tools

New tools, named like the site's tools but with their own prefix. They follow the patterns in
`internal/mcpserver/page_tools.go`. There is **no tool to publish, unpublish, roll back, delete or
change a published page's visibility**: those are an admin's call.

| Tool | Does |
|---|---|
| `simple_page_guide` | Markdown rules, numbering and anchors, languages, limits, and "an admin publishes". Also exposed as a resource. |
| `simple_page_list` | All pages: slug, visibility, live edition, open drafts. |
| `simple_page_get` | `{slug, edition?}` or `{version_id}`: title and body for every locale, plus outline and warnings. |
| `simple_page_list_versions` | The versions of a page, newest first, with status, edition, note and created_via. |
| `simple_page_create` | `{slug, visibility, title}`: a new page with an empty draft. It is not served until an admin publishes. Visibility defaults to `residents`. |
| `simple_page_create_draft` | `{slug, from_edition?, note, title?, body?}`: a new draft, copied from an edition (by default the live one), with the given locales replaced. |
| `simple_page_update_draft` | `{version_id, updated_at, title?, body?, note?}`: replaces the given locales and fails with `conflict` if the draft changed since. |

The draft tools return
`{version_id, admin_url, outline, warnings}`. `admin_url` is the editor, and the agent hands it to
the admin, as the site tools do. Writes record `created_via` and are audited with the MCP actor.

## 10. The bot

### `/rules` in groups

- It works in `group` and `supergroup` chats that are **accepted**. It accepts `/rules` and
  `/rules@<bot>`. Other chats are ignored silently.
- The bot looks up the page with `RulesFor(chat, topic)`. It replies in the same topic
  (`message_thread_id`) with one message: the text "Chat rules: <title>" and a URL button "Open
  rules" pointing to `<PUBLIC_URL>/p/<slug>`. When `PUBLIC_URL` is not https, the URL goes into the
  text instead, the same rule as the feed's buttons. The text uses the community's **default
  locale**, because a group has many readers.
- The bot **does not reply** when:
  - the module is off;
  - no page is chosen;
  - the chosen page has no live edition;
  - the page is only for admins.
- **Rate limit:** at most one answer per chat and topic every 60 seconds. Calls inside the window
  are ignored. The limit is kept in memory.
- In private chat, `/rules` answers with the default rules page under the same conditions.
  Otherwise it shows the usual help.
- **Command menu:** when the module is on and a default rules page is set, `SetMyCommands` with
  `BotCommandScopeAllGroupChats` registers `rules`. The private-chat menu gets `rules` too. This
  is refreshed at startup and when the module or its settings change.
- Telegram delivers commands to bots even with privacy mode on, so no bot setup changes are
  needed.

### "Send to chat" (admin)

- The action sits on a page's Live tab. A modal offers:
  - **labels** to send to, with the same multi-select and "only labels that reach an accepted
    chat" rule as the feed;
  - the message text, prefilled with "Chat rules: <title>" and editable, plain text up to 1000
    characters;
  - a checkbox **"Pin in the chat"**, on by default.
- Sending resolves the destinations of all chosen labels together, removing duplicates, as the
  feed does. It enqueues one outbox message per destination with origin
  `pages:<page_id>:<send_id>` and the URL button "Open rules".
- `OutMessage` gains `Pin bool`. After a successful send, the Telegram adapter calls
  `pinChatMessage` with `disable_notification: true`. A failed pin does not fail the delivery: the
  row is marked sent, and the error (for example "the bot has no right to pin") is stored and shown
  as a warning. The status block shows per-destination status, as the feed's does.
- The modal lists earlier sends with their per-destination status, from the outbox rows of the
  page's origins. The outbox's retention rule applies.

## 11. Audit

The actions are:

- `pages.page_created`
- `pages.page_updated` (slug or visibility, `{from, to}`)
- `pages.page_deleted`
- `pages.draft_created`
- `pages.draft_updated`
- `pages.draft_deleted`
- `pages.published` (`{edition, version_id, rollback: bool}`)
- `pages.unpublished`
- `pages.sent` (`{labels, pin, destinations}`)
- `module.settings_saved` (existing)

The actor is the admin, or the admin through MCP (with the client name), as today. Module service
accounts do not exist yet. When they do, actions taken by the module itself, such as rewriting
`pages.list`, move to them. Until then they use the system actor, as the feed does.

## 12. Shape of the work: two PRs

| Part | What | Depends on |
|---|---|---|
| 1 | Module, tables, renderer and outline, admin pages, public `/p/:slug`, cabinet card, `pages.list`, MCP tools, `p` reserved, link-preview meta | — |
| 2 | Bot `/rules`, command menus, the "Send to chat" modal, `OutMessage.Pin` and pinning in the adapter | 1 |

## 13. Testing and verification

Follow the project's patterns:

- domain tests with the test env;
- httpapi tests;
- MCP server tests;
- web tests with `mockApi` and `renderApp`;
- en/uk locale parity;
- the Telegram adapter tested against the fake API.

The key cases:

- **Outline:**
  - nested numbering;
  - `start` attributes;
  - numbered-heading prefixes;
  - unordered lists in between;
  - duplicates produce warnings;
  - Cyrillic slugs;
  - `{#id}` overrides.
- **Renderer safety:**
  - raw HTML is escaped;
  - `javascript:` links become text;
  - images become links.
- **Lifecycle:**
  - edition numbers are assigned on first publish and kept on republish;
  - only one version is published per page;
  - a non-draft version cannot be edited;
  - the slug is frozen after first publish;
  - a stale draft save is a conflict;
  - the default locale is required to publish.
- **Visibility:** a guest, a resident, a non-resident and an admin each read public, residents and
  admins pages and their old editions. Drafts are never served publicly.
- **Withdrawn pages:** after unpublish or delete, `/p/<slug>` is 404 but `?v=N` serves the edition with
  the "withdrawn" banner; module off makes both 404.
- **Numbers:** rendered HTML shows full labels (`3.1`) matching the anchors.
- **Module off:** routes return 404, MCP returns `module_off`, and the bot stays silent.
- **`Resolve`:** a valid citation, an unknown anchor, an archived edition, and an unpublished or
  deleted page (`PageGone`, URL still opens).
- **`/rules`:**
  - topic override, then chat override, then default;
  - not-accepted chats are ignored;
  - the rate limit;
  - silent cases.
- **Send to chat:** destinations are deduplicated, a pin follows the send, and a failed pin still
  counts as sent with a warning.
- **UI:** each new page (public page, admin list, page tabs, editor, settings) is checked in the
  running app and screenshotted at **1280 px and 375 px** before its PR is ready.

## 14. Decisions

### Made by the owner in the brainstorm

- Archived editions stay readable by their `?v=` link after the page is unpublished or deleted.
- Readers see full item numbers ("3.1"), the same as links and penalties.

- Chat rules are part of a general "Simple pages" module, not a rules-only feature.
- Pages are Markdown rendered to HTML, multilingual, managed in the admin panel and through MCP,
  and both ways are equal.
- Option B for citations: a penalty refers to page, edition and item, and old editions stay
  readable.
- Approach A: its own module, tables and renderer.
- The bot does `/rules` and "Send to chat". Different chats can use different rules pages.

### Made by the builder (the owner may revisit)

- Address `/p/<slug>`; slugs frozen after first publish; deleting a page is a soft delete.
- One edition holds all languages, and the default locale is required. Missing translations fall
  back to the default with a note.
- Old editions have the same visibility as the page.
- Anchors: displayed list numbers, dot-nesting, numbered headings as prefixes, slugs for other
  headings, and `r-` HTML id prefix. Duplicates are warnings, not errors.
- Markdown is rendered server-side with goldmark. There is no raw HTML and no images.
- Through MCP an agent can create pages (default visibility `residents`) and drafts, but cannot
  publish or change a published page's visibility.
- The module is on by default. `pages.list` lists public pages only.
- A "Pages" card on the cabinet home.
- `/rules` answers in the default locale, is limited to once per minute per chat or topic, and
  stays silent when there is nothing to show.
- "Send to chat" pins by default. A failed pin is a warning, not a failed delivery.
- A greeting for new members is left for later.
