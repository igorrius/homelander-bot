# Premises register, step 5: audit export — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An admin downloads the premises register of one house or the whole community as a ZIP for an audit: `register.csv` (state on a chosen date), `history.csv` (every record ever, deleted documents without their files) and `documents/` (every current file).

**Architecture:** One builder in the domain (`property_export.go`) reads the scope's premises, records, documents and the audit entries of deleted records in one read transaction, then writes the ZIP to any `io.Writer`: the documents first (straight from the document store), the two CSV files last, so they name exactly the files that made it in. Small exports stream to the browser from a GET (like the stock CSV); larger ones are built by a goroutine into a folder on the volume (`exports` next to the database) and tracked in a table `register_exports` (migration 24), with a random token as the download link, kept for a day. A sweeper removes expired and stale files hourly and on start.

**Tech Stack:** Go (domain, sqlite, httpapi, `archive/zip`, `encoding/csv`), SQLite migration, React + Mantine + TanStack Query, vitest, Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-01-premises-register-design.md` — §10.5 (this step), §6, §10.2, §10.4, §14, §15, §16 call 15, §17.1; addendum `2026-12-01-premises-entrances-design.md` (entrance column).

## Global Constraints

- Admin only on every route (they are all under `/api/v1/admin`, behind `RequireAdmin`), the module must be on (`require`), including the download of a prepared file.
- Temporary files live on the volume, outside anything served (`<folder of DATABASE_PATH>/exports`, mode 0700, files 0600); expired ones are removed hourly and on start; a build cut by a restart is marked failed and its partial file removed.
- No owner data reaches the data space, MCP or the public site; nothing here touches them.
- CSV in UTF-8 with a BOM and CRLF, comma in English and semicolon in Ukrainian, like the stock CSV (`WritePremiseCSV`); headers and types in the admin's interface language.
- Audit `register.exported` (actor, scope, house, date, counts, mode, size) once per export.
- Public repo: no real names, phones or addresses in tests, fixtures, docs or screenshots.
- Every new screen at 1280 and 375 px in UK and EN in `scripts/layout-check.mjs`.

## Builder calls (for the PR description)

1. **Threshold: 25 MB.** The estimate is the documents' bytes plus the CSV rows plus the ZIP overhead. Up to 25 MB the admin gets one "Download" button and the ZIP streams straight away; above it the button is "Prepare in the background". The server refuses a direct download above the threshold (`size: too_large`), so a large community never ties up a request. The write deadline of a download is lifted for that one response (the server's default is 60 s).
2. **Prepared exports.** Kept 24 hours after they are ready, then deleted with their row. One builds at a time (`export: busy`); at most 3 are kept at once (`export: too_many`, delete one first). Every admin sees every prepared export with who started it; any admin can download or delete it. The link is `/api/v1/admin/property/exports/<token>/file`, the token 32 random bytes (hex); it works only for a signed-in admin, only while the export is ready and not expired.
3. **Scope.** All, one house, or "Common" (community-level premises; the same choice the stock CSV offers). "All" includes the common premises and archived houses.
4. **register.csv:** one row per ownership held on the date (valid from ≤ date < valid to) that is not rejected; a premise with none gets one row with empty owner columns, so every premise is listed. Columns: house, entrance, number, type, total area, owner, owner kind, share, valid from, state, verified by, verified at, documents (the names inside `documents/`). The state is the record's current state; who owned on the date is decided by the record's dates.
5. **history.csv:** one table, a row per record or document, a "record" column saying which: ownerships and powers of attorney (every one, closed and rejected too), records deleted by an admin or withdrawn by a resident (their last state comes from the audit log, with who, when and why), and documents (every one: kind, original name, the name in the ZIP, size, SHA-256, uploaded by / at, records it backs; deleted ones with who, when and why and no file). Who rejected a record comes from its latest `*.rejected` audit entry.
6. **File names:** `<house>-<number>-<record>-<kind>.<ext>`. House is the house name, or `common`; record is `ownership<id>` or `poa<id>` (the lowest linked ownership, else the lowest linked power of attorney), `unlinked` for a document that backs no record (e.g. left by a withdrawn submission); kind is the English code (`extract`, `contract`, `inheritance`, `poa`, `other`). Letters and digits of any script are kept, anything else (spaces, slashes, dots, `·`) becomes `_`, each part at most 40 characters. A second document with the same name gets `-2`, `-3`… by document id. Documents are "current" when not deleted, whatever the date.
7. **Missing files.** A document whose file is not on the volume (documents not restored yet) is left out of `documents/`; its row in both CSV files says "file missing" instead of a name. The export still succeeds.
8. **CSV formulas.** A text cell starting with `=`, `+`, `-`, `@`, tab or CR gets a leading `'` so Excel and LibreOffice show it as text (owner names and reasons come from residents too).
9. **Documents are stored, not compressed** (scans are already compressed); the CSV files are deflated.

