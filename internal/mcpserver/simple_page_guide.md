# Simple pages (module "Pages")

Simple pages are text pages in Homelander's own design, at `/p/<slug>`: house
chat rules, useful contacts, how to apply. They are not the site you build
with `page_*` tools: no HTML, CSS or scripts here, only Markdown.

## Writing

- Markdown: CommonMark plus GFM tables, strikethrough, task lists and autolinks.
- Raw HTML is not rendered. Images are not shown: an image becomes a link.
- Links may be `https://…`, `http://…`, `mailto:`, `tel:`, site paths (`/p/other`) and
  anchors (`#3.2`). Anything else shows as plain text.
- Limits: title 120 characters per language, body 100 KB per language, note 200 characters.

## Numbering and anchors

Readers, links and other modules (penalties cite "item 3.2") all use the same
numbers, so keep them stable when you edit rules.

- Every item of a numbered list gets an anchor and readers see its full number.
  A list inside item 3 numbers its items `3.1`, `3.2`.
- A heading that starts with a number (`## 3. Parking`, `### 3.2 Guests`) gets
  that number, and numbered lists under it continue from it:

```markdown
## 3. Parking
1. Park only in marked places.   → shown and linked as 3.1
2. Guests park outside the gate.  → 3.2
```

- Other headings get an anchor from their text (`## Паркування` → `#паркування`),
  or one you set: `## Contacts {#contacts}`.
- The same number twice (two lists that both start at 1 under no numbered heading)
  gives a warning: only the first gets the anchor. Fix warnings before asking an
  admin to publish.
- Adding a rule: prefer appending it at the end of its section rather than
  renumbering existing rules. Old editions stay readable, but readers expect
  "3.2" to keep meaning the same thing.

## Languages

A page has text per language (`uk`, `en`, …). Write the languages the community
uses (`languages` of `site_get`), and only those. The community's default
language (`default_locale`) must have a title and body before an admin can
publish. Other languages are optional; readers without one see the default.
One edition holds all languages, so "3.2" means the same item in each.

## Drafts and editions

- `simple_page_create` makes a page with an empty draft. Nothing is shown to
  readers until an admin publishes.
- `simple_page_create_draft` starts a draft from the live edition (or from
  `from_edition`); `simple_page_update_draft` changes it. Pass back the
  `updated_at` you got: a draft changed by someone else since is a conflict, so
  read it again with `simple_page_get` and redo your change.
- You cannot publish, roll back, delete pages or change who can read a published
  page: an admin publishes in the admin panel. Give them the `admin_url` you get back.
