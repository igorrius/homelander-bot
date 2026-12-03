# Reports, step 0: the engine (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One engine that draws any report the same way: a module describes a report as data (the report model), and
the renderer turns it into a multi-page A4 **PDF**, a 1280 × 1280 **PNG card** for chats, an **SVG** of the card for
pages, and a **CSV** of its per-flat table. No module reports, no UI, no chat sending yet (steps 1–5).

**Architecture:** The model (`domain.Report` and its parts) lives in `internal/domain/report.go`, so modules build it
next to their own data and the MCP tools of step 5 can return it as JSON. The renderer is a new package
`internal/report`: it reads only the model and the server texts (`internal/i18n`), never module data. Drawing goes
through `github.com/tdewolff/canvas` (one drawing, three outputs). The font (Noto Sans regular + bold) is embedded in
`internal/report/fonts` with its OFL licence. A small gate in the renderer lets one render run at a time per server.
`homelander report demo` renders sample reports of every shape to a folder.

**Tech Stack:** Go, `tdewolff/canvas` (MIT, pure Go, no cgo), Noto Sans (OFL 1.1), `internal/i18n`, VitePress docs
EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §7 (this step), §2 anti-goals, §11 step 0, §12,
§13, §14.

## Global Constraints

- Pure Go, `CGO_ENABLED=0` builds as before; no headless browser, no external service (§3, approach A).
- A 500-premise PDF renders within 64 MB of extra heap; one render at a time; 20 s limit (§7.2).
- The model never carries names or phones; the engine has no field for them (§2). Privacy per level is decided by the
  module that builds the model (steps 1–3), not here.
- Tones are semantic; colours exist only in the renderer.
- Every text the renderer draws itself (footer, page numbers, level, floor and entrance labels) comes from
  `locales/*.json` in EN and UK. Texts in the model are already in the report's language.
- Public repo: the demo community, houses and numbers are made up.

## Builder calls (for the PR description)

1. **Library: `github.com/tdewolff/canvas`** (MIT). Pure Go: PDF (fonts subset and embedded, text extractable),
   PNG through its rasterizer, SVG. Builds with `CGO_ENABLED=0`. It has no tagged releases, so `go.mod` pins a
   pseudo-version; its module graph lists more modules than the binary links (its LaTeX and X11 helpers are never
   imported by the renderers we use). Numbers are written with 5 significant digits (`canvas.Precision`), 0.01 mm on
   a card.
2. **Font: Noto Sans 2.015** regular + bold (OFL 1.1, Latin + Cyrillic + ₴), unmodified, from the Noto project. The
   licence sits next to the files, NOTICE names it, and the image and release archives ship it as
   `NotoSans-OFL.txt`. Noto rather than Inter: same licence, and the Noto files carry the full Cyrillic set.
3. **SVG text as outlines.** Glyphs are drawn as paths instead of embedding the font: the file looks the same in any
   browser and in an `<img>`, and golden tests compare stable bytes. A card's SVG is 150–300 KB (50–100 KB gzipped);
   golden files are kept gzipped.
4. **Model in the domain, numbers typed.** Values are `Amount{V, Unit}` (count, money in kopecks, area in hundredths
   of m²): the PDF shows `12 500 ₴`, the CSV writes `12500,00` (uk) or `12500.00` (en). Labels in the model are plain
   text in the report's language; the renderer's own words are `report.*` in `locales/*.json`.
5. **Grid helper.** `domain.BuildGrid` lays premises out as the admin floor grid: entrances by number (premises in
   none last), every floor from the highest down (ground floor 0 only when used), natural order in a row ("2" before
   "10"), premises without a floor in their own row; the legend's counts come from the cells.
6. **Grid pages.** Each house starts a page; a small house that fits whole under the previous grid shares its page.
   Entrances sit side by side while their cells stay at least 8.5 mm wide; beyond that they go to more pages, spread
   evenly (five entrances of four flats: three and two). A house taller than a page continues on the next one. The
   floor label column grows to fit "Цоколь".
