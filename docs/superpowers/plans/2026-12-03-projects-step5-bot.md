# Projects, step 5: the bot as a full channel (#107)

> Design: `docs/superpowers/specs/2026-12-02-projects-design.md` §9.1 (with §4.3, §5, §6, §7, §8, §9, §12, §13 step
> 5, §14–§16). Builds on step 2 (Confirm / Reject in the bot, `project_contrib_bot.go`, the reason wait), step 3
> (`AddExpense`, `CloseStage`, `UploadFile`, the file store with backup), step 4 (`PostStatus`, the status message's
> deep link, `project_start.go`) and the poll ballot flow (`poll_bot.go`: edits in place, toasts, stale presses).

**Today:** the status message's buttons open the bot, which only answers with a login link to the cabinet. A
resident cannot see a project, say "I contributed" or withdraw from the bot; the team cannot record a contribution,
add an expense, close a stage, post the status or open the collection without the cabinet. The bot never reads
files people send it.

## Calls

1. **One card, one place.** `/projects` (in the menu while the module is on) lists the active published projects the
   person can see (a resident: all published; a team member who is not a resident: their teams'; an admin: all),
   one button each: `Title · Stages 2 of 5 · Execution` (or `· 40% ·`, or just the status), title cut to 40
   characters, at most 20. A press edits the list into the project's **card**; `/start project_<id>` (the status
   message's buttons) now sends the card instead of a login link. Drafts are never shown in the bot (also not to
   admins and the team: the bot is for running projects; drafts stay in the panels). One polite text for a missing,
   draft or invisible project, as in step 4.
