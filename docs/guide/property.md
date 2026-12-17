# Property

The **Property** module records who owns each premise and in what share, the powers of attorney
owners give, and the scanned documents behind every record. An admin checks each record against
its papers before it counts. Nothing is ever overwritten: a sale closes the old record and opens a
new one, and the audit log keeps every change.

It is off by default; turn it on in **Modules and integrations → Modules**. Find it in the admin panel under **Residents → Property**; the number next to
it is how many records wait to be checked. The premises themselves are the
[housing stock](stock.md), which is always on.

![The verification queue: the record on one side, its document on the other](/screenshots/en/admin-property-queue-light.webp){.shot .light-only}
![The verification queue: the record on one side, its document on the other](/screenshots/en/admin-property-queue-dark.webp){.shot .dark-only}

## Who sees what

| Who | Sees |
|---|---|
| Admins | Everything: owners, shares, powers of attorney, documents, history, the grid coloured by ownership. |
| Residents | In the cabinet, their own records and documents (names only) and, as a co-owner, how many owners are verified. Never other owners' names, shares or documents. See [Submissions from the cabinet](#submissions-from-the-cabinet). |
| The site, AI-built pages, AI agents (MCP) | Nothing. Owners, shares and documents never reach the data space or MCP. |

## What is recorded

### Owners

An owner is a **Person** or an **Organisation**, with its name as in the papers ("Ivan Sample",
"Demo Market LLC"). One owner can own several premises.

- **Notes**: contacts, where they live. Only admins see them.
- **Link to a user**: an owner does not have to be a user of the system (someone who lives abroad,
  a company). When they are, link them by hand on the owner's card. Under **May be:** the card
  suggests users whose name matches or whose phone is written in the owner's notes.

**Residents → Property → Owners** lists every owner, with a search by name or notes in any letter case.
**+ Owner** there adds an owner who is not on any record yet (for example, someone who is not a user of
the system); then add their record from the premise card: **+ Owner** → **Existing owner**. An owner's
card shows the notes, the linked user and all their records on every premise, and the powers of
attorney they gave: those that stand today on top, ended and rejected ones in a collapsed **History**,
as on the premise card.

#### Tax number {#tax-id}

A person owner's card has **Tax number (РНОКПП)**: ten digits, checked by the checksum.
The system knows what it is, so signing with a qualified e-signature can later match a signer to an
owner. It is the most sensitive thing on the card, so it is guarded more closely than a name:

- Only staff with the **Owners' sensitive data** permission (`property.sensitive`, risky) set, see and
  search by it. Everyone else sees only whether it is entered.
- The number never comes to the page with the card. **Show** asks the server for it, and each look is in
  the [audit log](#the-audit-log) as `owner.tax_id_viewed`; a change is `owner.tax_id_changed` (without the
  number).
- It is stored encrypted, with a key made from `APP_SECRET`; the database keeps only a keyed hash for an
  exact search and for the rule that two owner cards can't share a number. If `APP_SECRET` changes, stored
  numbers can no longer be read.
