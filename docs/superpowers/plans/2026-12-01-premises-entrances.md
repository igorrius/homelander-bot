# Premises register: entrances — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Entrances as an optional entity inside a house: rules number entrance by entrance with per-rule exceptions, Apply creates entrances and sets entrance + floor, the grid shows entrances side by side, and the list, card, stats, CSV, labels and polls know them.

**Architecture:** One additive migration (`0020_entrances.sql`). The domain keeps entrance *numbers* while planning (the generator, `PlanApply`, the import) and resolves them to ids only when writing, so dry runs need no rows. Reads join `entrances` so every premise and residency carries `EntranceID`, `EntranceNumber`, `EntranceName`. The web mirrors the generator in `lib/premises.ts` for the live summary.

**Tech Stack:** Go 1.x + SQLite (STRICT tables, one SQL file per schema change), React + Mantine + TanStack Query, vitest, Playwright layout check, VitePress docs (EN + UK).

**Spec:** `docs/superpowers/specs/2026-12-01-premises-entrances-design.md` (addendum) on top of `docs/superpowers/specs/2026-12-01-premises-register-design.md`. Patterns: plans `2026-12-01-premises-step1-housing-stock.md`, `2026-12-01-premises-step2-areas.md`.

## Global Constraints

- Migration additive only: existing houses get no entrances; nothing else changes. New file `internal/storage/sqlite/migrations/0020_entrances.sql`.
- Houses without entrances behave exactly as today (API shape only gains fields; grid draws as before).
- Entrance display name: `name` when set, else "Під'їзд N" / "Entrance N" (inline lower case: "під'їзд N" / "entrance N").
- Numbering of one rule: entrance by entrance, each bottom to top, floor by floor, left to right, continuing between entrances; an exception "entrance · floor · N" (N ≥ 0) replaces `per_floor` there; later numbers shift.
- Apply creates missing entrances the rules mention (the whole range), never removes one. Hand change of entrance → `manual`.
- An entrance with premises cannot be deleted.
- Public repo: no real addresses, names or phones anywhere (docs, demo, tests).
- Every new screen checked at 1280 and 375, UK and EN, by `scripts/layout-check.mjs`; look at the screenshots.

## Review Focus

1. A migrated house with residents gets entrances + floors from one rule + one exception: its premises are **updated**, never removed and re-created (residents and ballots stay); leftovers beyond the rules are kept when in use.
2. Shrinking a rule's entrance range or dropping it: matched rule premises are updated (entrance cleared/moved); entrances stay; deleting a still-used entrance is refused.
3. Entrance of another house, or any entrance on a community premise, is refused (`entranceId: invalid`) in the popover API and the import.
4. An import's `entrance` cell typed as a name with another apostrophe or case ("під’їзд", "СЕКЦІЯ А") matches; an unknown number is created on Apply and listed; an unknown name is an error.
5. A poll limited to entrances only (no houses) lets only those entrances' residents vote; houses + entrances is a union.

Each line has its test in the owning task (marked **RF**).

---

## File Structure

- `internal/storage/sqlite/migrations/0020_entrances.sql` — tables/columns.
- `internal/domain/entrance.go` — `Entrance`, `EntranceRepo`, `EntranceLabel`, entrance service methods on `StockService`.
- `internal/domain/premise.go` — rule entrance range, exceptions, generator, `PlanApply` entrance compare.
- `internal/domain/stock_service.go` — Apply resolves entrances; premise input entrance; list filter.
- `internal/domain/stock_import.go`, `premise_import.go` — `entrance` column.
- `internal/domain/poll*.go` — `EntranceIDs`.
- `internal/storage/sqlite/entrances.go` (new), `premises.go`, `houses.go`, `polls.go`, `sqlite.go` (wiring).
- `internal/httpapi/premises.go`, `entrances.go` (new), `polls.go`, `houses.go`, cabinet home handler, `public.go`.
- Web: `api/types.ts`, `api/stock.ts`, `api/polls.ts`, `lib/premises.ts`, `pages/admin/stock/{RulesPanel,RuleExceptions,ApplyPreview,FloorGrid,EntranceHeader,PremiseEditor,PremisesListPage,PremisePage,ImportPreview}.tsx`, `pages/admin/HousePage.tsx`, `pages/admin/PollForm.tsx`, `pages/cabinet/MyHomeCard.tsx`, locales `uk.json`/`en.json`.
- `cmd/homelander/demo.go`, `scripts/layout-check.mjs`, `scripts/screenshots.mjs` (if a docs shot is added).
- Docs: `docs/guide/stock.md`, `docs/uk/guide/stock.md`, polls and chats guides (EN + UK).

