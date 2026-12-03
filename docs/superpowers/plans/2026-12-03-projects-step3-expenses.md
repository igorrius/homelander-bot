# Projects, step 3: expenses and stage closing (#107)

> Design: `docs/superpowers/specs/2026-12-02-projects-design.md` §4 (Expenses, Show expense lines), §4.3, §6, §7,
> §11, §12, §13 step 3. Builds on step 0 (`expenses_on`, `show_expenses`, the empty `spent` fields) and #140 (admin
> routes reuse the cabinet's handlers; shared screens in `web/src/components/projects/`).

**Today:** the Expenses switch exists in the database and the API but is hidden; `spent` is `0` everywhere while it
is on; a stage set to Done records nothing; there are no project files and no CSV.

## Calls

1. **Who records expenses: the Money or Project tick, and admins** (the coordinator's brief; §6 already gives both
   ticks the lines). A new `OpExpenses` in `ProjectAccess.Can`; like money it is refused on a finished project for
   the team (`project_finished`), never for an admin. `OpMoneyView` (Money or Project, admins) reads the full list,
   deleted ones and history, and downloads the CSVs.
2. **Expenses are a part.** Every expense call answers `expenses_off` (409) while the project's Expenses switch is
   off; switching it off hides the lines and `spent` everywhere and keeps the rows (as the collection does).
3. **An expense** is what (≤200), amount (> 0, minor units, ≤ the target cap), day (not in the future), stage (any
   stage, also a Done one: receipts come late; 0 = the default stage — the open collection's, else the last not
   finished, else the last; the hidden stage when the project has none) and 0–5 files.
4. **Edits and deletions need a reason (≤500)** and keep history: `project_expense_history` stores a snapshot per
   version (fields + file ids), like contributions. **Delete is soft:** the row stays `deleted` with who, when and
   why; its files stay (evidence) and are shown to the team only; `spent` counts live expenses only. Removing a
   file from an expense while editing deletes that file (row kept as the fact, bytes and S3 copy removed) with the
   edit's reason.
5. **Stage closing = the stage's status becoming Done.** Whatever sets it (the status select, the closing dialog,
   the bot later) records `closed_by` / `closed_at`, and is audited as `stage.closed` (with from / to) instead of
   `stage.status_changed`. The closing dialog adds an optional note (≤2000) and 0–10 photos / acts. While the stage
   is Done the Work / Project team and admins may change the note and add or delete photos; moving it away from
   Done keeps the record, shown again when it is Done again. A project without stages has no stage closing.
