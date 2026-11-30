# Modules

Features beyond the core are built-in **modules**. **Settings → Modules** lists them, each with an
on/off switch, whether it is on by default, and who changed it last.

| Module | Default | What it does |
|---|---|---|
| **Feed** | on | News posts for the cabinet and the chats. |
| **Pages** | on | Markdown pages at `/p/<slug>`, such as the house rules. |
| **Penalties** | off | Moderation in the chats, with appeals. See [Penalties](penalties.md). |

While a module is off, residents don't see its section in the cabinet, its menu item is hidden in
the panel, and its data doesn't reach the site. Everything it saved stays and comes back when you
turn it on.

Each module acts through its own service account, so the audit log shows what it did as
**Module "Feed"**, **Module "Penalties"** and so on: penalties that end by themselves, refreshed
data tables.

## Feed

**Community → Feed** is the information feed: short news for residents.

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

Residents read posts in the cabinet under **News**. The module keeps the data table `feed.posts`
(the latest 20 posts), visible to residents by default, so the site can show them.

## Pages

**Community → Pages** holds simple text pages in Homelander's own design, at `/p/<slug>`: the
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
