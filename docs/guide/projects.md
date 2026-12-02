# Projects

The **Projects** module gives each piece of common work one place: cameras at the yard entrance, a
battery and inverter for the entrance lights, radiators replaced in several stages. Residents see
what is planned, what is being done and how to pay; the people who actually run the project keep
it up to date from the [resident cabinet](cabinet.md). It is on by default; turn it off in
**Settings → Modules**.

::: info What works today
This is the first part of the module: projects with who they are for, stages, statuses, a team with
permissions, ways to pay, linked polls, the cabinet pages and the public pages. Recording
contributions, "I contributed", expenses and the status message in the chats come in
[later steps](#what-comes-later). Until then a project shows its target with "collected 0".
:::

## How a project starts

1. **Community → Projects → New project**: a title and a short summary. The project is a **draft**.
2. Open it and, under **Team**, add the people who will run it, tick what each may do and press
   **Save the team** (see [The team](#the-team)).
3. **Manage in the cabinet** opens the project's management view, where you or the team fill in the
   rest: description, cover, dates, who it is for, stages, ways to pay, linked polls.
4. **Publish**. Residents now see it in the cabinet and, with **Show on the site**, on the site.

A draft is seen only by admins and the project's team, so the team can prepare it before anyone else
sees it. Publishing does not depend on the status: a project can be published as an **Idea** ("we
plan cameras at the yard entrance") and stay visible through every status. A published project cannot
go back to a draft.

## In the admin panel

![The projects in the admin panel](/screenshots/en/admin-projects-light.webp){.shot .light-only}
![The projects in the admin panel](/screenshots/en/admin-projects-dark.webp){.shot .dark-only}

**Community → Projects** has three tabs: **Drafts**, **Active** (Idea, Preparation, Execution) and
**Finished** (Done, Cancelled), plus **New project** and **Settings**.

A project's admin page holds only what is reserved for admins:

| Button | What it does |
|---|---|
| **Publish** | Drafts only. Makes the project visible to residents. |
| **Save the team** | Who runs the project and what each person may do (the **Team** card). |
| **Reopen** | A Done or Cancelled project goes back to Idea, Preparation or Execution, as you choose. |
| **Delete** | Removes the project with its stages and team. A published project asks for a reason, which goes to the audit log. |
| **Manage in the cabinet** | Everything else: the management screens are the same for admins and the team, and live in the cabinet. |

**Settings** holds the **currency**: a three-letter code such as `UAH`, `EUR` or `USD`, `UAH` by
default. It only changes how amounts are shown; nothing is converted.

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
| **Ways to pay** | Up to 5. See [Ways to pay](#ways-to-pay). |
| **Switches** | What residents and the site see. See [Switches](#switches). |
| **Linked polls** | Up to 10 polls, such as "Do we put up the cameras?". Any poll that is not a draft; residents open it from the project page. |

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
- When every stage is Done or Cancelled, the cabinet suggests marking the project Done.
- A Done or Cancelled project is read-only for the team. An admin can still change it, and
  **Reopen** it from the admin page.

Draft or published is separate from the status: a draft can be in any status, and publishing does not
change it.

## The team {#the-team}

![A project in the admin panel: Manage in the cabinet and the team](/screenshots/en/admin-project-light.webp){.shot .light-only}
![A project in the admin panel: Manage in the cabinet and the team](/screenshots/en/admin-project-dark.webp){.shot .dark-only}

The team is the people who run the project: in a residents' association the board, in a house
without one a few volunteers. Only an admin changes the team. Each member is an active user with
any combination of three ticks:

| Tick | Today they can | Later |
|---|---|---|
| **Project** | Change everything of the project: title, summary, description, cover, dates, who it is for, premise types, ways to pay, stages and their collection settings, switches, the site page, linked polls and the project's status. | Updates, the status message in chats. |
| **Work** | Change the stages' statuses. | Stage closing records with photos and acts. |
| **Money** | Nothing yet. | Contributions (record, confirm, reject) and expenses. |

All three ticks make the person the project's lead. A team has at most 30 members.

- Admins can do everything in every project without being in its team.
- Only admins change the team, publish, delete and reopen a project.
- A blocked user loses their team rights; what they did keeps their name in the audit log.
- Everything the team does is in the audit log under the person's own name.

## Who it is for {#who-it-is-for}

**Who it is for** is the whole community, one or more houses, or one or more entrances (from any
houses). **Premise types** says which premises count: apartments and non-residential premises by
default, as in [polls](polls.md); tick parking places or storage rooms when they share the cost.

Together they decide which premises **count**: the "of M premises" on the project page, and from
the next step the base of "contributed: N of M" and of the suggested amount.

- Premises of [archived houses](stock.md) do not count.
- Common premises (with no house) count only when the project is for the whole community.
- The count follows the housing stock: a premise added later counts from then on.

It does **not** limit who sees the project. Every resident sees every published project, also one
for another house.

## Stages and the collection

A small project needs no stages: a title, a target and the ways to pay are enough. A larger one is
split into **stages**, such as "Battery and inverter" and "Wiring in the entrances", each with its
own title, status and collection.

The **collection** settings are:

| Setting | What it does |
|---|---|
| **Target** | The amount to collect. Without it, the page shows only what was collected, with no bar. |
| **Collection is open** | Whether money is being collected now. |
| **Suggested amount** | **None**, **Equal** (the target divided between the counted premises) or **By area**. A hint only, never a debt; the suggestion itself appears with contributions in the next step. |

- A project **without stages** has these settings on the project itself.
- **Adding the first stage** moves them to that stage; the project's target is then the sum of its
  stages' targets.
- **Deleting the last stage** moves them back to the project.
- **One collection at a time:** only one stage may have its collection open. Close one before you
  open the next.
- A stage whose collection is open cannot be deleted. Close the collection first.
- Stages stay in the order they were added. To change the order, delete a stage and add it again.
  A project has at most 20 stages.

The **Work** tick changes only the stages' statuses; adding, editing and deleting stages needs the
**Project** tick.

## Ways to pay {#ways-to-pay}

Up to 5 ways, shared by all stages of the project:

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
| **Show which premises contributed** | off | Residents see which premises contributed, never the amounts or names. Takes effect with contributions in the next step. |
| **Show expense lines** | off | Residents see each expense, not only the totals. Takes effect with expenses in a later step. |
| **Show on the site** | on | The project is in `projects.list` and has a public page. |
| **Site page** | empty | A custom page for the project: a site path such as `/cameras`, or an `https://` address of a page an [AI agent](../mcp.md) built. The project list and the cabinet then link there instead of the default page. |

## In the cabinet

![A project in the cabinet on a phone](/screenshots/en/cabinet-project-light.webp){.shot .phone .light-only}
![A project in the cabinet on a phone](/screenshots/en/cabinet-project-dark.webp){.shot .phone .dark-only}
![Managing a project in the cabinet](/screenshots/en/cabinet-project-manage-light.webp){.shot .light-only}
![Managing a project in the cabinet](/screenshots/en/cabinet-project-manage-dark.webp){.shot .dark-only}

The cabinet's **Projects** section has three tabs:

- **Active** and **Finished**: published projects, for residents and admins.
- **My projects**: shown to team members and admins. A member sees the projects they are in,
  drafts included; an admin sees every project there.

A team member who is not a resident sees only **My projects**.

The **project page** shows the status, cover, summary and description, who it is for, the dates,
the target with "collected 0", the stages with their status and target, the ways to pay, linked
polls, the team's names with their permission words ("money", "work", "project"), and a link to the
site page when one is set.

**Manage** opens the management view with only the sections the person's ticks allow: a lead sees
everything, a member with only **Work** sees just the stages with their status selectors. Admins see
**Manage** on every project.

## Who sees what

| | The site, `projects.list`, AI agents | Residents | The team (its project) and admins |
|---|---|---|---|
| Drafts | never | never | yes |
| Title, summary, description, cover, status, who it is for, dates | yes, with **Show on the site** | yes | yes |
| Stages with status and target, totals, ways to pay | yes, with **Show on the site** | yes | yes |
| Team members' names and ticks | never | names and permission words | yes |

Premises, people and phones never reach the site, `projects.list` or AI agents.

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
**Admins** under **Community → Data**. One row per published project with **Show on the site**:

| Column | What it holds |
|---|---|
| `id`, `title`, `summary`, `description` | The project. |
| `status` | `idea`, `preparation`, `execution`, `done` or `cancelled`. |
| `scope` | Who it is for, in words: the community, house names, or houses with entrances. |
| `cover` | The cover image. |
| `planned_start`, `planned_end`, `actual_end` | Dates as `YYYY-MM-DD`. |
| `currency` | The module's currency, such as `UAH`. |
| `target`, `collected`, `other_sources`, `spent` | Amounts in currency units (`250.5`), not kopecks. Collected and spent are 0 until the next steps. |
| `contributed`, `counted` | Premises that contributed (0 until the next step) and premises that count. |
| `stages` | JSON text: a list of stages with `title`, `status`, `target`, `collected`, `spent`. |
| `pay_ways` | JSON text: the ways to pay. |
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
| Projects | `project.created`, `project.updated` (with the changed fields before and after), `project.published`, `project.deleted`, `project.status_changed`, `project.team_changed` |
| Stages | `stage.created`, `stage.updated`, `stage.deleted`, `stage.status_changed` (the stage is named in the details) |

## What comes later {#what-comes-later}

The module grows in steps:

- **Contributions:** "I contributed" from residents, confirmed by the Money team; contributions
  recorded by the team, also from other sources (a sponsor, a state programme); suggested amounts;
  the list of premises that contributed.
- **Expenses and closing:** expenses with receipts, closing records for stages, CSV export.
- **Telegram:** a live status message in the chats and project updates as Feed posts.
- **The bot as a full channel:** `/projects`, project cards and "I contributed" right in the bot.

## Turning it off

**Settings → Modules → Projects**. While it is off, the **Projects** menu item and the cabinet
section disappear, and `projects.list` is not served to the site, so the default site pages show no
projects. Projects, stages and teams
stay and come back when you turn it on again.
