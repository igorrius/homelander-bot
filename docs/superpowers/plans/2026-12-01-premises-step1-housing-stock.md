# Premises register, step 1: housing stock — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the house apartment range with a stored housing stock (premises built from floor rules and hand
edits), migrate every residency and poll ballot onto it, and move registration, residencies, polls, penalties,
cabinet, stats and the public counts onto premises.

**Architecture:** One forward SQL migration (`0018_premises.sql`) builds `premises` from the ranges, rebuilds
`houses` and `residencies` without the range columns, rewrites poll unit keys `h<h>a<n>` → `p<id>` and keeps the
old keys in `premise_legacy_units` for bot buttons already sent; count checks abort it on any loss. A new
`domain.StockService` owns premises, rules and Apply (a pure diff function plus one transaction); every other
service reads premises through `Residency`'s derived fields. The web gets a stock page (house chips, rules panel,
floor grid with an anchored popover / bottom sheet), a premises list, a premise card and a shared premise picker.

**Tech Stack:** Go 1.x, SQLite (modernc, STRICT tables), React 19 + Mantine 9 + TanStack Query, Vitest,
Playwright (root `package.json`), VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-01-premises-register-design.md` (§4–§7, §9, §12–§15, §16 calls 1–6,
12–13, §17.2). Areas, property, documents are not in this step.

## Global Constraints

- Premise types: `apartment`, `nonresidential`, `technical`, `parking`, `storage`. Origins: `rule`, `manual`, `migrated`.
- Floors may be negative, never 0; `NULL` only for migrated premises (and hand-made ones the admin leaves empty).
- `number` is text, trimmed, 1–16 runes, unique within its house; among community-level premises (no house) too.
- House `kind`: `residential` (default) | `other`; `other` houses are never offered as a house at registration,
  but their premises are found by the picker.
- Registration picker: types `apartment`, `nonresidential`, `parking`, `storage` (not `technical`); at most 20
  matches; query ≥ 1 character; returns house name, number, type only; rate limited like other public endpoints.
- Poll setting "premise types that vote" (apartment mode): default `["apartment","nonresidential"]`; existing polls
  get it; community-level premises vote only in polls with no house filter.
- Public `premises.stats`: counts by type per house and total; no numbers, no occupancy. Same item for MCP.
- All colouring of the grid is admin-only. The page never scrolls sideways; the grid scrolls inside its card.
- Audit actions: `premise.created`, `premise.updated` (before/after), `premise.deleted`, `premises.rules_applied`
  (counts).
- Repo is public: demo/fixtures/docs use invented names, phones and addresses only.
- Docs EN + UK with the feature; code and docs in English; chat with the owner in Ukrainian.

## Review Focus

1. **A residency or ballot outside the old range** (data the old UI should have refused): the migration creates a
   premise for it and keeps it; test `TestMigrationPremisesKeepsOutOfRange`.
2. **An old ballot button pressed after the upgrade** (`poll:v:<poll>:h1a5:…`): it votes for the mapped premise;
   test `TestPollButtonLegacyUnitKey` in `poll_bot_test.go`.
3. **Two rules that produce the same number** (overlapping ranges): Apply refuses with `rules: overlap` naming the
   number instead of silently dropping one; test `TestPlanApplyOverlap`.
4. **Removing a premise that has residents or ballots** (by hand or by Apply): refused / listed as kept with the
   reason; tests `TestDeletePremiseInUse`, `TestPlanApplyKeepsInUse`.
5. **A 500-premise migrated "No floor" row and a 26-floor house at 375 px**: no sideways page scroll, the popover
   stays in view; covered by the layout check on demo data (demo has a migrated-style leftover house).

---

## File structure

Backend
- `internal/storage/sqlite/migrations/0018_premises.sql` — schema + data migration (Task 1).
- `internal/domain/premise.go` — types, `PremiseSortKey`, rule generation, `PlanApply` (pure) (Task 2).
- `internal/domain/stock_service.go` — `StockService`: CRUD, Apply, search, stats data item (Task 4).
- `internal/storage/sqlite/premises.go` — `Premises` repo (Task 3).
- `internal/domain/house.go`, `catalog_service.go`, `users_service.go`, `penalty_people.go` — house kind,
  residency on premise (Task 5).
- `internal/domain/poll*.go`, `internal/storage/sqlite/polls.go` — premise units, premise types (Task 6).
- `internal/httpapi/premises.go` (new), `admin.go`, `dto.go`, `public.go`, `cabinet.go`, `polls.go`,
  `penalties_issue.go` — HTTP (Task 7).
- `locales/*.yaml` (bot texts) — premise labels (Task 6).

Web
- `web/src/api/stock.ts` — hooks for stock, premises, apply, search (Task 8).
- `web/src/lib/premises.ts` — labels, next free number, rule summary (Task 8).
- `web/src/components/PremisePicker.tsx` — capped search picker (Task 9).
- `web/src/pages/admin/stock/StockPage.tsx`, `RulesPanel.tsx`, `ApplyPreview.tsx`, `FloorGrid.tsx`,
  `PremiseEditor.tsx`, `PremisesListPage.tsx`, `PremisePage.tsx` (Task 10).
- Rewires: `RegisterPage`, `ResidencyEditor`, `HouseForm`, `HousesPage`, `HousePage`, `UsersPage`, `UserCardPage`,
  `ApplicationList`, `PenaltyIssuePage`, `PollForm`, `PollPage` (admin + cabinet), `MyHomeCard`, `SiteHeader`,
  `HomePage`/`Quarter` options (Task 9, 11).

Tooling and docs
- `cmd/homelander/demo.go` — realistic stock (Task 12).
- `scripts/layout-check.mjs`, `Makefile` `layout`, `.github/workflows/ci.yml` job `layout` (Task 12).
- `docs/guide/stock.md`, `docs/uk/guide/stock.md`, people/cabinet/polls pages, `docs/upgrading.md` (+ uk),
  `docs/.vitepress/config.*`, README(.uk) (Task 13).

---

### Task 1: Migration from ranges

**Files:** Create `internal/storage/sqlite/migrations/0018_premises.sql`; Test `internal/storage/sqlite/migrate_premises_test.go`.

**Interfaces — Produces (schema):**
- `houses(id, name, address, latitude, longitude, floors, kind TEXT NOT NULL DEFAULT 'residential' CHECK IN
  ('residential','other'), sort_order, archived)` — no `apartment_from/to`.
- `premises(id, house_id NULL REFERENCES houses(id), floor INTEGER NULL CHECK (floor <> 0), number TEXT NOT NULL,
  type TEXT CHECK IN (5 types), sort_key TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '', origin TEXT CHECK IN
  ('rule','manual','migrated'), rule_id INTEGER NULL REFERENCES premise_rules(id) ON DELETE SET NULL, created_by,
  updated_by, created_at, updated_at, UNIQUE(house_id, number))`; partial unique index on `number WHERE house_id
  IS NULL`; index `(house_id, floor, sort_key)`.
- `premise_rules(id, house_id NOT NULL REFERENCES houses(id) ON DELETE CASCADE, floor_from, floor_to, per_floor,
  type, prefix, start, sort_order)`.
- `premise_rule_skips(rule_id REFERENCES premise_rules(id) ON DELETE CASCADE, number, PRIMARY KEY(rule_id, number))`.
- `premise_legacy_units(unit TEXT PRIMARY KEY, premise_id REFERENCES premises(id) ON DELETE CASCADE)` — `h<h>a<n>`.
- `residencies(id, user_id, premise_id NOT NULL REFERENCES premises(id), status_id, created_at,
  UNIQUE(user_id, premise_id))`, index on `premise_id`.
- `polls.premise_types TEXT NOT NULL DEFAULT '["apartment","nonresidential"]'`.

Order inside the file (one transaction, foreign keys on): create `houses_new` and copy; create rules/premises
referencing `houses_new`; insert migrated premises from every range (recursive CTE), then `INSERT OR IGNORE` for
residencies and poll units (`poll_ballots`, `poll_changes`, `poll_messages`) outside the ranges; fill
`premise_legacy_units`; build `residencies_new`; rewrite poll units; count checks through a throwaway table with
`CHECK (ok = 1)`; drop `residencies`, drop `houses`, rename `*_new`; recreate indexes. Migrated `sort_key` =
`printf('%010d', n)` (matches `PremiseSortKey` for plain numbers).

- [ ] **Step 1: Write failing tests** using `upTo(t, 17)` to build an old database, then apply all:
  - `TestMigrationPremisesFromRanges`: houses 1–72 and 73–80 → 80 premises, all `migrated`, `type=apartment`,
    floor NULL, numbers `"1"`…; houses have `kind='residential'`, no `apartment_from` column.
  - `TestMigrationPremisesResidenciesAndBallots`: 3 residencies, 2 ballots, 3 changes, 2 ballot messages (one with
    unit `""`) → counts equal before/after; every residency's premise has the same house and number; units are
    `p<id>` of that premise; `premise_legacy_units` maps `h1a5` → that id; polls get the default premise types.
  - `TestMigrationPremisesKeepsOutOfRange`: residency in apartment 1000 of a 1–72 house and a ballot `h1a999` →
    premises `1000` and `999` exist in house 1, nothing lost.
- [ ] **Step 2:** `go test ./internal/storage/sqlite/ -run TestMigrationPremises` → FAIL (no such table).
- [ ] **Step 3:** Write `0018_premises.sql` as above.
- [ ] **Step 4:** Same command → PASS; `TestEmbeddedMigrationsApply` PASS.
- [ ] **Step 5:** Commit `feat: migrate apartment ranges to premises`.

(Other packages stop compiling against the old columns until Tasks 3–7; commit them together if needed.)

### Task 2: Premise domain: sort key, rules, Apply plan

**Files:** Create `internal/domain/premise.go`, `internal/domain/premise_test.go`.

**Interfaces — Produces:**
```go
type PremiseType string   // PremiseApartment, PremiseNonresidential, PremiseTechnical, PremiseParking, PremiseStorage
var PremiseTypes []PremiseType               // in that order
type PremiseOrigin string // OriginRule, OriginManual, OriginMigrated
type HouseKind string     // HouseResidential, HouseOther
type Premise struct { ID, HouseID int64 /*0 = community*/; Floor *int; Number string; Type PremiseType; SortKey, Notes string;
    Origin PremiseOrigin; RuleID *int64; CreatedBy, UpdatedBy *int64; CreatedAt, UpdatedAt time.Time; Residents int /*read-only*/ }
