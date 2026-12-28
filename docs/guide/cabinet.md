# Resident cabinet

The cabinet at `/my` is the residents' side of Homelander: a small web app they can install on the
phone's home screen. Every active account can open it; admins have **My cabinet** in the panel.

A guide written for residents themselves, which the cabinet's **?** button opens, is
[For residents](../residents.md): share it with your community.

## Getting in

- `/cabinet` in the bot sends a one-time link (5 minutes): one tap and they are in.
- Right after a person shares their phone in the bot, the bot sends the same kind of link, so the
  first visit needs no code.
- Or `/login`, the phone and a code from the bot. The code comes with a **🔑 Log in without the code**
  button, so in Telegram one tap is enough.

Telegram opens links in its own browser, which hides the chat. The login page remembers for
5 minutes that a code was sent: a person can close it, read the code in the bot and open the page
again without being asked for the phone or getting a new code.

## What residents see

On a wide screen the sections are in a sidebar, on a phone in a bottom bar: **Cabinet**, the
sections of modules that are on (**News** from the feed, **Polls**, **Projects**, **Requests**,
**My cars**, **Doorbell**, **Signatures**, **Meetings**), **Guests** for those who may issue [guest passes](people.md#guest-passes), and **Site**. In the middle of the bottom bar sits a big round button. What goes on it and the order of the rest an
admin chooses for the community under **Site → Phone menu** (or over MCP, `site_save`): the
**Cabinet** by default, or the **Site**, any section, or a module's action (say,
"Open the barrier"). An action in the middle shows only to residents the module allows it; everyone
else gets the cabinet there. Four sections fit beside the button; with more, three stay and the
rest go under **More**. When a signed-in resident opens the site on a phone, the same bar stays at
the bottom, so the site and the cabinet are one tap apart. Guests don't see it.

The page in the middle is the community's main one: the installed app opens on it, a resident
lands on it after signing in, and the phone's back button returns there from other sections. With
an action in the middle (it is pressed, not opened) that page is the cabinet.

On a phone and in the installed app the back button follows one rule everywhere: from a page inside a
section to the section, from the section to the main page, and from the main page out of the app. The
admin panel works the same way around its **Overview**, then returns to where the panel was opened
from. Sections opened one after another do not pile up. On Android, back with a
menu or a dialog open closes it first.