- The owners search finds a card by the full number, for staff with the permission.
- The [import](#import) reads a `Tax number` (`ІПН`, `РНОКПП`) column and the [export](#export)
  writes one, both only for staff with the permission. A background export never carries it.

When a change leaves a card without any record (a record moved to another owner, or a record still To
check deleted as a mistake), the card goes with that change: it holds no fact of its own, and the audit log
keeps it as `owner.deleted` with the record that left it. Any other card no record names (none of any
state: current, ended or rejected), such as one added by hand, can be removed with **Delete…** on it, with
a reason. The **Filter** list on Owners has **No records** to find such cards. A card with records stays: rejected and ended records are facts and are never deleted.

### Ownership

An ownership record says: this owner holds this **Share** of this premise **From** this date.

- The share is a fraction: `1/1`, `1/2`, `1/3`, `2/5`. Never a percent.
- **Ended on** is the day of the sale: from that day the next owner's record holds. For a sale,
  enter the same date as the old record's end and as the new record's start.
- The state is **To check**, **Verified** or **Rejected** (with a reason).

### Powers of attorney

A power of attorney is given by an owner of the premise to a **Representative**:

- **From whom**: the owner who grants it. Pick them from the records or just type the full name as
  in the power of attorney. They need no ownership record, no account and no Telegram: the owner may
  live abroad and never use the system. A power of attorney is checked by its own scan.
- **Representative**: a user of the system, or just a name when they are not one.
- **Scope**: what they may do, as text, for example "Voting at general meetings".
- **From** and **Valid until**: the last day it acts (that day included). Empty: no end.
- The state works as for an ownership.

An ended power of attorney simply stops acting and stays in the history.

#### Owner rights by power of attorney {#poa-rights}

Once a power of attorney is **Verified** and acts (today is between **From** and **Valid until**),
its representative gets owner rights in that premise: they take part in polls for owners and get
sends to the "Owner" status label. They keep their own status: someone "Resident" stays
"Resident", and the owner rights come on top. The resident card and the resident's cabinet show
**Owner by power of attorney** next to the status.

- Only a power of attorney whose representative is a user with a residency in that premise gives
  rights. One made out to a name without an account stays a record in the register.
- The rights go by themselves once the power of attorney ends (the label is updated every hour), and
  at once when it is rejected or changed so that it needs checking again.
- Owner rights are the status with the code `owner`. While it is archived, no power of attorney
  gives rights.
- While the **Property** module is off, powers of attorney give no rights.

### Documents

A document is a scan or a photo of the papers. Its **Kind** is **Register extract**, **Contract**,
**Inheritance certificate**, **Power of attorney** or **Other**.

- PDF, JPEG, PNG or WebP, up to 10 MB each. The type is checked by the file's content, not its name.
- One document can back several records of the same premise (one contract for two co-owners).
- Documents live as files on the server, not in the database. See [Where the files live](#files).

## Adding records

Open the premise: **Housing → Housing stock**, a premise, **Card**. Its **Property** section has
three buttons:

1. **Upload**: choose the file, its **Kind**, and under **It backs** the records it backs (you can
   attach it later too).
2. **+ Owner**: pick an existing owner or a **New owner** (person or organisation, name as in the
   papers), the **Share**, **From**, and under **Documents behind it** the documents to attach.
3. **+ Power of attorney**: from whom (an owner on record or just a name), the representative, the
   scope, the dates and the documents. The button is always available, even when the premise has no
   owner on record yet.

When the community's privacy rules have a confirmation text, papers of someone else need the admin's
**I confirm I may give the community this person's data** (the text is behind **What I confirm**):
on an upload, when attaching a document to a record, and when a new record is saved with documents.
Not asked for the admin's own ownership, or for a document the record's person sent themselves. The
confirmation goes into the consent log: the person's, with the admin's name, when they have an
account, otherwise the admin's.

A new record is **To check**. It goes to the queue.

![The Property section of a premise card](/screenshots/en/admin-premise-property-light.webp){.shot .light-only}
![The Property section of a premise card](/screenshots/en/admin-premise-property-dark.webp){.shot .dark-only}

The section has three cards:

- **Owners**: the current records with share, state and start date, and the shares check. **History**
  (collapsed) keeps closed and rejected records; **Owners on** a date answers who owned the premise
  that day.
- **Powers of attorney**: current ones; ended ones are collapsed below.
- **Documents**: each with its kind, the records it backs, and **Backed up** or **Waiting for its
  backup**. Its menu has **Attach to records** and **Delete…**.

Every record has a **⋯** menu: **Verified**, **Reject…**, **Edit**, **Close…** and **Delete…**
(only while it is To check).

### Importing from a table {#import}

To load owners from an extract of the State Register of Real Property Rights or an old spreadsheet, open
**Property → Owners → Fill from a file** and give it a CSV file, or paste cells from Excel or Google Sheets.
One line per record: a premise column (and a house column if you have several houses), `Owner`, `Share`
(`1/2`, `1`), `Registration date` (`15.03.1998` or `1998-03-15`), if needed `Owner kind` (`person` or
`organisation`; a person without it) and columns of [additional fields](#additional-fields).

- A line whose record is not there yet **adds the record for checking**. If an owner card with that name
  already exists (in any case), the record goes on it; otherwise a new card is made. The audit log marks such
  a record as imported. Like any record, it is **verified** only with a scan of the document.
- A line whose record is there only fills fields. The import never changes the owner, share or state of
  records that are there and never deletes anything.
- A line **without a name** finds its record by a field's value (a unique one such as the record number
  first, then any, such as the property number) and, among co-owners, by the share. It can't add a record:
  there is no telling whose it is.
- **Check** shows what happens to each line: a new record (and a new owner card), fields filled, unchanged,
  or an error, plus a warning when a premise's shares would add up to more than 1. **Write** saves the valid
  lines. Up to 5000 lines per file.
- An AI agent can do the same over [MCP](../mcp.md) (`property_import`; `property_export` gives the register the import reads back) once you give it the **Personal data** permission. Tax numbers and sensitive fields also need the person who connected the agent to hold **Owners' sensitive data**.

## Checking records

**Residents → Property → To check** is the verification queue: every record To check, newest
first, 10 a page. Filter it by house (**All houses**) and entrance (**All entrances**).

1. Pick a record. Its data is on one side, the document on the other. A PDF opens right in the page
   on a computer; on a phone, press **Open the document**. With several documents, switch between
   them above the viewer.
2. Compare the name, the premise, the share and the date with the paper.
3. Press **Verified** when they match. Without a document the button is off ("Attach a document
   first").
4. Otherwise press **Reject…** and write the reason. The reason stays with the record and in the
   audit log.

![The queue on a phone](/screenshots/en/admin-property-queue-phone-light.webp){.shot .phone .light-only}
![The queue on a phone](/screenshots/en/admin-property-queue-phone-dark.webp){.shot .phone .dark-only}

## Submissions from the cabinet

Residents send their own papers from the cabinet: under **My home**, **Ownership documents →
Submit** (see [Resident cabinet](cabinet.md#ownership-documents)). A submission is an ordinary record
**To check** with its documents:

- **I am an owner**: an ownership of the share the resident entered, from the date they entered,
  for their own owner. When an admin has linked an owner to the resident, that owner is used;
  otherwise a new person named after the resident and linked to them.
- **Power of attorney**: the resident is the representative. The owner who gave it is the owner of
  a record on that premise with the same name; otherwise a new owner of that name, not linked to
  anyone. Such an owner may have no ownership record: the queue says so ("…has no ownership record on
  this premise"). That is no obstacle: a power of attorney is checked by its scan, and the owner's
  share can be added later or not at all. Once checked, the resident gets
  [owner rights](#poa-rights).
- 1–5 files, the same checks as an upload in the panel. The document kind is the one the resident
  picked (a power of attorney is always **Power of attorney**).

![A submission from the cabinet in the queue](/screenshots/en/admin-property-queue-cabinet-light.webp){.shot .light-only}
![A submission from the cabinet in the queue](/screenshots/en/admin-property-queue-cabinet-dark.webp){.shot .dark-only}

In the queue, a submission carries **From a resident**. Check it like any other record: compare
it with the papers, edit what the resident got wrong, then **Verified** or **Reject…** with a
reason the resident will understand. The bot then tells the resident the decision in their language,
with the reason of a rejection and a button to the cabinet (when they have Telegram linked).

The resident can **Withdraw** a submission while it is To check. The record is deleted
(`ownership.withdrawn` or `poa.withdrawn` in the audit log, with the resident as the actor); its
files stay on the premise card, not attached to any record, until an admin deletes them.

Limits per resident: a premise they are registered in only, one submission per premise and kind at
a time, no ownership submission while their ownership is verified, at most 5 submissions an hour,
20 a day and 10 waiting at once.

## The rules

- A record can be **Verified** only with at least one document.
- Changing what a verified record says sends it back to **To check**: the owner, the share or the
  start date; for a power of attorney also the representative and the scope. The audit log keeps
  the values before and after.
- These keep the state: closing a record (its end date), attaching a document, fixing the owner's
  name, linking the owner to a user.
- The only document of a verified record cannot be deleted or detached. Attach another one first.
- A premise keeps one copy of a file: uploading a file it already has is refused. Attach the existing
  document to the other record instead (one scan can back several records). To give a record to the real
  owner, **Edit** it and pick the owner rather than adding a second record.
- Records are never deleted. The one exception is a record still **To check** that was entered by
  mistake: an admin deletes it with a reason, and the audit log keeps the whole record.
- Documents are deleted only by an admin, with a reason. The file disappears from the server (and
  from S3); the fact that it existed stays, with who deleted it, when and why.
- A sale is never an overwrite: close the old record and add the new one.
- On any date, the verified shares of a premise should add up to exactly 1. When they do not, the
  card and the queue say so ("Verified shares on … add up to 2/3, not 1"). Saving is still
  allowed: papers are often incomplete.

### A sale

Olena Sample owned flat 21 and sold it to Ivan Sample on 2023-06-15.

1. On Olena Sample's record, **⋯ → Close…**, **Ended on** `2023-06-15`. It keeps its state and
   moves to the History.
2. **+ Owner**: Ivan Sample, share `1/1`, **From** `2023-06-15`. Upload the new extract and attach
   it.
3. Check the new record in the queue.

**Owners on** `2023-06-14` shows Olena Sample, **Owners on** `2023-06-15` shows Ivan Sample. On no
day do both count, so the shares add up to 1 every day.

### Shares

Flat 34 has two owners: Ivan Sample with `1/3` and Olena Sample with `2/3`. Once both records are
verified, the shares add up to `1/1` and the card shows no warning. While only one is verified, the
card shows the sum (`1/3`) and says it is not 1.

## The floor grid and the list

- On the [floor grid](stock.md#the-floor-grid), **Colour → Ownership** colours each premise:
  green **Verified**, yellow **To check**, grey **No verified owners**. Only admins see it.
- The [list of premises](stock.md#list-and-card) has an **Ownership** filter with the same three
  values.

## The report {#report}

**Property → Report** draws the [register of ownership](/guide/reports#register): verified / awaiting
verification / no records, by entrance and house, premises by type and areas. Residents get its open
level (counts only) on **My home**; the closed level adds the grid and a table with the number of
verified owners and their shares — never who they are.

## Additional fields {#additional-fields}

Your community may need to keep more about an ownership than the share and the dates: the property's
registry number, the number of the ownership record in the state register, the number of a contract.
**Property → ⚙ Settings** (admins only; the old **Fields** tab address leads there) lets you add such fields
yourself, with no change to the program.

A field has:

- a **name** in each language the community uses, and a **code** (Latin letters, digits and `_`, such as
  `property_no`) used by files, modules and the export; the code can't change later;
- a **type**: text, number, date, yes / no, one of a list, several of a list, phone, e-mail or link;
- **rules**: required, unique (no two records share a value; a rejected record does not count, so the
  right record can take the number a rejected duplicate has, and the rejected one can't be brought back
  while the number is taken), and for text a **pattern** (a regular
  expression the whole value must match: `\d{13}` for exactly 13 digits, `\d{1,12}` for up to 12);
- whether the **owners search** finds owners by it, whether it is **in the short view** (shown at once, without
  opening the record: on the premise and owner cards, in the checking queue, and in the owners list under each
  premise of the owner; a dash when empty),
  whether it is a column of the [register
  export](#export), and whether the **owner sees it** in their cabinet (otherwise only the admin panel does);
- **Sensitive**: for values such as a passport number or a bank account. Such a value is stored encrypted,
  never comes to a page with the record (the record shows dots and **Show**, which asks the server and writes
  `field.value_viewed` to the audit log), and only staff with the **Owners' sensitive data** permission see
  it, fill it from a file or get it in the export (others get `•••`). Modules and AI agents learn only that it
  is filled. A sensitive field can't be searched or shown in the cabinet, and the mark can be changed only
  while the field has no values.

In the owners list premises go in address order; past four, the first three show and «N more» opens the rest.

Fields sit on ownership records, not on people or premises: when a flat is sold, the new record starts
empty and the old one keeps its numbers in the history. Numbers are kept as text, so leading zeros and long
numbers stay as typed.

To fill values:

- **By hand**: the **Additional fields** button under the record on the premise card and the owner card,
  and next to the scan in the checking queue (also in the record's **⋯** menu). The values show under the
  record.
- **From a file**: **Property → Owners → Fill from a file**, with a CSV file or cells pasted from a
  spreadsheet. One line per record: a premise column (`Premise`, `Apartment`, `Квартира`, …), a house
  column if you have several houses, an owner column (`Owner`, `Власник`) if a premise has several owners,
  then a column per field named by its code or name. **Check** shows what would change and which lines
  can't be read; **Write** saves the valid lines. Empty cells change nothing.
- **By a module** that you allowed to write the field (see [modules](build-a-module.md)).

On **Property → Owners**, the search also finds owners by searchable fields, and the **Filter**
list keeps the owners whose current record has a field empty or filled, so you can see whose numbers are
still missing. A field you no longer need goes to the archive: its values stay but are hidden; restore it
to bring them back. A field with values keeps its type. Every change of a field and of a value is in the
[audit log](#the-audit-log), with the old and the new value.

## Export for an audit {#export}

**Property → Export** puts the register and its papers into one ZIP file, for an auditor, a general
meeting or your own archive. Only admins can open it.

![The export: what to include, the size, and an export prepared on the server](/screenshots/en/admin-property-export-light.webp){.shot .light-only}
![The export: what to include, the size, and an export prepared on the server](/screenshots/en/admin-property-export-dark.webp){.shot .dark-only}

1. Choose **Premises**: all of them, one house, or **Common** (premises of the whole community).
2. Choose **Register on**: the date the register is taken on (today by default). Use the date of a
   meeting or the end of a year to see who owned what then.
3. The page counts what goes in and shows **about** how large the file will be.
4. Up to **25 MB**, **Download ZIP** gives you the file at once. A larger export is prepared on the
   server: press **Prepare in the background**, and it appears under **Prepared exports** with a
   **Download** button when it is ready. A prepared export is kept for **one day**, then deleted from
   the server; you can also delete it yourself. One is prepared at a time, and at most three are kept.

Every export is in the audit log as `register.exported`: who, which premises, the date and how many
records and files. Each download of a prepared export is there too, as `register.downloaded`.

### What is inside {#export-contents}

| File | What it holds |
|---|---|
| `register.csv` | Every premise on the chosen date: house, entrance, number, type, total area, and each owner whose record holds on that date (not rejected): owner, person or organisation, share, valid from, state, who verified it and when, its documents, then a column per [additional field](#additional-fields) marked for the export. A premise without an owner has one row with the owner columns empty. |
| `history.csv` | Everything ever recorded, premise by premise: every ownership and power of attorney (current, closed, rejected), records an admin deleted or a resident withdrew (from the audit log, with who, when and why), and every document: its kind, the name it was uploaded with, size, SHA-256, who uploaded it and which records it backs. A deleted document is listed with who deleted it, when and why; its file is not in the ZIP. |
| `documents/` | The file of every document that is not deleted. |

The CSV files are UTF-8 with a BOM, so Excel and LibreOffice show Cyrillic correctly. In Ukrainian
they use `;` between columns and a decimal comma, in English `,` and a point, like the
[stock's CSV file](stock.md#import). A cell that starts with `=`, `+`, `-` or `@` gets a leading
`'`, so a spreadsheet never runs it as a formula.

Files in `documents/` are named `<house>-<number>-<record>-<kind>.<ext>`, for example
`Section_3-512-ownership42-extract.pdf`: the house (or `common`), the premise number, the record
the document backs (`ownership42`, `poa7`, or `unlinked`), and its kind (`extract`, `contract`,
`inheritance`, `poa`, `other`). Spaces and signs become `_`. A second document with the same name
gets `-2`, `-3`. `register.csv` and `history.csv` use these names, so you can find each file.

If a document's file is missing on the server (for example, documents not restored after a move),
the export still works: the file is left out and the CSV files say "file missing" in its place.

Prepared exports wait in the `exports` folder next to the database on the server's volume, never in
a public folder. Files left by a restart are removed when the bot starts.

## The audit log

Every change is in the audit log, with the premise. So is every look at a scan: each time an admin
opens a document in the panel, `document.viewed` records who, when and which file.

| Records | Actions |
|---|---|
| Owners | `owner.created`, `owner.updated`, `owner.linked` |
| Ownerships | `ownership.created`, `ownership.updated`, `ownership.verified`, `ownership.rejected`, `ownership.closed`, `ownership.deleted` |
| Powers of attorney | `poa.created`, `poa.updated`, `poa.verified`, `poa.rejected`, `poa.closed`, `poa.deleted` |
| Documents | `document.uploaded`, `document.linked`, `document.unlinked`, `document.deleted`, `document.viewed` |
| Withdrawn submissions | `ownership.withdrawn`, `poa.withdrawn` |
| Export | `register.exported`, `register.downloaded` |

A resident's submission is logged with the resident as the actor: the owner made for them, the
record and each uploaded file.

## Where the files live {#files}

The scans are files on the server's volume, in `DOCUMENTS_DIR` (by default `documents` next to the
database; `/data/documents` on Docker and Railway). They are not in the database, so the database
backup stays small.

Each new document is backed up once, on its own, encrypted with the backup key: to S3 when S3
storage is set up, otherwise as a file to the Telegram backup label. Nothing leaves the server
unencrypted. Without an encryption key, or with neither S3 nor a Telegram label, documents wait,
and the **Backups** page says why. The module works without S3.

How it works, what the Backups page shows and how to bring the files back:
[Backups → Ownership documents](../backups.md#ownership-documents).

## Turning it off

**Modules and integrations → Modules → Property**. While it is off, the **Property** menu item, the premise card's
Property section, the **Ownership** colouring and the cabinet's **Ownership documents** disappear. The records and documents stay and come
back when you turn it on again. The housing stock is not affected.