type PremiseRule struct { ID, HouseID int64; FloorFrom, FloorTo, PerFloor int; Type PremiseType; Prefix string; Start, SortOrder int }
func PremiseSortKey(number string) string    // prefix + 10-digit zero-padded first digit run + rest; "512"→"0000000512"
func GenerateStock(rules []PremiseRule, skips map[int64][]string) ([]Premise, error) // ValidationError rules:overlap / out_of_range
type PremiseChange struct { Before, After Premise }
type KeptPremise struct { Premise Premise; Reason string } // "manual" | "in_use"
type ApplyPlan struct { Create []Premise; Update []PremiseChange; Remove []Premise; Kept []KeptPremise }
func PlanApply(generated, current []Premise, inUse map[int64]bool) ApplyPlan
```
Rule semantics: floors `from..to` ascending, 0 skipped; `per_floor` numbers per floor; numbers `prefix + (start+i)`
continue across floors; skipped numbers of a rule are not generated. Limits: `|floor| ≤ 200`, `1 ≤ per_floor ≤ 100`,
`start ≥ 0`, prefix ≤ 8 runes, ≤ 20 rules, ≤ 5000 generated. PlanApply matches by number among `rule`/`migrated`
rows only; a `manual` row with a generated number → Kept "manual"; matched rows whose floor/type/origin/rule differ
→ Update (After has `origin=rule`); unmatched `rule`/`migrated` rows → Remove, or Kept "in_use".

- [ ] **Step 1: Failing tests:** `TestPremiseSortKey` ("512"→"0000000512", "12а"→"0000000012а", "Н-3"→"Н-0000000003",
  "П"→"П"); `TestGenerateStockContinuesAcrossFloors` (floors 3–4 × 6 from 470 → 3rd 470–475, 4th 476–481);
  `TestGenerateStockSkipsFloorZeroAndSkips` (−2..1 × 2 = 6 premises on −2,−1,1; skip "П-3" absent);
  `TestPlanApplyOverlap` (two rules both make "5" → ValidationError field `rules`, code `overlap`);
  `TestPlanApplyDiff` (migrated "470" no floor → Update to floor 3; migrated "900" → Remove; manual "1000" not
  touched; manual "471" → Kept manual; new "481" → Create); `TestPlanApplyKeepsInUse`.
- [ ] **Step 2:** `go test ./internal/domain -run 'Premise|GenerateStock|PlanApply'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit `feat: premise rules and apply plan`.

