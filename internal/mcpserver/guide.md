# How to build the Homelander site

Homelander shows every page of the site in a sandboxed frame: the home page at `/`, other pages at
their own addresses (`/contacts`, `/rules`, …). By default it is **our header + your page below it**;
the site may instead take **the whole window** without our header (the full layout, section 11), and
then every page carries the account widget `<homelander-account>` in its place. You write the site
as a set of files (a *version*); an admin previews the draft and publishes the whole site at once in
the admin panel. You cannot publish: after `page_create_draft` or `page_update_draft`, give the admin the
`admin_url` you got back and ask them to look.

## 1. Files

- `index.html` is required; it is the home page `/`. Every other `*.html` in the root is a page too
  (see "Several pages").
- Paths are relative, like `index.html`, `style.css`, `js/app.js`, `img/logo.png`: letters, digits,
  `.`, `_` and `-`, folders separated by `/`; extensions in lower case. The top folder `preview/`
  is reserved.
- Allowed types: `.html`, `.css`, `.js`, `.json`, `.svg`, `.png` (APNG too), `.jpg`/`.jpeg`, `.webp`,
  `.gif`, `.woff2`.
- Limits: 5 MiB per file, 20 MiB and 200 files per version.
- Send text files as `text`, binary files as `base64` (standard base64) — exactly one per file.
- Refer to your files with relative URLs (`style.css`, `img/logo.png`). The published page is served
  from `/site/`, a draft from `/site/preview/<token>/`, so absolute paths like `/style.css` break.

## 2. The sandbox

Your page is served with this Content-Security-Policy (it replaces any `<meta>` policy you add):

```
sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation;
default-src 'self' data: blob:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline';
img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'self'
```

What that means:

- The page has an opaque origin: **no cookies, no localStorage of the site, no session**. It cannot
  call the admin API or the visitor's own API. Our header above the frame (or, in the full layout,
  the account widget in your page, section 11) does login and language, and the page learns whether
  a resident is logged in (section 3).
- **No external resources**: no CDNs, web fonts, analytics or images from other sites. Upload any
  library or font as a file of the version. Inline `<script>` and `<style>` are fine. A draft that
  loads a script, style, font, image or frame from another site is refused (`external_resource`,
  with the file and the address); links (`<a href>`) to other sites are fine. Check a draft first
  with `page_validate`: it runs every check without saving.
- `fetch` may reach only this site (`connect-src 'self'`) — that is how you read public data.
- Links that should open in the whole window (for example to `/login` or `/register`) need
  `target="_top"`: `<a href="/register" target="_top">Join</a>`. Other links may use
  `target="_blank"`; in the installed app on a phone such a link of this site (a document, say) opens in
  the same window, so the phone's back button returns to your page.
- Phone, e-mail and other app links (`tel:`, `mailto:`, `sms:`, `geo:`, …) and links to other sites
  work as plain `<a href>`: Homelander opens an app link in the whole window (the phone's dialer or
  mail app takes it, the site stays open) and another site in a new tab, because the page's own
  frame may show only this site. A script that opens such an address itself must do the same:
  `window.open('tel:+15551234567', '_top')`, not `location.href = …`.

## 3. Reading data

The page reads data items at view time, so when an admin changes a value the page shows it without a
new version. Every item has a **visibility** (`data_catalog` shows it, `data_set_visibility` changes
it):

| Visibility | Who sees it on the site | How the page gets it |
|---|---|---|
| `public` | everyone, guests too | `fetch('/api/v1/public/data')` |
| `residents` | signed-in residents and admins | a `homelander:data` message from our header |
| `admins` | nobody on the site (admins see it in the panel) | never |
| `admins` with **readers** | only the holders of one module permission (the admin sets it on the item) | the same `homelander:data` message, only for them |

