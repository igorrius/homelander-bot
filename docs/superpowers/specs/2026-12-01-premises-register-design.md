# Premises register — design

- **Date:** 2026-12-01
- **Status:** Direction agreed with the owner in a brainstorm (2026-12-01); open decisions settled (§17). Calls the designer made
  without the owner are marked **(call)** and listed in §16.
- **Owner:** Igor Artasevych
- **Issue:** #110. Unblocks #107 (projects: contributions by area) and #109 (area-weighted voting
  with an e-signature).
- **Builds on:** [foundation and identity](2026-11-27-m0-m1-foundation-and-identity-design.md)
  (houses, residencies), [polls and votes](2026-11-30-polls-and-votes-design.md) (ballot units),
  [database backups](2026-11-28-database-backups-design.md).

## 1. Intent

Today a house is a name plus a range of apartment numbers (`apartment_from`–`apartment_to`), and a
resident is tied to a house and a number. The system knows nothing about the apartment itself, and
nothing exists besides apartments.

Real communities are irregular. The owner's own complex has 7 sections, numbered through without
overlaps, but with extra apartments built later on technical floors and numbered at the end (a
section with 470–580 also has 1000). Commercial premises take the first two floors in one house,
the first floor in the next, and in a third house a shop sits on the first floor among apartments
(facing the street while the flats face the yard). Parking may be on −1, −2 and deeper, several
floors up, or a separate building next to the house in common ownership. Technical rooms may belong
to a section or to the whole complex.

