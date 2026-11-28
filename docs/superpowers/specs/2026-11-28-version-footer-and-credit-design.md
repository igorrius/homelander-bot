# Version footer and "Powered by" credit — design

Short design for issue #63. Builds on the
[site redesign design](2026-11-27-site-redesign-and-multipage-design.md) (built-in home page,
multi-page sites) and the [site data and MCP design](2026-11-27-site-data-pages-and-mcp-design.md)
(agent-built pages, the page guide).

## Intent

Homelander is an open-source product, and other communities will run it. When someone hits a bug,
they need to know which build they are on and be able to file it against that build on GitHub. So
our own pages show the version. Pages that AI agents build through MCP say they are powered by
homelander-bot and link to the repository. That credit has to come from the agent's own design, so
the rule lives where the design is made: in the page guide, with a check when a draft is saved.

## Goals

- A version line at the bottom of the admin panel, the resident cabinet and the built-in home page.
- Admins see the version as a link to that exact build on GitHub, plus a "Report a bug" link that
  opens a new issue with the version already filled in.
- Residents and guests see the version as plain text. Their link goes only to the repository, not
  into the commit history or the issue tracker.
- Every page of a site that an agent writes through MCP carries a visible
  **"Powered by homelander-bot"** link to the repository. The MCP guide makes the agent add it, and
  saving a draft through MCP without it fails with an error the agent can act on.

## Non-goals

- **Releases and distribution.** Tags, when to cut them, multi-platform builds and published
  containers are a separate issue (filed with this design). This design reads whatever version the
  build hands it: a tag later, the commit today.
- **The credit on sites an admin uploads as a zip.** That path is for restoring a downloaded version
  or placing a template. Owner's decision: no credit check there. Once an agent edits such a version
  through MCP, the check applies to the agent's draft.
- **Re-checking published or archived versions.** They stay as they are until an agent makes a new
  version.
- A version line on the login, register and OAuth pages, or our own footer under an agent's page.

## Anti-goals

- A resident landing on GitHub's commit or issue pages by accident and not knowing where they are.
- The web app showing a different version from the server it runs on.
- An agent unable to start from an uploaded template because the check blocks the copy.

## Approaches

**What the version is**

- **Build-time value with a fallback chain — chosen.** It is a tag if the build was given one, else
  the commit, else `dev`. It works today, when every merge to `main` deploys a commit, and carries
  over unchanged once the release issue introduces tags.
- *Dropped:* introducing semver tags now. That is the release question the owner put in its own
  issue.
- *Dropped:* the build date alone. It can't be linked to code, so it doesn't help a bug report.

