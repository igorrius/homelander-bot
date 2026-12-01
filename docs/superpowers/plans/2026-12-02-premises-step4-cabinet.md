# Premises register, step 4: cabinet submissions — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A resident submits ownership documents and powers of attorney for their premises from the cabinet "My home"; an admin checks them in the existing verification queue; the bot tells the resident the result.

**Architecture:** No parallel records. A submission is an ordinary `ownerships` / `powers_of_attorney` row (state `pending`) made through the Property module's own create, upload and link code, marked `source = 'cabinet'` (migration 23). A new `PropertyService` file (`property_cabinet.go`) adds the resident-facing calls with their own checks (own premise, active user, limits, no leaks); `checkOwnership` / `checkPOA` queue a bot message to the submitter in the same transaction as the verify / reject.

**Tech Stack:** Go (domain, sqlite, httpapi), SQLite migration, React + Mantine + TanStack Query, vitest, Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-01-premises-register-design.md` — §11 (this step), §6, §10.1–§10.2, §12, §14, §15, §16 call 9.

## Global Constraints

- Files: PDF / JPEG / PNG / WebP, sniffed by bytes, 10 MB each, 1–5 per submission (call 9); the same checks as the admin upload (`SniffDocument`, `MaxDocumentSize`).
- Residents see their own records and documents (names only) and, for each premise they co-own, only "verified X of Y owners" — never other owners' names, shares or documents (§6).
- Cabinet submissions are audited with the resident as the actor (§14).
- Only when the Property module is on; hidden in the cabinet otherwise.
- Dates in the UI in the interface language's format (`DayInput`, `formatDay`), never a native mm/dd/yyyy input.
- Every new screen at 1280 and 375 px in UK and EN in `scripts/layout-check.mjs`; no sideways scroll, nothing out of its card.
- Public repo: no real names, phones or addresses in demo data, tests or docs.
- Docs EN + UK with the feature: cabinet guide, Property guide, bot messages.

## Builder calls (for the PR description)

1. **Source mark.** `ownerships.source` / `powers_of_attorney.source` (`admin` | `cabinet`, default `admin`). The queue marks cabinet ones; the bot notifies `created_by` only for `cabinet` records.
2. **Owner party for "I am an owner".** The user's own party: the oldest `property_owners` row with `user_id = me` and kind person; none → a new person party named after the user (first + last name), linked to them (`owner.created` with the resident as actor).
3. **Grantor of a power of attorney.** The resident types the owner's name. If an owner of a record on that premise has the same name (spaces folded, case ignored), that party is used; otherwise a new person party (not linked to a user) is made. The cabinet does not require the grantor to have an ownership record (an owner abroad may not be recorded yet); the queue warns the admin when they have none (`grantorOwns = false`). The representative is the resident (`rep_user_id`).
4. **Who may submit.** An active user, for a premise of one of their residencies. One pending submission per premise and kind per user (`already_pending`); no ownership submission while their party holds a current verified ownership of the premise (`already_verified`).
5. **Limits.** Per user: 5 submissions an hour and 20 a day (in-memory limiter, like the other limits), and at most 10 pending submissions at once (database, survives restarts).
6. **Withdraw.** Only the resident's own `cabinet` record while `pending`; the row is deleted like an admin delete, audited as `ownership.withdrawn` / `poa.withdrawn` with the resident as actor. Its documents stay with the premise, unlinked (documents are removed only by an admin, §10.2).
7. **Co-owners summary.** Shown on a premise where the user's party has a current verified ownership and the premise has at least 2 current owners (not rejected): "verified X of Y owners", counted by owner party.
8. **"Own" records.** Ownerships of parties linked to the user, and powers of attorney with `rep_user_id = me`, on any premise (also ones an admin entered), current and past; premises with records but no residency are listed after the homes, without "Submit".
9. **Document kind.** "I am an owner" picks the kind (extract / contract / inheritance / other; default extract); a power of attorney is always `poa`.
10. **Notification.** On verify and reject of a `cabinet` record, in the submitter's language (`I18n.Pick(user.Locale, site default)`), with a button to `/my` when the public URL is https; through `Notifier.SendToUser` inside the same transaction.

## Review Focus

1. A resident probing ids: GET/DELETE of another user's record, POST for a premise they do not live in → 404 / 422 and nothing changes (Task 3, Task 4 tests).
2. A failed submission halfway (third file has a bad type) → no record, no owner party, no document rows, no files left in the store (Task 3 `TestSubmitRollsBackFiles`).
3. Module turned off → every cabinet property route answers like the admin ones (module off) and the cabinet block is hidden (Task 4, Task 6 tests).
4. A user without a linked messenger or with locale `en` → verify still succeeds; the message is in English or simply not queued (Task 5 tests).
5. The co-owner summary on a premise with a rejected or closed record of someone else → not counted; names never in the JSON (Task 3 `TestMineHidesOthers`, Task 4 HTTP leak test greps the body for the other owner's name).

---

### Task 1: Migration 23 — record source

**Files:**
- Create: `internal/storage/sqlite/migrations/0023_property_source.sql`
- Modify: `internal/domain/property.go` (`RecordSource`, `recordCheck.Source`), `internal/storage/sqlite/property.go` (`checkCols`, scan, insert)
- Test: `internal/storage/sqlite/property_test.go`

**Interfaces:**
- Produces: `type RecordSource string`; `RecordFromAdmin = "admin"`, `RecordFromCabinet = "cabinet"`; `recordCheck.Source RecordSource` (empty on create means admin); repo methods `OwnersByUser(ctx, userID) ([]Owner, error)` (oldest first), `OwnershipsByUser(ctx, userID) ([]Ownership, error)` (ownerships of parties linked to the user), `POAsByRep(ctx, userID) ([]PowerOfAttorney, error)`, `PendingBySubmitter(ctx, userID) (int, error)` (cabinet records, state pending, created_by = user).

- [ ] **Step 1:** Test `TestRecordSourceRoundTrip`: create an ownership with `Source: SourceCabinet` and a POA without a source → read back `cabinet` and `admin`; `PendingBySubmitter` counts only the cabinet pending one; `OwnershipsByUser`/`POAsByRep` return them.
- [ ] **Step 2:** Run `go test ./internal/storage/sqlite/ -run RecordSource` → FAIL.
- [ ] **Step 3:** Migration: `ALTER TABLE ownerships ADD COLUMN source TEXT NOT NULL DEFAULT 'admin' CHECK (source IN ('admin','cabinet'))`, same for `powers_of_attorney`; index `ownerships_created_by(created_by, state)`, `poa_created_by(created_by, state)`, `poa_rep(rep_user_id)`. Add `source` to `checkCols` (end), scan and insert (`""` → `admin`).
- [ ] **Step 4:** Run sqlite tests and the migration tests → PASS.
- [ ] **Step 5:** Commit `feat(property): record source column (admin / cabinet)`.

### Task 2: Upload without its own transaction cleanup leak

**Files:** Modify `internal/domain/property_documents.go`.

**Interfaces:** Produces `func (s *PropertyService) storeDocument(ctx, in UploadInput, a Actor) (Document, error)` — runs inside the caller's transaction, writes the file, links, audits `document.uploaded`; `Upload` keeps its behaviour by calling it in `InTx` and removing the file on error. Callers that write several files remove each written `StoredName` when their outer transaction fails.

- [ ] Refactor, run `go test ./internal/domain/ -run 'Upload|Document'` → PASS, commit with Task 3.

### Task 3: Domain — resident submissions, mine, withdraw

**Files:**
- Create: `internal/domain/property_cabinet.go`, `internal/domain/property_cabinet_test.go`
- Modify: `internal/domain/property_service.go` (`Limits *ratelimit.Limiter` field, actions `ActOwnershipWithdrawn = "ownership.withdrawn"`, `ActPOAWithdrawn = "poa.withdrawn"`)

**Interfaces:**
- Produces:
  - `type SubmissionKind string` (`SubmitOwnership = "ownership"`, `SubmitPOA = "poa"`)
  - `type SubmissionFile struct{ Name string; Data []byte }`
  - `type SubmissionInput struct{ PremiseID int64; Kind SubmissionKind; Share *Share; ValidFrom, ValidTo *string; DocumentKind DocumentKind; Grantor, Scope string; Files []SubmissionFile }`
  - `func (s *PropertyService) Submit(ctx, userID int64, in SubmissionInput, a Actor) (MyRecord, error)`
  - `type MyRecord struct{ Kind SubmissionKind; Ownership *Ownership; POA *PowerOfAttorney; OwnerName string; Documents []Document /* live ones */; Withdrawable bool }`
  - `type MyPremise struct{ PremiseID int64; Resident bool; Records []MyRecord; Summary *CoOwners }`, `type CoOwners struct{ Verified, Total int }`
  - `func (s *PropertyService) Mine(ctx, userID int64) ([]MyPremise, error)`
  - `func (s *PropertyService) Withdraw(ctx, userID int64, kind SubmissionKind, id int64, a Actor) error`
  - Limits constants `submitPerHour = 5`, `submitPerDay = 20`, `maxPendingSubmissions = 10`, `maxSubmissionFiles = 5`.
  - Validation fields: `files` (`required`, `too_many`, `type`, `size`), `premiseId` (`not_yours`), `submission` (`already_pending`, `already_verified`, `too_many_pending`), `grantor` (`required`, `too_long`), `scope`, `share`, `validFrom`, `validTo`, `kind`; `ErrRateLimited` for the limiter.

- [ ] **Step 1: Failing tests** (`property_cabinet_test.go`, on `newProp` with a resident user living in flat 1):
  - `TestSubmitOwnership`: 2 files → pending ownership, `Source == cabinet`, `CreatedBy == resident`, owner party linked to the resident and named after them, 2 documents linked, audit `owner.created`, `ownership.created`, 2× `document.uploaded` all with `actor_user_id = resident`; it is in `Queue`.
  - `TestSubmitReusesParty`: a party already linked to the user (admin-made) → no new party.
  - `TestSubmitPOAMatchesGrantor`: an owner "Ivan Sample" on flat 1; grantor "  ivan   sample " → POA owner is that party, `RepUserID = resident`, kind `poa` documents; grantor "Nobody Known" → new unlinked party.
  - `TestSubmitChecks`: premise not in residencies → `premiseId: not_yours`; 0 files → `files: required`; 6 → `files: too_many`; text file → `files: type`; second pending ownership on same premise → `already_pending`; with own verified current ownership → `already_verified`; 11th pending (raise per-day limits by using new premises/limiter nil) → `too_many_pending`; inactive user → `ErrForbidden`.
  - `TestSubmitRollsBackFiles`: files `[pdf, png, "hello"]` → error, no ownership, no new owner, `DocumentsByPremise` empty, store dir empty.
  - `TestSubmitRateLimit`: limiter set; 6th submission within an hour → `ErrRateLimited`.
  - `TestMineHidesOthers`: flat 1 with resident 1/2 verified, co-owner "Other Person" 1/2 pending, a third rejected → resident's `Mine` has one record (own), `Summary == {Verified:1, Total:2}`; a second resident sees none of it; a resident with only a pending own record → `Summary == nil`.
  - `TestWithdraw`: own pending cabinet record → deleted, `ownership.withdrawn` audited with the resident, documents still there unlinked; someone else's / verified / admin-entered → `ErrNotFound` / `record: not_pending`.
  - `TestSubmitModuleOff`: module off → `ErrModuleOff` (whatever `Require` returns) for `Submit`, `Mine`, `Withdraw`.
- [ ] **Step 2:** `go test ./internal/domain/ -run 'Submit|Mine|Withdraw'` → FAIL.
- [ ] **Step 3: Implement** in `property_cabinet.go`. `Submit`: require module; user active; premise in `Users.Card(userID).Residencies`; limiter keys `propsub:h:<id>` / `propsub:d:<id>`; files checked up front (count, size, sniff) before the transaction; then in one `InTx`: pending checks, party, record via the existing create paths with `Source` set (add `Source` to `OwnershipInput`/`POAInput`; cabinet POA path skips `checkGrantor`), each file through `storeDocument` linked to the record; on error remove written files. `Mine`: residencies' premises + premises of own records, ordered residencies first; `Withdrawable = Source == cabinet && State == pending && CreatedBy == user`.
- [ ] **Step 4:** Tests PASS; `go vet ./...`.
- [ ] **Step 5:** Commit `feat(property): resident submissions, own records and withdraw`.

### Task 4: HTTP — cabinet routes and queue mark

**Files:**
- Create: `internal/httpapi/property_cabinet.go`, `internal/httpapi/property_cabinet_test.go`
- Modify: `internal/httpapi/cabinet.go` (register; `homeDTO.premiseId`), `internal/httpapi/property.go` (`checkDTO.source`, queue item `grantorOwns`), `internal/domain/property_read.go` (`QueueItem.GrantorOwns bool`), `cmd/homelander/main.go` (`property.Limits = limits`).

**Interfaces:**
- `GET /api/v1/me/property` → `{"premises":[{"premiseId","resident","label":{houseName,number,type},"records":[{"kind","id","state","rejectReason","share","validFrom","validTo","grantor","scope","documents":[{"id","kind","fileName","size"}],"withdrawable","createdAt"}],"summary":{"verified","total"}|null}]}` — no user ids, no other owners.
- `POST /api/v1/me/property/submissions` multipart: `premiseId`, `kind` (`ownership`|`poa`), `shareNum`, `shareDen`, `validFrom`, `validTo`, `documentKind`, `grantor`, `scope`, `files` (1–5) → 201 with the record.
- `DELETE /api/v1/me/property/{kind}/{id}` → 204.
- All `RequireUser`; module check before reading the body; body capped at `5×MaxDocumentSize + 256 KiB`.

- [ ] **Step 1: Failing tests**: full flow (resident submits 2 files → 201 pending; admin queue item has `ownership.source == "cabinet"`; `GET /me/property` shows it withdrawable); leak test (co-owner's name, `ownerId`, other documents' names not in the body of another resident's or co-owner's `GET /me/property`); other user's DELETE → 404; module off → same status as admin routes, body never read; oversized total → 422 `files: size`; `GET /me/home` items carry `premiseId`.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** `go test -race ./internal/httpapi/` PASS. **Step 5:** commit `feat(property): cabinet submission routes`.

### Task 5: Bot tells the resident

**Files:** Modify `internal/domain/property_service.go` / `property_read.go` (`checkOwnership`, `checkPOA` call `s.notifyCheck`), `internal/domain/property_cabinet.go` (`notifyCheck`), `locales/en.json`, `locales/uk.json`, `cmd/homelander/main.go`, `internal/httpapi/apitest_test.go` (Notifier, I18n, DefaultLocale, PublicURL on PropertyService).

**Interfaces:** `PropertyService` gains `Notifier *Notifier`, `I18n Translator`, `DefaultLocale func(ctx) string`, `PublicURL string`. Keys `notify.property.verified.ownership`, `.verified.poa`, `.rejected.ownership`, `.rejected.poa` (data `Premise`, `House`, `Reason`), `notify.property.button`. Origin `property:<kind>:<id>`.

- [ ] **Step 1: Tests** `TestNotifyOnCheck`: cabinet record verified → one outbox row to the submitter with text containing the premise label; rejected → text contains the reason; submitter with `Locale = "en"` → English; admin-entered record → no row; submitter without channel → verify succeeds, no row.
- [ ] **Step 2–4:** FAIL → implement → PASS (`go test -race ./internal/domain/ ./internal/i18n/`).
- [ ] **Step 5:** Commit `feat(property): bot tells the resident about the check`.

### Task 6: Cabinet UI — "Ownership documents"

**Files:**
- Create: `web/src/api/myProperty.ts`, `web/src/pages/cabinet/OwnershipBlock.tsx`, `web/src/pages/cabinet/SubmitModal.tsx`, `web/src/pages/cabinet/OwnershipBlock.test.tsx`
- Modify: `web/src/pages/cabinet/MyHomeCard.tsx` (block under each home by `premiseId`; extra premises after), `web/src/api/types.ts` (`Home.premiseId`), `web/src/pages/admin/property/QueuePage.tsx` (badge "From the cabinet", grantor warning), `web/src/api/property.ts` (`source`, `grantorOwns`), `web/src/locales/{uk,en}.json`.
- Move `ShareInput` to `web/src/components/ShareInput.tsx` (admin imports it from there).

**Interfaces:** `useMyProperty(enabled)`, `useSubmitProperty()`, `useWithdrawProperty()`; query key `['cabinet','property']`, invalidated by both mutations. Block hidden unless `useMyModules()` has `property`.

- [ ] **Step 1: Tests**: block lists own records with state badges and the reject reason; summary "Перевірено 1 з 2 власників"; "Submit" opens the form; owner form sends multipart with `shareNum/shareDen/validFrom/documentKind/files`; POA form requires grantor and scope; a 6th file / an 11 MB file is refused before sending; withdraw asks to confirm and calls DELETE; module off → no block; queue shows the cabinet badge.
- [ ] **Step 2–4:** FAIL → implement → `npm run test`, `npx tsc -b`, `npx oxlint` PASS. Modal is `fullScreen` below 48em.
- [ ] **Step 5:** Commit `feat(cabinet): ownership documents and submissions`.

### Task 7: Demo data and layout check

**Files:** Modify `cmd/homelander/demo_property.go`, `scripts/layout-check.mjs`.

- [ ] Demo resident (people[0]): flat 17 stays her verified 1/3 (co-owner 2/3 verified → summary "verified 2 of 2"); through the cabinet API she submits ownership of her storage room S-4 (PNG scan) → the admin rejects it with an invented reason (`rejectScan`); she submits it again (PDF + PNG) → pending, in the admin queue marked "from the cabinet". people[1] (flat 58) submits a power of attorney from the owner abroad from the cabinet → the admin verifies it (a verified cabinet submission, notification queued).
- [ ] Layout shots (resident): `cabinet-property` (`/my`, scrolled to the block), `cabinet-submit-owner` (modal, owner tab, two files chosen), `cabinet-submit-poa` (modal, POA tab), `cabinet-withdraw` (confirm); admin: `property-queue-cabinet` (queue item from the cabinet). Run `make layout` both languages, look at every new PNG at 1280 and 375.
- [ ] Commit `chore(demo): cabinet submissions in the demo and layout check`.

### Task 8: Docs, checks, PR

- [ ] Docs EN + UK: `docs/guide/cabinet.md` (+ `docs/uk/...`) "Submitting ownership documents"; `docs/guide/property.md` (+ UK) "Submissions from the cabinet", notifications, limits, withdraw; bot messages page if one lists notifications. README line if the feature list mentions property.
- [ ] Run: `go vet ./...`, `golangci-lint run`, `go test -race ./...`, `cd web && npx oxlint && npx tsc -b && npx vitest run`, `npm run docs:build`, `make layout`, migration rehearsal (the project's script on a copy of the demo DB).
- [ ] Push, open PR to `main` with calls, screenshots 1280/375, test plan.