2. **The card** is rendered per viewer from `Get` (the bot sees the person as they are: admins keep their rights, so
   they get every team button — the brief's "admins get all"; residents' own lines come from the same
   `ProjectMoney`). HTML. Lines, top to bottom:
   `🏗 <b>Title</b>` · `scope · Status` · summary · progress (as the status message) · `Now: <first stage not
   finished> · <status>` (stages only) · then, **only with the collection on**: the status message's money lines
   (collected of target with the bar, contributed N of M, `Collecting now for …`), `Waiting for confirmation: N ·
   S` (Money / Project ticks and admins only), ways to pay while a collection is open (jar as a link, account as
   recipient + `<code>IBAN</code>` + purpose, cash and other as text), per counted premise of the person
   `Suggested for <premise>: S · contributed C` (or just `contributed C`), their own submissions (newest 5) with
   states (`⏳ waiting for confirmation`, `✅ confirmed`, `❌ not confirmed: reason`, `cancelled: reason`) · `Spent S`
   (expenses on, the total only — never expense lines, so §6's "Show expense lines" holds for every viewer) ·
   `📊 Poll: «question»` per linked poll (polls module on, not drafts).
   Buttons: **💰 I contributed** (`Money.CanContribute`), **↩️ Withdraw S (premise)** per own pending one,
   **📊 Vote: …** per linked poll that accepts votes (the polls module's own `poll:o:` button: a fresh ballot),
   the **team rows** (call 5), **🌐 Open in cabinet**, **◀ All projects**.
3. **Open in cabinet** is a callback, not a URL: the press mints the one-time login link (`LoginLink`, next
   `/my/projects/<id>`) and sends it at once through `Messengers` (never the outbox: it is a secret), so a card
   kept for days never carries a dead link. Rate limited → the step 4 text.
4. **Withdraw** asks first (`Withdraw 500 ₴ for House 1, apt 17?` **Yes, withdraw** / **No**), then calls
   `Withdraw` and shows the card again with a toast. A decided one answers with the card and "already decided".
5. **Team rows by ticks**, only while the project is not Done / Cancelled, checked with `ProjectAccess.Can` (the
   one permission check): **➕ Record contribution** (`OpProjectMoney`, collection on) · **🧾 Add expense**
   (`OpExpenses`, expenses on) · **✅ Close stage** (`OpStageStatus`, a visible stage that is neither Done nor
   Cancelled) · **📣 Post status** (`OpProjectEdit`) · **🔓 Open collection** / **🔒 Close collection**
   (`OpProjectEdit`, collection on). Residents and non-team never see them. A press after losing the permission —
   at the start, at any step or at Save — answers "You no longer have access to this." and ends the dialog.
6. **Dialogs** keep their state in `project_bot_dialogs` (one per person, migration 0030): kind, project, step,
   the answers so far (JSON), the dialog message (chat, id, text) and `seq`. Every button carries `seq`; a press
   on an older message (or an older step) answers "This step is over" and loses its buttons, so nothing is done
   twice. **Cancel** at every step returns to the card with the toast "Cancelled". **Timeout:** 15 minutes since
   the last step (`ProjectDialogTime`); a later press shows the card with "Time is up — start again", a later text
   gets the same with **Open the project**; the row is dropped. Starting a dialog drops the person's reject-reason
   wait and pressing Reject drops their dialog, so a typed text always goes to the one thing the bot asked for.
   Presses edit the dialog message in place; a typed answer or a file gets a new message for the next step and
   the previous one loses its buttons. A wrong answer repeats the step with the error on top. Every step checks
   the person's permission and the project's parts again; the dialog ends in the same domain call as the cabinet.
7. **I contributed** (§9.1): premise (only with several counted premises; buttons with the suggestion) → amount
   (text; a button with the suggested amount when there is one) → way (the project's kinds of ways to pay, all four
   when it lists none) → note (text ≤300 or **Skip**) → summary → **Send** → `Submit(CabinetUser(u))` (as the
   cabinet) → "⏳ Sent. The team will confirm it; I will write to you." with **Back to the project**. The team's
   Confirm / Reject messages and the resident's result messages are step 2's, unchanged.
8. **Record contribution:** "Write the premise number" (text; matches from the whole community, every type, active
   houses, up to 8, as buttons `House 1, apt 17`) or **Other source** → its name (≤120) → amount → way (all four) →
   date (**Today** / **Yesterday** or `DD.MM` / `DD.MM.YYYY`, not in the future) → summary (with the stage it goes to,
   `defaultStage` as the cabinet) → **Save** → `Record` (confirmed at once). Done: **Record another** / **Back**.
9. **Add expense:** receipt — send photos / PDFs (up to 5; each answered with the list so far) then **Done**, or
   **No file** → amount → what (≤200) → stage: the open collection's stage, else the only stage not finished, else
   ask (stages not finished; all stages when every one is finished); a project without stages uses its own →
   summary → **Save** → `AddExpense` (today). Done: **Add another** / **Back**.
10. **Close stage:** pick the stage (skipped when only one can be closed) → photos / acts (up to 10, then **Done**;
    or **Skip**) → note (≤2000 or **Skip**) → summary → **Close** → `CloseStage` (status Done with the closing
    record, audited `stage.closed`).
11. **Post status:** one step — `Post the status of «Title» to the chats of: residents, board? The previous status
    message there is replaced.` **📣 Post** / **📌 Post and pin** / **Cancel** → `PostStatus`. Refusals answered in
    words: no Announce to labels ("Choose the chats in Announce to in the cabinet first"), labels without chats,
    draft, finished, bot not ready.
12. **Open / close collection:** with a collection open — `Close the collection for «Stage»?` **🔒 Close**; without
    one — a project without stages: `Open the collection?` **🔓 Open**; with stages: pick the stage (stages not
    finished, the first marked "next"), then confirm. Calls `UpdateStage` / `Update{Collection}` (the one-open rule,
    `collection: off` and audit are the cabinet's).
13. **Files from the bot** (§9.1): the bot routes a private photo (largest size, named `photo-<n>.jpg`) or document
    to the module (`HandleFile`) only while a dialog waits for files; otherwise it answers with its help. Telegram's
    reported size is checked first (≤10 MB), then the file is fetched and checked like an upload
    (`checkDocumentFile`: PDF / JPEG / PNG / WebP by its bytes) and the count (5 / 10) — the person hears at once
    what is wrong. The dialog keeps only Telegram's file id; at Save the files are fetched again and passed as
    `UploadFile` to `AddExpense` / `CloseStage`, which store them in the module's file store and queue the backup
    (#141). Telegram adapter: `telegram.Files` (`BotFiles` over `gotgbot.Bot.GetFile` + download, capped at 10 MB +
    1 byte), `Bot.FetchFile` implements `domain.FileFetcher`. Several photos sent as an album come as several
    updates; dialog updates are serialised by a mutex in the service.
14. **Money texts** use `FormatMoney`; amounts are typed as `500`, `250.50`, `250,50`, `1 500`, with or without
    `₴`/`грн`; a separator followed by exactly 1–2 digits at the end is the decimal point, others group thousands.
    0, negatives, more than 2 decimals or over the module's maximum → "Write an amount like 500 or 250.50".
15. **Busy text:** Send / Save / Close / Post / Withdraw show `⏳ Saving…` while the domain works (the poll
    ballot's `ButtonBusy`), so a double press does nothing.
16. **Module off:** `/projects` falls back to the help (as `/polls`), buttons answer "Projects are turned off", the
    menu refreshes when the module changes.

## Data (migration `0030_project_bot_dialogs.sql`, additive)

- `project_bot_dialogs (messenger, external_id, user_id CASCADE, project_id CASCADE, kind, step, data JSON,
  chat_id, message_id, message_text, seq, until, PK (messenger, external_id))`.

## Domain

- `project_dialog.go`: `ProjectDialog`, `dialogData`, repo methods on `ProjectRepo` (`Dialog`, `SaveDialog`,
  `DropDialog`), `ProjectDialogTime`, button data `prj:<op>:…` (`l` list, `o` card, `k` login link, `w`/`W`
  withdraw ask/do, `d:<kind>:<pid>` start, `a:<seq>:<value>` answer, `x:<seq>` cancel), `parseAmount`, `parseDay`.
- `project_bot.go`: `OnCommand` / `InMenu` (`/projects`), the list, `card`, `OnStart` (card instead of the link),
  the `prj:` presses, `BusyText`.
- `project_dialogs.go`: the six dialogs' steps (render a step, take an answer, finish with the domain call);
  `OnText` (reason wait first, then the dialog), `OnFile`.
- `messenger.go`: `IncomingFile`, `FileHandler`, `FileFetcher`.
- Telegram: `files.go` (`HandleFile`, private photo / document routing, `Files`, `BotFiles`, `FetchFile`);
  `main.go` wiring (`prj:` buttons, `/projects`, files, menu refresh for projects).

## Checks

Domain tests (`project_bot_test.go`): the list per role; the card with collection on / off, expenses on / off, team
rows per tick, admin, non-team; each dialog's happy path to the domain result and audit; Cancel at each step;
timeout; invalid amount / date / note / name; stale press; permission lost mid-dialog; collection switched off
mid-dialog; expenses off; files: wrong type, too big, too many, no dialog; withdraw; open in cabinet; deep link.
Telegram routing tests (photo / document to the handler, largest size, fetch). Storage test for the migration.
`golangci-lint`. Docs EN + UK: Projects guide (bot section), bot commands, README. The PR shows each role's path as
exact rendered texts with buttons, produced by a test that prints them (`-run Walkthrough -v`).
