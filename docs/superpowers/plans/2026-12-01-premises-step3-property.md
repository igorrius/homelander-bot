# Premises register, step 3: property (admin side) — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A built-in module "Property" in which admins record who owns each premise and in what share, with
powers of attorney and scanned documents, verify every record against its papers in a queue, and keep a full
audited history; scans live as files on the volume and each is backed up once, encrypted, to S3 or Telegram.

**Architecture:** One additive migration (`0022_property.sql`) adds owner parties, ownerships, powers of attorney,
documents and document links. `domain.PropertyService` holds every rule of §10.2 (verification needs a document,
asserting changes reset to `pending`, closing keeps the state, deletion only with a reason) and writes the audit.
File bytes go through a small `domain.DocumentStore` interface implemented by a folder (`internal/docstore`);
`internal/backup.DocumentBackup` is a background worker that encrypts each new document with the backup public key
and puts it in S3 (`documents/` under the backup prefix) or sends it to the Telegram backup label; `homelander
restore` brings them back. The admin UI is a queue page, sections on the premise card, an owners list and an owner
card, and a third grid colouring.

**Tech Stack:** Go, SQLite (modernc, STRICT), `filippo.io/age`, minio-go, React 19 + Mantine 9 + TanStack Query,
Vitest, Playwright, VitePress EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-01-premises-register-design.md` — §10 (10.1–10.4), §6, §12, §13, §14, §15,
§16 calls 7, 8, 9, 14, §17.1. Addendum: `2026-12-01-premises-entrances-design.md`. Earlier plans:
`docs/superpowers/plans/2026-12-01-premises-step{1-housing-stock,2-areas}.md`, `2026-12-01-premises-entrances.md`.

## Global Constraints

- Module code `property`, on by default, can be turned off on the Modules page; its routes answer
  `404 module_disabled` when off; existing records stay. The stock stays core. Data keys `property.*` are reserved.
- Owner party: `kind` `person` | `organisation`; `name` 1–200 chars; optional `user_id`; `notes` ≤ 1000 chars.
- Share: integers `num`/`den`, 1 ≤ num ≤ den ≤ 10 000; shown as a fraction ("2/5"), never a percent.
- Dates are `YYYY-MM-DD` strings. Ownership: `valid_from` required, `valid_to` = the day it **ended** (the sale's
  date; the next owner's `valid_from`), exclusive. Power of attorney: `valid_to` = the **last day** it acts,
  inclusive (as written on the paper). Held on D: ownership `from ≤ D < to`; power of attorney `from ≤ D ≤ to`.
- States `pending` | `verified` | `rejected`. Rejection reason 1–500 chars; deletion reason 1–500 chars.
- §10.2, exactly:
  - `verified` needs at least one linked, not deleted document (`document: required`).
  - Asserting fields reset a `verified` or `rejected` record to `pending` (clears verified by/at and the rejection
    reason); the audit entry stores `before` and `after`. Ownership: owner, share, `valid_from`. Power of attorney:
    owner, representative (user or name), scope, `valid_from`. The premise of a record never changes (a new record
    is made instead).
  - Keep the state, audited: `valid_to` (set or cleared: `ownership.closed` / `poa.closed`), linking a document
    (`document.linked`), the owner party's name, kind, notes (`owner.updated`) and user link (`owner.linked`).
  - Unlinking or deleting the **only** document of a verified record is refused (`document: last_of_verified`).
  - Records are deleted only when `pending`, by an admin, with a reason (`ownership.deleted` / `poa.deleted`, the
    whole record in the details). Otherwise `record: not_pending`.
  - Documents are deleted only by an admin with a reason: the file is removed from the volume and from S3, the row
    stays with `deleted_by/at/reason` (the fact), its links stay so the history shows it.
  - Shares warning: for a premise and a date (default today) the verified ownerships held that day should sum to
    exactly 1; otherwise the card and the queue show the sum; saving is never refused.
- A power of attorney's owner must have an ownership record (any state) on the same premise (`owner: not_owner`).
- Files: sniffed with `http.DetectContentType`: `application/pdf`, `image/jpeg`, `image/png`, `image/webp`; at most
  10 MB (10 485 760 bytes); kinds `extract`, `contract`, `inheritance`, `poa`, `other`. Errors on field `file`:
  `type`, `size`, `required`.
- Files live in `DOCUMENTS_DIR`, default `documents` next to `DATABASE_PATH` (`/data/documents` on Railway, same
  volume). Stored name `<id>-<sha256[:16]>.<ext>`; mode 0600, folder 0700.
- Document backup: only encrypted (backup public key set), else waits ("set an encryption key"). To S3 when S3 is
  configured and on in the settings, else to the Telegram backup label, else waits ("no place"). Backup file name
  `homelander-doc-<id>-<sha256[:16]>.<ext>.age`; S3 key `<prefix>documents/<name>`. Each document once; failures
  retried with back-off (1 min doubling to 6 h). The database backup does not contain file bytes.
- Audit actions (§14): `owner.created|updated|linked`, `ownership.created|updated|verified|rejected|closed|deleted`,
  `poa.created|updated|verified|rejected|closed|deleted`, `document.uploaded|linked|unlinked|deleted`; targets
  `ownership:<id>`, `poa:<id>`, `owner:<id>`, `document:<id>`; every entry's details carry `premise` (id).
- Nothing of this in the data space, MCP, the public API or the cabinet (step 4 adds the resident's own view).
- Lists paginated (queue 10 a page, owners 20, history collapsed); page never scrolls sideways at 375 px; checked by
  `scripts/layout-check.mjs` at 1280/375, UK and EN. Public repo: invented names only.

## Review Focus

1. **A verified record whose only document an admin deletes** (or unlinks): refused with `last_of_verified`; after
   attaching a second document the first can go. Test `TestDeleteOnlyDocumentOfVerified`.
2. **A sale entered with the same date on both records** (old `valid_to` = new `valid_from` = D): on D only the new
   owner holds and the shares sum to 1 — no warning on the sale day. Test `TestOwnersOnSaleDay`.
3. **A file renamed to `.pdf` that is really HTML, or a 10 MB + 1 byte scan**: `file: type` / `file: size`, nothing
   written to the folder. Tests `TestUploadRejectsHTML`, `TestUploadTooLarge`.
4. **No encryption key, or no S3 and no Telegram label**: documents wait, the Backups page says why and how many;
   nothing leaves the server unencrypted. Test `TestDocumentBackupWaitsWithoutKey`, `TestDocumentBackupNoPlace`.
5. **The volume lost after a restore**: `homelander restore documents --from <folder>` finds files in sub-folders
   (Telegram Desktop export), checks sha256, skips files already present, reports missing ones and exits non-zero
   when any is missing. Test `TestRestoreDocumentsFromFolder`.

---

## File structure

Backend
- `internal/storage/sqlite/migrations/0022_property.sql` — tables (Task 1).
- `internal/domain/property.go` — types, `Share`, dates, repo interfaces (Task 1).
- `internal/storage/sqlite/property.go` (+ test) — repos (Task 1); `premises.go` `InUse` and list filter (Task 2).
- `internal/domain/property_service.go`, `property_documents.go` (+ tests) — rules, audit (Tasks 2–3).
- `internal/docstore/docstore.go` (+ test) — folder store (Task 3).
- `internal/backup/documents.go`, `documents_restore.go` (+ tests), `s3.go` — backup worker and restore (Task 4).
- `internal/config/config.go` — `DocumentsDir` (Task 3).
- `internal/httpapi/property.go` (+ test), `admin.go` (summary), `backup.go` — routes (Task 5).
- `cmd/homelander/main.go`, `commands.go`, `demo.go` — wiring, restore, demo data (Tasks 4, 9).

Web
- `web/src/lib/share.ts` (+ test), `web/src/api/property.ts`, `api/types.ts` (Task 6).
- `web/src/pages/admin/property/*`: `QueuePage`, `QueueItem`, `DocumentViewer`, `PremiseProperty`, `OwnershipModal`,
  `PoaModal`, `UploadModal`, `ReasonModal`, `OwnersPage`, `OwnerPage`, `StateBadge` (Tasks 6–8).
- `stock/FloorGrid.tsx`, `stock/colors.ts`, `stock/PremisePage.tsx`, `AdminLayout.tsx`, `ModulesPage.tsx`,
  `BackupsPage.tsx`, `App.tsx`, `locales/{en,uk}.json` (Tasks 7–8).

Tooling and docs: `scripts/layout-check.mjs`, `docs/guide/property.md` + UK, backups, configuration,
deploy-railway, modules, upgrading, README(.uk), VitePress sidebars (Tasks 9–10).

---

### Task 1: Tables, domain types, repositories

**Files:** Create `migrations/0022_property.sql`, `internal/domain/property.go`, `internal/storage/sqlite/property.go`,
`property_test.go`; Modify `repos.go`, `domain/users_service.go` (Repos), `migrate_test.go` if it counts versions.

**Interfaces — Produces:**
```go
type OwnerKind string // OwnerPerson "person", OwnerOrganisation "organisation"
type RecordState string // StatePending, StateVerified, StateRejected
type DocumentKind string // DocExtract "extract", DocContract, DocInheritance, DocPOA "poa", DocOther
type Share struct{ Num, Den int }      // String() "2/5"; Valid(); Rat() *big.Rat
func ParseDay(s string) (time.Time, error) // "2006-01-02" only
type Owner struct { ID int64; Kind OwnerKind; Name string; UserID *int64; Notes string; CreatedBy *int64; CreatedAt, UpdatedAt time.Time }
type Ownership struct { ID, PremiseID, OwnerID int64; Share Share; ValidFrom string; ValidTo *string; State RecordState
    VerifiedBy *int64; VerifiedAt *time.Time; RejectReason string; CreatedBy *int64; CreatedAt, UpdatedAt time.Time; DocumentIDs []int64 }
type PowerOfAttorney struct { ID, PremiseID, OwnerID int64; RepUserID *int64; RepName, Scope, ValidFrom string; ValidTo *string
    State RecordState; VerifiedBy *int64; VerifiedAt *time.Time; RejectReason string; CreatedBy *int64; CreatedAt, UpdatedAt time.Time; DocumentIDs []int64 }
type Document struct { ID, PremiseID int64; Kind DocumentKind; FileName, ContentType, SHA256, StoredName string; Size int64
    UploadedBy *int64; UploadedAt time.Time; DeletedBy *int64; DeletedAt *time.Time; DeleteReason string
    BackupName, BackupDest, BackupError string; BackedUpAt *time.Time; BackupAttempts int; NextBackupAt *time.Time
    OwnershipIDs, POAIDs []int64 }
type OwnerFilter struct{ Query string; Limit, Offset int }
type QueueFilter struct{ HouseID *int64 /* 0 = community */; EntranceID *int64; Limit, Offset int }
type QueueEntry struct{ Ownership *Ownership; POA *PowerOfAttorney } // exactly one set
type PropertyRepo interface {
    CreateOwner(ctx, *Owner) error; UpdateOwner(ctx, *Owner) error; Owner(ctx, id) (Owner, error)
    Owners(ctx, OwnerFilter) ([]Owner, int, error); OwnersByID(ctx, []int64) (map[int64]Owner, error)
    CreateOwnership(ctx, *Ownership) error; UpdateOwnership(ctx, *Ownership) error; Ownership(ctx, id) (Ownership, error)
    DeleteOwnership(ctx, id) error; OwnershipsByPremise(ctx, premiseID) ([]Ownership, error); OwnershipsByOwner(ctx, ownerID) ([]Ownership, error)
    CreatePOA / UpdatePOA / POA / DeletePOA / POAsByPremise / POAsByOwner — same shapes
    Queue(ctx, QueueFilter) ([]QueueEntry, int, error) // pending ones, newest updated first
    PendingCount(ctx) (int, error)
    CreateDocument(ctx, *Document) error; Document(ctx, id) (Document, error); DocumentsByPremise(ctx, premiseID) ([]Document, error)
    SetStoredName(ctx, id int64, name string) error
    Link(ctx, docID int64, ownershipID, poaID *int64) error; Unlink(ctx, docID int64, ownershipID, poaID *int64) error
    MarkDocumentDeleted(ctx, id int64, by *int64, at time.Time, reason string) error
    PendingBackups(ctx, now time.Time, limit int) ([]Document, error) // not deleted, not backed up, next_backup_at ≤ now or null
    BackupDone(ctx, id int64, dest, name string, at time.Time) error
    BackupFailed(ctx, id int64, msg string, next time.Time, counts bool) error // counts=false: waiting, attempts unchanged
    BackupStats(ctx) (DocumentBackupStats, error)
    AllDocuments(ctx) ([]Document, error) // for restore: not deleted
    PremiseStates(ctx, houseID *int64, day string) (map[int64]OwnershipState, error)
}
type OwnershipState string // "verified" | "pending" | "none"
type DocumentBackupStats struct{ Total, BackedUp, Waiting int; LastError string }
```
Migration: tables per the Global Constraints, `CHECK`s on kinds/states/shares (`share_num >= 1 AND share_den >=
share_num AND share_den <= 10000`), POA `CHECK (rep_user_id IS NOT NULL OR rep_name <> '')`, links table
`property_document_links(document_id, ownership_id, poa_id, CHECK exactly one, UNIQUE)` with `ON DELETE CASCADE` from
records; indexes `ownerships(premise_id)`, `ownerships(owner_id)`, `ownerships(state)`, same for POAs,
`property_documents(premise_id)`, partial index on documents waiting for backup. Additive only.

- [ ] **Step 1: Failing tests** in `property_test.go`: `TestOwnerRoundTrip`, `TestOwnershipRoundTripWithDocuments`
  (links read back into `DocumentIDs`), `TestQueueNewestFirstAndHouseFilter` (2 houses, entrance filter, community),
  `TestPremiseStates` (verified-only premise → verified; one pending → pending; rejected-only or closed-only → none),
  `TestPendingBackupsHonoursNextAt`, `TestMigrationPropertyKeepsRows` (`upTo(t, 20)` then apply → counts kept).
- [ ] **Step 2:** `go test ./internal/storage/sqlite/ -run 'Owner|Ownership|Queue|PremiseStates|PendingBackups|MigrationProperty'` → FAIL.
- [ ] **Step 3:** Implement the migration, types and repo.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/storage/sqlite/` PASS.
- [ ] **Step 5:** Commit `feat(property): tables and repositories`.

