# Reports, step 4: cards in chats (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A report's PNG card goes to the community's chats with one button (§8): the poll's and the project's labels,
labels the admin picks for the register and coverage reports. Always the open level, in the community's language.
Posting the same report again replaces the card in place (`editMessageMedia`), or sends a new one where Telegram
refuses. The admin panel's report panels and the cabinet's project report (Project tick) get **Post to chats**; the
bot's poll and project cards get **📊 Report** (the PDF of the person's level, privately) and, for admins and the
Project tick, **📣 Post report to chats** with a confirm step (§9).

**Architecture:**

- **Outbox.** A rendered picture is kept in a new `outbox_files` table (one row per posting, shared by its outbox
  rows; `OutMessage.ImageFileID`). The worker loads it at send time and deletes it once no pending row needs it
  (`OutboxRepo.DropFileIfUnused`); `Notifier.Clean` drops strays older than a day. An edit row with a picture is a
  **media edit** (`domain.MediaEditor`, Telegram `editMessageMedia`: picture, caption and buttons); with
  `OutMessage.Resend` a refused edit (message gone, cannot be edited) is sent as a new message in the same row, and
  the `OnSent` hooks hear the new id. A media edit with `Pin` pins the message (`domain.Pinner`) and records the pin
  as a send does.
- **`ReportCards`** (`internal/domain/report_cards.go`) builds the open report of a kind in the community's language,
  renders the PNG through a `domain.ReportDrawer` (the step-0 renderer; busy → `ErrReportBusy`), and queues per
  chat: an update of a still-pending row of the same report there, a media edit of the recorded card, or a new card.
  `report_cards` records the card message per report and chat (origin `report:<kind>:<id>`, id 0 for the register
  and coverage), filled by `OutboxWorker.OnSent("report:", …)`. Audit `report.posted` (kind, id, chats, pin,
  replaced). Who may post: admins every report; a project's **Project** tick its project
  (`ProjectAccess.CanPostReport`, finished projects included).
- **Bot.** Buttons `rep:` (`ReportCards.OnButton`): `f` sends the PDF privately (poll: closed for admins, open for
  people in scope; project: the highest of `ProjectAccess.ReportLevels`), `p` sends a confirm message, `a` posts
  (`ok` / `pin`), `x` cancels. The project card and the poll's ballots and a new poll card (`start=poll_<id>` for a
  poll that no longer takes the person's vote) carry the row. `start=home` answers with a login link to the
  cabinet's My home (the button of register and coverage cards).
- **HTTP.** `GET|POST /api/v1/admin/reports/{kind}/{id}/post` (admins; `?labels=` / `labelIds` for the register and
  coverage), `GET|POST /api/v1/projects/{id}/report/post` (cabinet, Project tick). GET is the preview (the chats it
  will reach, the cards there already); POST `{pin, labelIds}` answers `{chats, replaced}`.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §6, §8, §9, §12, §13 calls 6 and 7.

## Global Constraints

- Chats get the **open** level only, whatever the poster sees; the community's language (`DefaultLocale`).
- Chats and topics only: people carrying a label get nothing (`ChatPlaces`, as `SendToLabelChats`).
- Nothing public; the caption has no names or phones (title, one line of numbers, the leading section).
- Additive migration `0033_report_cards.sql`.

## Builder calls (for the PR description)

1. **Picture storage:** an `outbox_files` table, not the asset store (assets are public site files). One file per
   posting, shared by its rows, removed when the last pending row is done; strays after a day.
2. **Caption:** `Report.Lead` (each builder's one line: turnout, share collected or premises contributed, stages
   done, apartments with residents, ownership verified) plus "leading: <section>" when the open ranking has a single
   leader. Plain text, no HTML.
3. **Buttons:** poll → `?start=poll_<id>`, project → `?start=project_<id>`; register / coverage →
   `?start=home`: the bot answers privately with a one-time login link to the cabinet's **My home**, where the
   "Community in numbers" block and its PDFs are (a resident not known to the bot gets the usual `/start`).
4. **Repost:** replaces the card in every chat the labels reach now; a chat the labels no longer reach keeps its old
   card. A card is pinned only when asked; posting without the pin leaves an earlier pin as it is.
5. **Who:** admins every report; the Project tick its project also when Done or Cancelled (a final report is worth
   posting), never a draft. Polls need labels (`labelIds required`), as do projects; the register and coverage take
   the labels picked in the dialog.
6. **Bot:** the confirm step is a new private message (post / post and pin / cancel), so the card it came from stays
   as it is; the PDF is sent at once (not through the outbox: files are not kept), closed-level downloads audited
   as `report.exported` with `via: bot`.
7. **Poll card in the bot:** `start=poll_<id>` for a poll that ended, or for someone in scope who cannot vote now,
   answers with a short card (question, state, turnout, 📊 Report) instead of the bare "the poll has ended".

## Review Focus

- `TestOutboxPhotoCaptionButton`, `TestOutboxEditMedia`, `TestOutboxEditMediaFallback`, `TestOutboxFileCleanup`.
- `TestReportCardsRepostReplaces`, `TestReportCardsPermissions`, `TestReportCardsCaption`.
- `TestReportBotPDF` (per role, level), `TestReportBotPost` (confirm, post, cancel).
- HTTP per role (`TestReportPostHTTP`), web tests for the dialog.

---

## Tasks

### Task 1: Outbox and Telegram

**Files:** `internal/domain/outbox.go`, `outbox_worker.go`, `messenger.go`, `notifier.go`,
`internal/storage/sqlite/outbox.go`, `migrations/0033_report_cards.sql`, `internal/messenger/telegram/send.go`,
`telegram.go` (API), tests.

- [ ] `OutMessage.ImageFileID`, `Resend`; `OutboxRepo.AddFile/File/DropFileIfUnused/DropUnusedFiles`.
- [ ] `MediaEditor`, `Pinner`; worker media edit with fallback and pin; cleanup.
- [ ] Telegram `EditMedia` (`editMessageMedia`, "not modified" is fine, gone → permanent), `Pin`.

### Task 2: ReportCards

**Files:** `internal/domain/report_cards.go`, `report_cards_bot.go`, `report_cards_test.go`,
`internal/storage/sqlite/report_cards.go`, `project_perms.go`, the three builders (`Lead`), locales.

### Task 3: Bot

**Files:** `project_bot.go` (card row), `poll_bot.go` (ballot row, poll card), `cmd/homelander/main.go` (routes).

### Task 4: HTTP and web

**Files:** `internal/httpapi/report_cards.go`, tests; `web/src/api/reportCards.ts`,
`web/src/components/PostToChats.tsx`, `ReportPanel.tsx`, `CommunityReports.tsx`, `projects/ProjectReport.tsx`,
locales, tests.

### Task 5: Docs, layout check, walkthrough, PR

- [ ] Reports guide (EN + UK): "Cards in chats", "Reports in the bot"; bot commands page.
- [ ] `homelander demo --telegram-dump <dir>` writes what the offline Telegram is asked to send (photos with their
  caption and buttons, documents, texts), for the walkthrough.
- [ ] Layout check, walkthrough on `claude/pr-<n>-walkthrough`, PR, CI green, no merge.