### Task 3: Premises repository; houses and residencies on the new schema

**Files:** Create `internal/storage/sqlite/premises.go`, `premises_test.go`; Modify `houses.go`, `users.go`
(search), `repos.go`, `internal/domain/house.go`, `users_service.go` (Repos), `houses_test.go`.

**Interfaces — Produces:**
```go
// domain
type House struct { ...; Kind HouseKind } // ApartmentFrom/To removed
type Residency struct { ID, UserID, PremiseID, StatusID int64; CreatedAt time.Time
    // derived on read: HouseID int64 (0 = community), Number string, PremiseType PremiseType, Floor *int }
type HouseStats struct { People int; ByResidencyStatus map[int64]int; ByUserStatus map[UserStatus]int;
    ByType map[PremiseType]TypeCount } ; type TypeCount struct { Total, WithResidents int }
type PremiseFilter struct { HouseID *int64 /*0 = community*/; Floor *int; Type *PremiseType; Occupied *bool;
    Query string; Types []PremiseType; ActiveHousesOnly bool; Limit, Offset int }
type PremiseResident struct { User User; Residency Residency }
type PremiseRepo interface {
    Create(ctx, *Premise) error; Update(ctx, *Premise) error; Delete(ctx, id int64) error
    Get(ctx, id int64) (Premise, error); ByHouse(ctx, houseID int64) ([]Premise, error) // 0 = community; with Residents
    List(ctx, PremiseFilter) ([]Premise, int, error) // by house sort, floor, sort_key
    GetMany(ctx, ids []int64) (map[int64]Premise, error)
    InUse(ctx, ids []int64) (map[int64]bool, error)  // residencies, poll ballots/changes
    Residents(ctx, premiseID int64) ([]PremiseResident, error)
    Rules(ctx, houseID int64) ([]PremiseRule, error); SaveRules(ctx, houseID int64, rules []PremiseRule) ([]PremiseRule, error)
    Skips(ctx, houseID int64) (map[int64][]string, error); AddSkip(ctx, ruleID int64, number string) error
    CountByHouse(ctx) (map[int64]map[PremiseType]int, error) // active houses + community(0)
    MaxFloor(ctx) (map[int64]int, error)
    LegacyUnit(ctx, key string) (int64, error) // ErrNotFound when unknown
}
```
`HouseRepo` loses `ResidenciesOutside` and `Residents`; `Repos` gains `Premises PremiseRepo`. A duplicate number
maps to `ErrConflict`. User search: a token matches users living in a premise with that exact number (and house
when filtered).