---

### Task 1: Schema and storage of entrances

**Files:**
- Create: `internal/storage/sqlite/migrations/0020_entrances.sql`, `internal/storage/sqlite/entrances.go`, `internal/domain/entrance.go`
- Modify: `internal/storage/sqlite/premises.go`, `houses.go` (residency reads), `sqlite.go` (Repos wiring), `internal/domain/premise.go`, `house.go`, `users_service.go` (Repos)
- Test: `internal/storage/sqlite/entrances_test.go`, `premises_test.go`

**Interfaces — Produces:**
```go
// domain
type Entrance struct { ID, HouseID int64; Number int; Name string; SortOrder int; Premises int /* read */ }
const MaxEntrance = 50; const maxEntranceName = 40
type EntranceRepo interface {
    ByHouse(ctx, houseID int64) ([]Entrance, error)      // by number
    All(ctx) ([]Entrance, error)                         // active and archived houses, by house order then number
    Get(ctx, id int64) (Entrance, error)
    Create(ctx, e *Entrance) error                       // taken (house, number) → ErrConflict
    Update(ctx, e *Entrance) error                       // name, sort_order
    Delete(ctx, id int64) error
}
Repos.Entrances EntranceRepo
type RuleException struct { Entrance int /* 0: rule without entrances */; Floor, Count int }
PremiseRule: + EntranceFrom, EntranceTo int (0 = none); Exceptions []RuleException
Premise:  + EntranceID *int64; EntranceNumber int; EntranceName string   // number/name read (and set by the generator)
Residency: + EntranceID int64; EntranceNumber int; EntranceName string   // read from the premise
PremiseFilter: + EntranceID *int64 // pointer to 0 = premises without an entrance
```
SQL (`0020_entrances.sql`):
```sql
CREATE TABLE entrances (id INTEGER PRIMARY KEY, house_id INTEGER NOT NULL REFERENCES houses(id) ON DELETE CASCADE,
  number INTEGER NOT NULL CHECK (number BETWEEN 1 AND 50), name TEXT NOT NULL DEFAULT '', sort_order INTEGER NOT NULL DEFAULT 0,
  UNIQUE (house_id, number)) STRICT;
ALTER TABLE premises ADD COLUMN entrance_id INTEGER REFERENCES entrances(id);
CREATE INDEX premises_entrance ON premises(entrance_id);
ALTER TABLE premise_rules ADD COLUMN entrance_from INTEGER; ALTER TABLE premise_rules ADD COLUMN entrance_to INTEGER;
CREATE TABLE premise_rule_exceptions (rule_id INTEGER NOT NULL REFERENCES premise_rules(id) ON DELETE CASCADE,
  entrance INTEGER NOT NULL DEFAULT 0, floor INTEGER NOT NULL CHECK (floor <> 0), count INTEGER NOT NULL CHECK (count >= 0),
  PRIMARY KEY (rule_id, entrance, floor)) STRICT;
ALTER TABLE polls ADD COLUMN entrances TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(entrances));
```
Reads: `premiseSelect` and `List` LEFT JOIN `entrances e ON e.id = p.entrance_id` and scan `p.entrance_id, e.number, e.name`; residency queries likewise. `Rules` reads the range (NULL → 0) and exceptions; `SaveRules` writes them (delete + insert the rule's exceptions). `List` filter `entrance`. `Entrance.Premises` = count of premises in it.

- [ ] **Step 1: Failing tests** — `TestEntrancesCRUD` (create 1,2 in a house; duplicate number → `ErrConflict`; rename; `ByHouse` order and `Premises` count; delete); `TestPremiseEntranceRoundTrip` (premise with `EntranceID` reads back `EntranceNumber` 2, `EntranceName` "Секція А"; `List` with `EntranceID` filter, and pointer-to-0 → those without); `TestRulesWithExceptions` (save a rule with entrances 1–4 and exception {2,1,1}; read back equal; save again without exceptions → none); `TestResidencyEntrance` (residency read carries entrance number). `TestMigrationsKeepData` already exists for earlier steps — extend the migrations test to assert houses have no entrances after 0020.
- [ ] **Step 2:** `go test ./internal/storage/sqlite/ -run 'Entrance|Exceptions' ` → FAIL (undefined).
- [ ] **Step 3:** Implement migration, domain types, repo, wiring.
- [ ] **Step 4:** `go test ./internal/storage/sqlite/ ./internal/domain/` → PASS.
- [ ] **Step 5:** Commit `Premises: entrances schema and storage`.

### Task 2: Generator with entrances and exceptions

**Files:** Modify `internal/domain/premise.go`; Test `internal/domain/premise_test.go`

**Interfaces — Produces:** `GenerateStock(rules, skips)` unchanged signature; generated premises carry `EntranceNumber` (0 = none). `ApplyPlan` + `NewEntrances []int` (filled by the service). `PlanApply` also updates a matched premise whose `EntranceNumber` differs (after: generator's `EntranceNumber`, `EntranceID` nil — the service resolves it). Limits: `maxExceptions = 200` per rule.

Validation (`checkRule`): `EntranceFrom == 0 ⇔ EntranceTo == 0`; else `1 ≤ from ≤ to ≤ MaxEntrance` → else `rules: out_of_range`. Each exception: `Entrance` in the range (0 when no range), `Floor` in `[FloorFrom, FloorTo]` and ≠ 0, `0 ≤ Count ≤ maxPerFloor` → else `rules: out_of_range`; a second exception for the same entrance and floor → `rules: duplicate`.

Algorithm:
```
n := r.Start
for e := from..to (one pass with e = 0 when the rule has no entrances):
  for f := FloorFrom..FloorTo, f != 0:
    count := exception(e, f) ?? PerFloor
    repeat count: number := Prefix + n; n++; (skips, overlap as today); premise{Floor f, EntranceNumber e}
```

- [ ] **Step 1: Failing tests**
  - `TestGenerateEntrancesContinue`: entrances 1–4, floors 1–5, 2 per floor, start 1 → entrance 1 numbers "1".."10", entrance 2 "11".."20", entrance 4 "31".."40"; premise "11" is floor 1 entrance 2; "12" floor 1 entrance 2; "13" floor 2.
  - `TestGenerateExceptionShifts`: same + exception {2, 1, 1} → entrance 2 is "11".."19" ("11" on floor 1 alone, "12" on floor 2), entrance 3 starts "20", 39 premises in all.
  - `TestGenerateExceptionZeroAndNoEntrances`: no entrances, floors 1–3, 4 per floor, exception {0, 1, 0} → numbers "1".."8" on floors 2–3.
  - `TestGenerateExceptionChecks`: exception outside floors, entrance outside range, entrance set on a rule without entrances, count 101 → `out_of_range`; two for the same place → `duplicate`; `EntranceFrom` 3 `EntranceTo` 2 → `out_of_range`.
  - `TestPlanApplyEntrance`: a `migrated` "5" with no floor and no entrance vs generated "5" floor 3 entrance 1 → one update with `EntranceNumber` 1, floor 3, origin rule; a `rule` "5" already in entrance 1 floor 3 → no change.
- [ ] **Step 2:** `go test ./internal/domain/ -run 'Generate|PlanApply'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS (and the existing generator tests).
- [ ] **Step 5:** Commit `Premises: rules number entrance by entrance, with exceptions`.

### Task 3: Stock service — Apply, premise entrance, entrance rename/delete, stats

**Files:** Modify `internal/domain/stock_service.go`, `entrance.go`, `house.go` (stats), `internal/storage/sqlite/houses.go` (`Stats`); Test `internal/domain/stock_service_test.go`, `stock_entrances_test.go` (new)

**Interfaces — Produces:**
```go
StockView + Entrances []Entrance
PremiseInput + EntranceID *int64; ClearEntrance bool
func (s *StockService) Entrances(ctx) ([]Entrance, error)                          // all, for filters and polls
func (s *StockService) RenameEntrance(ctx, id int64, name string, a Actor) (Entrance, error) // trims; > 40 runes → name: too_long
func (s *StockService) DeleteEntrance(ctx, id int64, a Actor) error                  // premises → entrance: in_use
const ActEntranceCreated = "entrance.created"; ActEntranceUpdated = "entrance.updated"; ActEntranceDeleted = "entrance.deleted"
func EntranceTarget(id int64) string // "entrance:<id>"
HouseStats + ByEntrance []EntranceStats
type EntranceStats struct { Entrance Entrance; Premises int; Apartments TypeCount }
```
Apply: after validating, `NewEntrances` = numbers in any rule's range missing in the house (sorted). Not dry run: create them (sort_order = number), then set `EntranceID` on created and updated premises from number → id (0 → nil). Audit `premises.rules_applied` gains `"entrances": len(NewEntrances)` (no separate audit entry per created entrance). Create/Update premise: `EntranceID` must be an entrance of the premise's house (community premise: any entrance is invalid) → `entranceId: invalid`; a different entrance (or clearing it) makes a rule/migrated premise `manual`. `premiseDetails` adds `"entrance": number` when set.

- [ ] **Step 1: Failing tests**
  - `TestApplyCreatesEntrances`: house without entrances; rule entrances 1–4 floors 1–5 per 2 + exception {2,1,1}; dry run → `NewEntrances` [1 2 3 4], no entrance rows; apply → 4 entrances, premise "20" in entrance 3 floor 1; audit details `entrances: 4`.
  - **RF1** `TestApplyMigratedHouseGetsEntrances`: 40 `migrated` premises "1".."40" without floors, residents in "17" and "40"; apply the rule above → 39 updates (no creates, "17" keeps its residency, floor 4 entrance 2... compute: entrance 2 = 11–19, "17" is floor 4 → assert floor 4 entrance 2), "40" kept `in_use`, no removals of in-use rows.
  - **RF2** `TestApplyShrinkKeepsEntrances`: after the above, apply entrances 1–2 only → entrance 3–4 rows still exist; premises of 1–2 unchanged; deleting entrance 1 → `entrance: in_use`; deleting an empty entrance works and is audited.
  - **RF3** `TestPremiseEntranceChecks`: update with an entrance of another house → `entranceId: invalid`; community premise with any entrance → invalid; changing a rule premise's entrance → origin `manual`, rule id nil; renaming entrance → audited, "Секція А" read back on the premise.
  - `TestHouseStatsByEntrance`: counts per entrance (premises, apartments, with residents); a house without entrances → `ByEntrance` empty.
- [ ] **Step 2:** `go test ./internal/domain/ -run 'Entrance'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/domain/ ./internal/storage/...` → PASS.
- [ ] **Step 5:** Commit `Premises: Apply sets entrances; premises, stats and entrance edits`.

### Task 4: HTTP API

**Files:** Modify `internal/httpapi/premises.go`, `houses.go` (stats DTO), create `internal/httpapi/entrances.go`; Test `internal/httpapi/premises_test.go`, `entrances_test.go`

**Interfaces — Produces (JSON):**
- `premiseDTO` + `entranceId: number|null`, `entranceNumber: number|null`, `entranceName: string`.
- `ruleDTO` + `entranceFrom: number|null`, `entranceTo: number|null`, `exceptions: [{entrance: number|null, floor, count}]` (null ↔ 0).
- `GET /admin/stock/{house}` + `entrances: [{id, houseId, number, name, premises}]`.
- Apply response + `newEntrances: number[]`.
- `GET /api/v1/admin/entrances` → `[{id, houseId, houseName, number, name, premises}]`.
- `PATCH /api/v1/admin/entrances/{id}` `{name}` → entrance; `DELETE /api/v1/admin/entrances/{id}` → 204 / 400 `entrance: in_use`.
- `GET /admin/premises?entrance=<id>|none`.
- `premiseIn.entranceId`: absent keeps, null clears, number sets.
- House stats + `byEntrance: [{id, number, name, premises, apartments: {total, withResidents}}]`.

- [ ] **Step 1: Failing tests** — `TestStockEntrancesAPI` (apply with `entranceFrom/To` + exception via HTTP; stock view lists 4 entrances and premise "11" has `entranceNumber` 2; patch premise `entranceId: null` → `origin: manual`; list `?entrance=none`); `TestEntranceRenameDelete` (rename; delete in use → 400 `entrance: in_use`; non-admin → 403).
- [ ] **Step 2:** `go test ./internal/httpapi/ -run Entrance` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `Premises: entrances in the admin API`.

### Task 5: CSV import, template and export

**Files:** Modify `internal/domain/premise_import.go`, `stock_import.go`, `internal/httpapi/premises.go` (import DTO); Test `premise_import_test.go`, `stock_import_test.go`

**Interfaces — Produces:** column `entrance` (headers en `entrance`, uk `під'їзд`; aliases `підїзд`, `entrance number`); `normHeader` maps ’ ʼ ` to '. `ImportRow.Entrance string`. `ImportLine` gains entrance via `After.EntranceNumber`/`EntranceName`; `Changed` may contain `entrance`. `ImportResult.NewEntrances []ImportEntrance{HouseID int64; HouseName string; Number int}`. Import DTO + `newEntrances: [{houseId, houseName, number}]`. Export writes column order `house, entrance, number, floor, type, area_total, area_living, rooms, notes`, the entrance as its number.

Matching a cell: digits → number: existing entrance of the house, else 1..50 → new (listed once per house+number), else `entrance: out_of_range`; text → name (case-insensitive, apostrophes normalised) or the default label ("під'їзд 3" / "entrance 3") → else `entrance: unknown`; community premise with an entrance → `entrance: invalid`. Changing entrance of a rule/migrated premise → manual (as floor/type). On Apply: create new entrances first, then write lines with resolved `EntranceID`.

- [ ] **Step 1: Failing tests** — `TestParseEntranceColumn` (uk header `Під’їзд` with a typographic apostrophe read); `TestImportEntrances` (lines: `House A;2;11;…` existing entrance → update `changed: [entrance]`; `House A;5;99` → create + `NewEntrances` [{House A, 5}] and on apply entrance 5 exists; **RF4** `House A;СЕКЦІЯ А;12` matches an entrance named "Секція А"; `House A;Nowhere;13` → `entrance: unknown`; `;1;Н-9` community → `entrance: invalid`); `TestExportEntranceColumn` (header and a row with entrance "2", empty for none).
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/domain/ -run Import` PASS.
- [ ] **Step 5:** Commit `Premises: entrance column in CSV import and export`.

### Task 6: Residents and polls on the server

**Files:** Modify `internal/domain/poll.go`, `poll_service.go`, `internal/storage/sqlite/polls.go`, `internal/httpapi/polls.go`, `public.go` (register search hit), cabinet "my home" handler, residency DTO, `premiseHitDTO`; Go translations (`premise.entrance`); Test `poll_service_test.go`, `polls_test.go` (sqlite), httpapi cabinet/register tests.

**Interfaces — Produces:**
- `Poll.EntranceIDs []int64`; `PollInput.EntranceIDs *[]int64` (change key `entranceIds`); stored in `polls.entrances`; JSON `entranceIds` (admin) and the cabinet poll's `houses` list gains "<house> · <entrance label>" lines.
- Eligibility: `limited := len(HouseIDs) > 0 || len(EntranceIDs) > 0`; a residency counts when `!limited || HouseIDs ∋ r.HouseID || (r.EntranceID != 0 && EntranceIDs ∋ r.EntranceID)`. Community premises count only when not limited (as today).
- Validation: unknown entrance id → `entranceIds: invalid`.
- `residencyDTO`, `premiseHitDTO`, cabinet `Home` + `entranceNumber: number|null`, `entranceName: string`.

- [ ] **Step 1: Failing tests** — **RF5** `TestEligibleEntrances` (entrance only → its residents vote, others not; house 1 + entrance 2 of house 3 → union; no limits → everyone as today); `TestPollEntranceValidation`; sqlite poll round-trip of `EntranceIDs`; register search hit and cabinet home carry `entranceNumber`.
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `go test -race ./...` PASS.
- [ ] **Step 5:** Commit `Premises: entrance in labels, cabinet and poll eligibility`.

### Task 7: Web — types, labels, rules panel with entrances and exceptions

**Files:** Modify `web/src/api/types.ts`, `api/stock.ts`, `lib/premises.ts`, `pages/admin/stock/RulesPanel.tsx`, `ApplyPreview.tsx`; Create `pages/admin/stock/RuleExceptions.tsx`; locales; Test `lib/premises.test.ts`, `pages/admin/stock/Stock.test.tsx`, `src/test/fixtures.ts`.

**Interfaces — Produces (TS):**
```ts
interface Entrance { id: number; houseId: number; number: number; name: string; premises: number; houseName?: string }
Premise/Residency/PremiseHit/Home + entranceNumber: number | null; entranceName: string  (Premise also entranceId)
PremiseRule + entranceFrom: number | null; entranceTo: number | null; exceptions: { entrance: number | null; floor: number; count: number }[]
StockView + entrances: Entrance[]; ApplyPlan + newEntrances: number[]
entranceLabel(t, e: { number: number; name: string }, inline = false): string // name, else t('premise.entrance' | 'premise.entranceInline', { n })
premisePlace(t, p) // "Будинок 2 · під'їзд 2 · кв. 17" when entranceNumber is set; unchanged otherwise
generate(rule): { entrance: number | null; floor: number; number: string }[] // mirrors GenerateStock (no skips)
ruleSummary(rules)  // now honours entrances and exceptions
entranceRanges(rules): { entrance: number; ranges: string[] }[] // "11–19" per rule touching it, by entrance
```
RulesPanel row: inputs floors from/to, per floor, type, prefix, first number, **entrances from / to** (`SimpleGrid cols={{ base: 2, xs: 4, md: 8 }}`), then `RuleExceptions`: rows "entrance · floor · premises" (entrance input only when the rule has entrances; NumberInputs size xs; trash icon), "+ Exception" button (defaults: first entrance, first floor, `perFloor - 1` ≥ 0). Under the summary, one line per entrance: "Під'їзд 2: 11–19" (`data-testid="entrance-ranges"`). `nextRule` copies the last rule's entrance range. Preview blocked while an exception is incomplete. ApplyPreview: a line "New entrances: 1, 2, 3, 4" when `newEntrances` is not empty; updated lines mention the entrance change.

- [ ] **Step 1: Failing tests** — `premises.test.ts`: `generate` of the 4-entrance rule + exception {2,1,1} gives "11" alone on floor 1 of entrance 2 and "20" first of entrance 3; `entranceRanges` → `[{1,['1–10']},{2,['11–19']},{3,['20–29']},{4,['30–39']}]`; `ruleSummary` apartments 39; `premisePlace` with entrance name "Секція А" → "Будинок 1 · Секція А · кв. 5"; without entrance unchanged. `Stock.test.tsx`: setting entrances 1–4 and adding an exception shows "Під'їзд 2: 11–19"; Preview posts `entranceFrom: 1, entranceTo: 4, exceptions: [{entrance: 2, floor: 1, count: 1}]`; preview dialog lists new entrances.
- [ ] **Step 2:** `cd web && npx vitest run src/lib/premises.test.ts src/pages/admin/stock` → FAIL.
- [ ] **Step 3:** Implement. **Step 4:** PASS + `npx tsc --noEmit`.
- [ ] **Step 5:** Commit `Premises (web): rules with entrances and exceptions`.

### Task 8: Web — floor grid by entrance, header rename, popover entrance

**Files:** Modify `pages/admin/stock/FloorGrid.tsx`, `FloorGrid.module.css`, `PremiseEditor.tsx`, `StockPage.tsx`, `api/stock.ts` (`useRenameEntrance`, `useDeleteEntrance`, `useEntrances`); Create `pages/admin/stock/EntranceHeader.tsx`; Test `Stock.test.tsx`.

Grid with entrances (`house` has ≥ 1 entrance): a header row (`role="row"`, empty corner + one `role="columnheader"` per group) and per floor one `role="gridcell"` per group: the house's entrances by number (empty ones too, so "+" can add there), then "Без під'їзду" / "No entrance" when a premise with a floor has none. Groups are table cells, so columns line up across floors; a left border separates groups; floor labels stay sticky on the left. The "No floor" row is unchanged. Header = `EntranceHeader`: a button showing `entranceLabel` that opens a popover (same anchored pattern, bottom sheet not needed) with a name input (placeholder = default label), Save, Delete (disabled with a hint when `premises > 0`). "+" in an entrance group creates with that entrance; `nextFreeNumber` looks at the same floor and entrance first. Without entrances the grid renders exactly as today.

PremiseEditor: `Select` "Під'їзд" / "Entrance" (house's entrances + "—" none) when the house has entrances; sends `entranceId` (number or null) only when changed or on create. Defaults gain `entranceId: number | null`. Props gain `entrances: Entrance[]`.

- [ ] **Step 1: Failing tests** — grid with 2 entrances: column headers "Під'їзд 1", "Секція Б"; floor labels appear once per floor; a premise without an entrance sits in the "Без під'їзду" group; clicking a header and saving a name PATCHes `/admin/entrances/2` `{name}`; delete disabled for an entrance with premises; popover's entrance select changes entrance → PATCH body `entranceId: 2`; a house without entrances has no `columnheader` (existing tests unchanged).
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** PASS.
- [ ] **Step 5:** Commit `Premises (web): floor grid by entrance`.

### Task 9: Web — list, card, house stats, import preview, polls, cabinet

**Files:** Modify `PremisesListPage.tsx`, `PremisePage.tsx`, `ImportPreview.tsx`, `pages/admin/HousePage.tsx`, `PollForm.tsx`, `api/polls.ts`, `pages/cabinet/MyHomeCard.tsx`, locales; Tests alongside (`*.test.tsx`).

- List: column "Під'їзд" (entrance label or "—") shown when the community has any entrance (`useEntrances`); filter Select (entrances of the chosen house + "No entrance") shown when the chosen house has entrances; `?entrance=` in the query.
- Card: the editor (card variant) shows the entrance select; header line shows the entrance.
- House page: under the type lines, "Під'їзд 2: 9 квартир, 7 з мешканцями" per entrance when `byEntrance` is not empty.
- Import preview: entrance column/label in lines; a notice "Will create entrances: Будинок 4 · під'їзд 5" from `newEntrances`.
- Poll form: MultiSelect "Під'їзди" (grouped by house: "Будинок 4 · під'їзд 2") next to houses, shown when any entrance exists; hint "Residents of the chosen houses and entrances vote; where it is announced is set by labels".
- Cabinet My home: "під'їзд 2" next to the house name.

- [ ] **Step 1: Failing tests** — list shows entrance column and sends `entrance=3`; house page lists entrances; poll form posts `entranceIds: [3]`; import preview shows new entrances; My home shows "Секція А".
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `npx vitest run`, `npx tsc --noEmit`, `npx oxlint` PASS.
- [ ] **Step 5:** Commit `Premises (web): entrances in list, card, stats, import, polls and cabinet`.

### Task 10: Demo data and layout check

**Files:** Modify `cmd/homelander/demo.go` (houses text EN/UK), `scripts/layout-check.mjs`.

- Demo: a 4th residential house, made-up name/address ("Будинок 4" / "House 4", fictional street), five storeys, rule entrances 1–4, floors 1–5, 2 per floor, start 133+? — use its own numbering from 1, exception entrance 2 floor 1 → 1 premise; entrance 3 named ("Секція В" / "Section C") to show a rename; two residents in it.
- Layout check: shots `stock-entrances` (4-entrance house), `stock-entrances-7` (a house the script creates through the API with 8 entrances × 9 floors × 4, two exceptions), `stock-entrance-rename` (header popover open), `stock-rules-exceptions` (rules panel of the 4-entrance house, exceptions rows visible), `stock-list-entrances` (list filtered by that house), `house-entrances` (house page stats), `poll-new` already covers the form. At 1280 and 375, UK and EN.
- [ ] **Step 1:** `make build && PW_CHANNEL=chrome node scripts/layout-check.mjs` → passes; open every new screenshot and fix what looks wrong (misaligned inputs, clipped headers, wrapping labels).
- [ ] **Step 2:** Commit `Premises: demo house with entrances; layout check covers entrances`.

### Task 11: Docs EN + UK

**Files:** `docs/guide/stock.md`, `docs/uk/guide/stock.md`, polls guide, chats guide (EN + UK), README if it lists stock features.

- Stock guide: entrances (what, rename, delete rule), the rule with entrances and exceptions with a made-up four-entrance five-storey example ("вул. Вигадана, 7"), ranges per entrance, Apply creating entrances and fixing a migrated house, the side-by-side grid, `entrance` import column.
- Polls guide: limiting to entrances (eligibility only; announcing stays with labels).
- Chats guide: labels for one chat shared by two houses, a topic per section, a topic per entrance.
- [ ] **Step 1:** `cd docs && npm run build` (vitepress) passes.
- [ ] **Step 2:** Commit `Docs: entrances`.

### Task 12: Full checks and PR

- [ ] `go vet ./... && golangci-lint run && go test -race ./...`; `cd web && npx oxlint && npx tsc --noEmit && npx vitest run`; vitepress build; layout check.
- [ ] Push, open PR to `main` (squash) with screenshots at 1280/375 (upload to the PR), builder calls listed; leave a hand-over note in the shared notes folder.
