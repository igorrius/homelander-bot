# First steps

This guide is for the admins of a community: the few people who run the admin panel. It assumes
Homelander is already running ([Getting started](../getting-started.md)).

## Become the first admin

1. In Telegram, open your bot, press **Start** and then **📱 Share my phone number**, from the phone
   set in `BOOTSTRAP_ADMIN_PHONE`. The bot answers that you are the system's first administrator,
   with a link to the panel.
2. Open `https://<your address>/login`, type the phone and press **Send code**. A six-digit code
   arrives in the bot; it is valid for 5 minutes.
3. In the panel, open your user card (**Users** → you) and fill in your first and last name.
4. Open the **Audit log**. The IP of your login should be your real address. If it is an internal
   one (`10.x`, `172.x`, `100.64.x`), set `TRUST_PROXY=true`: otherwise every visitor shares one
   rate limit.

The first admin is protected: they cannot be disabled, lose admin rights or be unlinked from
Telegram. Nobody can remove the last active admin either.

## Find your way around the panel

The panel lives at `/admin`. The side menu first holds the day-to-day work, grouped by task, then
the system's own groups, which are folded until you open them:

![Admin panel: overview](/screenshots/en/admin-overview-light.webp){.shot .light-only}
![Admin panel: overview](/screenshots/en/admin-overview-dark.webp){.shot .dark-only}

| Group | Items |
|---|---|
| **Overview** | What waits for you, the community at a glance, open polls, the registration link. |
| **Residents** | **Applications**, **Users**, **Guest passes**, **Roles**, **Property** |
| **Housing** | **Houses**, **Housing stock** |
| **Communication** | **Chats**, **Feed**, **Polls**, **Pages** |
| **Community affairs** | **Requests**, **Projects**, **Penalties**, **Vehicles**, **Pets**, **Doorbell**, **Signatures**, **General meetings**, **Documents** |
| **Community** (folded) | **Site**, **Languages**, **Residency statuses**, **Notifications** |
| **Modules and integrations** (folded) | **Modules**, **Agents' proposals**, **Service accounts**, **Data** |
| **Security and maintenance** (folded) | **Personal data**, **Backups**, **Audit log**, **Metrics** |

A module's item shows only while the module is on, always in its own place in its group. Click a
group's heading to fold or unfold it; the panel remembers your choice in this browser, and the group
of the page you are on is always open. People see only the groups their roles allow.