![The resident cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The resident cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

The cabinet shows each person only what is theirs. Cards and sections that belong to residents (the person's
polls, penalties, **My home**, a module's actions, calls to their car) show only to a **resident**: an active
person with at least one premise. Staff with a role but no premise still open the cabinet and see the feed and
the community pages, read-only: they cannot vote and have no home of their own. A section of a module shows only
while the module is on.

The cabinet's home is a column of cards. Each appears only when it has something to show:

| Card | Shows |
|---|---|
| **A module's actions** | One card per module that offers actions the person may use (say, **Gates** with **Open** and **Status**): its current state, a button per action and the last result. An action may ask "Are you sure?" first. Who may use each action is set by an admin with [roles](modules.md#permissions): the action needs a permission of its module, and the people whose role holds it may use it; the server checks it again on every press, the same as [`/services`](bot-commands.md) in the bot. Modules never put their own code in the cabinet: the card is drawn from what the module declares. |
| **Someone at the door** | A [ring](doorbell.md#resident) waiting for an answer, or a call about the person's car, with the same buttons as in the bot. |
| **Latest news** | Pinned [important posts](modules.md#important-posts) first, highlighted, then the newest feed posts, with **All posts**. |
| **Waiting for your vote** | Open [polls](polls.md) where one of the person's premises has not voted yet. |
| **Penalties** | When the person has an active penalty, an open appeal, or a penalty in the last 90 days. Leads to **My penalties**. |
| **Community pages** | Published pages the person may read: rules, contacts, how-tos. |
| **Install the app** | Installs the cabinet. On iPhone: **Share → Add to Home Screen**. |
| **My home** | Each of the person's premises: house, entrance (when the house has them), number and type ("apt 512", "parking П-14"), floor, how many floors its section has, the total and living area and rooms (when an admin filled them in), and the residency status. Never anyone else's. While the [Property](property.md) module is on, each premise also has **Ownership documents** (below). |
| **Profile** | One row at the bottom with the person's name. It opens the **Profile** page (also in the account menu): name, phone, whether Telegram is linked, language (changes go through an admin), then **My data and consents** and **API tokens**. |

## Ownership documents

While the [Property](property.md) module is on, every premise under **My home** has an **Ownership
documents** block. It shows:

- the person's own records on that premise: **Owner · share 1/3** or **Power of attorney from …**,
  the dates, the state (**Being checked**, **Verified**, **Rejected** with the admin's reason) and
  the names of the files;
- for a co-owner whose own share is verified, a count such as **Verified owners: 1 of 2**. Other
  owners' names, shares and documents are never shown;
- premises the person has records on but does not live in, after the homes, without **Submit**.

![Ownership documents of a storage room: a rejected submission and the new one being checked](/screenshots/en/cabinet-property-light.webp){.shot .phone .light-only}
![Ownership documents of a storage room: a rejected submission and the new one being checked](/screenshots/en/cabinet-property-dark.webp){.shot .phone .dark-only}

### Submitting documents

1. Press **Submit** in the premise's block.
2. Choose **I am an owner** and fill in **Your share** (as in the document: `1/1` for the whole
   premise, `1/2` for half), **Owner since** and **Document**. Or choose **Power of attorney** when
   the person acts for an owner: **From whom** (the owner's full name, as in the power of attorney),
   **What for**, **Valid from** and **Valid until** (empty: no end date).
3. **Add files**: 1 to 5 scans or photos of the pages, PDF, JPEG, PNG or WebP, up to 10 MB each.
4. **Send for a check**.

![The submit form on a phone](/screenshots/en/cabinet-submit-light.webp){.shot .phone .light-only}
![The submit form on a phone](/screenshots/en/cabinet-submit-dark.webp){.shot .phone .dark-only}

The record appears as **Being checked** and goes to the admins'
[verification queue](property.md#submissions-from-the-cabinet). When an admin verifies or rejects it,
the bot sends the person a message in their language, with the reason of a rejection. After a
rejection the person can submit the documents again.

A verified power of attorney gives the person owner rights in that premise while it acts: polls and
sends for owners reach them, and **My home** shows **Owner by power of attorney** next to their own
status (see [Owner rights by power of attorney](property.md#poa-rights)). The owner who granted it
does not need to be in the system.

While a submission is being checked, **Withdraw** takes it back: the record leaves the queue. The
files already sent stay with the admins, who can delete them. Nothing else can be changed from the
cabinet: a verified record is changed only by an admin.

A person can submit only for a premise they are registered in, one submission per premise at a
time, and not as an owner when their ownership of it is already verified. At most 5 submissions an
hour, 20 a day and 10 waiting at once.

**My penalties** lists the person's penalties with status, end and reason, and lets them
[appeal](penalties.md#appeals).

## Projects

While the [Projects](projects.md) module is on, the **Projects** section has these tabs:

- **Active** (Idea, Preparation, Execution) and **Finished** (Done, Cancelled): published projects,
  for residents. Every resident sees every published project, also one for another house.
- **My projects**: for the people in a project's team, with their drafts too. A team member who is not
  a resident sees only this tab.
- **To confirm**: residents' "I contributed" waiting for the people with the **Money** tick, oldest
  first, with **Confirm** and **Reject**.

My projects and To confirm are the team's. Admins manage every project, and confirm for projects without
a Money member, in the [admin panel](projects.md#in-the-admin-panel); in the cabinet an admin is a
resident and sees only their own teams' projects under My projects.

A **project page** leads with what is being done: the status, cover, summary and description, who it
is for and the dates. Then how far it is: "Stages: 2 of 5 done" or the team's percentage, with a bar,
and the stages with their status. Money shows only when the project collects from residents: then a
separate block with collected of the target, other sources by name and "contributed: N of M
premises", and the ways to pay (an IBAN has a copy button). Then linked polls, the team's names with
what each does ("money", "work", "project"), and a link to the project's own site page when it has
one. A project without a collection shows no money at all.

When the project keeps expenses, the page says how much was **spent** (next to the money, or on its
own when nothing is collected). The expense lines with their receipts show only when the team turned
on **Show expense lines to residents**. A stage that is Done shows its **closing record**: the
team's note, who closed it and when, and the photos or acts. The public site shows neither the
lines nor the closing records. See [Expenses](projects.md#expenses) and
[Closing a stage](projects.md#closing-a-stage).

A project's **Updates** (posts its team wrote, also in **News** with a **Project: …** link) show on its
page. The Project tick sees **Write an update** there, under **Manage** the **Status in the chats**
block that posts the project's [status message](projects.md#status-message) to the community's chats,
and, when every stage is done, **Finish the project**.

### I contributed

While a project collects money, a resident of a premise that counts for it sees:

- the **suggested amount** for their premise, when the project has one, next to what the premise has
  contributed: "Suggested for your apt 17: 625 ₴ · you contributed 500 ₴". It is a hint, never a debt;
- **I contributed**: the premise (only when they live in several), the amount, how they paid, the date
  and a note. The team confirms it after checking the money; until then it says **Waiting for
  confirmation** and can be **withdrawn**. The bot tells the resident when it is confirmed or not
  (with the reason);
- with the project's **open collection** on, which premises contributed, without amounts or names.

A resident sees their premise's total and their own contributions, never what flatmates or neighbours
gave. See [The collection](projects.md#the-collection).

Team members also see **Manage**. It opens only the parts the person's
[ticks](projects.md#the-team) allow: a lead changes everything, someone with only **Work** sets the
stages' statuses and closes stages with a note and photos, the **Money** and **Project** ticks see
**Contributions** (who gave how much) and keep **Expenses** with receipts, and **Money** records,
confirms, corrects and cancels contributions. Both download the CSV of contributions and expenses.

## Languages

The cabinet, the site and the panel speak the languages your community has on (Ukrainian and English
by default, others an admin adds; see [Languages](site.md#languages)); the **Language** switch is in
the header and disappears when only one language is on. Texts admins write (welcome text, posts, pages, data) can be filled per language; a missing
translation falls back to another language with a note. The bot writes to each person in the
**Language of bot messages** set on their card.