### Task 2: PropertyService — owners, records, the §10.2 rules

**Files:** Create `internal/domain/property_service.go`, `property_service_test.go`; Modify `audit.go` (actions,
targets), `storage/sqlite/premises.go` (`InUse` counts ownerships, POAs and documents; `PremiseFilter.Ownership`).

**Interfaces — Produces:**
```go
const PropertyCode = "property"
type PropertyService struct { R Repos; Now Clock; Modules *ModuleService; Store DocumentStore; WakeBackup func() }
func (s *PropertyService) Def() ModuleDef // DefaultEnabled true, no Nav, no Ensure
type OwnerInput struct{ Kind *OwnerKind; Name, Notes *string; UserID *int64; ClearUser bool }
type OwnershipInput struct{ PremiseID int64 /* create only */; OwnerID *int64; NewOwner *OwnerInput; Share *Share; ValidFrom *string; ValidTo *string; ClearValidTo bool; DocumentIDs []int64 /* create only */ }
type POAInput struct{ PremiseID int64; OwnerID *int64; RepUserID *int64; RepName, Scope, ValidFrom, ValidTo *string; ClearRep bool; ClearValidTo bool; DocumentIDs []int64 }
func (s *PropertyService) CreateOwner(ctx, OwnerInput, Actor) (Owner, error)
func (s *PropertyService) UpdateOwner(ctx, id int64, OwnerInput, Actor) (Owner, error) // owner.updated / owner.linked
func (s *PropertyService) Owners(ctx, OwnerFilter) ([]Owner, int, error)
func (s *PropertyService) OwnerCard(ctx, id) (Owner, []Ownership, []PowerOfAttorney, error)
func (s *PropertyService) Suggestions(ctx, ownerID int64) ([]User, error) // ≤ 5: name tokens, phones found in notes
func (s *PropertyService) CreateOwnership(ctx, OwnershipInput, Actor) (Ownership, error)
func (s *PropertyService) UpdateOwnership(ctx, id int64, OwnershipInput, Actor) (Ownership, error)
func (s *PropertyService) VerifyOwnership(ctx, id int64, Actor) (Ownership, error)
func (s *PropertyService) RejectOwnership(ctx, id int64, reason string, Actor) (Ownership, error)
func (s *PropertyService) DeleteOwnership(ctx, id int64, reason string, Actor) error
// …and CreatePOA, UpdatePOA, VerifyPOA, RejectPOA, DeletePOA with the same shapes
type PremiseProperty struct{ Ownerships []Ownership; POAs []PowerOfAttorney; Documents []Document; Owners map[int64]Owner; On string; Sum Share; SumOK bool; Held []int64 /* ownership ids held on On */ }
func (s *PropertyService) Premise(ctx, premiseID int64, on string /* "" = today */) (PremiseProperty, error)
func (s *PropertyService) OwnersOn(ctx, premiseID int64, day string) ([]Ownership, error) // verified, held that day
func (s *PropertyService) Queue(ctx, QueueFilter) ([]QueueEntry, int, error)
func (s *PropertyService) States(ctx, houseID *int64) (map[int64]OwnershipState, error)
func SumShares(ss []Share) Share // reduced; 0/1 for none
```
Every method starts with `Modules.Require(ctx, PropertyCode)`; writes run in `R.Tx.InTx`. Today = `Now()` in the
process's location, formatted `2006-01-02`. Validation fields: `owner` (`required`, `not_found`, `not_owner`),
`name`, `kind`, `share` (`invalid`), `validFrom` (`required`, `invalid`), `validTo` (`invalid`, `before_from`),
`rep` (`required`), `scope` (`required`, `too_long`), `reason` (`required`, `too_long`), `document`
(`required`, `other_premise`, `deleted`), `record` (`not_pending`).