- [ ] **Step 1: Failing tests** (`premises_test.go`): create/get/update/delete; duplicate number in a house and among
  community premises → `ErrConflict`; `List` filters (house, community, floor, type, occupied, query prefix) and
  total; `InUse` true for a premise with a residency or a ballot `p<id>`; `SaveRules` keeps ids of existing rules
  and deletes missing ones (their skips go); `CountByHouse`; `LegacyUnit`. Update `houses_test.go` for kind and
  `Stats.ByType`.
- [ ] **Step 2:** `go test ./internal/storage/sqlite/` → FAIL.
- [ ] **Step 3:** Implement; residency reads join `premises` for the derived fields.
- [ ] **Step 4:** `go test ./internal/storage/sqlite/` → PASS.
- [ ] **Step 5:** Commit `feat: premises repository`.

### Task 4: StockService

**Files:** Create `internal/domain/stock_service.go`, `stock_service_test.go`; Modify `audit.go`, `cmd/homelander/main.go`.

**Interfaces — Produces:**
```go
type StockService struct { R Repos; Now Clock; Data *DataService }
type PremiseInput struct { HouseID *int64; Floor *int; Number *string; Type *PremiseType; Notes *string }
func (s *StockService) Ensure(ctx) error                       // premises.stats item + refresh
func (s *StockService) HouseStock(ctx, houseID int64) (StockView, error) // StockView{House *House; Rules []PremiseRule; Premises []Premise}
func (s *StockService) Apply(ctx, houseID int64, rules []PremiseRule, dryRun bool, a Actor) (ApplyPlan, error)
func (s *StockService) CreatePremise(ctx, in PremiseInput, a Actor) (Premise, error)
func (s *StockService) UpdatePremise(ctx, id int64, in PremiseInput, a Actor) (Premise, error)
func (s *StockService) DeletePremise(ctx, id int64, a Actor) error   // ErrConflict "in_use"
func (s *StockService) Premise(ctx, id int64) (Premise, []PremiseResident, error)
func (s *StockService) List(ctx, PremiseFilter) ([]Premise, int, error)
func (s *StockService) Search(ctx, q string, types []PremiseType, limit int) ([]PremiseHit, error) // PremiseHit{Premise; HouseName string}
const StockOwner = "core:premises"; const PremisesStatsKey = "premises.stats"
```
Hand edit of number/type/floor on a `rule`/`migrated` premise → `manual`, `RuleID=nil`. Deleting a `rule` premise
adds a skip. Validation fields: `number` (`required`, `too_long`, `taken`), `floor` (`out_of_range` for 0 or
|f|>200), `type` (`invalid`), `houseId` (`invalid`). Every write refreshes `premises.stats` (columns `house`,
`apartment`, `nonresidential`, `technical`, `parking`, `storage`, `total`; one row per active house with premises,
one "" row for community premises, one `*` total row), visibility public.

