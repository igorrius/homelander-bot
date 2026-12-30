# Site, pages and data

The community's public site has three parts: the **home page** at `/`, any number of **site pages**
at `/<name>`, and the Markdown [simple pages](modules.md#pages) at `/p/<slug>`. Behind them is the
**data space**: named values and tables that pages show.

## The built-in home page

![The built-in home page](/screenshots/en/home-light.webp){.shot .light-only}
![The built-in home page](/screenshots/en/home-dark.webp){.shot .dark-only}

Until you publish your own site, `/` shows the built-in page: the community name, the welcome text,
a drawn map of the houses, and "Good to know" cards. **Community → Site → Built-in page** sets
(the languages themselves are set in **Community → Languages**, see [Languages](#languages)):

- **Community name** and **Welcome text**, per language;
- **Show under the quarter**: public data items to show as cards, with an optional card title and
  order;
- a live **Preview**.

![Settings of the built-in home page](/screenshots/en/admin-site-light.webp){.shot .light-only}
![Settings of the built-in home page](/screenshots/en/admin-site-dark.webp){.shot .dark-only}

The header shows **Log in** and **Register** to guests; signed-in people see their premises, **My
cabinet** and, for admins, **Admin panel**.

## Site icon {#site-icon}

Every community can have its own icon instead of the default Homelander one. **Community → Site →
Appearance** shows the current icon; **Upload icon** replaces it and **Back to default** returns the
default one. The icon shows:

- on the browser tab (and at `/favicon.ico`);
- as the logo in the header of the site, the cabinet and the admin panel;
- as the home-screen icon when someone adds the site to a phone's home screen;
- in the header of [reports](reports.md): the PDF files and the cards sent to chats.

Upload a PNG, JPEG, WebP or GIF of up to 5 MB and at least 64×64 pixels. A square picture of
512×512 or more on a transparent background looks best; a picture that is not square is fitted into
a square, nothing is cut off. The server makes every size it needs from it. Browsers and phones keep
icons for a while, so the old one may still show for some time; a phone that already has the site on
its home screen picks up the new icon when the site is added again.

Your AI agent can change it too: it uploads the picture with `asset_upload` and passes its id to
`site_save` as `icon_asset_id` (`0` returns the default icon).

## Languages

By default the site, the cabinet, the admin panel and the bot speak Ukrainian and English, and
everyone picks their own language with the switcher in the header. Languages apply to the whole
system, so they have their own page, **Community → Languages**. Under **Community languages** you can turn either one off, so only the languages your community needs are used:

- a language turned off leaves the switcher (with one language left there is no switcher at all),
  the admin forms with text per language (the personal data texts too), and the bot's menu;
- people who had chosen it get the **Default language**, which is always on;
- texts already written in it (names, pages, data, modules) are kept, so you can turn it back on
  without losing anything;
- an [AI agent](../mcp.md) writes only the languages that are on, and can turn a language on or off
  itself (`language_enable`, `language_disable`).

### Add a language {#add-a-language}

A language the system does not ship (Polish, German, Romanian…) can be added without waiting for a
release, as a **language pack**: the texts of the site, the cabinet, the admin panel and the bot,
translated. The easiest way is to ask your [AI agent](../mcp.md) (with the **Settings** permission),
for example: "Add Polish and translate Homelander into it". The agent adds the language
(`language_add`), translates the texts part by part (`language_strings_get`,
`language_strings_save`) and checks the result (`language_validate`). Every text is checked as it
is saved: the placeholders in double curly braces must stay as in the original, and counted words get every
plural form the language needs.

**Community → Languages → Added languages** shows each added language and how much of it
is translated. There you can also:

- **File**: download the translation as JSON, to keep it or fix it by hand;
- **Upload**: replace the translation with a JSON file (one with a wrong text is refused, listing
  what to fix);
- **Delete** a language that is off;
- add a language by its two-letter code and translate it from a file.

Once a language is fully translated, it appears under **Community languages** and you can turn it
on, or make it the default. Until a text is translated (for example after an upgrade adds new
texts), people see it in the default language. Reports, CSV files and the personal data consent
texts stay in Ukrainian or English.

## Your own site

**Community → Site → Pages** manages site versions. A version is a set of files: `index.html` for
the home page and any other root `*.html` page (`contacts.html` is served at `/contacts`).

- **Upload zip**: a folder with `index.html`, other pages and their files. Up to 20 MB, 200 files,
  5 MB per file; HTML, CSS, JS, JSON, SVG, PNG, JPEG, WebP, GIF and WOFF2.
- Or let an [AI agent](../mcp.md) write it: it creates **Drafts**.
- **Preview and publish** a draft, switching between its pages. **Publish** replaces the live site
  as a whole. Older versions go to the **Archive**, from where they can be restored. **Back to the
  built-in page** unpublishes your site.

Pages run in a sandbox. Names such as `admin`, `login`, `register`, `my`, `p`, `api` and `mcp` are
reserved. `projects` is taken by the [Projects](projects.md#on-the-site) module's default list: a new
version cannot add `projects.html`, but a site that already publishes one keeps it, and that page
wins over the default list. A page written by an agent must carry the "Powered by homelander-bot" link; a zip you
upload yourself is not checked.
Phone, e-mail and other app links (`tel:`, `mailto:`, …) open the phone's app and links to other
sites open in a new tab, also in the installed app, without any `target` on the link.

::: warning
A published page can show residents-only data to any logged-in resident. Publish only pages you have
looked at.
:::

### How your site looks and loads {#how-your-site-works}

- **Under the header or in the whole window.** By default your pages sit under Homelander's header,
  with login, registration and the account menu. A site can take the whole window instead: then every
  page carries a small account widget (**Log in** and **Register** for guests, **My cabinet** and
  **Admin panel** when signed in, the language switch), styled to fit the design. See
  [MCP](../mcp.md) for the details an agent follows.
- **Its own name in the tab.** The browser tab shows each page's own title, and the community's name
  on pages without one.
- **Light and dark.** Pages get the visitor's light or dark choice live, without a reload, and may
  use their own fonts uploaded as files of the version.
- **The visitor's own home.** For a signed-in resident a page learns the house, entrance, floor and
  type of their premises (never the premise number), so it can show their own entrance first.
- **Fast.** Each page comes in one response, with its own stylesheets and scripts put inside it, and
  pages switch inside the app without flashing: the next one shows only once it is drawn. A visitor
  of the site downloads only the site, not the cabinet or the admin panel. While the first page loads,
  visitors see a plain loading screen, never the built-in page; if your page cannot load, the
  built-in home page appears instead, so people can always log in.

### Site settings {#site-settings}

A site your AI agent builds can describe its own settings, so you change them without a new version:
a holiday theme that turns on by itself between two dates (every year, if you like) or by hand, a
banner text, an accent color. Ask the agent, for example: "Make a New Year theme that is on from
20 December to 10 January, and let me turn it on or off myself". The agent describes the settings in
the file `homelander.json` of the site version.

Once that version is published, **Community → Site → Settings** shows them as a form, the same kind
as a module's settings. A **period** setting is **Off**, **On**, or **By dates** (from and to, with
**Every year**); the server decides each day whether it is on. Your values are kept when a new version
is published; a setting the new version no longer has disappears, and a new one starts at its
default. The agent can also read and change them (`site_settings_get`, `site_settings_save`), for
example when you ask it to "turn the theme on now". The settings are public, like the pages that read
them.

## The data space

**Modules and integrations → Data** holds what pages and agents read: the house address, the manager's phone, a
table of contractors, the feed.

**New data** asks for a key (such as `house.address`; it cannot change later) and a kind:

- **Value**: text, text in several languages, number, yes/no, image, JSON, link or phone;
- **Table**: columns and up to 1000 rows.

The **Description** is shown to admins and to the AI agent; write what the item is for.

### Who sees it

| Visibility | Who |
|---|---|
| **Everyone** | Guests too. Pages read it from `/api/v1/public/data`. |
| **Residents** | Signed-in residents and admins. The site header hands it to the page. |
| **Admins** | Only admins, in the panel and through MCP. Never served to the site. |

New items are **Admins** until you change that.

An **Admins** item can also be **visible to** the holders of one module permission (**Also visible to** on the item's
page): the site then gets it only for people whose roles hold that permission, such as the board's journal for the
chair alone. A page shows such a block only to them; everyone else never receives the data.



### Module data

Modules keep their own items: `feed.posts`, `pages.list`, `penalties.stats`,
[`projects.list`](projects.md#projects-list), [`documents.list` and `documents.residents`](documents.md#where). They are marked
"Managed by module": you can change only who sees them, and their key prefixes are reserved. While
a module is off its items are kept but not served.

The [housing stock](stock.md) keeps `premises.stats` the same way: how many apartments,
non-residential premises, technical rooms, parking places and storage rooms each house has, and in
total, and their total area in m² (`area_total`). It is public by default, shows no numbers and nobody's occupancy, and is what AI agents see of
the stock too. It cannot be turned off.