- [ ] **Step 1: Failing tests** (fake-free: use the sqlite test DB as the other domain tests do):
  `TestCreateOwnershipNewOwner` (party created, `owner.created` + `ownership.created` audited, state pending),
  `TestVerifyNeedsDocument`, `TestVerifyAndReject` (reason required; verified by/at set),
  `TestAssertingChangeResetsToPending` (share 1/2→1/3 on a verified record: state pending, audit `before.share`
  "1/2", `after.share` "1/3", `after.state` pending), `TestClosingKeepsState` (`ownership.closed`),
  `TestRenamingOwnerKeepsState`, `TestLinkUserKeepsState` (`owner.linked`), `TestDeleteOnlyPending` (verified →
  `record: not_pending`; pending without reason → `reason: required`; with reason → gone, audit has the record),
  `TestOwnersOnSaleDay` (A 1/1 from 2020-01-01 to 2024-05-10, B 1/1 from 2024-05-10: on 2024-05-09 A, on
  2024-05-10 B, sum 1 both days), `TestSharesWarning` (1/3 + 1/3 verified → Sum 2/3, SumOK false; pending ones
  ignored), `TestPOAOwnerMustOwn`, `TestPOAValidToInclusive` (held on its last day, not the day after),
  `TestPOAAssertingChange` (scope change resets), `TestPremiseInUseWithOwnership` (deleting the premise →
  `premise: in_use`), `TestPropertyModuleOff` (every call → `ErrModuleOff`), `TestSuggestions` (owner "Ivanenko
  Olena", notes "+380 67 000 00 01" → the user with that phone first, then name matches, ≤ 5).
- [ ] **Step 2:** `go test ./internal/domain/ -run 'Ownership|Owner|Verify|POA|Shares|Suggestions|PropertyModule|PremiseInUse'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS; `go test ./internal/domain/` PASS.
- [ ] **Step 5:** Commit `feat(property): owners, ownerships, powers of attorney and their rules`.

### Task 3: Documents — store, upload, link, delete

**Files:** Create `internal/docstore/docstore.go` (+ test), `internal/domain/property_documents.go` (+ test);
Modify `internal/config/config.go` (+ test, `.env.example` if the env test demands it).

**Interfaces — Produces:**
```go
// domain
type DocumentStore interface {
    Put(name string, data []byte) error   // atomic: temp file + rename, 0600
    Open(name string) (io.ReadCloser, error)
    Remove(name string) error             // missing is not an error
    Exists(name string) bool
}
const MaxDocumentSize = 10 << 20
type UploadInput struct{ PremiseID int64; Kind DocumentKind; FileName string; Data []byte; OwnershipIDs, POAIDs []int64 }
func (s *PropertyService) Upload(ctx, UploadInput, Actor) (Document, error)  // document.uploaded (+ document.linked per link)
func (s *PropertyService) SetLinks(ctx, docID int64, ownershipIDs, poaIDs []int64, Actor) (Document, error)
func (s *PropertyService) DeleteDocument(ctx, id int64, reason string, Actor) error
func (s *PropertyService) OpenDocument(ctx, id int64) (Document, io.ReadCloser, error) // deleted → ErrNotFound
// Deleter is set by main: removes the S3 copy (nil when there is none). Errors are logged in the audit details, not returned.
// PropertyService gains: RemoveBackup func(ctx context.Context, d Document) error
// docstore
func New(dir string) *Dir // implements domain.DocumentStore; names must match ^[0-9]+-[0-9a-f]{16}\.(pdf|jpg|png|webp)$
// config
Config.DocumentsDir; func DocumentsDir(getenv func(string) string, databasePath string) string // DOCUMENTS_DIR or "documents" next to the database
```
Upload: sniff → `file: type`; empty → `file: required`; > 10 MB → `file: size`; file name trimmed to its base,
≤ 200 chars; links must be records of the same premise (`document: other_premise`). Insert the row, write the file
named `<id>-<sha[:16]>.<ext>` and `SetStoredName` inside the transaction; on error remove the file. After commit call
`WakeBackup`. Delete: refused while it is the only not-deleted document of a verified record linked to it.

- [ ] **Step 1: Failing tests:** docstore `TestPutOpenRemove`, `TestRejectsBadNames` (`../x`, `a.exe`);
  domain `TestUploadSniffs` (PNG bytes named `x.pdf` → ContentType image/png, ext png), `TestUploadRejectsHTML`,
  `TestUploadTooLarge` (10 MB + 1 → `file: size`, folder empty), `TestUploadLinksOtherPremise`,
  `TestDeleteOnlyDocumentOfVerified` (refused; after a second upload linked → allowed; file gone, row has reason,
  `document.deleted` audited, `RemoveBackup` called), `TestLinkingKeepsState`, `TestOpenDeletedDocument` → not found;
  config `TestDocumentsDirDefault` (`/data/homelander.db` → `/data/documents`).
- [ ] **Step 2:** `go test ./internal/docstore/ ./internal/domain/ ./internal/config/ -run 'Put|BadNames|Upload|Delete.*Document|Linking|OpenDeleted|DocumentsDir'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS.
- [ ] **Step 5:** Commit `feat(property): documents on the volume`.

### Task 4: Document backup and restore

**Files:** Create `internal/backup/documents.go`, `documents_test.go`, `documents_restore.go`,
`documents_restore_test.go`; Modify `internal/backup/s3.go` (object helpers), `cmd/homelander/commands.go` (+ test),
`cmd/homelander/main.go`, `internal/domain/backup.go` / `httpapi/backup.go` (stats in the backup view).

**Interfaces — Produces:**
```go
// backup
type ObjectStore interface { // implemented by *S3, under its prefix
    PutObject(ctx context.Context, key string, data []byte) error
    GetObject(ctx context.Context, key, dst string) error
    RemoveObject(ctx context.Context, key string) error
}
type DocumentBackup struct {
    R domain.Repos; Store domain.DocumentStore; S3 ObjectStore /* nil: none */; Files LabelSender /* nil: none */
    Now func() time.Time; Log *slog.Logger
}
func DocumentBackupName(d domain.Document) string // "homelander-doc-<id>-<sha16>.<ext>.age"
const DocumentsPrefix = "documents/"
func (b *DocumentBackup) Wake()
func (b *DocumentBackup) Run(ctx context.Context)       // every minute and on Wake
func (b *DocumentBackup) RunOnce(ctx context.Context) (done int, err error) // ≤ 20 documents per pass
func (b *DocumentBackup) Remove(ctx context.Context, d domain.Document) error // S3 copy only
type DocumentRestore struct{ Store domain.DocumentStore; S3 ObjectStore; Folder string; Identity string; Log io.Writer }
type RestoreReport struct{ Restored, Present, Missing, Failed int }
func (r DocumentRestore) Run(ctx context.Context, docs []domain.Document) (RestoreReport, error)
```
Destination choice per pass from `R.Backups.Settings`: no `PublicKey` → `BackupFailed(…, "waiting: set an
encryption key", now+1h, false)`; `S3 != nil && S3Enabled` → S3; else `Files != nil && TelegramLabelID != 0` →
Telegram (caption via `LabelSender`); else waiting "no place: set up S3 or a Telegram label". Real failures count
attempts: next = now + min(1m·2^attempts, 6h). Restore looks up a document's backup name in `Folder` (walked
recursively; Telegram Desktop exports into sub-folders) or in S3, decrypts, checks sha256, writes through `Store`;
already present (same name, `Exists`) counts as Present.

