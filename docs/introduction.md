# What is Homelander

Homelander is a Telegram bot and a website for a residential community: the people of one or
several houses who share common chats. One installation serves one community.

![Admin panel: overview](/screenshots/en/admin-overview-light.webp){.shot .light-only}
![Admin panel: overview](/screenshots/en/admin-overview-dark.webp){.shot .dark-only}

It answers three questions every house chat runs into sooner or later:

- **Who is actually a resident?** People apply with their phone number, house and apartment. An
  admin approves them, and the bot links the application to their Telegram account (the form can
  open right inside Telegram, with the phone already confirmed). From then on the system knows who is
  who, and residents sign in with a one-time code that the bot sends. A module can then let them into
  a closed house group and give them a member tag with their entrance or apartment
  ([From registration to the group](guide/resident-group.md)).
- **How do we keep the chats in order?** The bot keeps a list of the groups, forums and topics it
  is in. Admins moderate with short reply commands (`/warn`, `/mute 24h 3.1`, `/ban 7d`), citing the
  house rules by item number. Every penalty is recorded, the person gets a private notice, and can
  appeal.
- **Where does the information live?** The house gets a home page, Markdown pages such as the
  rules, an information feed that posts to the chats, and a cabinet where residents see what
  concerns them.

## Who uses it

| Role | What they do |
|---|---|
| **Admins** | A few trusted people. They run the [admin panel](guide/index.md): approve residents, manage houses and chats, moderate, write the feed and pages, set up backups. |
| **Staff** | Board members, a dispatcher, a caretaker, a news editor: people with [roles](guide/people.md#roles) that give them only the parts of the panel and the bot they need, such as requests, projects or the feed. |
| **Residents** | Apply once, then use the bot and the [resident cabinet](guide/cabinet.md) at `/my`. |
| **Visitors of the site** | See the public home page and public pages. |
| **Guests with a pass** | Someone from outside with a [guest pass](guide/people.md#guest-passes): for a while they use the functions it opens, in the bot only. A visitor without one can ring a flat or call a car's or a pet's owner by a [QR code](guide/doorbell.md). |
| **AI agents** | Optional. An admin can connect Claude or ChatGPT through [MCP](mcp.md) to design the site, fill in data, set up the housing stock, run labels, chats, languages and settings, and [build modules](guide/build-a-module.md). Safe changes apply at once; risky ones (deleting, widening visibility) become proposals an admin applies, and news, pages and modules are drafts an admin publishes or installs. |

![The resident cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The resident cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

## How it is built

- **One process, one file.** A Go service with the web app built in, and all data in one SQLite
  file. No separate database server, queue or cache.
- **Runs anywhere.** A Docker image for `amd64` and `arm64` (a Raspberry Pi 4/5 is enough), a
  single binary, or Railway. See [Getting started](getting-started.md).
- **Your community's languages.** Ukrainian and English are built in. An admin turns off the one the
  community doesn't need, or adds another language as a pack an AI agent translates; the panel, the
  cabinet, the bot and the texts admins write follow the languages that are on. See
  [Languages](guide/site.md#languages).
- **Labels, not chat IDs.** Everything the system sends goes to a [label](guide/chats.md): the chats,
  forum topics and people carrying it get the message, people privately.
- **Modules.** Features beyond the core (the feed, pages, penalties, polls, projects, property, vehicles, pets,
  the doorbell, requests, documents, documents for signature, general meetings) are built-in
  modules that an admin turns on in **Modules and integrations → Modules**. An AI agent can also
  [build a module](guide/build-a-module.md): JavaScript that runs in a sandbox with only the
  permissions an admin approved. What a module does is in the audit log as `module:<code>`.
  Modules can call one another; a [map of links](guide/modules.md#map) and an
  [event trace](guide/modules.md#trace) show how they work together. The
  [module playbook](guide/module-playbook.md) collects recipes of modules communities have built.
- **Open to other systems.** Devices send data to a module's webhooks with a service account
  (**Modules and integrations → Service accounts**), residents read open data with their own API tokens, and modules
  call other systems' webhooks. Prometheus metrics are on the internal network.
- **Safe by default.** Logins by one-time codes, no passwords. New chats start muted. Every change
  is in the audit log. Backups are encrypted with a key that never leaves your computer.

## Status

Homelander is in active development and runs in production for real communities. Releases follow
[semantic versioning](upgrading.md#versions): every 1.x release installs without anything from you,
and only a new major (2.0) may need an action, which its upgrade notes describe.