A block only some people should see (the board's journal for the chair) needs both: the item with readers, so the
data reaches only them, and `viewer.permissions` to decide whether to draw the block. Hiding a block alone
protects nothing: whatever reaches the page can be read in it.

The same page then shows more when a resident is logged in: for example "60% collected" for
everyone and which apartments paid for residents. **Design for both states**: the page must look
complete for a guest and add the resident details when they arrive.

### Public data

- `GET /api/v1/public/data` — every public item in one object keyed by item key:

```json
{
  "house.address": { "kind": "value", "type": "text", "value": "1 Example Street" },
  "house.name": { "kind": "value", "type": "localized_text", "value": { "uk": "Будинок", "en": "House" } },
  "house.photo": { "kind": "value", "type": "image", "value": "/api/v1/assets/12" },
  "contacts": {
    "kind": "table",
    "columns": [
      { "name": "name", "label": "Name", "type": "text" },
      { "name": "phone", "label": "Phone", "type": "phone" }
    ],
    "rows": [ { "id": 1, "name": "Office", "phone": "+380000000000" } ]
  }
}
```

- `GET /api/v1/public/data/<key>` — one item in the same shape; `404` when it is missing or not public.
- Value types: `text`, `localized_text` (`{ "uk": ..., "en": ... }`, by language; any may be missing, write the community's languages),
  `number`, `bool`, `image` (a URL like `/api/v1/assets/<id>`), `url` (an `http(s)` link), `phone`
  (digits, spaces, `+ ( ) -`; link it as `tel:` with the spaces removed), `json`. Table column types:
  `text`, `localized_text`, `number`, `bool`, `image` (URL), `url`, `phone`. An empty cell is missing or `null`.
- Responses are cached for 30 seconds and rate-limited per visitor (about 120 requests a minute):
  load data once when the page opens, not in a loop.
- The keys above are examples. Never put real addresses or phone numbers into page files: keep them
  in the data space and read them at view time.

```js
async function loadData() {
  const res = await fetch('/api/v1/public/data')
  if (!res.ok) return {}
  return res.json()
}
```

### Residents data: the `homelander:data` message

The page cannot ask for residents data itself (it has no session), so our header sends it.
**You do not send anything for it**: Homelander adds a small script to every page it serves
(published and drafts) that tells the header the page is ready (`homelander:ready`, with a one-time
code from the frame address and a private channel) once the page has loaded (its `load` event). Do
not post `homelander:ready` yourself and do not remove the `hl` parameter from the address.

1. Listen for `message` events from `parent` with `type: 'homelander:data'`. The script also keeps
   the latest one in `window.homelanderData`, for code that starts later (an `async` script).
2. The message comes after the page has loaded (images and scripts included), and again when the
   visitor switches language or the data is reloaded:
   - signed in: `{ type: 'homelander:data', viewer: { signedIn: true, resident: true|false, admin: true|false, homes: [ ... ], permissions: [ ... ] }, items: { ... } }`
     — `items` has the same shape as `/api/v1/public/data` and holds the public items **and**, for
     a resident or an admin, the `residents` items, and the items whose readers the viewer holds.
     `permissions` are the module permissions the viewer holds through their roles
     (`module:<code>.<key>`), or `['*']` for an Administrator, who holds them all:
     `const can = (p) => v.permissions.includes('*') || v.permissions.includes(p)`. `homes` says where the viewer lives, one entry
     per house, entrance, floor and type of their premises (empty for someone without any):
     `{ house: 'House A', entrance: 2, entranceName: 'Section 2', floor: 7, type: 'apartment' }`
     (`house` is `''` for a premise of the whole community, `entrance` and `floor` may be `null`,
     `entranceName` `''` means "entrance N"). It never holds a premise number. Use it to put the
     viewer's own part first, for example their entrance's lifts; match an entrance by `house` and
     `entrance` (or `entranceName`), never by guessing from data;
   - guest: `{ type: 'homelander:data', viewer: { signedIn: false }, items: null }` — stop waiting
     and show the public view.
3. Keep loading `/api/v1/public/data` yourself (it is the guest view and the fallback, for example
   when the page is opened without our header). Keep it apart from the message: each
   `homelander:data` **replaces** the previous one, so rebuild the view from the public items plus
   the latest message's `items` every time, never by adding to what an earlier message gave.
   When the visitor logs out or another user logs in, the header reloads the page.
4. Residents data reaches only the page our header opened. If the frame goes to another document
   (a link without `target="_top"`, a form, `location.href = …`), that document gets nothing — so
   link pages with `target="_top"` (section 6).

Images of `residents` items arrive as signed URLs (`/api/v1/assets/<id>?exp=…&sig=…`) that work for
about an hour: use them as they are and do not store them in page files.

```html
<script>
  // Keep the two sources apart and rebuild the view from both on every change: each
  // homelander:data replaces the previous one, so nothing of an earlier viewer stays.
  let publicItems = {}  // from /api/v1/public/data
  let last = null       // the latest homelander:data message; null until the header answers
  function onData(msg) {
    last = msg
    render()
  }
  window.addEventListener('message', (e) => {
    if (e.source === parent && e.data && e.data.type === 'homelander:data') onData(e.data)
  })
  if (window.homelanderData) onData(window.homelanderData) // already arrived
  fetch('/api/v1/public/data').then((r) => (r.ok ? r.json() : {})).then((pub) => {
    publicItems = pub
    render()
  })

  function render() {
    const viewer = last ? last.viewer : null
    const data = { ...publicItems, ...((last && last.items) || {}) }
    // Public summary: everyone sees it.
    const share = data['dues.collected_percent']
    document.getElementById('summary').textContent = share ? share.value + '% collected' : ''
    // Resident detail: only when the header sent it.
    const paid = data['dues.paid_apartments']
    const detail = document.getElementById('detail')
    if (paid && paid.kind === 'table') {
      detail.textContent = 'Paid: ' + paid.rows.map((r) => r.apartment).join(', ')
    } else if (viewer && !viewer.signedIn) {
      detail.innerHTML = '<a href="/login" target="_top">Log in</a> to see which apartments paid.'
    } else {
      detail.textContent = ''
    }
  }
</script>
```

The keys in the example are made up; read `data_catalog` for the real ones. Anything a page shows to
a logged-in resident is visible to every logged-in resident, so keep personal data (phones of people,
debts of one family) `admins` unless the community agreed to share it.

### Module data: `feed.posts` and other items modules keep

Built-in modules (the information feed first; more later) publish their own data into the data space
under their code: the feed owns every key starting with `feed.`. Such an item has `owner` set (for
example `module:feed`) in `data_catalog` and `data_get`. It is **read-only** for you: you may change
only its visibility (`data_set_visibility`), and you cannot create new keys under a module's prefix
(`key: key_reserved`). When an admin turns a module off, its items are not served to the site at all,
so a page must cope with the key being missing.

`feed.posts` is a table of the latest 20 published feed posts, newest first, plus every important
post that is still pinned (even when older); it is `residents` unless an admin changed that, so it
arrives in the `homelander:data` message, not from `/public/data`:

| Column | Type | Content |
|---|---|---|
| `id` | number | post id |
| `date` | text | when it was published, ISO 8601 UTC (`2026-11-28T09:30:00Z`) |
| `text` | text | the post, plain text with line breaks |
| `image` | image | the post's image URL, or missing |
| `url` | url | the post in the resident cabinet; link to it with `target="_top"` |
| `important` | bool | an important announcement (a shutoff, a meeting, an emergency) |
| `pinned` | bool | important and still pinned in Telegram: show it prominently, e.g. as a banner |
| `until` | text | when a pinned post stops being relevant, ISO 8601 UTC, or missing |

```js
function renderNews(items) {
  const posts = items && items['feed.posts']
  const list = document.getElementById('news')
  list.replaceChildren()
  if (!posts || posts.kind !== 'table') return
  for (const row of posts.rows.slice(0, 3)) {
    const a = document.createElement('a')
    a.href = row.url
    a.target = '_top'
    a.textContent = new Date(row.date).toLocaleDateString() + ' — ' + row.text.split('\n')[0]
    list.append(a)
  }
}
```

A banner for what is pinned right now:

```js
const pinned = posts.rows.filter((row) => row.pinned)
banner.hidden = pinned.length === 0
banner.textContent = pinned.map((row) => '⚠️ ' + row.text.split('\n')[0]).join('  ·  ')
```

Pages only read. Anything a resident does (reading the whole post included) happens in the cabinet,
so link there rather than rebuilding it.

`documents.list` (public) and `documents.residents` (residents) are the community's papers when the Documents module is on: the
charter, budgets, reports. Never copy such a file into the site; draw the list from the tables, `documents.list` from the public data and
`documents.residents` from the `homelander:data` message. The two never share a row. Columns, already in the order to show:

| Column | Type | What it is |
|---|---|---|
| `section` | text | the section's name, empty for a document without one |
| `title`, `description` | text | as the admins wrote them |
| `date` | date | the paper's own date, may be empty |
| `type` | text | `pdf`, `image`, `word`, `excel` or `link` (a paper on another site) |
| `size` | number | bytes, empty for a link |
| `url` | url | the permanent link: use it as it is, with `target="_blank"` |

A residents' document asks a guest to sign in by itself, so its link is safe anywhere. Homelander has a ready page at `/documents`; a page of
yours named `documents.html` can't be added, but link to it or make one with another name.

## 4. Height: tell the header how tall the page is

(Only in the default layout. In the full layout the frame is the whole window and your page scrolls
inside it: skip this section, see section 11.)

The frame does not grow by itself. Post your height to the parent on load and whenever it changes:

```html
<script>
  function sendHeight() {
    const height = document.documentElement.scrollHeight
    parent.postMessage({ type: 'homelander:height', height }, '*')
  }
  new ResizeObserver(sendHeight).observe(document.documentElement)
  window.addEventListener('load', sendHeight)
</script>
```

Heights between 100 and 20000 pixels are accepted. Avoid `height: 100vh` on the body: the frame
height comes from your content.

## 5. Languages

The community uses the languages listed in `languages` of `site_get` (or `language_list`): by
default Ukrainian and English, but an admin may leave just one. Write your own texts in each of
those languages, and only in those.

The frame is opened with `?lang=<code>` (`uk`, `en`, …); when the visitor switches language in the
header (or in the account widget, in the full layout), the page receives a `homelander:lang` message
instead of a reload. With one language there is no switcher and no message comes.

```html
<script>
  let lang = new URLSearchParams(location.search).get('lang') || ''
  function pick(text) {
    // localized_text values look like { uk: '...', en: '...' }
    if (text && typeof text === 'object') return text[lang] || Object.values(text).find(Boolean) || ''
    return text ?? ''
  }
  window.addEventListener('message', (e) => {
    if (e.source === parent && e.data && e.data.type === 'homelander:lang') {
      lang = e.data.lang || lang
      render() // your function that redraws the texts
    }
  })
</script>
```

### Light and dark

Visitors pick light, dark or automatic in Homelander (automatic follows their system). Your page gets
that choice as `prefers-color-scheme`, and it changes **live**, without a reload, whenever they or
their system switch. So:

- Put the dark colours in `@media (prefers-color-scheme: dark) { … }` (for example the values of your
  CSS custom properties) and add `<meta name="color-scheme" content="light dark">`. That is all a page
  needs.
- Do not read the theme once in a script (`if (matchMedia('(prefers-color-scheme: dark)').matches) …`
  at load): the page then stays in the old theme until it is reloaded. If a script needs the theme, keep
  following it: `matchMedia('(prefers-color-scheme: dark)').addEventListener('change', …)`.

## 6. Several pages

- Every `*.html` file in the root of a version is a page: `index.html` → `/`, `contacts.html` →
  `/contacts`, `rules.html` → `/rules`. The whole site is published together, so a link between
  pages never points to a page that is not live.
- Page names: lower-case Latin letters, digits and `-` (`^[a-z0-9][a-z0-9-]{0,62}$`). These names are
  **reserved** (they are app addresses) and are refused with `files: reserved_page_name`: `admin`,
  `login`, `register`, `oauth`, `site`, `api`, `mcp`, `healthz`, `assets`, `telegram`, `favicon`,
  `robots`, `sitemap`. Any other bad name is refused with `files: invalid_page_name`. An `.html` file
  in a folder (`parts/menu.html`) is an ordinary file, not a page.
- Link pages by their address and **always with `target="_top"`**, so the browser address and the
  Back button follow: `<a href="/contacts" target="_top">Contacts</a>`, `<a href="/" target="_top">Home</a>`.
  Homelander injects a small `homelander:navigate` script into every page (you do not send or handle
  that message yourself): a click on such a link switches the page inside the open site, without
  loading the whole app again, and the current page stays on screen until the next one is ready. In
  the admin's preview the same links switch the previewed page. Links with a `?query` or `#anchor`
  also switch the page, but without the query or anchor: put such state in the page itself.
- Share CSS and JS between pages as files (`style.css`, `js/app.js`) and include them in every page
  with relative URLs. Each page sends its own height (section 4) and handles `homelander:lang`
  (section 5); the language the visitor chose carries over between pages.
- Write those files readable: you need not minify or bundle them. A sandboxed page cannot reuse the
  browser's cache, so Homelander sends each page in one response: every `<link rel="stylesheet">`
  and plain `<script src>` of the page's own files (up to 128 KB each) goes into the page itself,
  minified, with `url()`s fixed, and the `.woff2` fonts those stylesheets use are announced up front.
  `async`, `defer` and `type="module"` scripts, stylesheets with `@import` and files of other sites
  stay links. Put plain scripts at the end of `<body>` (they run where they stand) and keep `.woff2`
  fonts as files next to the CSS. The stored files stay exactly as you uploaded them.
- Give every page its own `<title>` in `<head>` (say "Contacts — Oak Street 5"): the browser tab
  shows it from the first moment on that page's address. Homelander reads it when the site is
  published (only the first `<title>`, before `<body>`); a page without one, and every app page
  (cabinet, admin), shows the community's name. Changing `document.title` from a script does not
  reach the tab, so the `<title>` is the only way.
- Every tool result lists the version's `pages` with their addresses: check it after each change.

## 7. Working with drafts

- `page_list_versions` lists versions (draft, published, archived); `page_get_version` returns a
  version's files with the content of text files.
- `page_create_draft` makes a new draft; `page_update_draft` puts or deletes files of a draft;
  published and archived versions cannot change — use `page_copy_to_draft` to start from one.
- `page_update_draft` needs the draft's `updated_at` as you last saw it (every draft answer,
  `page_get_version` and `page_list_versions` give it). If someone else changed the draft since, you
  get `conflict`: read it again with `page_get_version`, redo your change on top of what is there now,
  and pass the new `updated_at`. Never overwrite blindly.
- Validation errors name the field and the file, e.g. `validation failed: files: type (path=x.ico)`
  or `files: reserved_page_name (path=admin.html)`.
- To change a live site: `page_list_versions` → `page_get_version` of the published one →
  `page_copy_to_draft` → `page_update_draft` with only the files you change → give the admin the
  `admin_url`. A copy may come from a template an admin uploaded without the credit (section 8):
  your first `page_update_draft` must then add it to every page.
- The admin opens `admin_url`, previews the draft in the real header and frame, and publishes it.
  Tell them what you changed and what to check.

## 8. Credit: "Powered by homelander-bot"

Every page (every root `*.html`) must show a visible link **Powered by homelander-bot** to
`{{repo_url}}`, opening in a new tab. Put it near the bottom; small is fine, and style it to fit
your design, but never hide it (no `display:none`, no zero size or opacity, no text the colour of
the background). The text is the same in both languages.

```html
<footer class="credit">
  <a href="{{repo_url}}" target="_blank" rel="noopener">Powered by homelander-bot</a>
</footer>
```

What counts: an `<a>` whose `href` is exactly that address (a trailing `/` is fine) and whose text
contains `homelander-bot`. `page_create_draft` and `page_update_draft` check the draft as it will be
after the call and refuse it otherwise, naming every page that lacks it:
`validation failed: files: missing_credit (path=contacts.html,index.html)`. Files in folders
(`parts/menu.html`) are not pages and are not checked.

## 9. Reports on the site

To show a report (poll turnout, a project's collection, sections ranked) on a page, read `report_guide`
first and get the numbers with `report_data` at the **open** level. A site page never shows per-flat data
(grids of flats, the per-flat table), at any level: only headline numbers, the donut, the section ranking
and the bars. A report you make for the admin outside the site (slides, a poster) carries its own credit,
"Powered by Homelander" (`report_guide`, section 1).

## 10. Site settings: what the admin switches without a new version

A site may describe its own settings, and the admin then changes them in **Site → Settings** of the panel
(or you, with `site_settings_save`, when they ask) without a new version: a holiday theme turned on by
hand or between two dates, a banner's text, an accent color. Put a file `homelander.json` in the root
of the version:

```json
{
  "settings": {
    "fields": [
      {
        "key": "holiday_theme",
        "type": "period",
        "label": { "en": "Holiday theme", "uk": "Святкове оформлення" },
        "help": { "en": "Snow and garlands on every page" },
        "default": { "mode": "dates", "from": "12-20", "to": "01-10", "yearly": true }
      },
      { "key": "banner", "type": "localized_text", "label": { "en": "Banner text", "uk": "Текст банера" } },
      { "key": "accent", "type": "color", "label": { "en": "Accent color", "uk": "Колір акценту" }, "default": "#1c7ed6" }
    ]
  }
}
```

- The fields are written like a module's settings (`module_guide`, "Settings"): `key`, `type`, `label`
  by language (the community's languages), optional `help`, `required`, `default`, and `min`/`max` or
  `options` where the type has them. Types a site may use: `text`, `textarea`, `localized_text`,
  `number`, `bool`, `select`, `multiselect`, `time`, `time_range`, `date` (`"YYYY-MM-DD"`), `color`
  (`"#rrggbb"`) and `period`. A wrong file is refused on upload (`page_validate` shows why).
- `period` is off, on, or between two dates: `{"mode": "off" | "on" | "dates", "from", "to", "yearly"}`;
  dates are `"YYYY-MM-DD"`, or `"MM-DD"` with `yearly` (a yearly period may wrap over the new year).
  The server works out whether it is on today in its own time zone and adds `"active": true | false`:
  the page only reads `active`.
- The settings are one set for the whole site. The admin's values are kept apart from the versions: a
  new version keeps them; a new field starts at its default; a field you remove is gone.
- The settings that count are the **published** version's. A draft's preview reads the same values, so
  a field that only the draft has is missing there: always fall back to the default in the page.

Pages read the values as the public data item `site.settings` (owner `core:site`, read-only for you), in
`/api/v1/public/data` and in `homelander:data`:

```js
fetch('/api/v1/public/data').then((r) => (r.ok ? r.json() : {})).then((items) => {
  const settings = (items['site.settings'] && items['site.settings'].value) || {}
  const holiday = settings.holiday_theme
  document.body.classList.toggle('holiday', Boolean(holiday && holiday.active))
})
```

`site_settings_get` shows the published site's fields, the saved values and exactly what pages read now.

## 11. Full layout: the site takes the whole window

By default our header sits above your page. To give the whole window to your design instead, set
`layout` in `homelander.json` (section 10; `settings` may then be left out):

```json
{ "layout": "full" }
```

`"framed"` (or no `layout`) is the default. The layout is the whole site's: every page of the version
gets it, and the admin sees it in the preview.

What changes in the full layout:

- **No header from us.** The frame is the whole window (`100dvh`) and your page scrolls inside it, like
  an ordinary website: no `homelander:height` messages (they are ignored), and `height: 100vh` or a
  sticky header of your own are fine.
- **Every page must carry the account widget** `<homelander-account></homelander-account>`, usually in
  your own header or menu: without our header it is how visitors log in, register, reach their
  cabinet and switch language. A draft whose pages lack it is refused, naming them:
  `validation failed: files: missing_account_widget (path=contacts.html,index.html)`. The credit
  (section 8) is still required too.
- Everything else stays: the sandbox (section 2), data and `homelander:data` (section 3), languages and
  `homelander:lang` (section 5), links between pages with `target="_top"` (section 6).

### The account widget

Put the element where the account control belongs; Homelander's script fills it in once the page has
loaded and keeps it current:

| The visitor | The widget shows |
|---|---|
| a guest | **Register** and **Log in** (to `/register` and `/login`) |
| signed in | **My cabinet** (to `/my`); an admin also gets **Admin panel** (to `/admin`) |
| any, when the community uses two or more languages | a language select; choosing one switches the whole site and your page gets `homelander:lang` |

The texts come in the visitor's language. The widget never shows the visitor's name and your page
never learns who is looking (only `viewer` in `homelander:data`: whether someone is signed in and the house, entrance and floor they live on). Do not draw your own login or
cabinet buttons instead of it; extra links to `/login` or `/register` elsewhere on the page (with
`target="_top"`) are fine.

Style it to fit your design with CSS custom properties on the element or any ancestor:

| Property | What | Default |
|---|---|---|
| `--homelander-account-accent` | the main button's background (Log in, My cabinet) | `#1c7ed6` |
| `--homelander-account-accent-text` | the main button's text | `#fff` |
| `--homelander-account-text` | the other links' and the select's text | inherited |
| `--homelander-account-border` | the outline of the other links and the select | `currentColor` |
| `--homelander-account-radius` | corner radius | `999px` |
| `--homelander-account-gap` | space between the items | `8px` |
| `--homelander-account-font`, `--homelander-account-font-size` | font family and size | inherited, `14px` |

For finer control use `::part()`: `login`, `register`, `cabinet`, `admin`, `language`. The element
gets the attribute `data-ready` once it is filled in (it is empty for a moment before that), so you can
reserve its space or fade it in. It may stand on a page more than once (for example in a desktop
header and a mobile menu).

```html
<header class="top">
  <a href="/" target="_top" class="brand">Our house</a>
  <nav>
    <a href="/contacts" target="_top">Contacts</a>
    <homelander-account></homelander-account>
  </nav>
</header>
<style>
  .top { display: flex; justify-content: space-between; align-items: center; padding: 12px 20px; }
  homelander-account { --homelander-account-accent: #2f9e44; --homelander-account-radius: 8px; min-height: 34px; }
  homelander-account::part(register) { border-style: dashed; }
</style>
```

In the admin's preview the widget works too, but its links open the real login, registration or
cabinet pages, leaving the preview.

### The loading screen

Until your page is on screen, visitors see a plain loading screen: the whole window in one colour and,
only if loading takes a moment, a small spinner. Nothing of Homelander's (no header, no built-in home)
shows first, so the window goes straight from that screen to your page. It is drawn before any of your
files arrive, so it can only be coloured, not designed: give it your page's background (and an accent
for the spinner) in `homelander.json`, so the switch to your page is seamless:

```json
{ "layout": "full", "loading": { "background": "#0b1e33", "color": "#f5c518" } }
```

Both are optional, each `#rrggbb`; without them the screen is white (dark in a dark system theme) with
Homelander's green spinner. Any other key in `loading` is refused. Keep your own page quick to show
something too: its first screen should not wait for big pictures or for data.
