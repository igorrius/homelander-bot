# Premises register, step 2: areas — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give every premise a total area, a living area and a number of rooms, fill them by hand or from a
CSV file (with a dry-run preview), and show area statistics to admins, the resident's own area in the cabinet and
the total area in the public `premises.stats`.

**Architecture:** One additive migration (`0019_premise_areas.sql`) adds three nullable columns. Areas travel as
integer hundredths of m² everywhere except the public data item (m² as a number) and the screen (formatted per
language). The import is stateless: the admin uploads the file with `dryRun=true` to get a per-line plan, then
uploads the same file with `dryRun=false`; the server re-plans and applies in one transaction with one audit entry.
Parsing (encoding, separator, decimal comma, header aliases) is a pure function in `domain`; matching and applying
live in `StockService`.

**Tech Stack:** Go, SQLite (modernc, STRICT), `golang.org/x/text` (windows-1251 fallback, already a dependency),
React 19 + Mantine 9 + TanStack Query, Vitest, Playwright, VitePress EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-01-premises-register-design.md` — §8 (areas), §4.2 (fields), §6 (who
sees what), §12 (layout), §14 (`premises.imported`), §15, §16 calls 2, 3 and 10. Step 1's plan:
`docs/superpowers/plans/2026-12-01-premises-step1-housing-stock.md`.

## Global Constraints

- Areas are integers in hundredths of m² (`4550` = 45,50 m²); `NULL` = not known. Range 1…10 000 000
  (0,01…100 000 m²). Living area ≤ total area when both are set. Rooms: integer 0…50, `NULL` = not known.
- Screen: UK shows a decimal comma ("45,5 м²"), EN a point ("45.5 m²"); at most two decimals; `Intl.NumberFormat`.
- Import: CSV only (XLSX is not cheap: no library in `go.mod`; spec call 10). Columns `house, number, floor, type,
  area_total, area_living, rooms, notes`; separator `,` or `;`; decimal comma or point; UTF-8 (with or without BOM),
  falling back to windows-1251 when the bytes are not UTF-8; header names in English or Ukrainian; type as a code or
  its EN/UK name. At most 5 000 data lines, file ≤ 5 MB (`maxUpload`).
- Rows match existing premises by house + number. Empty `house` = a community premise ("Common").
- Owner decisions pending (asked 2026-12-01; defaults below until answered): lines with errors are **skipped** on
  apply (the rest is imported, the preview says how many are skipped); an **empty cell keeps** the current value.
- Changing the floor or type of a `rule`/`migrated` premise through the import makes it `manual` (same as a hand
  edit, §4.3). Areas, rooms and notes never change the origin.
- Audit: `premise.updated` before/after now includes areas and rooms; `premises.imported` (one entry, target
  `premises`, details `created`, `updated`, `unchanged`, `skipped`).
- Public `premises.stats` and MCP gain `area_total` (m², two decimals) per row; still no numbers, no occupancy.
- Migration must be safe on the live test client: `ALTER TABLE … ADD COLUMN` only, nothing dropped or rewritten.
- Every list is paginated (premises list 20, import preview 10 per page); the page never scrolls sideways; checked at 1280 and 375,
  UK and EN, by `scripts/layout-check.mjs`.
- Public repo: invented names and addresses only. Docs EN + UK with the feature; the presentation is not touched.

## Review Focus

1. **A CSV saved by Excel in a Ukrainian Windows** (`;`, decimal comma, windows-1251, no BOM): parses with Cyrillic
   house names intact; test `TestParseImportWindows1251Semicolon`.
2. **Two lines for the same house + number in one file**: the second is an error `number: duplicate`, not a silent
   overwrite; test `TestImportDuplicateLine`.
3. **Living area larger than total** (in the file, or file total smaller than the stored living area): error
   `areaLiving: more_than_total`; test `TestImportLivingMoreThanTotal`, `TestUpdatePremiseLivingMoreThanTotal`.
4. **A file with only a header, or without a `number` column, or with 5 001 lines**: one file-level error
   (`file: empty | columns | too_many_rows`) instead of an empty preview or a timeout; test `TestParseImportFileErrors`.
5. **A 300-line preview at 375 px**: paginated table scrolls inside its card, the page does not; layout check shot
   `stock-import-preview`.

---

## File structure

Backend
- `internal/storage/sqlite/migrations/0019_premise_areas.sql` — the three columns (Task 1).
- `internal/domain/premise.go` — `Premise` fields, `AreaStats`, repo methods (Task 1).
- `internal/storage/sqlite/premises.go` — read/write the columns, `AreaByHouse`, list filter `HasArea` (Task 1).
- `internal/domain/stock_service.go` — input fields, validation, `Areas`, stats item column (Task 2).
- `internal/domain/premise_import.go` (+ test) — `ParsePremiseCSV`, `WritePremiseCSV` (Task 3).
- `internal/domain/stock_import.go` (+ test) — `StockService.Import` (Task 4).
- `internal/httpapi/premises.go` (+ test), `cabinet.go`, `mcpserver/server.go` — routes and DTOs (Task 5).

Web
- `web/src/lib/area.ts` (+ test) — format and parse (Task 6).
- `web/src/api/types.ts`, `api/stock.ts` — fields, hooks (Task 6).
- `web/src/pages/admin/stock/PremiseEditor.tsx`, `PremisePage.tsx`, `PremisesListPage.tsx`, `StockHeader.tsx`,
  new `AreasPage.tsx`, `ImportPage.tsx`, `ImportPreview.tsx`; `HousePage.tsx`; `cabinet/MyHomeCard.tsx`; `App.tsx`;
  locales (Tasks 7–8).

Tooling and docs
- `cmd/homelander/demo.go` — areas on the demo stock (Task 9).
- `scripts/layout-check.mjs` — new shots (Task 9).
- `docs/public/samples/premises-sample.csv`, `docs/guide/stock.md`, `docs/uk/guide/stock.md`, cabinet and site
  pages, README(.uk) (Task 10).

---

### Task 1: Columns, domain fields, repository

**Files:** Create `internal/storage/sqlite/migrations/0019_premise_areas.sql`; Modify `internal/domain/premise.go`,
`internal/storage/sqlite/premises.go`, `premises_test.go`, `migrate_premises_test.go`.

**Interfaces — Produces:**
```go
// Premise gains:
AreaTotal  *int64 // hundredths of m²
AreaLiving *int64
Rooms      *int
// PremiseFilter gains:
HasArea *bool // true: area_total set; false: missing
// AreaStats sums one house's premises (house 0 = community, in the map key).
type AreaStats struct {
    Premises, WithArea int   // all premises; those with a total area
    Total, Living      int64 // sums, hundredths of m²
    Apartments, ApartmentsWithArea int
    ApartmentArea      int64 // sum of apartments' total area
}
func (a AreaStats) ApartmentAverage() int64 // ApartmentArea / ApartmentsWithArea, rounded; 0 when none
// PremiseRepo gains:
AreaByHouse(ctx context.Context) (map[int64]AreaStats, error)
```
Migration: `ALTER TABLE premises ADD COLUMN area_total INTEGER CHECK (area_total IS NULL OR area_total > 0)`, same
for `area_living`, `rooms INTEGER CHECK (rooms IS NULL OR rooms >= 0)`.

- [ ] **Step 1: Failing tests:** `TestMigrationPremiseAreasKeepsRows` (`upTo(t, 18)`, insert premises, apply → same
  count, new columns NULL); in `premises_test.go` `TestPremiseAreasRoundTrip` (create with 4550/3800/2, Get returns
  them; update to nil clears), `TestListHasArea`, `TestAreaByHouse` (house with 2 apartments 4550 + 6200 and a
  parking without area → Premises 3, WithArea 2, Total 10750, ApartmentAverage 5375; community key 0).
- [ ] **Step 2:** `go test ./internal/storage/sqlite/ -run 'Area|MigrationPremiseAreas'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS; `go test ./internal/storage/sqlite/` PASS.
- [ ] **Step 5:** Commit `feat: premise areas and rooms in the database`.