**Who sees what** (owner's choice of three)

- **Residents get text, admins get links — chosen.** Admins are the ones who file bugs. A resident
  can read the version out to an admin.
- *Dropped:* links for everyone. Residents get sent to GitHub.
- *Dropped:* no version for residents. That contradicts the issue.

**How the credit is enforced** (owner's choice of three)

- **Guide rule plus a check on MCP drafts — chosen.** An agent can't forget it. If it does, the
  error tells it what to fix.
- *Dropped:* the guide rule alone. Nothing catches a draft without the credit, and the admin may
  not notice in preview.
- *Dropped:* rendering the credit ourselves below the frame. It's guaranteed, but it isn't part of
  the page's design, and the issue asks for it in the design.

## Design

### Build info (one source)

- A small Go package (my call: `internal/buildinfo`) holds `Version` (a tag, may be empty),
  `Commit` (full SHA, may be empty) and `RepoURL`, all set with `-ldflags -X`.
  - `RepoURL` defaults to `https://github.com/igorrius/homelander-bot`. My call: it can be
    overridden at build time so a fork can point at itself.
  - When `Commit` is empty, fall back to `runtime/debug.ReadBuildInfo()` `vcs.revision`. That
    covers a plain `go build` in a git checkout.
- What it shows:
  - the tag if set;
  - else the first 7 characters of the commit;
  - else `dev`.
- Where it links (admins only):
  - a tag goes to `<RepoURL>/tree/<tag>`;
  - a commit goes to `<RepoURL>/commit/<sha>`;
  - `dev` has no link.
- Build wiring:
  - **Dockerfile:** `ARG RAILWAY_GIT_COMMIT_SHA` and `ARG VERSION`, both passed into the `go build`
    ldflags. Railway hands its commit variable to a build that declares the `ARG`. The release
    issue can pass `VERSION` later. `.dockerignore` keeps excluding `.git`.
  - **Makefile:** `make build` passes `git rev-parse HEAD` and, when HEAD is exactly on a tag,
    `git describe --tags --exact-match`.
- The server logs the version at startup next to `listening`.

### API

- `GET /api/v1/site` (public, already used by every shell) gains
  `build: { version, commit, repoUrl }`. `version` is the display string; `commit` is the full SHA
  or empty.
  - The browser never has its own copy of the version, so the web app and the server can't
    disagree.
  - Showing the running commit publicly is accepted: the code is public, and the issue asks for the
    version on the public home page.

### Footers

A shared `VersionFooter` component in `web/src/components/` with two modes.

- **Resident mode** shows `homelander-bot · a1b2c3d`. "homelander-bot" links to `repoUrl` in a new
  tab; the version is plain text. It uses small dimmed text and no translation (the name is a
  name).
  - **Built-in home page:** at the bottom of `BuiltInHome`, below the cards.
  - **Cabinet:** at the end of the main content, below `<Outlet />`. It is not fixed, so on phones
    it never competes with the bottom tab bar; you scroll to it.
- **Admin mode** shows `homelander-bot · a1b2c3d ↗ · Report a bug`.
  - The version links to the build (see above).
  - "Report a bug" (translated, uk/en) opens `<RepoURL>/issues/new` with a `body` that has only a
    `Version: <version> (<commit>)` line and an empty template for steps. Nothing about the
    deployment (community name, domain, user) goes into the URL.
  - **Placement:** the bottom section of the admin navbar, so it is on every admin page without
    taking content space. On phones it shows when the menu is open.

### Credit on agent pages

- **What counts as the credit:**
  - an `<a>` element whose `href` is the repository URL (`RepoURL`, a trailing `/` allowed);
  - its visible text contains `homelander-bot` (case-insensitive);
  - it must be in every root `*.html` page of the version (`index.html`, `contacts.html`, …). Files
    in folders aren't pages and aren't checked.
- **Where it is checked:**
  - in the page service, on `CreateDraft` and `PutFiles`;
  - only when the actor is an MCP client. `Actor.Client` is already set for MCP writes; the builder
    confirms it is the reliable signal;
  - against the **resulting** version, so an agent can fix several files in one call.
  - `CopyToDraft` isn't checked, so an agent can start from an uploaded template; its first save
    then has to add the credit.
- **Error:** `files: missing_credit (path=contacts.html)` in the same shape as `reserved_page_name`,
  one entry per page that lacks it.
- **Not checked:** CSS that hides the link. The guide forbids hiding it; the admin sees the page in
  preview.
- **Guide** (`internal/mcpserver/guide.md`): a new short section "Credit" saying:
  - every page must show `Powered by homelander-bot` linking to the repository URL, opening in a
    new tab;
  - it goes near the bottom, small is fine, and it may be styled to fit the design;
  - it must not be hidden; the text is the same in both languages;
  - with the error it gets otherwise;
  - with a snippet:

  ```html
  <footer class="credit">
    <a href="https://github.com/igorrius/homelander-bot" target="_blank" rel="noopener">Powered by homelander-bot</a>
  </footer>
  ```

  The guide shows the real repository URL, which comes from `RepoURL` so a fork's guide shows its
  own. The section 7 flow ("to change a live site") adds that the first save of a copied version
  must include the credit. `page_create_draft`'s description and `docs/mcp.md` mention the rule in
  one line each.

## Left to the builder

- How to parse the HTML for the check. My call: a real HTML tokenizer (`golang.org/x/net/html` if
  it is already a dependency), not a regex.
- The exact markup and spacing of the footers, within the texts above. The admin navbar section's
  look follows the existing navbar.
- Tests:
  - build-info fallback order;
  - `/site` returns `build`;
  - the check: a missing link, a wrong href, wrong text, a page in a folder ignored, an admin
    upload not checked, `CopyToDraft` not checked;
  - the guide mentions "Powered by homelander-bot";
  - the footers in both modes.

## Follow-up issue

"Releases and distribution": when and how versions are tagged, release notes, published container
images and multi-platform builds. It sets `VERSION` for the build; nothing in this design changes
when it lands.