- [ ] **Step 1: Failing tests:** `TestApplyDryRunWritesNothing`, `TestApplyCreatesAndAudits` (one
  `premises.rules_applied` entry with counts), `TestApplyRemovesMigratedLeftovers` (470–1000 migrated + rules
  470–580 + manual 1000 → 419 removed, resident's premise kept), `TestEditMakesManual`, `TestDeletePremiseInUse`,
  `TestDeleteRulePremiseRemembersSkip`, `TestSearchCapsAndTypes` (25 matches → 20; no technical),
  `TestPremisesStatsItem` (public, counts only, no number column).
- [ ] **Step 2:** `go test ./internal/domain -run 'Apply|Premise|Search|PremisesStats'` → FAIL.
- [ ] **Step 3:** Implement; wire in `main.go` and call `Ensure` at startup.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `feat: stock service`.

### Task 5: Houses, registration, residencies, penalties on premises

**Files:** Modify `catalog_service.go`, `users_service.go`, `penalty_people.go`, tests `catalog_service_test.go`,
`registration_test.go`, `users_service_test.go`, `testenv_test.go`.

**Interfaces:** `Application{...; PremiseID int64}` (HouseID/Apartment removed); `checkResidency(ctx, v, premiseID,
statusID, forRegistration bool)` — registration refuses `technical` premises and premises of archived houses
(`premiseId: invalid`); `ApartmentResidents` removed; `PersonHit.Premise string` (number) replaces `Apartment`;
house kind validated (`kind: invalid`).

- [ ] **Step 1:** Update tests: registration with `PremiseID`; technical premise refused; duplicate residency →
  `premiseId: taken`; house create with kind `other`.
- [ ] **Step 2:** `go test ./internal/domain` → FAIL. **Step 3:** Implement. **Step 4:** PASS.
- [ ] **Step 5:** Commit `feat: residencies on premises`.

### Task 6: Polls on premises

**Files:** Modify `poll.go`, `poll_service.go`, `poll_read.go`, `poll_bot.go`, `poll_render.go`,
`internal/storage/sqlite/polls.go`, `locales/*`; tests in `poll_*_test.go`, `polls_test.go`.

**Interfaces:** `PollUnit{PremiseID, UserID int64}`; `Key()` → `p<id>`/`u<id>`; `ParsePollUnit` accepts those;
`(s *PollService) unit(ctx, key string) (PollUnit, error)` also maps a legacy `h<h>a<n>` via
`Premises.LegacyUnit`; `Poll.PremiseTypes []PremiseType` and `PollInput.PremiseTypes *[]PremiseType` (default
apartment + nonresidential; validation `premiseTypes: required|invalid` in apartment mode); `UnitBallot{Unit;
HouseName, Number string; Type PremiseType; ...}`; `HouseTurnout.HouseID` 0 = community. Bot text key
`polls.ballot.flat` takes `House` and `Premise` (localized `premise.label.<type>` with `Number`).

- [ ] **Step 1: Failing tests:** `TestEligibleByPremiseType` (parking not voting by default; voting when chosen),
  `TestEligibleCommunityPremiseOnlyWithoutHouseFilter`, `TestPollButtonLegacyUnitKey`, unit key round trip.
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `go test ./internal/... ./cmd/...` PASS.
- [ ] **Step 5:** Commit `feat: polls vote by premise`.

### Task 7: HTTP API

**Files:** Create `internal/httpapi/premises.go`, `premises_test.go`; Modify `admin.go`, `dto.go`, `public.go`,
`cabinet.go`, `polls.go`, `penalties_issue.go`, `server.go`, existing tests.

Routes (admin unless noted):
- `GET /api/v1/admin/stock/{house}` (`{house}` = id or `common`) → `{house|null, rules, premises}`.
- `POST /api/v1/admin/houses/{id}/premises/apply` `{rules, dryRun}` → `{create, update, remove, kept, counts}`.
- `GET /api/v1/admin/premises?houseId=&common=1&floor=&type=&occupied=&q=&page=&pageSize=` → page.
- `POST /api/v1/admin/premises`, `GET|PATCH|DELETE /api/v1/admin/premises/{id}` (GET has residents).
- `GET /api/v1/public/premises?q=` (rate-limited, ≤ 20, `{id, houseId, houseName, number, type}`).
- `register` takes `premiseId`; `options` houses `{id, name, kind, floors}` with floors = manual or stock max.
- DTOs: residency `{id, premiseId, number, type, floor, houseId|null, houseName, statusId, statusNames}`; house
  `{..., kind, premises}` (count); house stats `{people, byResidencyStatus, byUserStatus, byType}`; cabinet home
  `{..., number, type, floor}`; poll ballots and turnout carry `number`/`type`/`houseId|null`; penalty hit `premise`.
- Poll ballots filter `house=0` = community.

- [ ] **Step 1: Failing tests:** apply dry run then apply; premise CRUD 409 in use; public search caps at 20, has no
  occupancy fields and is rate limited (429); register with `premiseId`; non-admin gets 403 on stock.
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** `go test ./...` PASS, `go vet ./...`, `golangci-lint run`.
- [ ] **Step 5:** Commit `feat: premises API`.

### Task 8: Web API layer and helpers

**Files:** Create `web/src/api/stock.ts`, `web/src/lib/premises.ts`, `web/src/lib/premises.test.ts`; Modify
`web/src/api/types.ts`, `admin.ts`, `public.ts`, `polls.ts`, `cabinet.ts`, `penalties.ts`, `test/fixtures.ts`;
delete `web/src/lib/apartments.ts`.

**Interfaces — Produces:** types `PremiseType`, `Premise`, `PremiseRule`, `ApplyPlan`, `StockView`, `PremiseHit`;
hooks `useStock(houseKey)`, `useApplyRules(houseId)`, `usePremises(filter)`, `usePremise(id)`,
`useCreatePremise()`, `useUpdatePremise()`, `useDeletePremise()`, `searchPublicPremises(q)`,
`searchAdminPremises(q)`; helpers `premiseLabel(t, {number,type})`, `nextFreeNumber(premises, floor)`,
`ruleSummary(rules)` → `Record<PremiseType, number>`.

- [ ] Tests for `nextFreeNumber` (floor 3 has 470–475 → "476"; empty floor → house max + 1; prefix kept "П-15") and
  `ruleSummary` (floors −2..−1 × 8 parking = 16) → FAIL → implement → PASS → commit `feat(web): stock api`.

### Task 9: Premise picker, registration and residency editor

**Files:** Create `web/src/components/PremisePicker.tsx`; Modify `RegisterPage.tsx`(+test), `ResidencyEditor.tsx`,
`UserCardPage.tsx`(+test), locales.

Picker: Mantine `Select` searchable, server results for the debounced (250 ms) query, ≥ 1 char, keeps the chosen
option, labels "House · кв. 512" (community: "Common · …"), `nothingFoundMessage`.

- [ ] Test: typing "51" calls the search and choosing an option submits `premiseId`; no house select on the page →
  FAIL → implement → PASS → commit `feat(web): premise picker`.

### Task 10: Stock pages

**Files:** Create `web/src/pages/admin/stock/*` (see file structure) with tests `StockPage.test.tsx`,
`PremisePage.test.tsx`; Modify `App.tsx` routes, `AdminLayout.tsx` nav ("Housing stock"), locales.

Routes: `/admin/stock` (redirects to the first house), `/admin/stock/:house`, `/admin/stock/list`,
`/admin/premises/:id`. Grid: rows floors desc, "No floor" row last (wraps), each row ends with "+"; cells show number,
manual corner mark; colour by type (default) / registration; legend; Mantine `Popover` anchored to the clicked cell
(`middlewares: flip, shift`, within the viewport) on ≥ 768 px, bottom `Drawer` below; editor fields number (taken
check against the loaded house), type, floor, notes; Save / Remove / Card. Rules panel: rows of inputs, "+ Rule",
delete, live summary, "Preview changes" → modal with four collapsible lists (paginated 20) and "Apply".

- [ ] Tests: clicking a cell opens the editor anchored to it and Save sends PATCH; "+" proposes the next number and
  Esc creates nothing; preview shows counts and Apply posts `dryRun:false` → FAIL → implement → PASS → commit.

### Task 11: Remaining web rewires

`HouseForm` (kind select, no range), `HousesPage` (premises count), `HousePage` (stats by type, link to the grid; the
apartment drawer goes), `UsersPage`, `ApplicationList`, `PenaltyIssuePage`, `PollForm` (premise types
`MultiSelect` in apartment mode), admin `PollPage` (house filter incl. "Common", unit labels), cabinet
`PollPage`, `MyHomeCard`, `SiteHeader`, `HomePage` (options without range). Update their tests. Commit.

### Task 12: Demo stock and the layout check

**Files:** Modify `cmd/homelander/demo.go` (+`demo_test.go`); Create `scripts/layout-check.mjs`; Modify `Makefile`
(`layout` target: build + node script), `.github/workflows/ci.yml` (job `layout`: setup-go, setup-node, build web +
binary, `npm ci`, `npx playwright install --with-deps chromium`, `node scripts/layout-check.mjs`, upload
screenshots artifact).

Demo stock: three sections with rules (section 1: floors −1 parking `П-`, 1–2 nonresidential `Н-`, 3–9 apartments;
section 2: floor 1 nonresidential, 2–16 apartments, plus a manual apartment on technical floor 17; section 3: floors
1–12 apartments with one shop on floor 1 as a manual nonresidential), a parking building (`kind=other`, floors −2..−1
parking + technical room) and a community-level boiler room; residents on premises.

Layout check: starts `./homelander demo`, logs in as admin/resident via the printed cookies, visits at 1280×800 and
375×812: `/admin/stock/<each house>`, `/admin/stock/common`, `/admin/stock/list`, `/admin/premises/<id>`, the grid
popover (click a cell), the apply preview, `/admin/houses/<id>`, `/admin/users`, `/admin/users/<id>`,
`/admin/applications`, `/admin/modules/polls/new`, `/register` with the picker open, `/my`. Fails when
`scrollWidth > clientWidth` or an element's box leaves its `.mantine-Card-root` (ignoring descendants of an
`overflow-x: auto|scroll|hidden` box inside the card) or the popover leaves the viewport. Saves
`layout-check/<lang>/<name>-<width>.png`.

- [ ] Run `make layout` → passes; look at every screenshot; commit `test: layout check in CI`.

### Task 13: Docs

`docs/guide/stock.md` + `docs/uk/guide/stock.md` (houses and kinds, rules, Apply and its preview, the grid and the
popover, list and card, who sees what, public `premises.stats`); update `people.md` (registration picker, residency
editor), `cabinet.md` (My home), `polls.md` (premise types), `site.md` (premises.stats), `upgrading.md` (+uk)
"Upgrading to the housing stock" (back up first; the upgrade migrates ranges; then per house add rules and Apply,
which assigns floors and removes empty leftovers); sidebar entries; README(.uk) feature list. Commit.

### Task 14: Verification and PR

`go test -race ./...`, `go vet ./...`, `golangci-lint run`, `cd web && npm run lint && npm run typecheck && npm test
&& npm run build`, `make layout`; a migration rehearsal on a demo-like database with ranges, residencies and ballots
(counts before = after, printed in the PR). Open the PR to `main` with screenshots at 1280/375.
