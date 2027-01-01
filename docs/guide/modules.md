# Modules

Features beyond the core are built-in **modules**. **Modules and integrations → Modules** lists them, each with an
on/off switch, whether it is on by default, who changed it last, and an **Open** button to the
module's own admin page.

The defaults apply to a new community. A community that already ran an older version keeps every
module as it was when it updated.

| Module | Default | What it does |
|---|---|---|
| **Feed** | on | News posts for the cabinet and the chats. |
| **Pages** | on | Markdown pages at `/p/<slug>`, such as the house rules. |
| **Penalties** | on | Moderation in the chats, with appeals. See [Penalties](penalties.md). |
| **Polls** | off | Two kinds of poll in one section. **Simple**: one question, residents vote privately with the bot or in the cabinet, the chat gets a pinned announcement and the results ([Polls](polls.md)). **Advanced**: pages of questions of many kinds with conditions, answered per premise, per resident or by people with labels ([Advanced polls](questionnaires.md)). Residents see both as polls. |
| **Projects** | off | Common work in one place: who it is for, stages, statuses, ways to pay, and a team with per-project permissions that runs it from the cabinet. Residents see published projects in the cabinet and on the site, and say "I contributed" to an open collection. See [Projects](projects.md). |
| **Join requests** | off | The **Form for newcomers** for groups where the bot is the guard in Telegram (Guard Mode): strangers asking to join get the registration form. Groups are chosen in [Chats](chats.md#form-for-newcomers). |
| **Vehicles** | off | Residents' cars by plate, so admins can find a car's owner, and **Call the owner** from the bot and the cabinet. See [Vehicles](vehicles.md). |
| **Pets** | off | Residents' pets with a QR code for a tag, or the tag they already wear. Whoever finds an animal calls its owner by the code or sends a photo to those who have such a pet. See [Pets](pets.md). |
| **Doorbell** | off | QR codes at entrances, gates and flats' doors: a visitor rings a flat through the bot, and residents and expected guests open a door or a barrier with a module's action. See [Doorbell](doorbell.md). |
| **Guest passes** | off | Someone from outside (a visitor, a courier, a repair crew) uses a module's function in the bot for a while, by a one-time link or their phone number. Needs a module you built that has such a function. See [Guest passes](people.md#guest-passes). |
| **Property** | off | Owners of every premise with their shares, powers of attorney and scanned documents, each record checked by an admin against its papers. Admins only. See [Property](property.md). |
| **Requests** | off | The community's service desk: residents and a dispatcher file requests (a leak, a stopped lift), each category's team takes them through its process, the resident hears about every step. See [Requests](requests.md). |
| **Signatures (КЕП)** | off | Documents for signature: an admin uploads a PDF and picks the signers, each signs it in Diia or with any КЕП and uploads the signature, or signs right on the page with a key file, and the server checks it against the national trusted list. See [Documents for signature](signatures.md). |
| **General meetings** | off | Votes of co-owners by area: the agenda, voting on paper and in the cabinet with a signature, the count, the minutes and reports. Needs Property. See [General meetings](meetings.md). |
| **Documents** | off | The community's papers (charter, budgets, reports, forms) as files or links, each for everyone, for residents or for admins, with a permanent link. See [Documents](documents.md). |

While a module is off, residents don't see its section in the cabinet, its menu item is hidden in
the panel, and its data doesn't reach the site. Everything it saved stays and comes back when you
turn it on.

Each module acts through its own service account, so the audit log shows what it did as
**Module "Feed"**, **Module "Penalties"** and so on: penalties that end by themselves, refreshed
data tables.

## Modules built by AI agents {#installed}

An AI agent connected over [MCP](../mcp.md#modules) can build a module with you; you install it by
applying its proposal. Installed modules appear under **Modules and integrations → Modules → Modules built by AI
agents**, each with its state: **On** or **Off**, **Paused** after ten failures in a row, and
**Shadow mode**. **Open** leads to the module's page:

- **Turned on**: off, the module gets no events and its data is not shown on the site or to
  residents (it is kept, with its settings). A paused module shows why, with **Resume**.
- **Shadow mode**: the module's messages go to admins privately instead of the groups, headed with
  where they would have gone. Every new module starts in it; switch it off once its messages look
  right. Admins have different duties, so while the mode is on you can pick labels under **Who gets
  the messages in shadow mode**: the messages then go only to the chats and people carrying them (say,
  the admin who builds the module, or a test group) instead of every admin. An update keeps the mode
  and these labels. A module may delete its own messages (for example to replace a
  schedule that changed); Telegram lets the bot do it for 48 hours, and in a channel only when the bot
  may post there.
- **Run now**: for a module with a schedule, runs it at once as if its time had come, so you can
  check it (in shadow mode, its messages come to you) without waiting for the time.
- **Settings**: a form drawn from the module's own description: texts in each language, numbers,
  switches, choices, times, schedules, message templates, a chat or forum topic to post to, one or more labels (the module then posts to every chat, topic and person carrying them),
  a house or an entrance, a data item. Secrets are never shown back: leave the field empty to keep
  the saved one.
- **Resident actions**: for a module that offers residents actions (say, "Open the barrier"; residents find them
  in the bot under [`/services`](bot-commands.md), in the cabinet and, where an admin put it, after scanning
  [a QR code at a door](doorbell.md#actions)), who may
  use each one (the roles holding the permission it names: see [Permissions for roles](#permissions)), a switch per action and **Actions are on** for all of
  them at once: an action switched off disappears from the bot and the cabinet and every call is refused,
  while the rest of the module keeps working. **Last calls** lists who used which action, where and what
  came of it, refusals included; every call is also in the audit log. Beyond each action's own pause
  between calls, one person may make at most 20 calls a minute and an action takes at most 60 calls a
  minute from everybody. When an action fails five times in a row, the admins get a private message once.
- **Log**: the module's own lines and one line per run, newest first. Phones, e-mails, tokens and
  secrets are masked.
- **Metrics**: runs, their time, memory and the module's own counters over the last minutes, kept
  in memory since the last restart; there is no history.
- **Data**: the data items the module writes, with links to them, and below them its **own storage
  (kv)**: what the module keeps for itself outside the data space (its state, caches, what it already
  sent). Read only: each key with its size against the 64 KiB limit of a value (yellow from half,
  red from 80%), when it was written and until when it is kept; click a key to see its value. The
  site never shows it.
- **Versions**: every version that was installed. **Code** shows it; **Roll back** installs an
  earlier one again (settings it knows stay).
- **Remove the module**: it stops at once, and its settings, log and versions are deleted. To stop it
  for a while, turn it off instead.

### Event trace {#trace}

**Event trace**, next to the heading **Modules built by AI agents**, shows how events went through the
modules, newest first. Each row is one chain: what started it (a signal from outside, a schedule, a change in the
data), when, how many modules ran and how it ended: **OK**, **Retried**, **Retrying** or **Error**. Open a row
to see each module as a step under the one that passed it the event: what it got, what it changed or sent, how long
it took and the error, if there was one. A module that another one called is a step under its caller. Choose one
module, or turn on **Only with errors**. The **Event trace** tab on a module's own page shows the chains it took part in.

The trace keeps the last 7 days and up to 10 000 steps of each module. It never holds the contents of events or
messages, and secrets in errors are masked. The agent reads the same trace with `module_trace`.

### Map of links {#map}

**Map of links**, next to **Event trace**, shows which module depends on which: who sends events to whom, who calls
whom and whose data a module reads, with outside systems and the [rules that open requests](requests.md). A built-in
module or another part of the system, such as **Requests** or **Users**, appears once a module listens to its events,
uses its functions or reads its data. Nobody draws it: it is made from what the modules declare, so it is always up to
date. On a phone it is a list.

Choose a module to see what it depends on, who depends on it and what stops working if you turn it off. Broken links
are orange and listed at the top: a module waits for an event nobody sends, reads data nobody writes, or needs a module
that is off or paused. The agent reads the same map with `module_map`.

### Permissions for roles {#permissions}

A module may declare permissions of its own, such as "reset the boiler". The proposal to install or update it lists
them under **Permissions for roles**, so you see what you can hand out before you apply it. Afterwards:

- They appear in the role editor in **Residents → Roles**, in a section under the module's name; a risky one is
  marked **Sensitive** there. Putting a risky one into a role alerts every Administrator. An Administrator holds them all.
- Every resident action requires such a permission: only people whose roles hold it see the action and can call it,
  and the core checks it again on every call. To give an action to every resident, add its permission to the
  [Residents](people.md#roles) role; to give it to some people, add it to another role and give them that role.
  Labels never give access to an action. The same permissions tell the module who pressed a
  button of its messages.
- An update or a roll back that drops a permission takes it from every role, with an audit entry for each role.
- Removing the module takes its permissions from the roles at once when it left no data; otherwise they stay
  hidden until you delete or keep the data (or its 30 days pass). Installing it again within that time brings
  them back.
- Whenever the actions a module offers change, everyone's bot menu is refreshed, so `/services` appears or goes.

See also [Roles and permissions](people.md#roles).

### Module pages and forms {#module-pages}

A module may also have **pages** of its own, such as "Board decisions" or "Meter readings", and **forms** they open.
Each page is guarded by one of the module's permissions, so it appears only to people whose roles hold it:

- **In the panel**, in the menu group the module chose (Residents, Housing, Communication or Community affairs), after
  the built-in items. It opens at `/admin/m/<module>/<page>`.
- **In the cabinet**, as a section of its menu at `/my/m/<module>/<page>`. Such a page can also be put into the phone
  bottom bar in **Site → Phone menu**, and may show a card on the cabinet home.
- **In the bot**, as a command of its own in the bot's menu (such as `/board`), only for the people who may open it;
  the page is also listed in `/services`, above the actions. The page is a message with buttons, and a form opens
  inside Telegram.
- **On the Overview**, as a card under **From the modules**, for staff whose roles hold the page's permission: a short
  form of the page, such as whether the power is on now, with a link to the whole page.
- **On a record's card in the panel** (a premise, an owner card, a person), as a section of that card, for staff
  whose roles hold the page's permission. On the person card it is an item of the card's menu under Modules. The
  module learns only which record the card is for, and reads the rest as far as its permissions allow (the premise's
  number and area, ownership records without names). This is how one community adds what it needs to a card, such
  as a check against the state register on the premise card.

A page's menu item in the panel may carry a **number**, like the counts next to the panel's own items ("Board
decisions 2"): the module decides what it counts and sets it. Staff can tell a module's item from the panel's own by a
small grey puzzle mark beside it; hovering over the mark names the module and its version, and clicking it opens the
module's card (for those who may manage modules). The same line, **Module "…" · version …**, sits under every module
page, card section, Overview card and cabinet card, for staff only: residents never see it.

The module lays a page out from a fixed set of parts that nest: sections that fold, cards, columns, a side panel,
tabs, and inside them text, figures, label–value fields, tables (search, ticking rows, a row that opens its own page,
cards on a phone), lists, timelines, charts, documents such as protocols (copy and print), pictures and galleries.
A page has a title with a badge, crumbs back to where it came from, and buttons beside the title. Icons come from the
whole [Tabler Icons](https://tabler.io/icons) outline set. Homelander draws all of it in its own look, in the light and
the dark theme and on a phone. A module never brings HTML, styles or scripts of its own.

A page may be a **sub-page** of another (a question of the board's journal): the menu shows only the main page, and
the sub-page's crumbs lead back to it.

**Pictures** on a page are pictures of the community's data space that the module may read (for example an image
column of its own table), and only while the module they belong to is on. A module can't show pictures from other
sites: they would learn who opens the page.

**In the bot** a page is one message: sections become bold headers, tables and lists numbered lines with a key for
each, pictures keys that open them. When the page holds more than a message can (ticking rows, pictures, a long
document), the message has a **🔎 Open in full** key that opens the whole page inside Telegram.

Every opening, button and form is checked against the permission again on the server, and every button press and
form sent is in the audit log.

A form or a setting may ask for a **person**: the list offers only the people whose roles hold the permission the
module names (never Administrators by the mere fact of being one, never all residents), so "the chair" or "a board
member" is set by giving roles, not by typing names.

### Handing a message to a module {#messages}

Work often starts in another chat: someone posts an invoice, a neighbour describes a problem. A module can take such a
message as it is, so nobody retypes it. There are two ways, both only for people whose roles hold the module's
permission:

- **Forward it to the bot** in private: one message, several at once, or just send a photo or a PDF. The bot asks
  **What should I do with this?** and lists what this person's modules can do with it, such as "Question to the
  board". Nothing is kept until they choose.
- **Reply to it with the module's command** in a group, such as `/vote`. The command works only in the chats an admin
  chose in the module's settings, and until they choose one, nowhere. Whoever gave the command gets the answer in
  private; the module may post in that chat itself, for example a message with voting buttons.

The module gets the text and the files of that message only. It never learns the name of who wrote it; if they hold a
role with the module's permission too, it learns which person it was. All other messages in groups stay anonymous
to modules, as before. Photos and PDFs up to 10 MB are taken; the bot names any file it left out.

An admin sees every such call on the module's page under **Resident actions** and can switch each off there.

Worth knowing about Telegram:

- The chat must not be [muted](chats.md#active-or-muted) if the module is to post there.
- A reply to an album gives the bot only one of its files. Forward the album to hand over all of it.
- If the bot is not an admin of the group, turn privacy mode off for it in BotFather, then remove it from the group and
  add it again. Otherwise it may see only `/vote@name_of_the_bot`.
- An admin who writes on behalf of the group cannot use the command: the bot does not see who it is.

### A removed module's data {#removed}

A removed module's own data (`<code>.*`) is not deleted at once. It is hidden from the site, residents
and other modules for **30 days**, and the modules page shows it under the removed module's name with
the date it goes:

- **Keep the data**: the items become ordinary data items. They are shown as their visibility says,
  and you can change or delete them. A module with the same code cannot be installed while they exist.
- **Delete the data now**: gone at once.
- Installing a module with the same code again within the 30 days gives it its data back.

An agent can ask to remove a module too (`module_remove`): that is a proposal you apply.

The proposal of an update shows what it may do that the installed version may not (or that it
asks for nothing new), and the code changes line by line.

How to build one step by step, and how a module works inside: [Build a module with an AI agent](build-a-module.md).

### Service accounts and webhooks {#service-accounts}

A module can take data from systems in the building (a meter, an inverter, a sensor) through its
**webhooks**. Such a system gets a **service account**: **Modules and integrations → Service accounts**, or **Add a
service account** under a webhook on the module's **Webhooks** tab, which ticks that webhook for you.

- **Add a service account**: a name ("Meter in the switch room"), a note, the webhooks it may call
  (only those of installed modules) and, if you like, a date it stops working.
- The **token** is shown once, with an example call. Copy it into the system's settings; if it is
  lost, revoke the account and create another. Homelander keeps only a fingerprint of it.
- The system posts JSON to `https://<your address>/api/v1/hooks/<module>/<webhook>` with
  `Authorization: Bearer <token>`. A body that does not match what the module described is refused
  (`422`) before the module sees it; a good one is answered `202` and the module gets it at once.
  At most 64 KiB a call and 60 calls a minute per account.
- **Copy instructions** (next to the token, and on each account's row) copies, in Markdown, what
  whoever connects the system needs: each webhook's address, fields, the module's description and an
  example call, the token (or a place for it) and the answers. Hand it to them, or to their AI model.
- With its token the system also reads `GET /api/v1/hooks/openapi.json`: an OpenAPI 3.1 description
  of exactly the webhooks it may call, always as the installed modules describe them now
  (`?lang=en` picks the language of the modules' texts).
- A service account can also **read data** you choose (whatever its visibility) at
  `GET /api/v1/ext/data/<key>` and **follow module events** that modules open to residents at
  `GET /api/v1/ext/events`, the same API residents use with their
  [API tokens](../residents.md#api-tokens); at most 60 reads a minute.
- **New token** (after a confirmation) issues a new token, shown once like the first; the old one
  stops working at once, so put the new one into the system right away. The name and what it may do
  stay. Use it when a token may have leaked or was lost.
- **Edit** changes the name, what it may do and the date; **Revoke** stops the token for good. The
  list shows when each token was last used. Creating, changing and revoking are in the audit log.
- A module can also tell another system that something happened: an **outgoing webhook**
  (`http.send`) to a site its manifest lists. The request leaves only when the module's run succeeds,
  is retried for about two and a half hours when the other side fails, and can be signed with a
  secret from the module's settings. Each attempt is in the module's log; in shadow mode nothing is
  sent. A module reaches only the sites its manifest lists.
- **Devices in the building's own network**, such as Home Assistant or a controller, are closed to
  modules until an admin lists their addresses under **Modules → Local network** (`192.168.1.20:8123`,
  `homeassistant.local`). A module then calls one, over http or https, only when its manifest lists it
  too. The server itself and link-local addresses (169.254.x.x, where clouds keep their metadata) stay
  closed whatever the list says.
- A server without a public address ([behind NAT](../no-domain.md)) takes webhooks only from its own
  network or through a tunnel, which usually suits devices in the building.

## Feed

**Communication → Feed** is the information feed: short news for residents.

![The feed in the admin panel](/screenshots/en/admin-feed-light.webp){.shot .light-only}
![The feed in the admin panel](/screenshots/en/admin-feed-dark.webp){.shot .dark-only}

- A post is plain text, up to 4000 characters, with an optional image (then up to 1000
  characters, Telegram's caption limit).
- **Also post to**: labels whose chats, topics and people get one copy each (people privately in
  the bot). Leave it empty to publish in the cabinet only.
- A post is a **Draft** until you publish it. After publishing, its labels cannot change; later
  edits change the cabinet and the site only, not the copies already in Telegram.
- **Delivery to Telegram** on the post shows how many copies are sent, queued or failed.
- The **Settings** tab chooses the labels new posts start with.

### Important posts

For what residents must not miss (a water or power shutoff, a general meeting, an emergency),
switch on **Important ⚠️** before publishing:

- Every Telegram copy starts with ⚠️ and is **pinned**, silently, in each chat, topic and private
  chat it goes to. In groups and forums the bot needs the **Pin messages** right (see
  [Telegram bot setup](../telegram-bot-setup.md#3-rights-per-chat)); without it the copy is still
  sent, and **Delivery to Telegram** says why it was not pinned.
- **Relevant until** (optional, date and time as the interface writes them, or from the calendar button):
  at that time the post unpins itself everywhere. Without a date it stays pinned until you press
  **Unpin everywhere** on the post. Deleting a pinned post unpins it too.
- In the cabinet the post is highlighted and stands first under **Latest news** while it is pinned.
- **Important** can't change after publishing; **Relevant until** can, while the post is pinned.
- **Pinned in Telegram** on the post lists where each copy is pinned and when it was unpinned. The
  posts list shows **Pinned until …**, **Pinned** or **Unpinned**. Unpinning by date is done by
  **Module "News feed"** in the audit log.

Residents and admins read posts in the cabinet under **News**; other signed-in accounts (an admin
added them with "resident" off) do not. The module keeps the data table `feed.posts`
(the latest 20 posts, plus any post still pinned), visible to residents by default, so the site
can show them.

## Pages

**Communication → Pages** holds simple text pages in Homelander's own design, at `/p/<slug>`: the
house chat rules, contacts, how-tos.

![A rules page with numbered items](/screenshots/en/rules-light.webp){.shot .light-only}
![A rules page with numbered items](/screenshots/en/rules-dark.webp){.shot .dark-only}

- **New page**: a title, an address (it cannot change after the first publication) and **Who can
  read**: everyone, or residents only. Guests get "Sign in to read this page".
- The text is Markdown, with a **Preview**, an **Items** outline and **Markdown tips**. Numbered
  items get stable anchors such as `#3.2`, which links and penalty commands cite.
- Changes are written as **Drafts** and published as numbered **editions** with a "What changed"
  note. Published editions are read-only: **Copy to a new draft** or **Publish again** an older
  one. If someone else changed the draft meanwhile, the editor warns about the conflict.
- **Unpublish** takes a page out of lists and the bot; links to cited editions still open, marked
  as withdrawn. **Delete page** is permanent.
- **Send to chat** sends the page's link to the chats of chosen labels, optionally pinned, and
  remembers earlier sends.

### Chat rules

**Pages → Rules settings** chooses the **Default rules** page and, optionally, **Own rules for
chats and topics**. That decides:

- what `/rules` answers in a chat or in the bot;
- which item numbers penalty commands can cite in each chat.

The module keeps the public table `pages.list` (published public pages and their links). An AI
agent can write drafts of pages too ([AI agents](../mcp.md)); an admin publishes them.