6. **Files** live in `project_files` (one row per file, linked to exactly one of an expense or a stage's closing)
   with Property's backup columns. The bytes go to the same `DOCUMENTS_DIR` store under `p<id>-<sha16>.<ext>`;
   the document backup worker copies both kinds once, encrypted (S3 `documents/`, else the Telegram label) as
   `homelander-pfile-<id>-<sha16>.<ext>.age`; `homelander restore documents` and the restore after a database
   restore bring both back; the Backups page counts both. Same checks as Property: PDF / JPEG / PNG / WebP by the
   bytes, ≤10 MB. Served only by `GET …/projects/{id}/files/{fid}` (cabinet and admin), `private, no-store`, the
   document CSP, `nosniff`, `inline` with the original name.
7. **Who may open a file:** an expense file — whoever may see that expense's line (below); a closing file —
   whoever may see the project in the cabinet (residents of a published project, the team, admins), never the
   site. A file of a deleted expense or a deleted file is 404 for anyone but the Money / Project team and admins
   (deleted file: 404 for all).
8. **Who sees expense lines (§6):** admins and the Money / Project team always (deleted ones and history too);
   residents and Work-only members only with **Show expense lines** on, live lines only, no "recorded by". The
   site, the data space and MCP get the spent total only. **Balance** (collected − spent) goes to those who see
   who gave how much, only when both parts are on.
9. **Deleting** a stage with live expenses is refused (`has_expenses`), except the last one, which becomes the
   hidden stage with its expenses (as with contributions); its closing photos are deleted with it. Deleting a
   project with live expenses is refused (`project_has_expenses`, cancel it instead); its closing photos go with it.
10. **CSV** (§11): `GET …/{id}/contributions.csv?lang=` (needs the collection on) and `GET …/{id}/expenses.csv?lang=`
    (needs expenses on), Money / Project team and admins, `project.exported` with the kind. UTF-8 with BOM; `uk`
    semicolons and a decimal comma, otherwise commas and a point (the stock CSV's rule). Contributions: collection
    (stage title, "—" for the project's own), source (other source's name, or empty), premise (house · number),
    amount, way, date, state, recorded by, confirmed by, note — withdrawn ones left out, as in the list. Expenses:
    stage, what, amount, date, files (names joined by ", "), recorded by, plus state and reason so a deleted
    line is not silently dropped.
11. **Audit (§12):** `expense.created|updated|deleted` (target the project, the expense in the details, `before` on
    update), `stage.closed`, `stage.updated` for a closing note change, `project.file_uploaded|file_deleted` (file,
    expense or stage, name, type, size, sha256, reason), `project.exported` (kind, lang, rows).

## Data (migration `0028_project_expenses.sql`, additive)

- `project_stages`: `closed_note TEXT NOT NULL DEFAULT ''`, `closed_by INTEGER REFERENCES users ON DELETE SET NULL`,
  `closed_at TEXT`.
- `project_expenses` (id, project_id CASCADE, stage_id CASCADE, what, amount > 0, day, state live|deleted, reason,
  created_by / updated_by / deleted_by SET NULL, created_at, updated_at, deleted_at); indexes (project_id, state),
  (stage_id, state).
- `project_expense_history` (id, expense_id CASCADE, at, by_user, action, snapshot JSON, reason).
- `project_files` (id, project_id CASCADE, expense_id CASCADE NULL, stage_id CASCADE NULL — exactly one, file_name,
  content_type, size, sha256, stored_name, uploaded_by, uploaded_at, deleted_by, deleted_at, delete_reason, backup_*
  as `property_documents`); index on the backup queue like Property's.

## Domain

- `project_expense.go`: types (`Expense`, `ExpenseSnapshot`, `ExpenseEvent`, `ProjectFile`, `ExpenseRepo` incl. files
  and the backup queue), errors `ErrExpensesOff`, `ErrProjectHasExpenses`, actions.
- `project_expenses.go`: `AddExpense`, `EditExpense`, `DeleteExpense`, `Expenses` (visibility per call 8),
  `ExpenseHistory`, `OpenProjectFile`, spent sums into `ProjectDetail.Spent` / per stage.
- `project_closing.go`: `CloseStage` (note + files, status → Done), `SetClosingNote`, `AddClosingFiles`,
  `DeleteProjectFile`; `UpdateStage` records the closing when the status becomes Done.
- `project_export.go`: `ExportContributions`, `ExportExpenses` writers.
- Perms: `OpExpenses`; `ProjectAccess.SeesExpenseLines(p)`.
- `projects.list`: `spent` and stage `spent` filled from live expenses.
- Backup: `domain.FileBackupQueue` (PendingBackups / BackupDone / BackupFailed / BackupStats) — the Property repo
  and the projects' files repo both are one; `backup.DocumentBackup` runs over a list of queues each with its
  backup-name function; restore uses the stored backup name when there is one.

## HTTP

Shared (cabinet `asCabinetUser` + admin through `projectManageRoutes`):
`GET|POST /{id}/expenses`, `GET|PATCH /{id}/expenses/{eid}`, `POST /{id}/expenses/{eid}/delete`,
`POST /{id}/stages/{stageId}/close` (multipart: note, files), `PATCH /{id}/stages/{stageId}/closing` (note),
`POST /{id}/stages/{stageId}/files` (multipart), `POST /{id}/files/{fid}/delete` (reason), `GET /{id}/files/{fid}`,
`GET /{id}/contributions.csv`, `GET /{id}/expenses.csv`. Expense create / edit are multipart (fields + `files`;
edit: `removeFiles` comma list, `reason`). Bodies capped at 5 × 10 MB (+ fields) or 10 × 10 MB for closing.

Project DTO: `spent` (expenses on), `balance` (call 8), `stages[].spent`, `stages[].closing` {note, closedBy,
closedAt, files[]} for signed-in viewers when the stage is Done, `can.expenses`, `can.seeExpenses`,
`can.export`. File DTO: id, name, contentType, size, url (the place's own base).

## Web

- `components/projects/ProjectFiles.tsx`: file list with image thumbnails and PDF chips (opens the URL), a file
  picker with the limits.
- `components/projects/ExpensesBlock.tsx` (management): Expenses switch + "Show expense lines to residents", spent
  (and balance), the list (stage, what, amount, day, files, recorded by; deleted struck through with the reason),
  add / edit modal with files and reason, delete with reason, history modal, `expenses.csv` download.
  `contributions.csv` download in `ContributionsBlock`.
- `components/projects/StageClosing.tsx`: the closing dialog (note + photos) opened when a stage is set to Done
  (or "Closing record" on a Done stage) — used in `StagesBlock`.
- Cabinet `ProjectPage`: spent next to the money (or its own Expenses card without the collection), expense lines
  with receipts when visible; stage list shows a Done stage's closing note, who / when and photos.
- Admin page: the same blocks through `ProjectManageBlocks`.
- Public page: spent from `projects.list` only.

## Tests

- domain: permissions per tick (Money, Project add / edit / delete; Work and residents refused; finished project;
  admin); expenses off; validation; history and reasons; soft delete and spent; visibility of lines (switch, Work,
  resident, admin, deleted); stage closing via status and dialog, note and file limits, closing visibility;
  file deletes; stage and project delete rules; projects.list has spent, no lines; CSV contents both languages.
- backup: the worker backs up project files under their name; restore finds them.
- httpapi: every endpoint refuses residents / Work / other projects as per calls 1, 7, 8; admin routes work for an
  admin outside the team; cabinet routes drop admin rights; file endpoint headers; CSV headers and BOM; multipart
  limits.
- web: expenses block (add with file, edit with reason, delete), closing dialog from the status select, resident
  page with and without lines, admin page.
- Layout: `admin-project-expenses`, `admin-expense-new`, `admin-stage-close`, `cabinet-manage-expenses`,
  `cabinet-project-expenses`, `cabinet-project-closing`, `cabinet-project-nomoney-expenses`, uk + en, 1280 + 375.

## Docs

Guide `projects.md` + uk (Expenses, Closing a stage, CSV, files and backups), cabinet page + uk, backups page
(project files are backed up with the documents), README line, design §15 calls.