CLI: `homelander restore documents --from <folder|s3> [--identity <file>] --yes` (needs `DATABASE_PATH`,
`DOCUMENTS_DIR`, `BACKUP_S3_*` for s3); `homelander restore --from …` runs the document restore from S3 afterwards when
S3 is set up, and otherwise prints how many documents are missing and the `restore documents` command. Exit error when
any document is missing or failed.

- [ ] **Step 1: Failing tests** (s3fake already exists): `TestDocumentBackupToS3` (object at
  `prefix/documents/<name>`, decrypts to the bytes, row done with dest `s3`), `TestDocumentBackupToTelegram` (fake
  `LabelSender` gets the name), `TestDocumentBackupWaitsWithoutKey`, `TestDocumentBackupNoPlace`,
  `TestDocumentBackupRetryBackoff`, `TestDocumentBackupSkipsDeleted`, `TestRestoreDocumentsFromFolder` (nested folder,
  one file corrupt → Failed 1, one absent → Missing 1, one present → Present 1), `TestRestoreDocumentsFromS3`;
  cmd `TestRestoreDocumentsCommand` (flags, `--yes` required).
- [ ] **Step 2:** `go test ./internal/backup/ ./cmd/homelander/ -run 'DocumentBackup|RestoreDocuments'` → FAIL.
- [ ] **Step 3:** Implement; wire in `main.go` (`docstore.New(cfg.DocumentsDir)`, worker goroutine, `PropertyService`
  in `modules.Defs` after polls, `RemoveBackup`, `WakeBackup`), backup stats in `GET /admin/backup` as
  `documents: {total, backedUp, waiting, lastError}`.
