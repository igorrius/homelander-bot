<div align="center">

<img src="web/public/favicon.svg" width="96" height="96" alt="Homelander logo">

# Homelander

**A Telegram bot and a website for a residential community.**

It knows who the residents are, keeps the house chats in order,<br>
and gives the house its own site and resident cabinet.

[![CI](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml/badge.svg?event=pull_request)](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/igorrius/homelander-bot?sort=semver)](https://github.com/igorrius/homelander-bot/releases)
[![Docs](https://img.shields.io/badge/docs-igorrius.github.io-228be6)](https://igorrius.github.io/homelander-bot/)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**English** · [Українська](README.uk.md)

[Documentation](https://igorrius.github.io/homelander-bot/) ·
[Getting started](https://igorrius.github.io/homelander-bot/getting-started) ·
[Admin guide](https://igorrius.github.io/homelander-bot/guide/) ·
[Presentation](https://igorrius.github.io/homelander-bot/presentation/) ·
[What's new](https://igorrius.github.io/homelander-bot/whats-new) ·
[Releases](https://github.com/igorrius/homelander-bot/releases)

</div>

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/admin-overview-dark.webp"><img src="docs/public/screenshots/en/admin-overview-light.webp" alt="The admin panel: overview with new applications and the registration link"></picture></p>

---

## Why

Every house chat runs into the same questions: who here is actually a resident, how do we keep the
chat civil, and where does the information live once it scrolls away. Homelander answers them for
one community — the people of one or several houses who share common chats — and runs on a
machine as small as a Raspberry Pi.

## Features

- 🪪 **Verified residents.** People apply with phone and their apartment, found by its number; an
  admin approves them and the bot links their Telegram account. The form opens right inside Telegram,
  with the phone already confirmed. Sign-in is a one-time code in Telegram, no passwords.
- 🔐 **Personal data by consent.** Each purpose has its own consent text and a privacy policy made
  for you. When a text changes, the bot sends people the new one with an "I agree" button, and the
  admin overview shows who still has to agree. Residents see and download what the community keeps
  about them, and can ask to have it erased. A resident who moves out is closed with their history
  kept, and can come back with the same account.
- 🏢 **Housing stock.** Every apartment, shop, parking place and storage room of every house, built
  from floor rules in minutes and corrected on a floor grid. Areas and rooms come from a spreadsheet
  with a preview before anything is saved; the site shows only counts and the total area.
- 📜 **Property.** Who owns each premise and in what share, powers of attorney and scanned
  documents, each record checked by an admin against its papers, with the full history. Residents
  send their own papers from the cabinet and the bot tells them the result; they never see other
  owners. Scans are backed up one by one, encrypted. One click exports the register on any date with
  its full history and every scan as a ZIP for an audit. Owners and their records come in from a
  spreadsheet or a register extract (a preview first; new records wait for a check against a scan).
  Custom fields hold what your community tracks, such as a registry number; a tax number or a field
  marked sensitive is stored encrypted and shown only on click, and every look is in the audit log.
- 💬 **Chats and labels.** The bot tracks the groups, forums and topics it is in. Hang labels on
  them and on people, and send to a label, not to a chat ID: a message to a label reaches its chats,
  its topics and its people (privately). One label picker across the panel. New chats start muted.
  Modules can let residents into a closed house group, give them member tags with their entrance or
  apartment, and clean up join notices ([From registration to the group](docs/guide/resident-group.md)).
- ⚖️ **Penalties and appeals.** `/warn`, `/mute 24h 3.1`, `/ban 7d`, `/purge 6` as a reply in the
  chat, citing the house rules by item number. The person gets a private notice and can appeal.
- 📰 **Feed and pages.** Post news to chats by label, and pin important announcements (shutoffs,
  meetings) in Telegram until they stop being relevant; keep the rules as numbered Markdown pages
  with stable anchors.
- 🗳 **Polls, simple and advanced.** Residents see one Polls section; you pick the kind. A simple
  poll asks one question: only the residents you choose vote, a flat can count as one vote (you pick
  which premise types vote), everyone votes privately with the bot or in the cabinet, and the chat
  gets a pinned announcement with the turnout and the results at the end. An advanced poll is a
  multi-page form (choices, yes/no, numbers, dates, phone, photos, the premise filled in from the
  housing stock) with questions shown on conditions; one answer per flat, per person or for the
  people with a label; residents answer in the cabinet and can save a draft.
- 📊 **Reports.** A poll, a project, the register of ownership or who is in Homelander as a PDF, a
  card for the chat and a CSV: turnout, money or coverage by entrance, results, bars per stage, the grid of flats. An open level for residents and a closed one for admins; never a name or a phone. Custom
  reports and presentations are made by an AI model through MCP from the same data.
- 🏗 **Projects.** Cameras, a new battery for the entrance lights, radiators in stages: each project
  says who it is for (the community, houses or entrances), has stages with statuses and ways to pay,
  and is run from the cabinet by its own team with per-project permissions. Residents follow it in
  the cabinet and on the site's `/projects` pages. Residents say "I contributed" and the team
  confirms it in the cabinet or with a tap in the bot; everyone sees the totals and a suggested
  amount (never a debt), only the team sees who gave how much. Expenses with receipts (residents see
  what was spent, the lines only when the team shows them), an estimate with plan and fact that an AI
  agent can fill from a contractor's quote or a bill, stage closing records with photos and
  acts, and CSV of contributions and expenses. A live status message in the chats (edited by the bot
  as the work and the numbers change, final and unpinned when done) and updates as Feed posts. The
  bot is a full channel: `/projects` and project cards, "I contributed" as a short dialog, and the
  team records contributions, adds expenses with receipt photos, closes stages with photos, posts the
  status and opens the collection right from Telegram.
- 🐾 **Pets that find their way home.** Residents add their pets and get a QR code to order a tag, or scan the tag the pet already
  wears. A neighbour who finds a dog scans the tag or sends a photo, and the [owner hears at once](docs/guide/pets.md) in the bot.
- 🔔 **A doorbell by QR code.** A visitor scans the sign at the entrance or the sticker on a flat's door and rings the flat
  through the bot; residents see who is there and answer with a button. With a module for your lock or barrier, residents and
  the guests they expect [open it by the same code](docs/guide/doorbell.md#actions). Four designs to print, and your AI can
  draw more for your house.
- 🚗 **Cars and "call the owner".** Residents register their cars in the cabinet; a car blocks the
  way out, and anyone types its plate (`/car` in the bot or the cabinet) to reach every owner at once.
  Owners answer **I'm coming** or send their phone, only to that caller; nobody answered, and the
  admins hear. Plates match however they are typed, in any country's format. A plate camera module can
  call owners too. With a QR code under the windshield, someone from outside can call as well, once the bot has their
  phone.
- 🛠 **Requests.** A leak, a broken lift, a dark stairwell: residents file a request with photos in the
  cabinet or with `/request` in the bot, and a dispatcher files the phone calls. Each category has its
  team, which takes new requests with one tap or gets them assigned. The resident hears about every
  step in the bot and can reply; receipts, estimates and notes stay in the team's closed part. Admins
  draw each category's process as steps and moves, with conditions and approvals, in a visual editor.
  [Deadlines](docs/guide/requests.md#deadlines) remind the team and escalate, and a
  [rule](docs/guide/requests.md#rules) can open a request when a module reports trouble, such as a stopped
  lift. Duplicates merge into one request, and requests fixed together go into a [project](docs/guide/projects.md)
  that keeps their people posted.
- ✍️ **Documents for signature.** Upload a PDF and choose who signs it, people or a label. Each
  signer signs it right on the page with a [key file](docs/guide/signatures.md#key-file), which never
  leaves their device, or with Diia.Signature or any qualified e-signature (КЕП) and uploads the file they get:
  Diia's XAdES (`.asice`, `.xml`), CAdES (`.p7s`, `.asics`) or a signed PDF (PAdES). The server
  checks every signature itself against Ukraine's trusted list with
  [uapki-go](https://github.com/igorrius/uapki-go): the same PDF, a qualified certificate, not revoked,
  the right person. Admins download the signed set and a copy with a stamp for each valid signature.
- 🏛 **General meetings.** Co-owners vote with the weight of the area they own: on a printed sheet, or in the
  cabinet with a qualified signature. The bot invites and reminds, the server checks signatures and counts the
  votes, and the [minutes and reports](docs/guide/meetings.md) come out as PDFs.
- 📁 **Documents.** The charter, budgets, reports and forms in one place, as files or links. Each is for everyone,
  for residents or for admins, and its [permanent link](docs/guide/documents.md#link) stays the same when the file is replaced.
- 🏠 **Site and resident cabinet.** A public home page and an installable cabinet (PWA) at `/my`. Your
  own site (from a zip or written by an AI agent) sits under Homelander's header or takes the whole
  window with a small sign-in widget; it loads in one response, switches pages without flashing,
  follows light and dark, and can put a signed-in resident's own entrance first.
- 🧑‍💼 **Roles and access.** Rights come from roles: the built-in Administrator holds everything, and
  menus show only what a person may use. A person joins staff by a personal invitation link with
  the roles already set. Phones are masked for staff without the right to see contacts, staff can keep
  a private note on a person's card, and every administrator is told in the bot when anyone gets access.
  A role can end on a date by itself.
- 🎫 **Guest passes.** A one-time bot link lets a visitor or a repair crew use the module functions you chose for
  a while; with the guest's phone typed in, scanning the QR code on the spot is enough. Admins decide who may issue
  passes.
- 🧭 **Admin overview.** Where the panel opens: what waits for an admin (applications, chats,
  ownership checks, appeals, proposals, paused modules), setup warnings and the community at a glance.
- 🤖 **AI agents through MCP.** Connect Claude or ChatGPT to design the site, fill in data, set up the
  housing stock from photos and tables, run labels, chats, languages and settings, and make custom
  reports (slides, posters) from the reports' data. The agent writes drafts and makes safe changes;
  risky ones (deleting, widening visibility) become proposals an admin applies, and phones stay
  masked.
  A site can declare its own settings (a holiday theme on by dates, a banner) that the admin switches
  in the panel without a new version.
- 🧩 **Modules built by AI.** Describe what the building needs, such as the weather forecast in the
  chat every morning, and the agent builds, tests and proposes a module; it runs in a sandbox with only the
  permissions an admin approved, and posts to the chats and people on the labels you choose. Devices
  send it data through its webhooks with a service account, it calls other systems' webhooks and
  devices on the building's own network that an admin lists, and residents' systems read its data
  with their API tokens. Modules can call one another, and the panel shows a map of their links and a trace of
  every event. See [Build a module with an AI agent](docs/guide/build-a-module.md) and the
  [module playbook](docs/guide/module-playbook.md) with recipes of modules communities have built.
- 🛟 **Encrypted backups.** Daily, to disk, S3 or a Telegram group, with a key that never leaves
  your computer.
- 📈 **Metrics.** A live dashboard in the panel, `/metrics` in the bot, a health summary for AI agents,
  and Prometheus `/metrics` on the internal network for your own monitoring.
- 🌐 **Your community's languages.** Ukrainian and English are built in; turn off the one you don't
  need, or add any other language as a pack your AI agent translates. Panel, cabinet, bot and the
  texts admins write follow the languages that are on.

## Screenshots

<table>
<tr><td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/cabinet-home-dark.webp"><img src="docs/public/screenshots/en/cabinet-home-light.webp" alt="Resident cabinet" width="240"></picture><br><sub>Resident cabinet</sub></td> <td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/cabinet-penalties-dark.webp"><img src="docs/public/screenshots/en/cabinet-penalties-light.webp" alt="My penalties and an appeal" width="240"></picture><br><sub>My penalties and an appeal</sub></td> <td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/register-dark.webp"><img src="docs/public/screenshots/en/register-light.webp" alt="Registration" width="240"></picture><br><sub>Registration</sub></td></tr>
</table>

<table>
<tr><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/admin-chats-dark.webp"><img src="docs/public/screenshots/en/admin-chats-light.webp" alt="Chats, topics and labels"></picture><br><sub>Chats, topics and labels</sub></td><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/admin-penalties-dark.webp"><img src="docs/public/screenshots/en/admin-penalties-light.webp" alt="Penalties"></picture><br><sub>Penalties</sub></td></tr>
<tr><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/home-dark.webp"><img src="docs/public/screenshots/en/home-light.webp" alt="The built-in home page"></picture><br><sub>The built-in home page</sub></td><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/en/rules-dark.webp"><img src="docs/public/screenshots/en/rules-light.webp" alt="House rules with numbered items"></picture><br><sub>House rules with numbered items</sub></td></tr>
</table>

Made with `make screenshots` from a made-up demo community: every name and phone is invented.

## Quick start

You need a bot from [@BotFather](https://t.me/BotFather) with privacy mode off
(`/setprivacy` → **Disable**) and a phone with Telegram.

**In one click on Railway** — no server, no terminal:

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/homelander?referralCode=6mpzOK&utm_medium=integration&utm_source=button&utm_campaign=homelander)

Paste the bot token and your phone, press **Deploy**. Railway gives the first 30 days free, then the
Hobby plan ($5 a month) covers it; prices are Railway's, see
[railway.com/pricing](https://railway.com/pricing). Step by step:
[Railway → One click](https://igorrius.github.io/homelander-bot/deploy-railway#one-click).

**On your own server** — a Linux machine with Docker and a public HTTPS address:

```bash
mkdir ~/homelander && cd ~/homelander
# download compose.yaml and env.example from the newest release
cp env.example .env && chmod 600 .env   # fill in the required values
docker compose up -d
```

Then share your phone with the bot to become the first admin, and follow
[First steps](https://igorrius.github.io/homelander-bot/guide/).

| Run it on | Guide |
|---|---|
| Your server or a Raspberry Pi (Docker Compose) | [deploy-docker](https://igorrius.github.io/homelander-bot/deploy-docker) |
| Railway, in one click | [deploy-railway](https://igorrius.github.io/homelander-bot/deploy-railway#one-click) |
| At home, without a domain | [no-domain](https://igorrius.github.io/homelander-bot/no-domain) |
| A single binary | [without Docker](https://igorrius.github.io/homelander-bot/deploy-docker#without-docker) |

Every release publishes a signed image for `amd64` and `arm64`
(`ghcr.io/igorrius/homelander-bot`), binaries and a ready `compose.yaml`.

## Documentation

The full documentation is at **[igorrius.github.io/homelander-bot](https://igorrius.github.io/homelander-bot/)**,
in English and Ukrainian. Its source is the [`docs/`](docs) folder:

- **Install and run:** [Docker](docs/deploy-docker.md), [Railway](docs/deploy-railway.md),
  [configuration](docs/configuration.md), [Telegram bot setup](docs/telegram-bot-setup.md)
- **Admin guide:** [first steps](docs/guide/index.md), [people and roles](docs/guide/people.md),
  [housing stock](docs/guide/stock.md), [property](docs/guide/property.md), [chats](docs/guide/chats.md),
  [from registration to the group](docs/guide/resident-group.md), [modules](docs/guide/modules.md),
  [build a module with AI](docs/guide/build-a-module.md), [module playbook](docs/guide/module-playbook.md),
  [penalties](docs/guide/penalties.md), [polls](docs/guide/polls.md),
  [advanced polls](docs/guide/questionnaires.md), [reports](docs/guide/reports.md),
  [projects](docs/guide/projects.md), [vehicles](docs/guide/vehicles.md), [pets](docs/guide/pets.md), [doorbell](docs/guide/doorbell.md), [requests](docs/guide/requests.md),
  [documents for signature](docs/guide/signatures.md), [general meetings](docs/guide/meetings.md), [documents](docs/guide/documents.md), [site](docs/guide/site.md),
  [cabinet](docs/guide/cabinet.md), [bot commands](docs/guide/bot-commands.md),
  [personal data](docs/guide/privacy.md)
- **For residents:** [the cabinet and the bot](docs/residents.md)
- **Operate:** [backups](docs/backups.md), [upgrading](docs/upgrading.md), [AI agents (MCP)](docs/mcp.md)

## Tech stack

| | |
|---|---|
| Backend | Go, one process, SQLite (one file) |
| Web | React, Mantine, TanStack Query, Vite — built into the binary |
| Bot | Telegram Bot API, long polling or webhook |
| Docs | VitePress, published to GitHub Pages |

## Development

```bash
cp .env.example .env   # a test bot token goes here; never commit it
make build             # the web app and the binary
make run               # http://localhost:8080
make test              # Go and web tests
make docs-dev          # the docs site with live reload
make screenshots       # retake the screenshots from a made-up demo community
```

Prerequisites: Go 1.27, Node.js 26. Details: [docs/development.md](docs/development.md).
Decisions are recorded as [ADRs](docs/adr/README.md). `main` is protected: open a pull request.

## License

Homelander is licensed under the [Apache License 2.0](LICENSE). If you redistribute it or a fork,
keep the [NOTICE](NOTICE) file: it names the project and links back to this repository.
Why this license: [ADR-0002](docs/adr/0002-apache-2-license.md).