A number next to a menu item says how many things wait for you there: applications, new chats,
property records to check, changes AI agents proposed (**Agents' proposals**), drafts of the site and
of simple pages AI agents left for you (not the admins' own), paused modules, open penalty appeals, project contributions to confirm, requests waiting for you (new ones for a
dispatcher, your own open ones for a worker) and signers' certificates to confirm. A folded group
still shows the items that have a number. The numbers refresh when you open another page and by themselves every half minute. On a phone, where the menu
is folded away, a red dot on the menu button says something inside waits.

![Admin panel: the side menu on a phone](/screenshots/en/admin-menu-phone-light.webp){.shot .phone .light-only}
![Admin panel: the side menu on a phone](/screenshots/en/admin-menu-phone-dark.webp){.shot .phone .dark-only}

### Find a section {#find-a-section}

The field at the top of the menu (or **Ctrl K**, **⌘ K** on a Mac, or **/**) finds any section by
name, in the interface's language or in English, including places inside sections such as
**Labels**, **Auto-approve by phone** or the site's **Phone menu** tab. Pick one to open it.

The user menu (top right) switches the theme and the language, opens the site and logs you out.
Its last line, "Powered by Homelander", links to the project on GitHub. When a newer release exists,
the version under the title (on phones, at the bottom of the side menu) shows "v0.x.y available".

## Set up the community

**Overview** keeps a checklist until these are done. Registration opens only once there is at
least one house and one residency status.

1. **Site → Built-in page.** The community name and welcome text, in each language the community uses; the
   languages and the default one are under **Languages**. See [Site, pages and data](site.md).
2. **Houses → Add house.** One per building or section: name, address, floors, and whether it is a
   residential house or a separate non-residential building (parking, boiler house). Latitude and
   longitude place it on the map of the home page. An archived house is hidden from registration.
3. **Housing stock.** For each house add the floor rules (which floors, how many premises, which
   numbers) and apply them; fix the exceptions on the floor grid. People register in these premises.
   See [Housing stock](stock.md).
4. **Residency statuses.** Owner, tenant and registered (lives or is registered at the flat but
   does not own it) exist; add others if you need them (the code cannot change later). [Polls](polls.md)
   choose who votes by these statuses.
5. **Chats.** Add the bot to the community group or forum and to a private admins' group, as an
   admin of the system. See [Chats and labels](chats.md) and
   [Telegram bot setup](../telegram-bot-setup.md).
6. **Notifications.** Pick the label whose chats hear about each new application.
7. **Backups.** Create the encryption key and keep the private key safe. See
   [Backups](../backups.md).
8. **Invite residents.** **Overview → Invite residents** has the registration link
   (`/register`) and a QR code. Pin it in the community chat, or press **Send to chats** to have the
   bot post the invitation there (see [People and registration](people.md#invite-a-chat)).

## Then, day to day

- Review **Applications** as they come in ([People and registration](people.md)).
- Turn on the [modules](modules.md) you want: the feed, pages (house rules) and penalties.
- Enter owners and their documents, and check new records under **Residents → Property**
  ([Property](property.md)).
- Look at the **Audit log** now and then: every action of admins, the bot, modules and AI agents is
  there.

## Overview {#overview}

**Overview** is where the panel opens. From top to bottom:

- **Warnings** while something needs setting up: the setup checklist, a site address that
  residents' phones cannot open, backups that are off, failing or not reaching every storage, and a
  personal data controller that is not named yet. When a consent text changed and people must agree
  again, how many still have to and how many the bot can reach, with **Remind again** (see
  [When a text changes](privacy.md#when-a-text-changes)).
- **Needs attention**: every queue that waits for an admin, one row each with its count and a link:
  new applications, new chats, ownership and powers of attorney to check, penalty appeals, project
  contributions to confirm, AI agent proposals, site and simple page drafts written by AI agents
  (an agent can't publish them) and modules paused after errors. Only rows with
  something waiting appear (and none of a module that is off); when nothing waits, it says so.
- **Invite residents**: the registration link and its QR code, beside the queue.
- **Community now**: **Active accounts**, people **Waiting for the bot** (approved but not linked
  to Telegram yet), **Houses**, **Apartments with residents** (from the housing stock) and
  **Confirmed ownership** (while Property is on), each linking to its list or report.
- **Community life** over the last 30 days. Point at a day on a chart (or touch it) to see its number.
  - **Registration**: how many apartments have residents by day, how many were added this week, and the
    entrances where the fewest are registered: where to put up the QR code next.
  - **Chats**: messages by day in the chats the bot was accepted in, the topics people talk in this week,
    how many people wrote, and how many of those who write are not registered. **Who** lists them. The bot
    counts messages from the day you install this version and keeps only the numbers, never texts. Who
    wrote comes from the [Penalties](penalties.md) module, so both people counts need it on.
  - **Vehicles**: registered cars and owners, and how the calls to owners ended.
  - **Requests**: open ones, how many nobody took yet, new ones per week and how long closing usually takes.

  A card is there only while its module is on, it has something to show, and your role opens its page.
  An AI agent reads the same numbers with `community_life` ([MCP](../mcp.md)).
- **From the modules**: cards that [installed modules](modules.md#module-pages) draw, when there are any.
- **Open polls** and **Open advanced polls** with their turnout and end date, while the Polls module
  is on and something is open.
- **Latest applications**.

The page has no settings: what does not apply to the community is simply not shown.

## The audit log {#audit-log}

**Security and maintenance → Audit log** records every change: who (**By**), what (**Action**) to what (**Object**),
when and from which IP. Entries are never changed or deleted.

- Every action is shown in plain words in the site's language (for example "Consent to personal
  data processing given"). A language added as a pack translates them like any other text; an
  action without a text (say, from a newer version) is shown by its code, such as
  `privacy.consent.given`.

- The actor is a person, the bot, a **Module "…"** (things a module does by itself, such as a
  penalty that ends) or an AI agent, marked **via MCP** with the client's name. An action done with a
  one-time link from the bot is marked **with a link from the bot**.
- The **Object** is named and links to its page: a person (with their number, as names repeat), a house, a role, a
  questionnaire, a project, a premise, a service account and so on. An object deleted since keeps the name it had,
  marked **(deleted)**, without a link; people are never kept that way, only named while they exist.
- To see one person's actions, open their user card: **History** shows the latest and links to the
  full list. **Show all entries** removes the filter.