### Task 2: StockService: edit areas, area stats, public total area

**Files:** Modify `internal/domain/stock_service.go`, `stock_service_test.go`.

**Interfaces — Produces:**
```go
// PremiseInput gains (nil = keep; Clear* = set to none):
AreaTotal, AreaLiving *int64; Rooms *int; ClearAreaTotal, ClearAreaLiving, ClearRooms bool
type HouseArea struct { HouseID int64; HouseName string; AreaStats }
func (s *StockService) Areas(ctx context.Context) ([]HouseArea, AreaStats, error) // active houses in order, community last if any; total
const ActPremisesImported = "premises.imported"
```
Validation fields: `areaTotal`/`areaLiving` `out_of_range` (≤ 0 or > 10 000 000), `areaLiving` `more_than_total`,
`rooms` `out_of_range` (< 0 or > 50). `premiseDetails` adds `areaTotal`, `areaLiving`, `rooms` when set. Stats item
gains column `{Name: "area_total", Label: "Total area, m²", Type: DataNumber}` (after `total`), value = sum / 100 as
a JSON number with at most two decimals (`strconv.FormatFloat(float64(x)/100, 'f', -1, 64)`).

- [ ] **Step 1: Failing tests:** `TestUpdatePremiseAreas` (set, keep, clear; origin stays `rule`; audit before/after
  has `areaTotal`), `TestUpdatePremiseLivingMoreThanTotal`, `TestPremiseAreasOutOfRange`, `TestAreas` (per house +
  total + average), `TestPremisesStatsItem` extended: `area_total` column, `45.5` for 4550, no number column.