- [ ] **Step 4:** Same → PASS; `go test ./internal/backup/ ./cmd/homelander/` PASS.
- [ ] **Step 5:** Commit `feat(property): back up and restore documents one by one`.

### Task 5: HTTP API

**Files:** Create `internal/httpapi/property.go`, `property_test.go`; Modify `admin.go` (register, summary
`pendingProperty` when the module is on, `readUploadLimit`), `public.go` (`API.Property`), `premises.go` (list filter
`ownership=verified|pending|none`).

**Routes (all admin):**
```
GET    /api/v1/admin/property/queue?house=<id|common>&entrance=<id>&page=&pageSize=
GET    /api/v1/admin/property/states?house=<id|common>          → {"<premiseId>": "verified|pending|none"}
GET    /api/v1/admin/premises/{id}/property?on=YYYY-MM-DD
GET    /api/v1/admin/property/owners?q=&page=   POST /api/v1/admin/property/owners
GET    /api/v1/admin/property/owners/{id}       PATCH /api/v1/admin/property/owners/{id}
GET    /api/v1/admin/property/owners/{id}/suggestions
POST   /api/v1/admin/property/ownerships        PATCH /api/v1/admin/property/ownerships/{id}
POST   /api/v1/admin/property/ownerships/{id}/verify   POST …/{id}/reject {reason}   DELETE …/{id} {reason}
(same five for /api/v1/admin/property/poas)
POST   /api/v1/admin/premises/{id}/documents    multipart: file, kind, ownershipIds, poaIds (comma lists)
GET    /api/v1/admin/property/documents/{id}/file
PUT    /api/v1/admin/property/documents/{id}/links {ownershipIds, poaIds}
DELETE /api/v1/admin/property/documents/{id} {reason}
```
DTOs (camelCase): owner `{id, kind, name, userId, userName, notes}`; ownership `{id, premiseId, ownerId, share:
"1/3", shareNum, shareDen, validFrom, validTo, state, verifiedBy:{id,name}|null, verifiedAt, rejectReason,
documentIds, createdAt, updatedAt}`; POA adds `repUserId, repUserName, repName, scope`; document `{id, premiseId,
kind, fileName, contentType, size, uploadedBy, uploadedAt, deleted:{by, at, reason}|null, backedUp: bool,
ownershipIds, poaIds}`; queue item `{kind: "ownership"|"poa", ownership|poa, premise: premiseDTO, owner, documents,
shares: {sum, ok}}`. The file response: `Content-Type` = stored type, `Content-Disposition: inline; filename*=`,
`Cache-Control: private, no-store`, `X-Content-Type-Options: nosniff`, CSP `default-src 'none'; img-src 'self';
style-src 'unsafe-inline'; frame-ancestors 'self'` (PDF viewers need no sandbox). Upload body cap 10 MB + 64 KB.

