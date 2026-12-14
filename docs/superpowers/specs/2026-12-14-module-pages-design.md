# Module pages: menu items, pages and forms for modules a model builds

- **Date:** 2026-12-14
- **Status:** Approved by the owner on 2026-12-14 (option B of the analysis)
- **Builds on:** [modules](2026-12-04-modules-design.md) (manifest, host API, settings schema), module actions
  (#236–#239), [roles and access](2026-12-13-roles-and-access-design.md) (module permissions, menus by permission).
- **Revises:** decision of 2026-12-04 "no module pages in the cabinet". The other half, "no HTML or JS of a module in
  the panel", stays.
- **Closes:** #425 (bot menus on module on/off).

## 1. Problem

A module a model builds has no place where people work with it. Built-in modules have an item in the admin menu and
sections in the cabinet; a model's module has only its maintenance card (settings, log, data) and, since #236, actions
that answer with a line of text. A real case, a board-voting module: questions are entered as rows of a raw data table,
the board's members are typed into a text setting next to the roles that already say who they are, the bot menu of the
module opens only from a button under a message it sent, and its journal and minutes exist only in the bot.

## 2. Decision

A module declares **pages** and **forms** in its manifest. One declaration gives a menu item in the admin panel, the
cabinet and the bot, shown only to people whose role holds the page's module permission, while the module runs. The
module fills a page with **blocks** from a fixed catalog; Homelander draws them in its own look on every surface. The
module writes data and logic, never interface code.

```
manifest pages/forms ──▶ menu items by permission (admin sidebar · cabinet nav · own bot command)
person opens a page ──▶ core checks permission ──▶ view:<page> event (sync) ──▶ module returns blocks
person presses a button ──▶ core checks ──▶ call:<page> / opens a form / opens another page
person submits a form ──▶ core checks permission and validates values ──▶ form:<form> event (sync)
```

## 3. Manifest

```json
"pages": [
  {"name": "board", "title": {"en": "Board", "uk": "Правління"}, "icon": "gavel", "permission": "view",
   "surfaces": ["admin", "cabinet", "bot"], "admin_group": "affairs", "card": true}
],
"forms": [
  {"name": "question", "title": {"en": "New question"}, "permission": "protocols",
   "submit": {"en": "Put to the vote"}, "fields": [
     {"key": "title", "type": "text", "label": {"en": "Question"}, "required": true},
     {"key": "text", "type": "textarea", "label": {"en": "Details"}},
     {"key": "proposer", "type": "person", "permission": "vote", "label": {"en": "Proposed by"}}
   ]}
],
"people": {"read": true}
```

- `name`: `^[a-z][a-z0-9_]{0,23}$`, unique. At most 10 pages and 20 forms.
- `permission`: one of the module's own permission keys. Required: there is no page without a guard.
- `surfaces`: any of `admin`, `cabinet`, `bot` (at least one). `admin` lists the page only for staff (people with a
  role); residents use the cabinet.
- `admin_group`: the admin menu group: `residents`, `buildings`, `communication` or `affairs` (default). No new groups.
- `icon`: a name from a fixed set (§9); an unknown one is refused by validation.
- `card`: the cabinet home shows the page's card (the page rendered for surface `card`).
- Form `fields`: the settings field schema (§7), except `secret`, `destination`, `data_key` and `schedule`. At most
  30 fields. `submit` is the button's label (default "Save").
- `people.read`: the module may call `people.*` (§6). Shown on the install proposal like other rights.

All are optional: a module without them works as before.

## 4. Events (answered at once, outside the queue, like actions)

| Event | When | Data | Module answers |
|---|---|---|---|
| `view:<page>` | someone opens a page | `page, arg, surface, locale, user, permissions, resident, premises?` | `{title?, blocks}` or a bare array of blocks |
| `call:<page>` | a `call` button on the page is pressed | the same + `call, arg` | `{ok?, text?, goto?}` |
| `form:<form>` | a form is submitted | `form, arg, values, surface, locale, user, permissions, resident` | `{ok?, text?, errors?, goto?}` |

- `surface`: `admin`, `cabinet`, `bot` or `card`. The module may give less on `bot` and `card`.
- `arg`: a string up to 200 characters the module chose (a tab, a filter, a page of a table, an item's id).
- `goto`: `{page?, arg?}` opens another page (or the same page with a new `arg`) after a call or a form.
- `errors`: `{field: message}` keeps the form open and shows the messages next to the fields.
- Like actions: one person 60 opens and 20 calls or forms a minute per module; time limit of the module's runs;
  failures logged, never pausing the module. Calls and forms are written to the audit log (`module.call`,
  `module.form`) with the result; opening a page is not.
- The core checks the page's or form's permission before every run. A `call` button is not declared in the
  manifest: the module checks finer rights itself from `permissions`, as with button events today.
- Module actions may also answer with `buttons` (§5): from the bot's menu straight into the module's page or form.

## 5. Blocks

Every text is a plain string in the module's chosen language (`locale` is in the event). `text` blocks allow a small
Markdown subset: `**bold**`, `_italic_`, `[link](https://…)` and line breaks. At most 60 blocks and 64 KB per page.

| Block | Fields | Bot shows |
|---|---|---|
| `heading` | `text` | bold line |
| `text` | `text`, `tone?: muted` | the text |
| `notice` | `text`, `title?`, `tone: info\|success\|warning\|danger` | icon + text |
| `stats` | `items: [{label, value, hint?, tone?}]` (≤ 8) | `label: value` lines |
| `fields` | `items: [{label, value}]` (≤ 30) | `label: value` lines |
| `table` | `columns: [{key, label, align?}]` (≤ 8), `rows: [{cells: {key: value}, buttons?, tone?}]` (≤ 100), `empty?` | one line per row, its buttons as keys |
| `cards` | `items: [{title, subtitle?, text?, badge?: {text, tone}, meta?, buttons?}]` (≤ 50) | a paragraph per card |
| `progress` | `label`, `value`, `max`, `text?`, `tone?` | `label: value/max` + bar of characters |
| `timeline` | `items: [{at, title, text?, tone?}]` (≤ 50), `at` = `YYYY-MM-DD` or `YYYY-MM-DDTHH:MM` | dated lines |
| `chart` | `kind: bar\|line`, `points: [{label, value}]` (≤ 60), `unit?`, `title?` | bars of characters |
| `tabs` | `items: [{label, arg}]` (≤ 8), `active?` (an `arg`) | buttons, the active one marked |
| `buttons` | `buttons` (≤ 8) | keys |
| `pager` | `text?`, `prev?`, `next?` (args) | ◀ ▶ keys |
| `form` | `form`, `arg?`, `values?` | a key opening the form |
| `divider` | — | an empty line |

`tone` is `default`, `muted`, `info`, `success`, `warning` or `danger`. Buttons (at most 3 in a row of a table or a
card):

```json
{"label": "Sign", "style": "primary|default|danger|subtle", "confirm": "Sign minutes No. 12?",
 "page": "board", "arg": "p:12"}          // open a page (this or another), or
 "call": "sign", "arg": "P12"}            // call:<page> with call and arg, or
 "form": "question", "arg": "", "values": {"title": "…"}}   // open a form, prefilled, or
 "url": "https://…"}                      // a link (https, or a path of this site)
```

An unknown block or button is refused as a whole page with a clear error in the module's log and test, so a model
finds its mistake in `module_test`.

## 6. People who hold a permission

With `people.read`, two host calls:

- `people.with_permission(key)` → `[{id, name}]`: active people whose roles list the module's permission `key`.
  The Administrator's "everything" does not count: a board is who the community put in the board's role.
- `people.get(id)` → `{id, name, permissions}` or null: one person's name and their keys among this module's
  permissions.

No phones or other contacts. This replaces lists of people typed into settings: the board's members are the people
in the "Board" role, one source of truth.

## 7. New field types (settings and forms)

| Type | Component | Module gets |
|---|---|---|
| `list` | repeated rows of sub-fields (`fields`: scalar types only), add, remove, reorder; `min?`, `max?` (≤ 100) | array of objects |
| `datetime` | date and time picker | `YYYY-MM-DDTHH:MM` |
| `person` | picker among holders of the module permission named in `permission` | user id |

`person` needs `people.read`. Existing types keep working; telemetry modules' "one per line" textareas can move to
`list`.

## 8. Surfaces

- **Admin panel.** `GET /api/v1/me/pages` lists the pages the person may open. The sidebar adds each `admin` page to
  its group after the built-in items, icon and title from the manifest. Route `/admin/m/:module/:page?arg=`.
- **Cabinet.** The `cabinet` pages of `GET /api/v1/me/pages` join the cabinet sections (key `page:<module>:<page>`,
  which `site.menu` accepts), so they appear in the cabinet menu and, unchanged, among the items the community may
  order in "Menu on phones". Route `/my/m/:module/:page`. Pages with `card` show a card on the cabinet home.
- **Forms** open in a modal (admin, cabinet) or inline (`form` block).
- **Bot.** Each `bot` page has its own command in the person's bot menu (`command`, default the page's `name`; not one of the bot's own commands, not another installed module's page command: `taken` at install), added 2026-12-14 after the owner found pages hidden under `/services`. `/services` also lists the person's `bot` pages above the actions. A page is one message: blocks as text, their
  buttons as inline keys, and "◀ Menu". A key's target is stored on the server (`mp:<id>`), so Telegram's 64-byte
  limit does not bind args. A form opens as a Telegram Mini App (`/tg/form/<id>`) checked with the Mini App's launch
  data; after submit the page message refreshes. Action results show their buttons too.
- **Menus refresh** (#425): turning a module on or off and switching actions off queue every person's bot menu, as an
  upgrade that changes pages or actions already does.

## 8a. The community's site (added 2026-12-14, owner's choice)

- `homelander:data` gives the viewer's `permissions`: the module permissions they hold (`["*"]` for an
  Administrator). `/me` now lists the module permissions the Residents role gives a resident, too.
- A data item may have **readers**: a module permission whose holders also get an `admins` item through
  `/api/v1/me/data` (the site's signed-in data). Only with `admins` (`readers_need_admins`); only module permissions.
  Set in the panel (Data → item → "Also visible to") and by MCP `data_set_visibility` (`readers`); adding or
  changing readers through MCP is a proposal, as widening is. Column `data_items.readers` (migration 0076).
- Hiding a block on the page protects nothing by itself: the readers decide who receives the data.

## 9. Icons

`gavel, vote, file, list, calendar, chart, users, user, home, building, key, car, tool, bolt, droplet, flame, bell,
message, clipboard, check, alert, info, settings, star, heart, money, box, map, clock, shield`.

## 10. MCP and docs

`module_guide` gets a "Pages and forms" section with the catalog; `module_test` runs `view:`, `call:` and `form:`
events and checks the answer against the catalog. Docs: build-a-module (en, uk) and a playbook recipe.

## 11. Not in scope

Module HTML or scripts in the panel; file uploads (need storage and privacy rules of their own); maps.