7. **Card.** 1280 × 1280: header, KPIs (up to four in a row, labels on two lines), the donut with its legend under
   it, then the grid when the scope has at most 120 premises and its cells stay at least 4.2 mm (≈ 34 px), else the
   ranking (rows that fit, then "+ще N"), then the first bars (a poll's results) while they fit; footer with the
   credit and the repo. No page number on the card: it is one picture.
8. **Limits.** One slot per server: a render waits up to 3 s for the running one, then fails with `report.ErrBusy`
   (text `report.busy`); a render stops after 20 s with `report.ErrTimeout` (`report.timeout`). The drawing checks
   the deadline between blocks and pages, and the slot is freed only when the drawing really stops; the output goes
   to the caller only when complete. A panic in drawing becomes an error.
9. **CSV helper.** One `domain.NewCSV(w, lang)` (BOM, CRLF, `;` for uk) now writes the report CSV and the premise,
   property and project exports, which each repeated it. The poll ballots CSV (`httpapi`) keeps its own format, as
   the design asks.
10. **Level on the page.** The header shows the level: "Відкритий звіт" / "Open report"; closed — "Закритий звіт: не
    для чатів" / "Closed report: not for chats", in red, so a printed closed report is not mistaken for one to share.
11. **Docs.** Developer pages are English only in this repo (`docs/.vitepress/config.mts`), so the engine note is in
    `docs/development.md` alone; the user guide comes with step 1.

## Tasks

### Task 1: Model and CSV (domain)

**Files:** `internal/domain/report.go`, `internal/domain/report_grid.go`, `internal/domain/csvfile.go`,
`internal/domain/report_test.go`, the three exports switched to `NewCSV`.

- [ ] `Report{Kind, Title, Subtitle, Community, Generated, Level, Lang, Currency, KPIs, Donut, Ranking, Bars, Grids,
  Table, Notes}`, `Tone` (`done`, `partial`, `pending`, `none`, `accent`, `option-1`…`option-8`), `Amount`, `KPI`,
  `Donut`, `Ranking`, `Bars`, `Grid` → `GridEntrance` → `GridFloor` → `GridCell`, `Legend`, `Table`.
- [ ] `BuildGrid`, `Grid.CountLegend`, `Grid.Premises`, `SortRanking` (share, then count).
- [ ] `WriteReportCSV(w, r)`: header row from columns, cells as text or typed amounts; formula guard as the other
  CSVs. Tests: bytes for uk and en (BOM, CRLF, `;`, decimal comma), grid order, legend counts. Commit.

### Task 2: Look — font, palette, texts

**Files:** `internal/report/fonts/*` (+ `OFL.txt`), `internal/report/theme.go`, `locales/en.json`, `locales/uk.json`,
`NOTICE`.

- [ ] Palette: done `#0ca678`, accent `#228be6`, none grey, pending amber, partial light teal; options from the Okabe–Ito
  set ordered by lightness; each tone has a fill and a readable text colour; a test checks tones differ in lightness.
- [ ] Logo drawn from `favicon.svg`'s shapes. Texts `report.*` in both locales. Commit.

### Task 3: Renderer

**Files:** `internal/report/render.go` (API, gate, timeout), `draw.go` (text, boxes, donut, bars), `pdf.go` (pages),
`card.go` (card), `grid.go`, `table.go`, `*_test.go`, `testdata/*.svg`.

- [ ] `Renderer.PDF / PNG / SVG(ctx, w, r)`. PDF: page 1 header, KPIs, donut, ranking, notes; then bars; then grid
  pages; then the table, paginated with a repeated header row. Header and footer on every page with "Сторінка 1 з 4".
- [ ] Tests: golden SVGs of the demo reports (`-update` rewrites them), PDF page count and texts (via the PDF's text
  objects), PNG 1280 × 1280 and < 1 MB, busy and timeout, memory for 500 premises (< 64 MB peak heap growth, sampled).
  Commit.

### Task 4: `homelander report demo`

**Files:** `cmd/homelander/report_demo.go`, `commands.go` (usage), `internal/report/samples` (sample models).

- [ ] Samples in UK and EN: a poll (options, turnout ranking, grid by option), a collection with stages (KPIs money,
  ranking with sums, bars per stage, grid done / pending / none, per-flat table), a 500-premise house (grid split by
  entrance, long table), a person-mode poll (no grid). Writes `<name>.<lang>.pdf|png|svg|csv` to `--dir`. Commit.

### Task 5: Look, checks, docs, PR

- [ ] Render the samples, convert PDFs to PNG, look at every page in UK and EN; fix overlaps, cut text, unreadable
  cells, missing glyphs.
- [ ] `go test -race ./...`, `golangci-lint run`, Docker image builds; binary size before / after.
- [ ] Docs EN + UK: development page — where the engine lives and how a module plugs in. No guide yet.
- [ ] PR "Reports, step 0: the engine" with the rendered samples on a `claude/pr-<n>-walkthrough` branch; CI green; do
  not merge.
