# What is Homelander

Homelander is a Telegram bot and a website for a residential community: the people of one or
several houses who share common chats. One installation serves one community.

![Admin panel: overview](/screenshots/en/admin-overview-light.webp){.shot .light-only}
![Admin panel: overview](/screenshots/en/admin-overview-dark.webp){.shot .dark-only}

It answers three questions every house chat runs into sooner or later:

- **Who is actually a resident?** People apply with their phone number, house and apartment. An
  admin approves them, and the bot links the application to their Telegram account. From then on
  the system knows who is who, and residents sign in with a one-time code that the bot sends.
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
| **Residents** | Apply once, then use the bot and the [resident cabinet](guide/cabinet.md) at `/my`. |
| **Guests** | See the public home page and public pages. |
| **AI agents** | Optional. An admin can connect Claude or ChatGPT through [MCP](mcp.md) to design the site and fill in data. The agent writes drafts only; an admin publishes. |

![The resident cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The resident cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

## How it is built

- **One process, one file.** A Go service with the web app built in, and all data in one SQLite
  file. No separate database server, queue or cache.
- **Runs anywhere.** A Docker image for `amd64` and `arm64` (a Raspberry Pi 4/5 is enough), a
  single binary, or Railway. See [Getting started](getting-started.md).
- **Two languages.** Ukrainian and English everywhere: the panel, the cabinet, the bot and the texts
  admins write.
- **Modules.** Features beyond the core (the feed, pages, penalties) are built-in modules that an
  admin turns on in **Settings → Modules**. Each has its own service account, so the audit log shows
  what a module did.
- **Safe by default.** Logins by one-time codes, no passwords. New chats start muted. Every change
  is in the audit log. Backups are encrypted with a key that never leaves your computer.

## Status

Homelander is in active development and runs in production for its first community. Releases follow
[semantic versioning](upgrading.md#versions); while the version starts with `0.`, a new minor may
need an action from you, which its upgrade notes describe.