## Review Focus

1. A non-admin, a signed-out user, a wrong token, an expired or deleted export → 401 / 403 / 404, never a file (Task 4 tests).
2. A date before a sale → the old owner in `register.csv`, the new one only in `history.csv` (Task 2 `TestExportDateCutoff`).
3. A deleted document: its row in `history.csv` with who / when / why, nothing in `documents/` (Task 2 `TestExportDeletedDocument`).
4. Restart while building / after expiry → no file left in the folder, the row failed or gone (Task 3 `TestSweep*`).
5. Cyrillic house and owner names open in Excel: BOM, `;` in Ukrainian, UTF-8 flag on ZIP names (Task 2 tests read the bytes).

---

### Task 1: Migration 24 and storage

**Files:**
- Create: `internal/storage/sqlite/migrations/0024_register_exports.sql`
- Modify: `internal/domain/property.go` (repo methods), `internal/domain/audit.go` (`AuditFilter.Actions`), `internal/storage/sqlite/property.go`, `internal/storage/sqlite/audit.go`
- Test: `internal/storage/sqlite/property_test.go`

**Interfaces:**
- `register_exports(id, token UNIQUE, scope 'all'|'house'|'common', house_id, day, lang, status 'building'|'ready'|'failed', size, error, counts (JSON), created_by, created_at, finished_at, expires_at) STRICT`.
- `PropertyRepo`: `ExportOwnerships(ctx, houseID *int64) ([]Ownership, error)`, `ExportPOAs`, `ExportDocuments` (deleted ones too; nil = all, 0 = community premises); `CreateExport(ctx, *RegisterExport)`, `UpdateExport(ctx, *RegisterExport)`, `ExportByToken(ctx, token)`, `ListExports(ctx)`, `DeleteExport(ctx, id)`.
- `AuditFilter.Actions []string`.

- [ ] Test `TestExportReads`: two houses, records and documents on both → per-house reads return only that house's, `nil` all, `0` the community premise's; deleted document included. `TestRegisterExportsRoundTrip`: create, update to ready, by token, list newest first, delete. Audit filter by actions.
- [ ] Implement; `go test ./internal/storage/sqlite/` PASS. Commit.

### Task 2: Domain — the ZIP

**Files:** Create `internal/domain/property_export.go`, `internal/domain/property_export_test.go`.

**Interfaces:**
- `type ExportRequest struct{ HouseID *int64; Day, Lang string }`
- `type ExportCounts struct{ Premises, Ownerships, POAs, Documents, DeletedDocuments, MissingFiles int }`
- `type ExportEstimate struct{ ExportCounts; Size int64; Background bool; Limit int64 }`
- `func (s *PropertyService) EstimateExport(ctx, ExportRequest) (ExportEstimate, error)`
- `func (s *PropertyService) WriteExport(ctx, w io.Writer, ExportRequest, a Actor, mode string) (ExportCounts, error)` — audits `register.exported`.
- `const ActRegisterExported = "register.exported"`, `ExportStreamLimit = 25 << 20`.
- Validation: `date` (`invalid`), `house` (`not_found`), `size` (`too_large` for a direct download above the limit).

