# Projects

The **Projects** module gives each piece of common work one place: a clean-up day in the yard,
cameras at the yard entrance, a battery and inverter for the entrance lights, radiators replaced in
several stages. Residents see what is planned, what is being done and how far it is; the people who
actually run the project keep it up to date from the [resident cabinet](cabinet.md); admins manage
every project from the admin panel, whether or not they are in its team. Money is an
optional part: a project collects from residents only when its team switches the
[collection](#parts) on. It is off by default; turn it on in
**Modules and integrations → Modules**.

::: info What works today
Projects with who they are for, stages, statuses, [progress](#progress), a team with permissions,
linked polls, an [estimate](#estimate) with plan and fact, the cabinet pages and the public pages, and, for a project that collects money, ways
to pay and the [collection](#the-collection): "I contributed" from residents, confirmed by the team in the cabinet or with buttons in the bot,
contributions the team records itself, totals and suggested amounts; [expenses](#expenses) with
receipts, [closing records](#closing-a-stage) for stages with photos and acts,
[CSV](#csv) of contributions and expenses, the live [status message in the chats](#status-message),
[updates](#updates) as Feed posts, the bot's [team notifications](#notifications), and the
[bot as a full channel](#in-the-bot): `/projects`, project cards, "I contributed" and the team's work
right in Telegram.
:::

## How a project starts

1. **Community affairs → Projects → New project**: a title and a short summary. The project is a **draft**.
2. The project's page opens. Fill in what you know (description, cover, dates, who it is for, stages or
   progress, linked polls and, when the project needs money from residents, the collection with its
   ways to pay), or leave it to the team.
3. Under **Team**, add the people who will run it, tick what each may do and press **Save the team**
   (see [The team](#the-team)). They fill in the rest from their cabinet.
4. **Publish**. Residents now see it in the cabinet and, with **Show on the site**, on the site.

A draft is seen only by admins and the project's team, so the team can prepare it before anyone else
sees it. Publishing does not depend on the status: a project can be published as an **Idea** ("we
plan cameras at the yard entrance") and stay visible through every status. A published project cannot
go back to a draft.

## In the admin panel

![The projects in the admin panel](/screenshots/en/admin-projects-light.webp){.shot .light-only}
![The projects in the admin panel](/screenshots/en/admin-projects-dark.webp){.shot .dark-only}

**Community affairs → Projects** has the tabs **Active** (Idea, Preparation, Execution), **Drafts**,
**Finished** (Done, Cancelled) and **To confirm** (see [Confirming](#confirming)), plus **New project**
and **Settings**.

**An admin manages everything about every project here**, whether or not they are in its team. A
project's admin page has the same management cards the team has in the cabinet (status and progress,
contributions, about, stages, money, who it is for, residents and the site), all of them open to you,
plus what only admins do:

| Button | What it does |
|---|---|
| **Publish** | Drafts only. Makes the project visible to residents. |
| **Save the team** | Who runs the project and what each person may do (the **Team** card). |
| **Reopen** | A Done or Cancelled project goes back to Idea, Preparation or Execution, as you choose. |
| **Delete** | Removes the project with its stages and team. A published project asks for a reason, which goes to the audit log. A project with confirmed contributions is not deleted: cancel it instead. |
| **View as residents** | Published projects: the project's page in the cabinet, as residents see it. |

In your own cabinet an admin is a resident: you see published projects as everyone does, and only the
projects of your own teams under **My projects**, with your ticks there.

**Settings** holds the **currency**: a three-letter code such as `UAH`, `EUR` or `USD`, `UAH` by
default. It only changes how amounts are shown; nothing is converted.

**Settings** also holds **Allow projects to show their balance**, off by default. While it is off,
only the team and admins ever see a project's balance (collected − spent). Switched on, each project
that collects and keeps expenses gets its own [**Show the balance to residents**](#switches) switch.
Switching it off again hides every project's balance at once; the projects' own switches stay as they
were.

## What a project holds

| Field | What it is |
|---|---|
| **Title** | Required, up to 120 characters. |
| **Summary** | Up to 300 characters, for lists and cards. |
| **Description** | Up to 5000 characters of plain text with line breaks. |
| **Cover** | An image (JPEG, PNG or WebP) shown in lists and on the project page. |
| **Status** | One of the five [statuses](#statuses). |
| **Who it is for** | The whole community, chosen houses or chosen entrances, and the premise types that count. See [Who it is for](#who-it-is-for). |
| **Planned start**, **Planned end**, **Finished on** | Optional dates. |
| **Stages** | Optional. See [Stages and the collection](#stages-and-the-collection). |
| **Progress** | Optional, from 0 to 100 %, for a project without stages. See [Progress](#progress). |
| **Collection from residents** | Off by default. See [Parts: money is optional](#parts). |
| **Expenses** | Off by default. See [Expenses](#expenses). |
| **Estimate** | Off by default. See [Estimate](#estimate). |
| **Ways to pay** | Up to 5, while the collection is on. See [Ways to pay](#ways-to-pay). |
| **Switches** | What residents and the site see. See [Switches](#switches). |
| **Linked polls** | Up to 10 polls, such as "Do we put up the cameras?". Any poll that is not a draft; residents open it from the project page. |

## Parts: money is optional {#parts}

A project is any common work, and many need no money from residents: an internal project of the
residents' association paid from its own funds, a clean-up day, an agreement with the city. So money
is a part the **Project** tick or an admin switches on, never the base of the project:

| Part | Default | While it is off |
|---|---|---|
| **Collection from residents** | off | No money is shown anywhere: no "collected", no "contributed: N of M", no ways to pay, no suggested amount, no **I contributed**, no list of who contributed. The site and `projects.list` get no money either. |
| **Expenses** | off | No expenses and no "spent" anywhere: not in the cabinet, not on the site, not in `projects.list`. The part is independent of the collection: a project can keep [expenses](#expenses) paid from the association's funds without collecting anything. Switching it off hides the expenses again; recorded ones stay and come back when it is on. |
| **Estimate** | off | No [estimate](#estimate) anywhere. It works without a collection and without expenses. Switching it off keeps the lines; a target that followed the estimate stays the same number as the stage's own. |

Turn the collection on under **Manage → Collection from residents** (on the project's admin page for
an admin). Then the block shows the
collection's settings, the ways to pay and **Show which premises contributed**.

- **Switching it off** hides all of that again and closes an open collection. Contributions already
  recorded stay in the project and in the audit log, and come back when it is switched on.
- It cannot be switched off while contributions are **waiting for confirmation**: confirm or reject
  them first.
- A project whose collection is off cannot be deleted while it has confirmed contributions: cancel
  it instead.

Projects that existed before collect when they have a target or any contribution; the rest start
without a collection.

## Progress {#progress}

![A project without money: progress only](/screenshots/en/cabinet-project-nomoney-light.webp){.shot .phone .light-only}
![A project without money: progress only](/screenshots/en/cabinet-project-nomoney-dark.webp){.shot .phone .dark-only}

Progress comes from the work, never from money:

- **With stages:** "Stages: 2 of 5 done" with a bar. Cancelled stages are left out of both numbers;
  when every stage is cancelled, only the status is shown.
- **Without stages:** the **Project** tick or an admin may set how much is done, from 0 to 100 %,
  under **Manage → Status and progress**; the page shows "60% done" with a bar. Left empty, the
  status alone says how it goes.

The progress shows on the project cards, the project page, the admin pages, the site and in
`projects.list`. When the project collects money, the collection is a separate block below it.

## Statuses

A project and each of its stages have one of five statuses:

| Status | Means |
|---|---|
| **Idea** | Planned, nothing decided yet. |
| **Preparation** | Choosing a contractor, getting quotes, collecting money. |
| **Execution** | The works, a purchase or anything else being done. |
| **Done** | Finished. |
| **Cancelled** | Will not be done. |

- Statuses are set by hand, in any direction: a project can go from Execution back to Preparation.
- Setting a project to **Done** fills **Finished on** with today when it is empty.
- When every stage that is not Cancelled is Done (at least one) and the project is still running, the
  project's page suggests **All stages are done — finish the project?** with **Finish the project**,
  which sets the status to Done like the status selector. Only those who may change the status see it:
  admins in the admin panel and the Project tick in the cabinet; residents and the site never do.
- A Done or Cancelled project is read-only for the team. An admin can still change it, and
  **Reopen** it from the admin page.

Draft or published is separate from the status: a draft can be in any status, and publishing does not
change it.

## The team {#the-team}

![A project in the admin panel: the admin's card and the management](/screenshots/en/admin-project-light.webp){.shot .light-only}
![A project in the admin panel: the admin's card and the management](/screenshots/en/admin-project-dark.webp){.shot .dark-only}

The team is the people who run the project: in a residents' association the board, in a house
without one a few volunteers. Only an admin changes the team. Each member is an active user with
any combination of three ticks:

| Tick | They can | In the [bot](#in-the-bot) too |
|---|---|---|
| **Project** | Change everything of the project: title, summary, description, cover, dates, who it is for, premise types, stages, progress, the [parts](#parts) (switching the collection and expenses on and off), the collection's settings and ways to pay, switches, the site page, linked polls and the project's status. See who gave how much, without changing it. Record, correct and delete [expenses](#expenses); [close stages](#closing-a-stage); download the [CSV](#csv). Post the [status message](#status-message) to the chats and write [updates](#updates). | Post the status to the chats, open and close the collection, add expenses, close stages. |
| **Work** | Change the stages' statuses and [close stages](#closing-a-stage) with a note, photos and acts. Otherwise they see what residents see. | Close stages with photos and acts. |
| **Money** | While the project collects: [contributions](#the-collection): confirm or reject residents' "I contributed" (also with buttons in the bot), record money the team received, correct and cancel contributions. While it keeps expenses: record, correct and delete [expenses](#expenses). Download the [CSV](#csv). | Confirm and reject, record contributions, add expenses with receipt photos. |

All three ticks make the person the project's lead. A team has at most 30 members.

- Admins can do everything in every project without being in its team, from the admin panel. The
  team works in the cabinet.
- Only admins change the team, publish, delete and reopen a project.
- A blocked user loses their team rights; what they did keeps their name in the audit log.
- Everything the team does is in the audit log under the person's own name.

## Who it is for {#who-it-is-for}

**Who it is for** is the whole community, one or more houses, or one or more entrances (from any
houses). **Premise types** says which premises count: apartments and non-residential premises by
default, as in [polls](polls.md); tick parking places or storage rooms when they share the cost.

When the project collects money, they also decide which premises **count**: the "of M premises" of
"contributed: N of M premises", the base of the [suggested amount](#suggested-amount), and who gets
the **I contributed** button.

- Premises of [archived houses](stock.md) do not count.
- Common premises (with no house) count only when the project is for the whole community.
- The count follows the housing stock: a premise added later counts from then on.

It does **not** limit who sees the project. Every resident sees every published project, also one
for another house.

## Stages and the collection

A small project needs no stages: a title and a status are enough. A larger one is split into
**stages**, such as "Battery and inverter" and "Wiring in the entrances", each with its own title and
status, and its own collection when the project collects. The stages give the project its
[progress](#progress).

While the project's [collection](#parts) is on, the **collection** settings are:

| Setting | What it does |
|---|---|
| **Target** | The amount to collect. Without it, the page shows only what was collected, with no bar. |
| **Target from the estimate** | While the project keeps an [estimate](#estimate): the target is always the estimate's total and changes with it. Switch it off to type your own. |
| **Collection is open** | Whether money is being collected now. |
| **Suggested amount** | **None**, **Equal** or **By area**: a hint for each premise, never a debt. See [Suggested amount](#suggested-amount). |

- A project **without stages** has these settings on the project itself.
- **Adding the first stage** moves them to that stage; the project's target is then the sum of its
  stages' targets.
- **Deleting the last stage** moves them back to the project.
- **One collection at a time:** only one stage may have its collection open. Close one before you
  open the next.
- A stage whose collection is open cannot be deleted. Close the collection first.
- A stage with contributions cannot be deleted, unless it is the last one: then it turns back into the
  project's own collection, with its contributions.
- Stages stay in the order they were added. To change the order, delete a stage and add it again.
  A project has at most 20 stages.

The **Work** tick changes only the stages' statuses; adding, editing and deleting stages needs the
**Project** tick.

## Ways to pay {#ways-to-pay}

Up to 5 ways, shared by all stages of the project. They are part of the [collection](#parts): set
and shown only while it is on.

| Way | What you fill in |
|---|---|
| **Jar** | A link, for example to a monobank jar. |
| **Bank account** | The recipient, the IBAN and the purpose of payment. The cabinet has a copy button for the IBAN. |
| **Cash** | To whom: "Emma Collins, flat 12", for example. Free text. |
| **Other** | Any text. |

Homelander never takes the money: it only shows people how to pay.

## Switches

| Switch | Default | What it does |
|---|---|---|
| **Show which premises contributed** | off | In the collection block, while the project collects. The **open collection**: residents see which premises contributed, never the amounts or names. In the cabinet only. See [Open collection](#open-collection). |
| **Show expense lines to residents** | off | In the expenses block, while the project keeps expenses. Residents see each expense with its receipts in the cabinet; off, only the total. The site never shows lines or files. See [Expenses](#expenses). |
| **Show the estimate to residents** | off | In the estimate block, while the project keeps an estimate. Residents see its lines with plan and fact in the cabinet; off, only the team and admins do. The site never shows it, and residents never see contractors' files. See [Estimate](#estimate). |
| **Show the balance to residents** | off | In the expenses block, while the project collects and keeps expenses, and only when the module's **Settings** allow it. Residents, the site, `projects.list`, the chats' [status message](#status-message) and the open [report](#report) get the balance (collected − spent) next to the spent total. See [A standing fund](#standing-fund). |
| **Show on the site** | on | The project is in `projects.list` and has a public page. |
| **Site page** | empty | A custom page for the project: a site path such as `/cameras`, or an `https://` address of a page an [AI agent](../mcp.md) built. The project list and the cabinet then link there instead of the default page. |

## The collection {#the-collection}

This section is about projects whose [collection](#parts) is on. A collection is bookkeeping:
Homelander never takes the money. People pay as the
[ways to pay](#ways-to-pay) say, and the project records **who contributed**, per premise, so that
everyone sees the totals and the team knows who gave what.

Each **contribution** has a source, an amount, a date, a way (jar, bank account, cash or other), an
optional note and a state:

| State | Means |
|---|---|
| **Waiting for confirmation** | A resident said "I contributed"; it does not count yet. |
| **Confirmed** | It counts. A contribution the team records itself is confirmed at once. |
| **Not confirmed** | The team rejected it, with a reason the resident sees. |
| **Withdrawn** | The resident took it back while it was waiting. |
| **Cancelled** | The team cancelled a confirmed one, with a reason. It no longer counts. |

The **source** is a premise (the normal case) or **another source** with a name the team types:
"State programme", "Sponsor: the café on the corner", "HOA funds". Another source counts in the total
and is shown by name ("of which State programme 10 000"), but not in "contributed: N of M premises".

A premise **contributed** when it has at least one confirmed contribution. Several flatmates may
contribute for the same flat.

### I contributed

![I contributed on a phone](/screenshots/en/cabinet-contribute-light.webp){.shot .phone .light-only}
![I contributed on a phone](/screenshots/en/cabinet-contribute-dark.webp){.shot .phone .dark-only}

While a collection is open, a resident who lives in a premise that [counts](#who-it-is-for) sees
**I contributed** on the project page:

1. The premise: asked only when they live in several that count.
2. The amount, the way, the date (today by default, never in the future) and an optional note.
3. **Send**. The contribution waits for confirmation; the page lists it under **Your contributions**.

While it waits, the resident can **Withdraw** it. They get a bot message when it is confirmed or
rejected (with the reason). A person may have at most 5 contributions waiting in a project.

"I contributed" always goes to the **open** collection: the stage that is collecting now, or the
project itself when it has no stages.

### Confirming {#confirming}

![The confirmation queue on a phone](/screenshots/en/cabinet-projects-queue-light.webp){.shot .phone .light-only}
![The confirmation queue on a phone](/screenshots/en/cabinet-projects-queue-dark.webp){.shot .phone .dark-only}

Each new "I contributed" goes to the team members with the **Money** tick as a bot message with
**Confirm** and **Reject**. When the project has no Money member, it goes to the admins.

- **Confirm** counts it at once.
- **Reject** asks for the reason: write it to the bot as your next message within 10 minutes
  (**Back** returns to the buttons). The resident gets the reason.

The same contributions are in the cabinet: **Projects → To confirm** lists every waiting one of the
running projects where you have the Money tick, oldest first. The admins' list is in the admin panel,
**Community affairs → Projects → To confirm**: the projects without an active Money member (the ones the bot
sends to the admins, whose message links there). An admin can still confirm any project's contribution
under **Contributions** on the project's admin page. A Money member may confirm their own "I contributed";
the audit log shows who did. Whichever way
someone decides, in the bot, the cabinet or the admin panel, every team member's bot message turns into the outcome
("✅ Confirmed by Olena") without buttons, so nobody confirms twice.

Check the jar or the account before you confirm: the resident's word is not proof of payment.

### Recorded by the team

![The contributions of a project](/screenshots/en/cabinet-contributions-light.webp){.shot .light-only}
![The contributions of a project](/screenshots/en/cabinet-contributions-dark.webp){.shot .dark-only}

Money the team received itself (cash at the entrance, a transfer it found in the account) is
recorded under **Manage → Contributions → Record a contribution**: a premise, found by typing its
number, or another source by name; the stage (the open collection by default); the amount, way, date
and note. It is confirmed at once.

The premise may be any premise of the housing stock, also one outside the project's scope, such as
a neighbour from the next house: it counts in "collected", not in "contributed: N of M".

### Correcting and cancelling

A confirmed contribution can be **corrected** (premise or source, stage, amount, way, date, note) or
**cancelled** by the Money team or an admin, always with a reason. **History** shows every version:
who did what, when and why. When a resident's own "I contributed" is cancelled after it was confirmed,
the bot tells them, with the reason. A premise with contributions cannot be deleted from the
[housing stock](stock.md).

### Totals

Per stage and for the whole project:

| | Who sees it |
|---|---|
| **Collected** (confirmed money), with the target and a bar | everyone, also the site |
| **Of which other sources**, by name | everyone in the cabinet; the site gets the sum |
| **Contributed: N of M premises** | everyone, also the site |
| **Waiting for confirmation** (money and count) | the Money and Project team, admins |
| **Who gave how much**, history, who recorded it | the Money and Project team, admins |
| **Spent**, while the project keeps [expenses](#expenses) | everyone, also the site |
| **Balance** (collected − spent), while both parts are on | the Money and Project team, admins; everyone, also the site, with **Show the balance to residents** |

### Suggested amount {#suggested-amount}

A collection with a target may suggest an amount per premise. It is a hint only: there are no debts,
no lists of who did not pay and no reminders.

- **Equal:** the target divided by the premises that count, rounded up to whole hryvnias (or the
  module's currency).
- **By area:** the target × the premise's total area ÷ the total area of the premises that count,
  rounded up. Premises without an area in the [housing stock](stock.md) get no suggestion; the team
  sees how many there are ("Premises without an area: 12").

A resident sees it next to what their premise gave: "Suggested for your apt 17: 625 ₴ · you
contributed 500 ₴". Without a target, or without an open collection, there is no suggestion.

### Open collection {#open-collection}

With **Show which premises contributed** on, the project page shows residents the premises that
contributed, by house: labels such as "apt 17", never amounts, names or who did not contribute. It is
shown in the cabinet only, never on the site, in `projects.list` or to AI agents. The Money and Project
team always see this list.

## Expenses {#expenses}

![Expenses with receipts in a project's management](/screenshots/en/admin-project-expenses-light.webp){.shot .light-only}
![Expenses with receipts in a project's management](/screenshots/en/admin-project-expenses-dark.webp){.shot .dark-only}

With the **Expenses** [part](#parts) on, the project keeps what it spent. It works with or without a
collection: an internal project paid from the association's funds shows residents how much was spent,
with nothing to contribute.

- **Who:** the Money and Project ticks in the cabinet, admins on the project's admin page. A Work-only
  member and residents read.
- **An expense** is what (up to 200 characters), the amount, the date (not in the future), the stage
  (when the project has stages; a receipt that came late can go to a Done stage too) and up to five
  receipts, invoices or acts: PDF, JPEG, PNG or WebP, up to 10 MB each.
- **Correcting** an expense (its fields, adding receipts or deleting one) asks for a reason; a
  deleted receipt is gone, with the reason in the audit log. **History** shows every version: who,
  when, what and why.
- **Deleting** an expense asks for a reason too. It stops counting as spent; the line and its receipts
  stay for the team, struck through, with the reason. Residents no longer see it.
- **Spent** is the sum of the expenses, per stage and for the project. Everyone sees it: next to the
  money in the collection block, or in its own **Expenses** block when the project does not collect;
  the site and `projects.list` get the sum. The team and admins also see the **balance**: collected
  minus spent. Everyone else sees it only with **Show the balance to residents** (allowed in the
  module's **Settings**).
- **Show expense lines to residents** (off by default): residents see each expense with its receipts
  in the cabinet. Off, they see only the total. The site and the data space never get lines or files.
  An AI agent gets the lines, never the files or who recorded them, only when an admin gave it the
  [settings permission](../mcp.md#permissions).
- A stage with expenses cannot be deleted (but the last one, which keeps them as the project's own),
  and a project with expenses cannot be deleted: cancel it instead.

## Estimate {#estimate}

With the **Estimate** [part](#parts) on, the project keeps what it plans to do and buy and what that should
cost, next to what it really spent.

![A project's estimate: plan and fact line by line](/screenshots/en/admin-project-estimate-light.webp){.shot .light-only}
![A project's estimate: plan and fact line by line](/screenshots/en/admin-project-estimate-dark.webp){.shot .dark-only}

- **Who:** the **Project** tick and admins switch it on and show it to residents; the **Money** and
  **Project** ticks and admins keep the lines.
- **A line** is what (up to 200 characters), a quantity (up to three decimals), a unit and a price for one
  unit. The sum is counted. In a project with stages each line is on a stage, and each stage has its own
  plan; the project shows the total. At most 300 lines.
- **Plan and fact:** when you record an [expense](#expenses), you may choose the line it pays for. The fact of
  a line is the sum of its expenses, red when it is over the plan. Choosing a line is optional: other
  expenses count as **outside the estimate**. While the project keeps no expenses, only the plan is shown.
- **Target from the estimate:** a [collection's](#stages-and-the-collection) target can follow the estimate, so there are
  never two different numbers.
- **Contractors' files:** up to 10 quotes (PDF, JPEG, PNG or WebP, up to 10 MB each), only for the Money and
  Project team and admins.
- **History** shows every change of a line: who, when and what it became. **Excel** downloads the estimate
  with plan and fact.
- **Deleting a line** keeps its expenses: they count as outside the estimate. A line with expenses cannot
  move to another stage. A stage with lines cannot be deleted, unless it is the last one.
- No approval is needed before collecting. To let residents decide, link a [poll](polls.md) to the project.

**With an AI agent.** Give an agent connected over [MCP](../mcp.md) a contractor's quote or a bill. It makes the
estimate from the quote, matches the bill's rows to the estimate's lines and records them as expenses with the
bill attached. The agent needs the **Settings** permission.

## Closing a stage {#closing-a-stage}

![Closing a stage: a note, photos and acts](/screenshots/en/admin-stage-close-light.webp){.shot .light-only}
![Closing a stage: a note, photos and acts](/screenshots/en/admin-stage-close-dark.webp){.shot .dark-only}

When the Work or Project tick (or an admin) sets a stage to **Done**, the cabinet asks for a
**closing record**: an optional note and up to ten photos or acts (PDF, JPEG, PNG or WebP, up to 10 MB
each). Who closed it and when is recorded however the status was set. While the stage is Done the
same dialog (the clipboard button next to its status) changes the note, adds photos and deletes
them.

Residents see the note, who closed it and when, and the photos under the stage on the project page.
The public site does not: there the stage only says Done. Setting the stage back from Done keeps the
record; it shows again when the stage is Done again. Deleting a stage deletes its photos.

## CSV {#csv}

The Money and Project team and admins download two files from the project's management:

- **contributions.csv** (in the contributions block): collection (the stage, or the project), source,
  premise, amount, way, date, state, recorded by, confirmed by, note, reason. Withdrawn ones are left
  out, as in the list.
- **expenses.csv** (in the expenses block): stage, what, amount, date, files, recorded by, state,
  reason, estimate line. Deleted expenses are in it, marked so.

They are UTF-8 with a BOM and follow the interface language like the
[housing stock's CSV](stock.md): Ukrainian uses semicolons and a decimal comma (what Excel expects in a
Ukrainian locale), English commas and a point. Each download is in the audit log
(`project.exported`).

## A standing fund {#standing-fund}

Some communities keep a standing fund rather than one-off collections: neighbours chip in, the money
pays for repairs as they come (the barrier, the entrance door, the intercom), and they top it up again
when it runs low. One long-running project does it:

1. Turn on **Allow projects to show their balance** in **Settings**.
2. Create a project such as "Fund: barrier", publish it and keep it in **Execution**: a fund is never
   Done.
3. Switch on the **collection** and **expenses**, add the ways to pay (who holds the money) and turn
   on **Show the balance to residents**. **Show expense lines to residents** shows what each repair cost,
   with its receipt.
4. Record the money the fund already holds as a contribution from **another source**, such as
   "Balance on 1 March".
5. Make each top-up a [stage](#stages-and-the-collection) ("Top-up, March") with its own target and,
   if you like, a [suggested amount](#suggested-amount); open its collection, close it when it is done.
6. Record every repair as an [expense](#expenses) with its receipt.

Residents then see in the cabinet, on the site and in the chats how much was collected, how much was
spent and what is left. When a repair runs as its own project, pay it from the fund with two records:
an expense in the fund and a contribution from another source ("Fund: barrier") in the repair project.

## Report {#report}

A published project has a **report**: a PDF to keep or print, a picture for a chat and a CSV, about
the whole project with the status message's numbers — collected of the target, who contributed by
entrance or house, bars per stage, the grid of premises; or, without the collection, the progress of
the work. Admins open it on the project's **Report** tab; in the cabinet residents get the open PDF
and the Money and Project team both levels. What each level shows is in
[Reports → The project report](/guide/reports#project).

## Files and backups {#files}

Receipts, closing photos and contractors' files are kept like the [Property documents](property.md#files): on the
server's volume in `DOCUMENTS_DIR`, not in the database, each backed up once, encrypted with the
backup key — to S3 when it is set up, otherwise to the Telegram backup label. The
[Backups](../backups.md) page counts them with the documents, and
`homelander restore documents` brings them back. They are served only to people who may see them,
never cached and never as public files.

## The status message in the chats {#status-message}

![The status message block in the admin panel](/screenshots/en/admin-project-telegram-light.webp){.shot .light-only}
![The status message block in the admin panel](/screenshots/en/admin-project-telegram-dark.webp){.shot .dark-only}

A short message about the project in the community's Telegram chats, kept up to date by the bot. The
Project tick (in the cabinet's **Manage**) and admins (on the project's admin page) find it under
**Status in the chats**:

1. **Announce to**: the [labels](chats.md) whose chats and topics get the message, then **Save labels**.
   People who carry a label get it privately in the bot (never pinned).
2. **How it looks now** shows the exact text and buttons the chats will get.
3. **Post status to chats**, optionally with **Pin it in the chats** (pinned silently, without a
   notification).

The message has the title, who it is for and the status, the summary, then the
[progress](#progress) and, only while the project collects money, the money:

```
🏗 Battery and inverter for the entrance lights
House 1 · Execution
Lights in the entrances and lift halls during power cuts.

Stages: 1 of 2 done  ▓▓▓▓▓░░░░░ 50%
Collected 17,000 ₴ of 25,000 ₴  ▓▓▓▓▓▓░░░░ 68%
Contributed: 12 of 50 premises
Spent 12,250 ₴
Collecting now for: Wiring in the entrances — 5,000 ₴ of 13,000 ₴
How to pay: jar · cash
[ 💰 I contributed ]  [ More ]
```

- **Every amount is the project's**, as on the cabinet's project page: collected (other sources
  included) of the stages' targets, the premises that contributed, and what was spent. The stage that
  is collecting now has its own line with its own numbers.
- **Without a collection** there is no money line, no "Contributed", no ways to pay and no
  **I contributed**: only the progress (and **Spent**, when the project keeps expenses).
- **While no collection is open**, the project's totals show without a button and without the ways
  to pay.
- Both buttons open the project's card in the bot ([below](#bot-link)).

The bot **edits the message as things change**: a confirmed contribution, a stage done, a new
percentage. It looks every few seconds and edits a project's messages at most every 30 seconds,
only when the text changed. When the collection closes the button goes; when the project is
**Done** or **Cancelled** the message gets its final state ("✅ Done" with the final numbers) and is
unpinned, and is not touched after that.

**Posting again** replaces the previous message: the old one in the chats becomes "This status is out of
date: the current one is posted below", loses its buttons and is unpinned, and the new one goes to the
labels chosen now. A draft cannot be posted, nor a finished project (write an [update](#updates) instead).
While the module is off nothing is edited; turning it on catches up.

### The bot's answer to the buttons {#bot-link}

**I contributed** and **More** open the bot with the project. The bot answers in private:

- a registered person who may see the project: the project's [card](#the-card), where
  **💰 I contributed** starts the dialog;
- a project that does not exist, is a draft, or that the person may not see: "This project is not
  available", the same for all three;
- someone the bot does not know: the usual greeting with registration.

## Updates {#updates}

![Updates on a project page](/screenshots/en/cabinet-project-updates-light.webp){.shot .phone .light-only}
![Updates on a project page](/screenshots/en/cabinet-project-updates-dark.webp){.shot .phone .dark-only}

An update is a [Feed](modules.md) post about the project: "the electrician started the cable in
entrance 2". The Project tick and admins write one with **Write an update** on the project page (in
the cabinet and on the admin page): the text, the labels it goes to in Telegram (the Feed's default
labels first) and **Important** (⚠️ and pinned, as an important Feed post). It is published at once:

- on the project page under **Updates**, newest first;
- in the cabinet's Feed, with a **Project: …** link to the project;
- in Telegram, to the chosen labels, starting with "🏗 Project title".

Updates are written for published projects; on a finished one only admins write them. Admins edit or
delete them in the Feed like any post. While the Feed module is off, the updates and the button are
hidden.

A project can lead [residents' requests](requests.md#projects): its updates and status changes also reach the
people of those requests, and Done closes them. The **Residents' requests** card on the project's admin page
lists them.

## Notifications in the bot {#notifications}

The bot writes privately only to the people a thing concerns; nothing goes privately to all residents:

| Who | When |
|---|---|
| The Money members (the admins when the project has none) | A new "I contributed", with **Confirm**, **Reject** and a link to **To confirm** ([Confirming](#confirming)). The message turns into the outcome once someone decides. |
| The resident who said "I contributed" | It was confirmed, rejected (with the reason), or cancelled after being confirmed (with the reason). |

## In the bot {#in-the-bot}

Everything a resident or a team member needs from a phone works in a private chat with the bot, without
opening the cabinet. Each action is a short dialog: one question at a time, buttons where there is a
choice, **✖️ Cancel** at every step. Each ends in the same action as the cabinet, so the rules, the audit
log and who sees what are the same. The bot speaks the language set on the person's card.

### /projects and the card {#the-card}

`/projects` (in the bot's menu while the module is on) lists the projects in progress the person can
see, one button each with the progress: `🏗 Battery and inverter · stages 1 of 2 · Execution`. Drafts and
finished projects are not listed. A tap opens the project's **card**, the same one the status message's
buttons open:

```
🏗 Battery and inverter for the entrance lights
House 1 · Execution
Lights in the entrances and lift halls during power cuts.

Stages: 1 of 2 done  ▓▓▓▓▓░░░░░ 50%
Now: Wiring in the entrances · Execution
Collected 17,000 ₴ of 25,000 ₴  ▓▓▓▓▓▓░░░░ 68%
Contributed: 12 of 50 premises
Collecting now for: Wiring in the entrances — 5,000 ₴ of 13,000 ₴
Spent 12,250 ₴

How to pay
• Jar: https://send.monobank.ua/jar/…
• Bank account: HOA "Our House"
   IBAN: UA21…
   Purpose: Contribution for the battery
• Cash: to the board, Mon–Fri evenings

Suggested for House 1, apt 17: 260 ₴ · contributed 500 ₴
Your contributions
• 500 ₴ · House 1, apt 17 · 02.12 — ⏳ waiting for confirmation
[ 💰 I contributed ]
[ ↩️ Withdraw 500 ₴ (House 1, apt 17) ]
[ 🌐 Open in cabinet ] [ ◀ All projects ]
```

- **Money only while the project collects.** Without a [collection](#parts) the card shows no money
  line, no ways to pay, no suggestion and no **I contributed**; **Spent** shows only while the project
  keeps expenses, and only the total: expense lines are in the cabinet.
- **How to pay** shows while a collection is open: a jar as a link, a bank account with the IBAN as
  text you can copy with a tap.
- **Your contributions:** the newest five "I contributed" with their states, and **Withdraw** for each
  one still waiting (it asks first).
- **Waiting for confirmation: N** shows to the Money and Project ticks and admins. The Money tick and
  admins also get **⏳ To confirm (N)**: the project's waiting contributions one by one, oldest first,
  with the same **✅ Confirm** and **❌ Reject** as the [notification](#confirming) (Reject asks for the
  reason), then **⏳ Next** or back to the card. A decision there is the same as anywhere else: the
  resident gets the result and the other team members' messages show the outcome.
- A [linked poll](#what-a-project-holds) shows with **📊 Vote** while it is open: it sends a fresh ballot.
- **Open in cabinet** sends a one-time login link to the project's page at that moment.

### I contributed in the bot

**💰 I contributed** is on the card while the project's collection is open and one of the person's
homes counts for it. The dialog:

1. **Which home** — asked only when several of the person's homes count, each with its suggested amount.
2. **How much** — typed, like `500`, `250.50`, `250,50` or `1 500 ₴`; the suggested amount is also a
   button.
3. **How it was paid** — the kinds of the project's ways to pay.
4. **A note** for the team (up to 300 characters) or **Skip**.
5. **The summary** and **✅ Send**.

It is then waiting for confirmation, exactly as from the cabinet: the Money members get it with
**Confirm** and **Reject**, and the resident gets the result ([notifications](#notifications)).

### The team in the bot

The card shows the team's buttons by the person's ticks, while the project is not finished; admins get
them all. Residents and people outside the team never see them, and a press after losing the tick
answers "You no longer have access to this."

| Button | Who | The dialog |
|---|---|---|
| **⏳ To confirm (N)** | Money, admins, while contributions wait | The waiting contributions one by one with **Confirm** / **Reject**, as described [above](#the-card). |
| **➕ Record contribution** | Money, while the project collects | The premise: type its number and pick it from the matches (the whole community), or **Other source** and its name → the amount → how it was paid → the date (**Today**, **Yesterday** or typed like `03.12`) → **Save**. Confirmed at once. |
| **🧾 Add expense** | Money, Project, while it keeps expenses | Photos or PDFs of the receipt (up to 5, then **Done**) or **No file** → the amount → what it was → the stage, asked only when it is not clear (the stage collecting now, or the only one not finished) → **Save**. Dated today. |
| **✅ Close stage** | Work, Project | The stage (asked only when several are not done) → photos or acts (up to 10, then **Done**, or **Skip**) → a note or **Skip** → **Close the stage**: the stage is Done with its closing record. |
| **📣 Post status** | Project | **Post** or **Post and pin** the [status message](#status-message) to the chats of Announce to. Without Announce to it says to choose the chats first. |
| **🔓 Open collection** / **🔒 Close collection** | Project, while the project collects | Closes the open collection, or opens one: the project's own, or a stage's (asked among the stages not finished). One collection is open at a time. |

Files sent to the bot pass the same checks as uploads in the cabinet — PDF, JPEG, PNG or WebP, up to
10 MB each — and go to the module's [files](#files) with their backup. Several photos can be sent at
once.

### How the dialogs behave

- **One dialog at a time.** Starting another one, or pressing **Reject** under a contribution, ends
  the one before.
- **Cancel** at every step returns to the card; nothing is saved.
- **15 minutes** per step: after that the dialog ends, nothing is saved, and the bot says so.
- A wrong answer (an amount like `abc`, a date in the future, text where a button is expected) repeats
  the step with what was wrong on top.
- Buttons of an earlier step do nothing ("This step is over"), so a double tap never saves twice.
- Every step checks the person's ticks and the project again: if the collection closes or the tick
  goes away in the middle, the dialog ends with a word on why.

## In the cabinet

![A project in the cabinet on a phone](/screenshots/en/cabinet-project-light.webp){.shot .phone .light-only}
![A project in the cabinet on a phone](/screenshots/en/cabinet-project-dark.webp){.shot .phone .dark-only}
![Managing a project in the cabinet](/screenshots/en/cabinet-project-manage-light.webp){.shot .light-only}
![Managing a project in the cabinet](/screenshots/en/cabinet-project-manage-dark.webp){.shot .dark-only}

The cabinet's **Projects** section has these tabs:

- **Active** and **Finished**: published projects, for residents (an admin counts as one here).
- **My projects**: shown to team members: the projects they are in, drafts included. An admin sees
  only the projects of their own teams there; every project is in the admin panel.
- **To confirm**: for people with the Money tick in a running project, see [Confirming](#confirming).
  The admins' list is in the admin panel.

A team member who is not a resident sees only **My projects**.

The **project page** leads with what is being done: the status, cover, summary and description,
who it is for and the dates. Then the [progress](#progress) with the stages and their status. Then,
only when the project collects money, the money (collected of the target, other sources,
"contributed: N of M premises"), the resident's suggested amount and their own contributions with
**I contributed**, and the ways to pay. When the project keeps [expenses](#expenses), what was spent,
and the expense lines with their receipts when they are shown to residents. A Done stage shows its
[closing record](#closing-a-stage). Then the project's [updates](#updates), linked polls, the team's names with their permission words ("money",
"work", "project"), the [open collection](#open-collection) when it is on, and a link to the site
page when one is set.

**Manage** opens the management view with only the sections the person's ticks allow: a lead sees
everything, a member with only **Work** sees just the stages with their status selectors, the Money
and Project ticks see **Contributions** while the project collects and **Expenses** while it keeps
them, and the Project tick switches the parts on and off. An admin outside the team sees no
**Manage** in the cabinet: the same view, with everything open, is the project's admin page.

## Who sees what

| | The site, `projects.list`, AI agents | Residents | The team (its project) and admins |
|---|---|---|---|
| Drafts | never | never | yes |
| Title, summary, description, cover, status, who it is for, dates | yes, with **Show on the site** | yes | yes |
| Stages with status, progress | yes, with **Show on the site** | yes | yes |
| Targets, totals, ways to pay (only while the project collects) | yes, with **Show on the site** | yes | yes |
| Other sources by name | only their sum | yes | yes |
| Their own contributions, their premise's total, the suggested amount | — | yes | yes |
| Which premises contributed (no amounts) | never | only with **Show which premises contributed** | Money and Project ticks, admins |
| Who gave how much, waiting money, history | never | never | Money and Project ticks, admins |
| Spent (while the project keeps expenses) | the sum, with **Show on the site** | yes | yes |
| Expense lines and receipts | the site and `projects.list` never; an AI agent with the settings permission: the lines, no receipts | only with **Show expense lines to residents** | Money and Project ticks, admins (deleted ones and history too) |
| [Estimate](#estimate): lines, plan and fact | the site and `projects.list` never; an AI agent with the settings permission | only with **Show the estimate to residents** | Money and Project ticks, admins (contractors' files and history too) |
| Balance (collected − spent) | only with **Show the balance to residents** | only with **Show the balance to residents** | Money and Project ticks, admins |
| Stage closing notes and photos | never | yes | yes |
| [Updates](#updates) | as Feed posts, while the Feed's data is shown | yes | yes |
| The chats' [status message](#status-message) | — | in the chats of the chosen labels, with only what the site may show | posting it: the Project tick and admins |
| Team members' names and ticks | never | names and permission words | yes |

A resident sees their premise's confirmed total (also what the team recorded) and their own
"I contributed", not which flatmate gave what, nor anyone else's waiting or rejected ones. A team
member with only **Work** sees what residents see. Premises, people and phones never reach the site,
`projects.list` or AI agents.

## On the site

![The default projects page of the site](/screenshots/en/site-projects-light.webp){.shot .light-only}
![The default projects page of the site](/screenshots/en/site-projects-dark.webp){.shot .dark-only}

The site has two default pages in Homelander's own design:

- `/projects`: the list, with **Active** and **Finished**;
- `/projects/<id>`: one project.

They show published projects with **Show on the site** and read the data table `projects.list`, so they
follow its visibility: with **Residents** only signed-in residents see them, with **Admins** they are
not shown at all.

`projects` is a reserved page name: a new site version cannot add a `projects.html` page. A site that
already publishes one keeps it, and that page is shown at `/projects` instead of the default list.

### The data table `projects.list` {#projects-list}

The module keeps the table `projects.list` in the [data space](site.md#module-data). It is
**Everyone** by default, because the totals are public; an admin can make it **Residents** or
**Admins** under **Modules and integrations → Data**. One row per published project with **Show on the site**:

| Column | What it holds |
|---|---|
| `id`, `title`, `summary`, `description` | The project. |
| `status` | `idea`, `preparation`, `execution`, `done` or `cancelled`. |
| `scope` | Who it is for, in words: the community, house names, or houses with entrances. |
| `cover` | The cover image. |
| `planned_start`, `planned_end`, `actual_end` | Dates as `YYYY-MM-DD`. |
| `progress` | 0–100: the stages done of the stages not cancelled, or the team's percentage without stages. Empty when only the status says how it goes. |
| `stages_done`, `stages_total` | With stages: how many are done, of how many not cancelled. Empty without stages. |
| `collection`, `expenses` | Whether the project collects money from residents and keeps expenses (`true` / `false`). |
| `currency` | The module's currency, such as `UAH`. |
| `target`, `collected`, `other_sources` | Amounts in currency units (`250.5`), not kopecks; empty unless `collection` is `true`. `collected` counts confirmed contributions only. |
| `spent` | The expenses' total in currency units; empty unless `expenses` is `true`. Never the lines or files. |
| `balance` | Collected − spent in currency units; empty unless the project shows its balance to residents (allowed in the module's **Settings**). |
| `contributed`, `counted` | Premises that count and contributed, and premises that count; empty unless `collection` is `true`. |
| `stages` | JSON text: a list of stages with `title`, `status`, `target`, `collected`, `contributed`, `spent` (the money ones `null` while the project does not collect, `spent` `null` while it keeps no expenses). |
| `pay_ways` | JSON text: the ways to pay; empty unless `collection` is `true`. |
| `page` | The project's page: its site page when set, otherwise `/projects/<id>`. |
| `updated_at` | When the project last changed. |

It never holds people or premises. An AI agent connected through [MCP](../mcp.md) can build a page
for a project that reads this table, so its numbers stay live; set that page as the project's
**Site page**.

## The audit log

Every change is in the audit log with the project as its target, so one filter shows a project's
whole history:

| Records | Actions |
|---|---|
| Projects | `project.created`, `project.updated` (with the changed fields before and after, also `collectionOn`, `expensesOn`, `estimateOn`, `progress` and `labelIds`), `project.published`, `project.deleted`, `project.status_changed`, `project.team_changed`, `project.status_posted` (the labels, how many chats, pinned, how many older messages it replaced) |
| Updates | `feed.post_created` and `feed.post_published`, as the person who wrote it, with `projectId` |
| Stages | `stage.created`, `stage.updated` (also a closing note's change), `stage.deleted`, `stage.status_changed`, `stage.closed` (set to Done: from which status, the note and how many files; the stage is named in the details) |
| Contributions | `contribution.submitted`, `contribution.withdrawn`, `contribution.recorded`, `contribution.confirmed`, `contribution.rejected`, `contribution.updated` (with the version before), `contribution.cancelled` (the contribution, premise or source, amount and reason in the details) |
| Expenses | `expense.created`, `expense.updated` (with the version before and the reason), `expense.deleted` (with the reason) |
| Estimate | `estimate.line_created`, `estimate.line_updated` (with the version before), `estimate.line_deleted`; the switches are in `project.updated`, a target that follows the estimate in `stage.updated` |
| Files | `project.file_uploaded`, `project.file_deleted` (the file's name, type, size and checksum, the expense, stage or estimate, the reason) |
| CSV | `project.exported` (which file, the language and how many rows) |

## What comes later {#what-comes-later}

- **Reports in the chats**: posting a report's card to the project's chats comes with the next
  step of reports. The report itself (PDF, card, CSV, the grid of premises) is here already: see
  [The project report](/guide/reports#project).

## Turning it off

**Modules and integrations → Modules → Projects**. While it is off, the **Projects** menu item and the cabinet
section disappear, `/projects` leaves the bot's menu, the bot's buttons and its project links answer
that projects are off, the status messages in the chats stop being edited (they catch up when it is on again), and
`projects.list` is not served to the site, so the default site pages show no projects. Projects,
stages, teams and contributions stay and come back when you turn it on again.
