# Upgrading

This applies to a community that runs a **release**: Docker Compose ([deploy-docker.md](deploy-docker.md)),
Railway from the image ([deploy-railway.md](deploy-railway.md)), or a binary. A Railway service
that builds from `main` updates by itself on every merge.

## Versions

Releases are tagged `vX.Y.Z`, from 1.0 on:

- **A new patch** (`1.3.1` → `1.3.2`) only fixes things.
- **A new minor** (`1.3` → `1.4`) adds features and stays compatible: it installs without anything
  from you, and the database migrates itself at start. When a feature wants a decision from an admin
  (as naming the data controller did), the admin panel's **Overview** asks for it after the upgrade.
- **A new major** (`1.x` → `2.0`) may break something: a removed feature, a required variable, a
  data change worth a backup. It never installs by itself. The release's **Upgrade notes** say what
  to do.

The image is published as `ghcr.io/igorrius/homelander-bot` with these tags:

- `1.3.2`, the exact version;
- `1.3`, the newest patch of 1.3;
- `1`, the newest release of 1.x: the [one-click template](deploy-railway.md#one-click) follows it;
- `latest`, the newest release. It never follows `main`.

Stay on a major tag such as `1`, and move to the next major deliberately.

**Before 1.0** (`0.x`), a minor could need you to act, so the template followed a minor tag such as
`0.8`. If your service runs `:0.7` or `:0.8`, change it once to `:1` (step 3 below): from then on
every 1.x release installs by itself.

## How you find out

- **Watch releases on GitHub:** repository → **Watch → Custom → Releases**.
- **In the admin panel:** a release build asks GitHub once a day for the newest release. When it
  is newer, the bottom of the admin menu shows "v0.4.0 available" with a link to its release notes.
  Residents never see it. The request is anonymous and carries nothing about your community;
  `UPDATE_CHECK_DISABLED=true` turns it off. Builds from `main` don't check.
- **What a feature is for and how to use it:** [What's new](whats-new.md), for the releases that bring one.

## Steps

1. **Read the Upgrade notes** of every release between yours and the new one, on the
   [Releases page](https://github.com/igorrius/homelander-bot/releases). Your version is in the
   startup log line `listening … version=v0.3.1`.
2. **Take a backup.** On the admin panel's **Backups** page, or with
   `docker compose exec homelander /homelander backup`. See [backups.md](backups.md). Keep a copy
   off the server for a minor upgrade.
3. **Upgrade.**
   - **Within your major line** (`1.x`):
     - Compose: `docker compose pull && docker compose up -d`.
     - Railway: nothing to do with the [one-click template](deploy-railway.md#one-click) or with
       auto-updates on: Railway installs the release at night. Railway shows the exact version it
       installed (for example `:1.38.0`) in **Settings → Source**; that is expected, not a pin.
       Otherwise redeploy the service.
   - **To a new major, or from `0.x` to `1`:** first change the tag, then do the same.
     - Compose: change the tag in `compose.yaml`, for example `:0.8` → `:1`.
     - Railway from the template: service → **Settings → Source**, change the image tag, for
       example `ghcr.io/igorrius/homelander-bot:0.8` → `:1`, and deploy.
     - Railway with `.railway/railway.ts`: change `imageTag`, then run `railway config plan` and
       `railway config apply`.
     - Binary: download the new archive and replace the file.
   While the new version starts, open pages show **The system is being updated** and continue by themselves; nobody has to
   reload anything.
4. **Check** that `/healthz` answers `{"status":"ok"}`, the log shows the new version, and you can
   log in.
5. **Going back** means restoring the backup from step 2 ([backups.md → Restore](backups.md#restore))
   and then running the older version. Database migrations only move forward, so an older version
   does not start on a database that a newer one has migrated.

## Release notes that need you

### Housing stock {#housing-stock}

The release with the [housing stock](guide/stock.md) replaces each house's apartment range with
stored premises. **Back up before upgrading** (step 2 above): the upgrade rewrites residencies and
poll votes.

What the upgrade does by itself, in one step that is undone completely if anything fails:

- every number of every house's range becomes an apartment without a floor; a number someone lives
  in or voted for outside the range is kept too;
- every residency points at its premise, and every vote at the premise it was cast for; ballot
  buttons in messages the bot sent before keep working;
- it checks that no residency and no vote is lost, and stops (leaving the database as it was) if one
  would be;
- existing polls get the default "which premises vote": apartments and non-residential premises.

What you do afterwards, at leisure: open **Community → Housing stock**, and for each house add its
floor rules and apply them. Apply gives the apartments their floors and removes empty leftover
numbers (a house stored as 470–1000 to fit apartment 1000 loses the unused numbers in between, never
one with residents or votes). Mark a separate parking building or boiler house as a
**Non-residential building** on its house page. Until you do, everything keeps working as before;
the floor grid just shows the apartments in a row without a floor.

### Property {#property}

The release with the [Property](guide/property.md) module only adds new tables: nothing that
exists changes, and no residency, vote or premise is touched.

- The module is **on** after the upgrade. Turn it off in **Settings → Modules** if your community
  will not keep owners and scans.
- Scans are files in `DOCUMENTS_DIR`, by default `documents/` next to the database (`/data/documents`
  on Docker and Railway, the volume you already have). Nothing to set.
- Each scan is backed up once, encrypted, to S3 or to the Telegram backup label. If the Backups page
  has no encryption key yet, **create one**: until then, documents wait for their backup. See
  [backups.md → Ownership documents](backups.md#ownership-documents).
- On Railway, scans grow the volume: see [the volume's size](deploy-railway.md#volume-size).

### Projects {#projects}

The release with the [Projects](guide/projects.md) module only adds new tables and one empty column
(the project a Feed post belongs to): nothing that exists changes.

- The module is **on** after the upgrade, with no projects in it. Turn it off in
  **Settings → Modules** if your community will not run projects.
- Receipts and stage closing photos are files next to the Property scans, in `DOCUMENTS_DIR`
  (`/data/documents` on Docker and Railway). Nothing to set. They are backed up once, encrypted,
  like the scans: if the Backups page has no encryption key yet, **create one**. See
  [projects → Files and backups](guide/projects.md#files).
- The bot gets a **/projects** command; its menu updates by itself.
- If your site already publishes its own `projects` page, it keeps it, and that page is shown at
  `/projects` instead of the default project list.

### Personal data and consents {#personal-data}

The release with [personal data and consents](guide/privacy.md) only adds new tables: nothing that
exists changes, and nobody is signed out or asked again at login.

- Until you publish your own rules, a built-in pack applies, picked by `DEFAULT_PHONE_REGION`:
  the Ukrainian pack for `UA`, a minimal one for other regions. Open **Settings → Personal data**,
  fill in who is responsible for the data, check the rules and texts (with a lawyer of your
  country) and **Publish**.
- People who registered before are not asked for the membership consent. They are asked at the first
  use the rules name: their next contribution to a project or their next property paper.
- Until they agree, residents see the names of earlier contributors in an open collection, and of a
  project's team, hidden (the person is still counted). Admins and the team still see them.
- A page in **Community → Pages** with the address `privacy` is no longer shown: `/p/privacy` now
  shows the policy made from your rules. Move anything you need from it into the policy texts.
- The bot gets a **/privacy** command.

### Reports {#reports}

The release with [reports](guide/reports.md) only adds new tables and one column: nothing that
exists changes. Nothing to set.

- A poll closed before the upgrade did not keep who could vote, so its report uses today's residents
  and says so.
- A report card posted to labels reaches chats where **Bot writes here** is on and the people who
  carry the labels, privately in the bot, like Feed posts.
- AI agents connected through [MCP](mcp.md) get report tools. A closed report an agent downloads is
  in the audit log, like one an admin downloads.

### AI agents and modules {#agents-and-modules}

The release with [modules built by AI agents](guide/build-a-module.md) and agent permissions only
adds new tables and one column. No module is installed, and nothing needs to be set. Read this if
an AI agent is connected over [MCP](mcp.md):

- **Agents connected before keep what they could do**: read, data and pages. The new permissions
  (**Settings**, **Housing stock**, **Modules**, **Personal data**) are never given by themselves. To
  give one, connect the agent again and tick it on the consent page. See
  [MCP → Permissions](mcp.md#permissions).
- **Phone numbers are masked for agents** (every digit but the last two) unless the agent has
  **Personal data**. An agent that read phones before now sees them masked.
- **Risky changes are proposals.** Deleting a data item, making one more visible, turning a module off,
  deleting a label, leaving a chat and removing premises wait for an admin under **Agents'
  proposals**. The admin who connected the agent gets a bot message with the link.
- **Metrics** for your own Prometheus are off. `METRICS_ADDR` turns them on, on a port of their own
  ([configuration](configuration.md#metrics)).
- **Residents can make API tokens** in their profile card to read open data from Home Assistant or
  a similar system ([residents](residents.md#api-tokens)). A token cannot change anything.

### Languages, labels and module webhooks {#languages-and-labels}

The release with community languages, outgoing module webhooks and labels that reach people only
adds tables and one column. Nothing needs to be set. What changes for an admin:

- **A label reaches its people too.** Poll announcements and results, a project's status message
  and report cards posted to a label now also go privately to the people you gave that label, as
  news and notifications already did. If you gave people a label only to sort them, check who
  carries it under **People** before the next poll. A person gets each report card as a new
  message.
- **Languages** have their own section, **Settings → Languages**. A community that never chose
  keeps both Ukrainian and English. See [languages](guide/site.md#languages).
- **Service accounts** moved under **People** (`/admin/service-accounts`); the old address
  redirects. Residents find **API tokens** in the account menu.
- **Modules reach the building's network** only at the addresses an admin lists on the **Modules**
  page. The list starts empty.

### Labels by residency status {#status-labels}

The release with labels by residency status and the community's own icon adds two columns and
nothing else changes. Nothing needs to be set. What an admin sees:

- **A label for every residency status** (owner, tenant and any status you added) appears on the
  **Labels** page at the first start, kept by the system on exactly the people of that status. It
  reaches nobody until you send to it or hang it on a chat. If one of your own labels already has a
  status's name, yours stays as it is and the new one gets a number, such as "Owner (2)". A status
  can go without one: turn off **Label for its people** on its form. See
  [labels by residency status](guide/chats.md#labels-by-residency-status).
- **Module shadow mode** still messages every admin privately until you choose labels for it on
  the module's page.

### Data controller {#data-controller}

The release that names a legal or natural person as the data controller changes no tables: the
controller kind and processors are kept with the personal data rules. What an admin should do:

- **Say who the controller is**: **Settings → Personal data**, **Who the data controller is**: a
  legal person (an HOA, a managing company) or a natural person, usually the site's admins when the
  community is not registered. The rules cannot be published without the kind and the name.
- **If you published your own rules**, their texts stay as they are until you publish again. If they
  named your unregistered community as the controller, name the right one, list your processors
  (hosting, backup storage) and publish with **Material change** ticked, so people agree again.
- **If you never published rules**, the default texts now say "the administrators of this site"
  instead of the community's name, until you name a controller.

See [who the controller is](guide/privacy.md#who-the-controller-is).

### Vehicles and module defaults {#vehicles}

The release with vehicles and "call the owner" adds tables and nothing else changes for a community that
already exists. Nothing needs to be set. What an admin should know:

- **Modules keep their state.** Every module that was on stays on, and Penalties stays off unless
  you turned it on. Only a community installed from this release on starts with just Pages,
  Penalties and Feed on.
- **Vehicles are off.** To let residents register their cars and call an owner by plate, turn on
  **Vehicles** under **Modules**, then check the limits and where an unanswered call goes on its
  **Settings** tab. See [vehicles](guide/vehicles.md) and [limits and escalation](guide/vehicles.md#settings).
- **Callers are not anonymous.** The owner sees the caller's name and premise; say so to residents
  when you turn the module on.

### Roles and access {#roles}

The release with roles moves everyone's rights into roles by itself, at the first start, and keeps
every person, residency, premise and ownership record. Nothing needs to be set before you upgrade.
What an admin should check after it:

- **Admins hold the Administrator role**, with every permission, now and later. The first admin keeps
  their protection: they can't be disabled, erased or lose the role.
- **Former operators hold a role named "Operator"**, created only if your community had operators, with
  the same rights they had. Rename it or change its permissions on **Residents → Roles**. It doesn't
  include **See contacts**: without it phones and messenger contacts are hidden everywhere, so add it
  if your operators need them. See [roles and permissions](guide/people.md#roles).
- **"Add user" is gone.** Staff and residents you add yourself get a personal invitation link
  instead; the person signs in through Telegram with their own phone. See
  [inviting a person](guide/people.md#invitations).
- **Labels give no rights.** A module button that was opened to people with a label is hidden until
  the module declares a permission and you add it to a role, or to **Residents**, the role every
  resident holds automatically. See [who is a resident](guide/people.md#who-is-a-resident).
- **The bot menu is per person**: each person sees only the commands they may use.
- **AI agents** manage roles only with the new `roles` scope, which no connection has until you give
  it; giving a role or widening one is always a proposal you apply in the panel.

Going back to an older version means restoring the backup made before the upgrade.

### One file store and files in S3 {#file-store}

The release with the one file store (1.51) moves the records of every private file (ownership
scans, project receipts, questionnaire, request and signature files) into one table. **Back up
before upgrading** (step 2 above): the upgrade rebuilds those tables. The files themselves are not
touched or copied again, and their backup copies keep their names.

- **With `BACKUP_S3_*` set** and S3 on in **Settings → Backups** (on by default), the files start
  moving from the server to the bucket, under `files/`, right after the upgrade. Each is copied,
  read back and compared before it leaves the server. The **Storage** tab shows the progress.
- The files and their backup copies are then in the same S3 storage, one place of loss. Keep a
  Telegram backup label as well, or use a bucket with versioning. To keep the files on the server,
  turn S3 off before or after the upgrade: they move back. See
  [backups.md → Files in S3](backups.md#files-in-s3).
- Without S3 nothing changes: the files stay in `DOCUMENTS_DIR`.


## Checking that an image is genuine (optional)

Each release image is signed in GitHub Actions without a stored key. With
[cosign](https://docs.sigstore.dev/cosign/system_config/installation/):

```bash
cosign verify ghcr.io/igorrius/homelander-bot:0.3 \
  --certificate-identity-regexp '^https://github.com/igorrius/homelander-bot/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

To check the release's files, download them next to `SHA256SUMS` and `SHA256SUMS.sigstore.json`,
then:

```bash
cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github.com/igorrius/homelander-bot/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum -c SHA256SUMS --ignore-missing
```

With the GitHub CLI, `gh attestation verify oci://ghcr.io/igorrius/homelander-bot:0.3 --repo
igorrius/homelander-bot` checks where the image was built.