The **premises register** replaces the apartment range with a real **housing stock**: every premise
is a record with its house, floor, number, type and (later) area, built quickly from rules and
corrected by hand. On top of it, a **property** part records who owns each premise and in what share,
backed by documents that an admin has checked against the papers, with a full history. That is what
an ОСББ needs to show to an auditor at any moment and what area-weighted voting (#109) and
contributions by area (#107) will read.

The owner's words: the system should be "comprehensive and closed": every ownership document is in
the system; once a record is verified, it stays verified and saved, and the log shows every step.

## 2. Goals, non-goals, anti-goals

### Goals

- Replace the apartment range with premises everywhere (registration, residencies, admin, cabinet,
  polls, penalties, stats), migrating existing data automatically, with nothing lost and every
  current feature working the same the day after the upgrade.
- Let an admin build a section in minutes from floor rules, then fix the exceptions right on the
  floor grid ("шахматка") without scrolling back and forth.
- Premise types: apartment, non-residential (commercial), technical, parking place, storage room.
  Floors can be negative. A premise may belong to a house or to the whole community.
- Areas (total, living), rooms, notes; bulk import from a spreadsheet.
- Ownership: several owners per premise with fractional shares ("2/5"), owners who are not users of
  the system (abroad) or are organisations, history by dates (sale = close one record, open another),
  powers of attorney with a validity period, documents for every record, an admin verification step,
  everything in the audit log, export for an audit.
- Residents submit ownership documents and powers of attorney from the cabinet; admins can enter them
  too.
- Privacy: residents and the site see only counts and their own premises; coloured grids (who lives
  where, verification, votes) are admin-only.
- Every list fits the screen (pagination, search, filters); every new screen is checked at 1280 and
  375 px by an automated layout check.

### Non-goals

- Entrance / section hierarchy inside a house. A section stays a "house" in the system, as today
  (it draws better on the quarter and people pick their section at registration). A multi-entrance
  building in another community is entered as one "house" per entrance (§4.1).
- Area-weighted voting, signatures, quorum rules (#109); contributions by area (#107). They read the
  register later.
- A national property registry integration. Data comes from documents the admin holds.
- Tax IDs, passport numbers and similar fields as structured data. They may appear inside a scanned
  document; we do not index them.

### Anti-goals

- **Breaking what works.** After step 1 a resident registers, votes and is shown exactly as before.
  A failed or partial migration that loses a residency or a ballot is the worst outcome.
- **A map for burglars.** No public or resident view shows which apartments are empty.
- **Silent edits of verified data.** A verified ownership changed without a trace defeats the purpose.
- **Layouts that fall apart.** The owner has seen forms out of line and lists stretching a page to
  thousands of pixels; that must not happen here (§12).
- **Two sources of truth.** No "range or premises" fallback forever.

## 3. Approaches

- **A. One big change** (stock, migration, property, documents, cabinet in one PR): too big to review,
  nothing to try on a real house for a long time. Rejected.
- **B. Steps, each a working release (chosen by the owner).**
  1. Housing stock: premises, rules and exceptions, floor grid with the generator, migration from
     ranges, registration with a premise picker, polls / penalties / cabinet on premises, public counts.
  2. Areas: total and living area, rooms, spreadsheet import, area statistics.
  3. Property in the admin panel: owners, shares, history, documents, verification queue, audit.
  4. Cabinet: residents submit ownership documents and powers of attorney; the bot reports the result.
  5. Export of the register with documents for an audit.
- **C. Premises next to the ranges** (optional, fall back to the range): lower migration risk, but two
  sources of truth forever. The owner asked for a replacement. Rejected.

Each step is built in its own session from this document; this brainstorm session coordinates (§18).

## 4. Concepts

### 4.1 House

Unchanged meaning: one building or one section of a big building, what a resident picks. New field
`kind`:

- `residential` (default): a section or a house with flats; appears at registration.
- `other`: a separate non-residential building of the community (a parking building, a boiler house).
  Has premises (parking places, technical rooms) and a place on the quarter; never offered at
  registration as a house to live in, but its premises can be picked by type (§7.1).

`apartment_from` / `apartment_to` go away after the migration (§9). `floors` stays as an optional
manual value; when empty, the quarter uses the highest floor of the house's premises **(call)**.

A community with several multi-entrance buildings enters each entrance as a house named like
"Буд. 2 · під'їзд 3". An optional "building" label to group them can be added later if counting per
building is ever needed; it is not part of this work.

### 4.2 Premise

| Field | Notes |
|---|---|
| `house_id` | nullable: no house = belongs to the whole community (shared boiler room, common parking) |
| `floor` | integer, may be negative; 0 is a ground floor ("цоколь", allowed since 2026-12-01, migration 21); nullable only for premises migrated without a floor |
| `number` | text: "512", "12а", "Н-1", "П-14"; unique within its house (or within the community-level set) |
| `type` | `apartment`, `nonresidential`, `technical`, `parking`, `storage` |
| `sort_key` | order on the floor (derived from the number by default: numeric part, then the rest) |
| `area_total`, `area_living`, `rooms` | step 2; areas in hundredths of m² as integers **(call)** |
| `notes` | free text ("facing the street") |
| `origin` | `rule` (made by a rule and untouched), `manual` (added or edited by hand), `migrated` (made by the step-1 migration) |
| `rule_id` | the rule that made it while `origin = rule` |
| created/updated by/at | |

A premise with residents, owners, documents or ballots cannot be deleted (§5.3). Otherwise it can.

### 4.3 Rules and exceptions

A **rule** belongs to a house: floors `from`–`to` (0 skipped), `per_floor` premises, a `type`, a
number `prefix` ("", "Н-", "П-") and the first number `start`. Numbers run floor by floor upwards,
left to right, continuing between floors (3rd floor 470–475, 4th 476–481…). Rules are stored: they
describe the house and are shown above the grid.

**Premises are always stored as rows**; rules are the tool that makes them. An **exception** is a
premise with `origin = manual`: one added by hand (1000 on the 26th floor), or a rule-made one whose
number, type or floor an admin changed. **Editing a rule-made premise by hand turns it into `manual`
and clears `rule_id`** **(call)**; from then on Apply never touches it. A rule-made premise an admin
removes is remembered as a removed number of that rule (a small `premise_rule_skips` list), so the
next Apply does not create it again **(call)**. The grid marks manual premises.

## 5. Building a house's stock (admin)

### 5.1 Rules panel

Above the grid, the house's rules as rows of inputs (floors from / to, per floor, type, prefix, first
number) with "+ Rule" and a delete button per row. Below them a live summary ("Will be: 138
apartments, 8 non-residential, 16 parking places, 1 technical"). Changing rules does not touch the
data until **Apply**.

### 5.2 Apply = a preview of the difference

Apply computes the difference between what the rules produce and the current rows, matching by
number:

- numbers the rules produce and the rows lack → **created**;
- numbers in both → **updated** where floor or type differ (this is how migrated premises without a
  floor get their floors);
- rows with `origin = rule` or `migrated` that the rules no longer produce → **removed**.

Matching by number considers only `rule` and `migrated` rows; a `manual` row with the same number
blocks creation of that number and is listed as "kept (edited by hand)". A matched `migrated` row
becomes `origin = rule` with the rule's floor and type. This is how the step-1 migration's leftovers
disappear: a section stored today as 470–1000 to fit apartment 1000 migrates as 531 premises; after
the admin adds rules for 470–580 and a manual 1000, Apply removes the ~420 empty `migrated` numbers
in one go (those with residents are kept and listed).

The admin sees the three lists (counts, expandable, paginated) and confirms. Removal is refused for
any premise that has residents, owners, documents or ballots; the preview lists those as "kept" with
the reason. `manual` premises are never removed by Apply. The whole apply is one transaction and
one audit entry with the counts.

### 5.3 The floor grid ("шахматка")

One grid per house, picked by house chips at the top (sections, then `other` buildings, then
"Common" for community-level premises). Rows are floors, highest at the top; premises without a floor
are in a last row "No floor". Each row ends with a "+" cell.

- **Clicking a premise or "+" opens a popover anchored to that cell** (above it near the bottom of
  the grid), not a panel at the end of the page. Fields: number, type, area (step 2), and buttons
  *Save*, *Remove*, a link *Card* to the premise page. "+" opens the same popover for a new premise
  with the next free number; closing without saving creates nothing. Esc or a click outside closes it.
  Number uniqueness is checked as you type. On a phone the popover becomes a bottom sheet.
- The grid scrolls horizontally inside its card on narrow screens; the page itself never scrolls
  sideways. A very tall house keeps its floor labels readable; the popover always stays in view.
- **Colour by:** type (default) and registration (has residents / empty). Step 3 adds ownership
  verification (verified / pending / no documents); polls can add votes later. **All colouring is
  admin-only.**
- A legend explains the colours. Exceptions get a small corner mark.

The owner reviewed an interactive mock of this grid and the popover (2026-12-01) and approved it.

### 5.4 Premises list and premise card

Besides the grid, a **list** of all premises with search by number, filters (house, floor, type,
has residents, verification state from step 3) and pagination, for work that is easier as a table.

The **premise card** (`/admin/premises/:id`) shows the fields, the residents (from residencies), and
from step 3 the owners, powers of attorney, documents and the premise's audit history.

## 6. Who sees what

| Who | Sees |
|---|---|
| Public site, AI-built pages (data space) | per house and total: count of premises by type; total area (step 2). No numbers, no occupancy **(call: counts only)** |
| Resident (cabinet) | their own premises: house, number, floor, type, area; from step 3 their own ownership records and documents, and for each of their premises a summary "verified 1 of 2 owners" without other owners' names or documents |
| Admin | everything, coloured grids, owners, documents, history |
| MCP clients | the same public counts as the data space; never owners, shares, documents or occupancy **(call)** |

The public counts are a read-only data item owned by the system (like module-owned items, e.g.
`feed.posts`), e.g. `premises.stats`, so AI-built pages can show them.

## 7. Residents and the rest of the system (step 1)

### 7.1 Registration

One field "Apartment" with type-ahead over the premises a person can live in or use: types
`apartment`, `nonresidential`, `parking`, `storage` **(call: not `technical`)**. Typing "512" shows
"Секція 3 · кв. 512"; when two houses have the same number both are shown with the house name. The
separate house select goes away **(call)**; the house is implied by the premise. Free typing of a
number that is not in the stock is not possible (as today).

The registration page is public, so the picker must not dump the stock: a search endpoint returns
at most 20 matches for what was typed (at least one character), with house, number and type only,
never occupancy, and is rate limited like the other public endpoints **(call)**. Numbers were public
before too (the ranges were); types are not sensitive.

### 7.2 Residencies

`residencies.premise_id` replaces `(house_id, apartment_number)`. The admin residency editor picks a
premise the same way. The status a person chose at registration (owner / tenant / registered…) stays
what it is: **their own statement**. Legal ownership is only what step 3 records and an admin
verifies (owner's decision).

### 7.3 Polls

A ballot unit in apartment mode becomes the premise: key `p<premiseId>` instead of
`h<house>a<apartment>`. Eligibility is unchanged in meaning: a resident votes for each premise they
are registered in that matches the poll's houses, statuses and **premise types** (a new poll setting,
default apartment + non-residential; §17.2). Existing ballots, changes and ballot
messages are rewritten by the migration (§9). Bot callback data that carries the old key format on
messages already sent must keep working: the parser accepts both formats and maps the old one through
the migration's mapping **(call)**.

### 7.4 Everything else

House stats ("apartments total / with residents") count premises of type `apartment` (other types
shown separately). Penalties, the user card, the cabinet "My home", the users list and the admin
application list show the premise number (and house) instead of the apartment integer. The quarter on
the built-in home page keeps working: it gets floors from the house or from the stock (§4.1) and draws
`other` buildings too.

## 8. Areas (step 2)

- Fields `area_total`, `area_living`, `rooms` on the premise card and in the grid popover (total area
  only in the popover).
- **Import** from CSV (and XLSX if cheap; otherwise CSV only, **call**) with columns house, number,
  floor, type, area_total, area_living, rooms, notes. A dry run shows per-row results (create /
  update / error with reason) on a paginated table before anything is written; one audit entry with
  counts on apply. Rows match existing premises by house + number.
- Stats: total and living area per house and in total, average apartment area; public counts gain
  total area.

## 9. Migration from ranges (step 1)

One schema migration plus Go code where SQL is awkward, inside one transaction:

1. For every house create premises `apartment_from`..`apartment_to`, type `apartment`, no floor,
   `origin = migrated`. Migrations are SQL files today; this step adds a Go migration hook (or a
   recursive CTE if it stays readable) **(builder decides)**.
2. Point every residency at its premise. A residency whose number is outside its house's range (should
   not exist; the admin UI refused it) gets a premise created for it rather than being dropped.
3. Rewrite `poll_ballots.unit`, `poll_changes.unit`, `poll_messages.unit` from `h<h>a<n>` to
   `p<id>`. (`polls.result` holds only counts, no unit keys.)
4. Drop `apartment_from`, `apartment_to` and `apartment_number` (SQLite table rebuild where needed).

A count check before and after (residencies, ballots) fails the migration if anything is missing.
The upgrade notes tell admins to make a backup first (the existing backup command) and then, at
leisure, open each house and add rules: Apply then assigns floors to the migrated premises by number
(§5.2).

## 10. Property (step 3, built-in module "Property")

A built-in module (registry code `property`), on by default, that an admin can turn off: some
communities will not want to store scans **(call)**. The stock itself (steps 1–2) is core and cannot
be turned off: registration depends on it.

### 10.1 Records

- **Owner** (a party): `kind` person or organisation, display name, optional link to a user
  (`user_id`), optional contact notes. One person may own several premises. Linking to a user is done
  by an admin; the card suggests users with a matching name or phone **(call)**.
- **Ownership**: premise, owner, share as integer numerator / denominator (2/5; shown as a fraction,
  never as a rounded percent), `valid_from`, `valid_to` (null = current), `state`
  (`pending` / `verified` / `rejected`), verified by / at, rejection reason, documents.
- **Power of attorney**: premise, the owner it is from, the representative (a user, or a name if not
  a user), scope as text ("voting at meetings"), `valid_from` / `valid_to`, state and documents like
  an ownership. An expired one simply stops acting and stays in history.
- **Document**: kind (extract from the property register, contract, inheritance certificate, power
  of attorney, other), file name, content type, size, sha256, who uploaded it and when, which records
  it backs. Files are PDF, JPEG, PNG or WebP, sniffed, at most 10 MB each **(call)**.

### 10.2 Rules

- A record cannot become `verified` without at least one document.
- Changing what a verified record **asserts** (premise, owner, share, `valid_from`, the
  representative or scope of a power of attorney) sets it back to `pending`; the audit entry stores
  the before and after. Nothing changes silently.
- These keep the state but are audited **(call)**: closing a record with `valid_to` (a sale, an
  expired power of attorney), adding a document, fixing the owner party's display name or linking it
  to a user. Deleting the **only** document of a verified record is refused until another one is
  attached.
- Ownership is never overwritten for a sale: the old record gets `valid_to`, a new one is opened.
  Records are not deleted, except a `pending` one made by mistake, by an admin, with a reason (audit).
- For a date, the shares of a premise's current verified ownerships should sum to 1. If not, the card
  and the queue show a warning; saving is still allowed (papers are often incomplete).
- "Who owned what on date D" is answerable from the records (#109 will use the poll's opening date).
- Documents are deleted only by an admin, with a reason, recorded in the audit log (a wrongly
  uploaded passport must be able to disappear). The record keeps the fact that a document existed.

### 10.3 Admin UI

- **Verification queue** (like applications): pending ownerships and powers of attorney, newest
  first, paginated, filter by house. Opening one shows the document viewer next to the data; buttons
  *Verified* and *Reject with reason*.
- On the premise card: owners with shares and state, current and past (history collapsed), powers of
  attorney, documents, "+ Owner", "+ Power of attorney", upload.
- An owner card listing their premises and records.
- The grid gains the colouring "ownership verification".

### 10.4 Where the files live

Files on the server's volume, backed up one by one (§17.1). The Telegram backup copy stops at 50 MB
(`internal/backup/engine.go`), which is why scans stay out of the database.

## 10.5 Export for an audit (step 5)

Admin-only, audited (`register.exported`), for one house or the whole community **(calls)**:

- a ZIP with `register.csv` (state on a chosen date, default today: premise, area, owner, share,
  verified by / at, document file names), `history.csv` (every ownership and power of attorney ever,
  including closed and rejected, with states and dates; deleted documents listed with who deleted
  them, when and why, without the file), and `documents/` with every current file named
  `<house>-<number>-<record>-<kind>.<ext>`;
- built in the background when large, with a download link in the admin panel when ready (kept for a
  day); the size is shown before starting.

## 11. Cabinet submissions (step 4)

- In "My home", for each premise: "Ownership documents": the person's own records and states, and
  "Submit": choose "I am an owner" (with share) or "Power of attorney" (from whom, until when), attach
  1–5 files. This creates a `pending` record linked to the user (and an owner party linked to them).
- States shown: pending / verified / rejected with the reason. Other co-owners are shown only as the
  summary "verified 1 of 2 owners".
- The bot tells the person when an admin verifies or rejects their record (same delivery as other
  bot notifications, in their language).
- Rate limits per user on submissions; the same file checks as the admin upload.

## 12. Layout and list quality (all steps)

- No list grows without bound: the verification queue, premises list, apply preview, import preview,
  owners, documents and history are paginated or collapsed, with search and filters where they help.
  Large grids scroll inside their card.
- Forms use the same field grid as the rest of the admin panel; labels and inputs line up.
- **Automated layout check:** a Playwright script (there is already Playwright in the root
  `package.json`, used by `scripts/screenshots.mjs`) opens every new page and popover on demo data at
  1280 and 375 px, saves screenshots, and fails when the document scrolls sideways or when an element
  sticks out of its card. It runs in CI **(call)**. Each step's builder looks at the screenshots
  before handing over.
- Demo data (`cmd/homelander/demo.go`) gets a realistic stock: several sections with commercial
  floors, an extra apartment on a technical floor, a parking building, and (step 3) owners with shares
  and fake documents, so the check and the screenshots have something to show.

## 13. Data model sketch

New migration files only (one per step). Names are a suggestion.

- `houses`: + `kind TEXT NOT NULL DEFAULT 'residential'`; − `apartment_from`, `apartment_to` (step 1).
- `premises` (step 1; areas in step 2): as §4.2; `UNIQUE(house_id, number)`, plus uniqueness of
  `number` among rows with `house_id IS NULL`; index on `(house_id, floor, sort_key)`.
- `premise_rules` (step 1): `id, house_id, floor_from, floor_to, per_floor, type, prefix, start,
  sort_order`.
- `residencies`: `premise_id` replaces `apartment_number`; `house_id` removed or kept as a derived
  copy **(builder decides; one source of truth)**.
- Step 3: `property_owners`, `ownerships`, `powers_of_attorney`, `property_documents`,
  `property_document_links` (document ↔ ownership / power of attorney). File bytes per §17.

## 14. Audit

New actions, all with the premise or record as target: `premise.created`, `premise.updated`,
`premise.deleted`, `premises.rules_applied` (counts), `premises.imported` (counts), and in step 3
`ownership.created|updated|verified|rejected|closed|deleted`,
`poa.created|updated|verified|rejected|deleted`, `document.uploaded|deleted`, `owner.linked`,
`register.exported`. Updates store before / after. Cabinet submissions are logged with the resident as
the actor.

## 15. Testing and docs

- Domain tests for rules → rows, the apply diff (create / update / remove / kept), number ordering,
  uniqueness, the deletion guard; migration tests from a database with ranges, residencies, ballots
  and ballot messages (counts before = after, old callback keys still work); shares arithmetic;
  verification rules; visibility (no owner data in data space, MCP or other residents' cabinet).
- Web tests for the grid popover, type-ahead registration, queue, import preview.
- The layout check (§12) for every new screen.
- Docs, EN + UK, with every step: guide pages (housing stock, property), the registration and
  cabinet pages, upgrade notes for step 1 (backup first, then add rules), configuration if storage
  settings are added, README. The presentation's "Premises register" card stays; the EN "General
  meetings" card should read "a personal e-signature (Diia in Ukraine)" when the presentation is next
  updated (owner's note).

## 16. Calls the designer made (owner may revisit)

1. `floors` on a house stays optional; the quarter falls back to the stock's highest floor.
2. Areas stored as integer hundredths of m².
3. Public and MCP see counts (and total area) only; no premise numbers or occupancy.
4. Registration offers apartment, non-residential, parking and storage premises, not technical ones.
5. The separate house select at registration goes away; the premise picker implies the house.
6. Old poll callback keys keep working after the migration.
7. Property is a module that can be turned off; the stock is core.
8. Owner ↔ user linking is manual with suggestions.
9. Files: PDF / JPEG / PNG / WebP, 10 MB each, 1–5 per submission.
10. XLSX import only if cheap; CSV is required.
11. The layout check runs in CI.
12. Premise `origin` (`rule` / `manual` / `migrated`); a hand edit makes a premise `manual`; removed
    rule numbers are remembered; Apply removes empty `migrated` leftovers.
13. The registration picker is a capped, rate-limited search, not a full list.
14. Which changes reset a verified record to `pending` and which keep it (§10.2).
15. The audit export's form and contents (§10.5).

## 17. Decisions the owner made after the review

1. **Scans live as files on the server's volume** next to the database, not in it, so the database
   backup stays small. Each new document is backed up once, on its own, encrypted with the backup key
   (age, as backups are): to S3 when it is configured, otherwise as a separate file to the Telegram
   backup chat (each file is at most 10 MB, under Telegram's 50 MB limit). Restore brings the
   documents back from the same place. The Property module works without S3. Rejected: scans in the
   database (S3 becomes mandatory for backups) and scans only in S3 (Property needs S3).
2. **Ballot units in "one apartment, one vote" polls:** the poll's author picks which premise types
   vote, next to houses and statuses; the default is `apartment` and `nonresidential`. Parking
   places and storage rooms do not vote unless chosen. Community-level premises (no house) count only
   in a poll not limited to some houses. Existing polls get the default.

## 18. How the work is run

Each step is built in its own session from this document and its own plan, on its own branch and PR.
This brainstorm session coordinates: it starts each step's session with a brief, checks the result
(PR, CI, screenshots) and keeps this document current. Steps run in order 1 → 2 → 3 → 4 → 5 (each
needs the previous one); step 5 may run in parallel with step 4 once step 3 is merged.

## 19. Left to the builder

- Exact table and column names, indexes, the SQLite rebuild of `residencies` and `houses`.
- Whether `residencies.house_id` stays as a derived copy.
- The number sort key for mixed numbers ("12а", "Н-3").
- Component structure of the grid and popover; the bottom sheet on phones.
- How the import parses CSV dialects (comma / semicolon, decimal comma).
- Rate limit values for cabinet submissions.