- [ ] Tests (fake document store in memory, made-up names): `TestExportZipContents` (entries, BOM, `;` for uk, file names with a Cyrillic house, collision suffix, `unlinked`), `TestExportDateCutoff`, `TestExportDeletedDocument`, `TestExportDeletedRecords` (deleted and withdrawn rows from the audit), `TestExportMissingFile`, `TestExportScope` (one house has none of the other's), `TestExportAudited`, `TestExportFormulaCells`, `TestEstimate`.
- [ ] Implement; PASS. Commit.

### Task 3: Domain — prepared exports and the sweeper

**Files:** Create `internal/domain/property_export_jobs.go`, `internal/docstore/exports.go` (+ tests).

**Interfaces:**
- `type ExportFiles interface{ Create(id int64) (ExportFile, error); Open(id int64) (ExportReader, error); Remove(id int64) error; IDs() ([]int64, error) }`; `ExportFile` = `io.Writer` + `Commit() (size int64, err error)` + `Abort()`; `ExportReader` = `io.ReadSeekCloser` + `Size() int64`.
- `type RegisterExport struct{ ID; Token; Scope; HouseID *int64; Day, Lang; Status; Size; Error; Counts ExportCounts; CreatedBy *int64; CreatedAt; FinishedAt, ExpiresAt }`
- `PropertyService.Exports ExportFiles`; `StartExport(ctx, ExportRequest, a) (RegisterExport, error)`, `ListExports(ctx)`, `OpenExport(ctx, token) (RegisterExport, ExportReader, error)`, `DeleteExport(ctx, token, a)`, `SweepExports(ctx, startup bool) error`, `RunExportSweeper(ctx)`.
- `docstore.Exports` in `<folder of DATABASE_PATH>/exports`: `export-<id>.zip`, written as `.part` then renamed.

- [ ] Tests: `TestStartExportBuilds` (ready, file there, counts, expires in 24 h, audit once), `TestStartExportBusy`, `TestStartExportTooMany`, `TestOpenExpired` (404 after a day), `TestSweepStartup` (building → failed, stray and `.part` files removed), `TestSweepExpired`, `TestDeleteExport`.
- [ ] Wire in `cmd/homelander/main.go`: `property.Exports = docstore.NewExports(...)`, `SweepExports(ctx, true)` before serving, `go property.RunExportSweeper(ctx)`. Commit.

### Task 4: HTTP

**Files:** Modify `internal/httpapi/property.go`; create `internal/httpapi/property_export.go`, `internal/httpapi/property_export_test.go`; `internal/httpapi/apitest_test.go` (exports folder in the test API).

**Routes (admin):**
- `GET /api/v1/admin/property/export/estimate?house=&date=` → counts, `size`, `background`, `limit`
- `GET /api/v1/admin/property/export.zip?house=&date=&lang=` → the ZIP (`Content-Disposition: attachment; filename=register-<scope>-<date>.zip`, `no-store`)
- `POST /api/v1/admin/property/exports` `{house, date, lang}` → 202 export
- `GET /api/v1/admin/property/exports` → `{items}`
- `GET /api/v1/admin/property/exports/{token}/file` → the file (`http.ServeContent`, resumable)
- `DELETE /api/v1/admin/property/exports/{token}` → 204

- [ ] Tests: a resident and a signed-out client get 403 / 401 on every route; download streams a valid ZIP with `register.csv`; too large → 422; background flow (POST → poll list → ready → file) with a tiny limit; wrong token 404; expired 404; module off → refused. Commit.

### Task 5: Admin UI

**Files:** Create `web/src/api/propertyExport.ts`, `web/src/pages/admin/property/ExportPage.tsx`, `web/src/pages/admin/property/Export.test.tsx`; modify `PropertyHeader.tsx` (tab "Export"), `App.tsx` (route `property/export`), `web/src/locales/{uk,en}.json`.

- [ ] Page: scope select (all / houses / common) and date (`DayInput`, default today) in one row; a summary card with the counts and "about N MB"; "Download" (link to `export.zip`) or "Prepare in the background" with a note why; the list of prepared exports (scope, date, size, who, state, expires, Download / Delete), refreshed every 3 s while one builds.
- [ ] Tests: estimate shown; small → download link with the query; large → POST and the list shows it building, then ready with a link; failed shows the error; delete confirms. `npx tsc -b`, `npx vitest run`, `npx oxlint`. Commit.

### Task 6: Demo, layout check, docs, PR

- [ ] Layout: `property-export` (the page with the estimate and a ready prepared export), at 1280 and 375, UK and EN; look at every PNG.
- [ ] Docs EN + UK: `docs/guide/property.md` "Export for an audit" (how, what is inside, the 25 MB rule, a day, file names), screenshot; README feature line if it lists Property.
- [ ] `go vet ./...`, `go test -race ./...`, web checks, `npm run docs:build`, `make layout`. Push, PR "Premises register, step 5: audit export".
