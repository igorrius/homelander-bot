# Module page layout (A+): composable markup, icons, pictures

Follows [module pages](2026-12-14-module-pages-design.md). The owner found model-built pages plain: no crumbs, no
sections or columns, tables without clickable rows or a phone layout. Chosen option A+ (2026-12-16): the page stays
JSON checked by the core, but nests.

- **Head**: `title`, `subtitle`, `badge`, `crumbs` (≤ 6; a sub-page without them gets module › parent), `actions`
  (≤ 4), `menu` (≤ 10).
- **Containers**: `section` (folds, variants, tone edge), `card` (icon, badge, cover picture, open), `grid` (1–4
  columns), `row`, `split` (main + aside), `tabs` with blocks (switched in place) besides the old arg tabs.
- **Components** added: `list`, `badge`, `image`, `gallery`, `document`, `empty`. Table v2: row `id`/`open`, cell
  objects, column `width`/`main`/`hide`, `search`, `select` (call buttons get the ticked ids), phone cards.
- **Tokens** only, each on the blocks that take it: tone, size, gap, weight, align, width. No CSS, no HTML.
- **Limits**: 60 top blocks, 400 in all, depth 6, 200 rows, 256 KB, documents 100,000 characters.
- **Icons**: the whole Tabler outline set, embedded gzipped in the server (`internal/domain/pageicons`, made by
  `web/scripts/gen-tabler-icons.mjs`); a page answer carries the drawings of the icons it names, menus carry
  `iconNodes`, so the browser bundles nothing more.
- **Pictures**: `{asset: id}` only. The core gives a signed address when the module may read an item that refers to
  the asset and that item's module is on; otherwise an empty frame. No outside URLs (they would see who opens the
  page).
- **Sub-pages**: manifest `parent` (one level); menus leave the sub-page out while the parent is listed.
- **Telegram**: crumbs line, ◀ key to the last crumb with a page, sections as bold headers, numbered rows and list
  entries with `n ›` keys, local tabs one after another, pictures as link keys. When the chat leaves something out
  (ticking, pictures, long documents, a clipped message) the message gets "🔎 Open in full": `/tg/page/<key>`, a Mini
  App of the whole page; its key names the module and the person, and every page, call and form inside is checked
  again (`POST /api/v1/miniapp/pages/{key}`).