- [ ] **Step 1: Failing tests:** `TestPropertyRoutesAdminOnly` (resident → 403), `TestPropertyModuleOffRoutes` (404
  `module_disabled`), `TestOwnershipFlowHTTP` (create with new owner → upload PDF linked → verify → GET premise
  property shows verified, sum "1/1"), `TestDocumentFileHeaders`, `TestUploadTooLargeHTTP` (422 `file: size`),
  `TestNoOwnerDataOutsideAdmin` (owner name "Testowner Unique" absent from `/api/v1/me`, `/api/v1/my/home`,
  public data item list and every data item, and the MCP `list_data`/`read_data` results; no `property.` data key),
  `TestPremisesListOwnershipFilter`.
- [ ] **Step 2:** `go test ./internal/httpapi/ -run 'Property|Ownership|DocumentFile|UploadTooLarge|NoOwnerData|OwnershipFilter'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS; `go test -race ./...` PASS.
- [ ] **Step 5:** Commit `feat(property): admin API`.

### Task 6: Web — types, hooks, share helpers, queue page

**Files:** Create `web/src/lib/share.ts` (+ test), `web/src/api/property.ts`, `pages/admin/property/QueuePage.tsx`,
`QueueItem.tsx`, `DocumentViewer.tsx`, `StateBadge.tsx`, `ReasonModal.tsx`, `Property.test.tsx`; Modify `api/types.ts`,
`App.tsx` (`/admin/property`, `/admin/property/owners`, `/admin/property/owners/:id`), `AdminLayout.tsx` (nav "Property"
in Community when on, badge = pending), `ModulesPage.tsx` (`property: /admin/property`), locales.

**Interfaces — Produces:** `formatShare(num, den)`, `parseShare("2/5") → {num, den} | null` (accepts "1", "1/1",
spaces), `sumShares`; hooks `usePropertyQueue(filter)`, `usePremiseProperty(id, on?)`, `usePropertyStates(house,
enabled)`, `useOwners(q, page)`, `useOwner(id)`, `useOwnerSuggestions(id)`, mutations `useCreateOwnership`,
`useUpdateOwnership`, `useRecordAction(kind)` (verify / reject / delete), `useCreatePoa`, `useUpdatePoa`,
`useCreateOwner`, `useUpdateOwner`, `useUploadDocument`, `useSetDocumentLinks`, `useDeleteDocument`;
`documentUrl(id)`. All invalidate `['property']` and the premise card.

Queue: filters (house select incl. "Common", entrance select of that house), list of items 10 a page; selecting an
item (or the only one) shows the data card next to the viewer (`SimpleGrid cols={{base:1, md:2}}`); buttons
**Verified** (disabled with a hint when no document) and **Reject…** (ReasonModal, reason required). Viewer: images
as `<img>` fit to width; PDF in an `<iframe>` 70vh on ≥ md, and on phones a button "Open document" (new tab) instead;
a document switcher (SegmentedControl / chips) when there are several.

- [ ] **Step 1: Failing tests:** `share.test.ts` (format "2/5", parse " 2 / 5 " → {2,5}, "0/3" and "4/3" → null, sum
  1/3+2/3 = "1/1"); `Property.test.tsx` `queue shows the item and verifies it`, `reject needs a reason`,
  `verify disabled without documents`, `nav hides Property when the module is off`.
- [ ] **Step 2:** `cd web && npx vitest run src/lib/share.test.ts src/pages/admin/property` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS; `npx tsc -b` and `npx oxlint` clean.
- [ ] **Step 5:** Commit `feat(property): verification queue`.

### Task 7: Web — premise card sections, dialogs, grid colouring

**Files:** Create `property/PremiseProperty.tsx`, `OwnershipModal.tsx`, `PoaModal.tsx`, `UploadModal.tsx`,
`DocumentList.tsx`; Modify `stock/PremisePage.tsx`, `stock/FloorGrid.tsx`, `stock/colors.ts`,
`stock/PremisesListPage.tsx` (ownership filter), locales; extend `Property.test.tsx`.

Premise card (when the module is on), below the existing two cards: **Owners** (current records: owner link, share,
state badge, from; shares warning Alert when `!ok` with the sum; actions menu: Edit, Close (date), Verify, Reject,
Delete (pending only)); **History** collapsed (`Accordion`) with closed and rejected records and an "On date" input
that asks `?on=`; **Powers of attorney** (current and expired collapsed); **Documents** (kind, name, size, linked
records, backed-up mark, deleted ones greyed with reason; Delete… with ReasonModal); header buttons **+ Owner**,
**+ Power of attorney**, **Upload**. OwnershipModal: owner (Select over owners with search, or "New owner": kind +
name), share as two NumberInputs "num / den", from date, documents to link (checkboxes of the premise's documents);
editing shows a note when the change will send a verified record back to checking. UploadModal: Dropzone-free
`FileInput` (accept pdf/jpg/png/webp), kind Select, link checkboxes. Grid: `colorBy` gains `ownership` (only when the
module is on) with colours verified green, pending yellow, none gray; legend items; data from `usePropertyStates`.

- [ ] **Step 1: Failing tests:** `premise card shows owners with shares and the warning`, `editing the share of a
  verified record warns about re-checking`, `upload sends kind and links`, `grid colours by ownership`.
- [ ] **Step 2:** `npx vitest run src/pages/admin/property src/pages/admin/stock` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS.
- [ ] **Step 5:** Commit `feat(property): premise card sections, dialogs, grid colouring`.

### Task 8: Web — owners list and owner card

**Files:** Create `property/OwnersPage.tsx`, `OwnerPage.tsx`, `OwnerModal.tsx`; tabs header `PropertyHeader.tsx`
(Queue | Owners); Modify locales; extend tests.

Owners list: search, 20 a page, kind icon, linked user, number of premises. Owner card: name, kind, notes, linked user
(or **Link to a user** with the suggestions as buttons and a user search Select), Edit (OwnerModal), records grouped
by premise (premise link, share, from–to, state), powers of attorney given.

- [ ] **Step 1: Failing tests:** `owners list searches`, `owner card links a suggested user`.
- [ ] **Step 2–4:** Run, implement, pass (`npx vitest run src/pages/admin/property`).
- [ ] **Step 5:** Commit `feat(property): owners list and owner card`.

### Task 9: Demo data and the layout check

**Files:** Modify `cmd/homelander/demo.go` (+ `demo_test.go`), `scripts/layout-check.mjs`; Create
`cmd/homelander/demo_docs.go` (tiny generated PDF and PNG bytes with "SAMPLE" text, no real data).

Demo: owners (invented): a person owning 1/3 and another 2/3 of one flat (both verified, with an extract); an
organisation "Demo Market LLC"-style name owning a shop (verified); an owner not linked to any user ("lives abroad"
note); a flat with a closed record (sold 2023-06-15) and the new owner verified; an expired power of attorney and a
current one; four pending records in the queue (one without documents, one with a PDF, one with two images, one
POA); a premise whose verified shares sum to 2/3 (warning). Documents go through `PropertyService.Upload` into the
demo's own folder. Layout shots (both widths, both languages): `property-queue`, `property-queue-item` (viewer open),
`property-reject` (dialog), `premise-property` (card with owners, history opened), `premise-property-warning`,
`property-upload` (dialog), `property-ownership-new` (dialog), `owners`, `owner-card`, `stock-ownership` (grid
coloured by ownership). Screenshots looked at by the builder before the PR.

- [ ] **Step 1:** `TestDemoHasProperty` in `demo_test.go` (queue ≥ 4, a 1/3 + 2/3 premise, an organisation owner,
  a closed record, an expired POA) → FAIL; implement; PASS.
- [ ] **Step 2:** Add the shots; `make layout` (`PW_CHANNEL=chrome` locally) → exit 0; look at every new PNG.
- [ ] **Step 3:** Commit `feat(property): demo owners and layout checks`.

### Task 10: Docs EN + UK

**Files:** Create `docs/guide/property.md`, `docs/uk/guide/property.md`; Modify `docs/backups.md` (+uk) ("Ownership
documents": where, how backed up, restore command, Telegram Desktop export, deleting from Telegram by hand),
`configuration.md` (+uk) `DOCUMENTS_DIR`, `deploy-railway.md` (+uk) (one volume at `/data` holds the database,
`backups/` and `documents/`; size it for the scans), `guide/modules.md` (+uk), `guide/stock.md` (+uk) (grid colouring,
list filter, card sections), `upgrading.md` (+uk), README(.uk) feature line, VitePress sidebar config, `.env.example`.

- [ ] **Step 1:** Write; `npm run docs:build` (or the repo's VitePress build script) → no dead links.
- [ ] **Step 2:** Commit `docs(property): guide, backups, configuration, Railway`.

### Task 11: Verification and PR

- [ ] `go vet ./...`, `golangci-lint run`, `go test -race ./...`, `cd web && npx oxlint && npx tsc -b && npx vitest run`,
  docs build, `make layout`.
- [ ] Migration rehearsal: build `main` in a temp worktree, `homelander demo --dir <tmp>` to get a database from main,
  stop it, run this branch's migrations on a copy (`sqlite.Migrate`), check row counts of every table equal and
  `PRAGMA foreign_key_check` empty.
- [ ] Push, open the PR to `main` with the screenshots (1280 and 375) in the description and the builder's calls.