- [ ] **Step 2:** `go test ./internal/domain -run 'Area|PremisesStats'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `feat: premise areas in the stock service`.

### Task 3: CSV parse and write

**Files:** Create `internal/domain/premise_import.go`, `premise_import_test.go`.

**Interfaces — Produces:**
```go
// ImportRow is one data line as read, before matching. Cells are nil when empty.
type ImportRow struct {
    Line   int // 1-based line in the file (header is 1)
    House  string
    Number string
    Floor  *int
    Type   *PremiseType
    AreaTotal, AreaLiving *int64
    Rooms  *int
    Notes  *string
    Errors map[string]string // column → code: invalid, out_of_range
}
func ParsePremiseCSV(data []byte) ([]ImportRow, error) // file-level *ValidationError{"file": empty|columns|too_many_rows}
// PremiseCSVLine is what the export writes per premise.
func WritePremiseCSV(w io.Writer, lang string, rows []Premise, houseNames map[int64]string) error
```
Parsing: strip UTF-8 BOM; if `!utf8.Valid`, decode with `charmap.Windows1251`; separator = `;` when the first line
has more `;` than `,`; `encoding/csv` with `LazyQuotes`, `FieldsPerRecord = -1`; skip blank lines. Header names
trimmed and lower-cased, matched against `house|будинок`, `number|номер`, `floor|поверх`, `type|тип`,
`area_total|загальна площа`, `area_living|житлова площа`, `rooms|кімнати`, `notes|примітки`; `number` required,
unknown columns ignored. Area: remove spaces and NBSP, `,`→`.`, `^\d+(\.\d{1,2})?$`, → hundredths. Type: code or
EN/UK name (`apartment|квартира`, `nonresidential|non-residential|нежитлове`, `technical|технічне`,
`parking|паркомісце|паркувальне місце`, `storage|комора`), case-insensitive. Write: UTF-8 BOM; `uk` → `;` and
decimal comma, UK header and type names; otherwise `,`, point, EN names; sorted as `List` sorts.

- [ ] **Step 1: Failing tests:** `TestParseImportCommaPoint`, `TestParseImportSemicolonDecimalComma`
  (`"45,5"` → 4550), `TestParseImportWindows1251Semicolon`, `TestParseImportUkrainianHeaderAndTypes`,
  `TestParseImportCellErrors` (`"abc"` area → `areaTotal: invalid`, `"45.555"` → invalid, floor `0` →
  `floor: out_of_range`, unknown type → `type: invalid`), `TestParseImportFileErrors` (empty, header only, no number
  column, 5 001 lines), `TestWriteParseRoundTrip` (uk and en: write then parse gives the same values).
- [ ] **Step 2:** `go test ./internal/domain -run 'ParseImport|WriteParse'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `feat: premises csv format`.

### Task 4: Import plan and apply

**Files:** Create `internal/domain/stock_import.go`, `stock_import_test.go`.

**Interfaces — Produces:**
```go
type ImportOutcome string // ImportCreate "create", ImportUpdate "update", ImportUnchanged "unchanged", ImportError "error"
type ImportLine struct {
    Line      int
    HouseID   int64 // 0 = community, or unknown when Errors has "house"
    HouseName string
    Number    string
    Outcome   ImportOutcome
    Errors    map[string]string // column → code
    Before    *Premise          // the matched premise (update/unchanged)
    After     Premise           // what it becomes / is created as
    Changed   []string          // "floor","type","areaTotal","areaLiving","rooms","notes"
}
type ImportResult struct { DryRun bool; Lines []ImportLine; Created, Updated, Unchanged, Skipped int }
func (s *StockService) Import(ctx context.Context, data []byte, dryRun bool, a Actor) (ImportResult, error)
func (s *StockService) Export(ctx context.Context, w io.Writer, lang string, houseID *int64) error
```
Line errors on top of parse errors: `house: unknown` (no house with that name, `strings.EqualFold` after trim);
`number: required`/`too_long`; `number: duplicate` (house + number seen earlier in the file); `type: required` when
creating; `areaLiving: more_than_total` against the merged values. Empty cell = keep (pending owner decision;
one constant `importEmptyKeeps = true` so flipping it is one line). Apply (not dry run): one transaction; create
(`origin=manual`) and update through the repo directly (not `UpdatePremise`, to keep one audit entry), floor/type
change on `rule`/`migrated` → `manual`, `RuleID=nil`; lines with errors skipped; one `premises.imported` audit entry
with counts, target `"premises"`; `Refresh` once. A unique-number conflict inside the transaction rolls back
everything.

- [ ] **Step 1: Failing tests:** `TestImportDryRunWritesNothing`, `TestImportCreatesUpdatesAndAudits` (one audit
  entry with counts; areas stored), `TestImportMatchesByHouseAndNumber` (same number in two houses),
  `TestImportCommunityPremise` (empty house), `TestImportUnknownHouse`, `TestImportDuplicateLine`,
  `TestImportLivingMoreThanTotal`, `TestImportEmptyCellKeeps`, `TestImportFloorChangeMakesManual`,
  `TestImportSkipsErrorLines`, `TestExportRoundTrip` (export then import → all `unchanged`).
- [ ] **Step 2:** `go test ./internal/domain -run 'Import|Export'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS; `go test ./internal/...` PASS.
- [ ] **Step 5:** Commit `feat: premises import and export`.

### Task 5: HTTP API, cabinet, MCP

**Files:** Modify `internal/httpapi/premises.go`, `premises_test.go`, `cabinet.go`, cabinet test,
`internal/mcpserver/server.go`.

Routes (admin):
- `premiseDTO` + `areaTotal`, `areaLiving` (hundredths | null), `rooms` (int | null); `premiseIn` the same, `null`
  clears (same `json.RawMessage` trick as `floor`).
- `GET /api/v1/admin/premises?…&area=known|missing` → `HasArea`.
- `GET /api/v1/admin/stock/areas` → `{houses: [{houseId|null, houseName, premises, withArea, areaTotal,
  areaLiving, apartments, apartmentsWithArea, apartmentAverage}], total: {…same without house}}`.
- `GET /api/v1/admin/premises/export.csv?lang=uk|en&house=<id|common>` → `text/csv; charset=utf-8`,
  `Content-Disposition: attachment; filename="premises.csv"`.
- `POST /api/v1/admin/premises/import` multipart `file`, form `dryRun=true|false` → `{dryRun, created, updated,
  unchanged, skipped, lines: [{line, houseId|null, houseName, number, outcome, errors, before|null, after, changed}]}`.
- Cabinet `homeDTO` + `areaTotal`, `areaLiving`, `rooms`.
- MCP instructions: "premises.stats … and their total area in m²".

- [ ] **Step 1: Failing tests:** PATCH areas then GET; `area=missing` filter; areas endpoint totals; export has BOM
  and header; import dry run → nothing written, apply → written; non-admin 403 on import/export; cabinet home has
  `areaTotal`.
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `go test ./...`, `go vet ./...`, `golangci-lint run` PASS.
- [ ] **Step 5:** Commit `feat: areas and import api`.

### Task 6: Web types, helpers, hooks

**Files:** Create `web/src/lib/area.ts`, `area.test.ts`; Modify `web/src/api/types.ts`, `api/stock.ts`,
`api/cabinet.ts` types, `test/fixtures.ts`.

**Interfaces — Produces:**
```ts
formatArea(hundredths: number | null | undefined, lang: string): string // "45,5 м²" / "45.5 m²", "—" for null
areaToNumber(h: number | null): number | ''   // 4550 → 45.5, for NumberInput
numberToArea(v: number | string): number | null // 45.5 → 4550; '' → null
decimalSeparator(lang: string): ',' | '.'
// types: Premise + areaTotal/areaLiving/rooms; Home + same; AreaRow, AreasView, ImportLine, ImportResult
useAreas(); useImportPremises() // mutation (file, dryRun) → ImportResult; exportUrl(lang, house?) string
```

- [ ] Tests: `formatArea(4550,'uk')` contains `45,5` and `м²`; `formatArea(123456789,'en')` → `1,234,567.89 m²`;
  `numberToArea(45.555)` → 4556; `numberToArea('')` → null → FAIL → implement → PASS → commit `feat(web): area helpers`.

### Task 7: Editor, card, list, house page, cabinet

**Files:** Modify `PremiseEditor.tsx`, `PremisePage.tsx`, `PremisesListPage.tsx`, `HousePage.tsx`,
`cabinet/MyHomeCard.tsx`, their tests, `locales/en.json`, `uk.json`.

- Editor: `variant: 'popover' | 'card'` (default popover). Popover adds total area (NumberInput, `decimalScale=2`,
  locale `decimalSeparator`, suffix-free, label "Total area, m²"); card adds total, living, rooms (one grid row of
  three, wraps on 375) and keeps notes. Client check: living > total → error under living.
- List: columns total area, living area, rooms (formatted); filter "Area": known / missing.
- House page: a card "Area" with total, living, average apartment, "area known for N of M".
- Cabinet: facts "Total area" (and "Living area", "Rooms" when known).

- [ ] Tests: popover shows only total area and PATCH sends `areaTotal: 4550` for "45,5" in UK; card sends all three;
  list renders `45,5 м²`; cabinet shows the area → FAIL → implement → PASS → commit `feat(web): areas on premises`.

### Task 8: Areas page and import page

**Files:** Create `web/src/pages/admin/stock/AreasPage.tsx`, `ImportPage.tsx`, `ImportPreview.tsx`, `Areas.test.tsx`,
`Import.test.tsx`; Modify `StockHeader.tsx` (tabs Floors | List | Areas | Import), `App.tsx` (`/admin/stock/areas`,
`/admin/stock/import`, both before `stock/:house`), locales.

- Areas page: table house | premises | with area | total | living | average apartment, a bold total row; scrolls
  inside its card.
- Import page: card 1 "Download": language-aware export link (whole stock or a house) and a sample-file link to the
  docs; card 2 "Upload": Mantine `FileInput` (accept `.csv,text/csv`) → dry run automatically; then the preview:
  counts as badges (create / update / unchanged / errors), a `SegmentedControl` filter by outcome, a table 10 per
  page (line, house, number, result, what changes "45,5 → 46 м²" or the error reasons translated), and buttons
  "Apply" (disabled when nothing to create or update; label says how many lines are skipped) and "Choose another
  file". After apply: a green alert with counts, preview cleared.

- [ ] Tests: choosing a file posts `dryRun=true` and shows counts; filter "errors" shows only error lines with the
  reason; Apply posts `dryRun=false`; areas page shows the total row → FAIL → implement → PASS → commit
  `feat(web): areas and import pages`.

### Task 9: Demo areas and the layout check

**Files:** Modify `cmd/homelander/demo.go` (+test), `scripts/layout-check.mjs`.

- Demo: after the stock is built, import a generated CSV through the API (`/admin/premises/import`): apartments
  38–92 m² by position on the floor (1/2/3 rooms), living ≈ 55 % of total, commercial 60–140 m², parking 13,25 m²,
  storage 4–6 m², house 3 left without areas (so "missing" shows). Deterministic (no randomness).
- Layout check shots (both languages, 1280 and 375): `premise-card` (already; now with areas), `stock-popover`
  (with area), `stock-list` (area columns), `stock-areas`, `stock-import`, `stock-import-preview` (set the sample
  file on the `input[type=file]`, wait for the table), `house` (area card), `cabinet` (area facts).
- [ ] Run `make layout` (`PW_CHANNEL=chrome` locally) → passes; look at every new screenshot; commit
  `test: layout check for areas and import`.

### Task 10: Docs

`docs/guide/stock.md` + `docs/uk/guide/stock.md`: section "Areas" (fields, units, decimal comma, where they show),
"Import from a spreadsheet" (download the stock as CSV, fill in, upload, the preview and its four results, errors
and what they mean, apply, the audit entry, Excel tips: "CSV UTF-8" or the plain CSV both work), "Area statistics";
`docs/public/samples/premises-sample.csv` (invented); cabinet page (area in My home), site page (`premises.stats`
`area_total`), README(.uk) feature line. `npm run docs:build` passes. Commit `docs: premise areas and import`.

### Task 11: Verification and PR

`go test -race ./...`, `go vet ./...`, `golangci-lint run`, `cd web && npm run lint && npm run typecheck && npm test
&& npm run build`, docs build, `make layout`; migration rehearsal on a step-1 demo database (row counts equal, new
columns NULL). PR to `main` with screenshots at 1280/375 (UK), the builder calls and the pending owner decisions.
