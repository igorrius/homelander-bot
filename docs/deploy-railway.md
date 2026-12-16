# Deploying on Railway

One Homelander deployment serves one community: one Railway project with one service and one
volume. There are two ways to set it up:

- **[One click](#one-click)** from the Railway template — recommended. No terminal, no files: you
  paste the bot token and your phone and press Deploy.
- **[Infrastructure as code](#infrastructure-as-code)** with the Railway CLI — for the project's
  own community and for those who want to build from `main`.

To run on your own server instead, see [deploy-docker.md](deploy-docker.md).

## Cost {#cost}

Railway's trial gives the first 30 days free. After that the **Hobby** plan, $5 a month, covers one
community with room to spare. The Free plan puts a service to sleep when nobody uses it, and a
sleeping service makes no scheduled backups, so it does not suit a live community. These are
Railway's prices, not ours: check [railway.com/pricing](https://railway.com/pricing) for the
current ones.

## One click {#one-click}

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/homelander?referralCode=6mpzOK&utm_medium=integration&utm_source=button&utm_campaign=homelander)

The template runs the newest release image `ghcr.io/igorrius/homelander-bot:1` with a volume at
`/data`, a `*.up.railway.app` domain, a health check and generated secrets.

1. **Create the bot** as in [step 1](#1-create-the-production-bot) below: `/newbot` in @BotFather,
   then `/setprivacy` → your bot → **Disable**.
2. **Press Deploy on Railway** (the button above), sign in to Railway, then **Configure** the
   `homelander` service:
   - `TELEGRAM_BOT_TOKEN`: the token from @BotFather;
   - `BOOTSTRAP_ADMIN_PHONE`: your phone, e.g. `+380…`; it becomes the first admin.

   Leave the other variables as they are: `APP_SECRET`, `TELEGRAM_WEBHOOK_SECRET` and
   `DOCUMENTS_KEY` are generated for you, and `PUBLIC_URL` follows the service's domain. Press
   **Deploy**. Copy `DOCUMENTS_KEY` into your safe later: it encrypts the stored documents once you
   turn that on ([backups.md](backups.md#encrypting-the-documents-on-the-server)).
3. **Check** that the deployment is **Active**, and that `https://<domain>/healthz` answers
   `{"status":"ok"}`. The domain is on the service's **Deployments** tab.
4. **Become the first admin** ([step 8](#8-become-the-first-admin)), turn on
   [backups](#6-backups) and [configure the community](#9-configure-the-community).

**Updates.** The template turns on Railway's image auto-updates and follows the `1` tag: every 1.x
release, patch or minor, installs itself at night (02:00–06:00 UTC). A new major (2.0, …) may need
something from you, so it is never installed by itself: read its upgrade notes, then change the
image tag in the service's **Settings → Source**. A service started before 1.0 runs `:0.7` or
`:0.8`: change it once to `:1`. See [upgrading.md](upgrading.md).

After the first night, **Settings → Source** shows an exact version such as `:1.38.0` instead of
`:1`. That is how Railway's auto-updates work: they replace the tag with the newest release and move
it forward each night. Nothing is pinned, and you don't need to change it back.

**Your own domain.** Service → **Settings → Networking → Custom Domain**, then set `PUBLIC_URL` to
`https://<your domain>` and redeploy.

## Infrastructure as code {#infrastructure-as-code}

The repository is public, so nothing about a particular deployment goes into it:

- the infrastructure lives in `.railway/railway.ts`, which is **git-ignored** — you create it from
  the template [`docs/railway.example.ts`](https://github.com/igorrius/homelander-bot/blob/main/docs/railway.example.ts) and keep it on your computer;
- secrets and personal data are typed into the Railway UI only.

Choose where the service comes from (the `source` constant in step 3):

- **A release** (`source = "image"`, recommended for a new community): Railway runs the published
  image `ghcr.io/igorrius/homelander-bot` and installs fixes of the same minor line by itself. You
  move to a new minor when you choose. See [upgrading.md](upgrading.md).
- **`main`** (`source = "github"`): Railway builds every merge to `main`. It follows development
  as it happens; this is how the project's own community runs.

## What you need

- A Railway account and the CLI (`railway login`).
- Node.js, then `npm install` in the repository root (the Railway SDK that reads `.railway/railway.ts`).
- `openssl` for generating secrets.
- A phone with Telegram — the number that becomes the first admin.

## 1. Create the production bot

1. In @BotFather: `/newbot`, pick a name and a username. Keep the token for step 4. Use a different
   bot from the one you develop with.
2. `/setprivacy` → choose the bot → **Disable**. Without this the bot sees only commands and
   replies in groups, not the messages it will later react to. More on the bot's group settings
   (who may add it, rights per chat, `/setjoingroups`): [Telegram bot setup](telegram-bot-setup.md).
3. Optional: `/setdescription` and `/setuserpic` — residents see them before pressing Start.

## 2. Create and link the Railway project

1. In the Railway UI create an **empty project**. Name it as you like; the name stays in Railway.
2. In the repository root:

   ```bash
   railway link
   ```

   and pick that project.

## 3. Apply the infrastructure

```bash
mkdir -p .railway && cp docs/railway.example.ts .railway/railway.ts
```

In `.railway/railway.ts`:

- set `projectName` to the project name exactly as in Railway;
- set `source` and, for `"image"`, `imageTag` to the newest release from the
  [Releases page](https://github.com/igorrius/homelander-bot/releases) (without the `v`);
- leave `domain` empty for now.

Then:

```bash
railway config plan
```

Read the plan: it should create the service `homelander` (from the image
`ghcr.io/igorrius/homelander-bot:<tag>`, or from GitHub `igorrius/homelander-bot` branch `main`
built from the `Dockerfile`), the volume `homelander-data` mounted at `/data`, and
the variables listed in `.railway/railway.ts`. Nothing should be deleted. Then:

```bash
railway config apply
```

The first deployment fails: the secrets are not set yet. That is expected.

## 4. Set the secrets in the Railway UI

Service `homelander` → **Variables**. Add:

| Variable | Value |
|---|---|
| `APP_SECRET` | output of `openssl rand -hex 32` |
| `TELEGRAM_WEBHOOK_SECRET` | output of another `openssl rand -hex 32` (only `A-Z a-z 0-9 _ -` are allowed) |
| `TELEGRAM_BOT_TOKEN` | the token from step 1 |
| `BOOTSTRAP_ADMIN_PHONE` | your phone, e.g. `+380…`; used only until the first admin exists |

Optional: `DOCUMENTS_KEY` (another `openssl rand -hex 32`, kept in your safe) lets an admin encrypt the
stored documents on the volume; see [backups.md](backups.md#encrypting-the-documents-on-the-server).
`MCP_REDIRECT_URIS` (comma-separated) lists the redirect URIs AI agents may register to
connect through MCP. Leave it unset for Claude and local clients; see [mcp.md](mcp.md).

Never paste these values into a chat, an issue or a file in the repository. `.railway/railway.ts`
keeps them with `preserve()`, so later `apply` runs leave them as they are.

## 5. Give the service a domain

Service → **Settings → Networking → Generate Domain** (port `8080`). Then write it into `domain` in
`.railway/railway.ts` so later plans keep it:

```bash
railway config plan   # should show no changes, or only the domain
```

`PUBLIC_URL` follows the domain by itself (`https://${{RAILWAY_PUBLIC_DOMAIN}}`). Redeploy the
service so it starts with the secrets and the domain.

## 6. Backups

The service backs the database up by itself into `/data/backups`: daily at 03:00 UTC from the first
start. After step 8, open **Security and maintenance → Backups** in the admin panel and press **Create encryption
key**. Keep the private key it shows outside Railway, for example in a password manager. Details and
the restore procedure: [backups.md](backups.md).

`/data/backups` is on the same volume as the database. To keep copies outside Railway, add the
`BACKUP_S3_*` variables of a private S3-compatible bucket (Cloudflare R2, Backblaze B2, AWS S3, …):
every encrypted backup is then copied there too. See
[backups.md → S3 storage](backups.md#s3-storage). Without a bucket, the bot can send the files to a
private Telegram group ([backups.md → Telegram](backups.md#telegram)). Also turn on Railway's volume backups: volume
`homelander-data` → **Backups** → a **daily** schedule (and weekly, if you like). They survive
losing the volume's contents.

### The volume's size {#volume-size}

The one volume mounted at `/data` holds everything: the database `homelander.db`, the backups in
`backups/` and the scans of the [Property](guide/property.md) module in `documents/`. Scans take
room: roughly 0.3–2 MB each, so 500 flats with two scans each come to about 1–2 GB. Check the
volume's size in the service's settings on Railway (volume `homelander-data`) now and then, and
grow it when it fills up. Each scan is also backed up once on its own, encrypted, to S3 or
Telegram ([backups.md → Ownership documents](backups.md#ownership-documents)).

## 7. Check that it runs

- `https://<domain>/healthz` answers `{"status":"ok"}`.
- The deploy logs show `listening` and no `telegram setWebhook failed`.
- Telegram sees the webhook — run this yourself, it contains the token:

  ```bash
  curl -s "https://api.telegram.org/bot<TOKEN>/getWebhookInfo"
  ```

  `url` must be `https://<domain>/telegram/webhook/…` and `last_error_message` empty.

## 8. Become the first admin

1. Open the bot, press **Start**, then **Share my phone number** (from the phone in
   `BOOTSTRAP_ADMIN_PHONE`). The bot answers with a link to the admin panel.
2. Open `https://<domain>/login`, enter the phone; the code arrives in the bot.
3. In the admin panel, open your user card and fill in your name.
4. **Audit log**: the IP of your login should be your real address, not a `10.x` / `100.64.x`
   one. If it is internal, `TRUST_PROXY` does not see the client and all rate limits would be
   shared by everyone — report it before inviting residents.

## 9. Configure the community

1. **Site → Built-in page**: community name and welcome text (in each language the community uses); the default
   language is under **Languages**. The home page draws a map of the houses by itself.
2. **Houses**: one per building or section — name, address, the apartment number range (floors come from the premises).
3. **Residency statuses**: owner and tenant exist; add others if you need them.
4. Add the bot to the community group or forum and to the admins' journal, as an admin of the
   system. They appear under **Chats** as accepted. Create labels (for example "journal"), hang
   them on the chats, and in **Community → Notifications** pick the label that gets new
   applications. Details and checks: [Telegram bot setup](telegram-bot-setup.md). A group the bot
   was in before this version shows up only after a message in it, or after re-adding the bot.
5. Pin the registration link from **Overview** (`https://<domain>/register`, also as a QR code) in the chat. Review the
   applications as they come in; approved residents activate themselves in the bot.

## Updating

- **From the template:** every 1.x release installs by itself at night. To move to a new major,
  read its upgrade notes, take a backup, then change the image tag in the service's
  **Settings → Source**, for example `:1` (or the exact `:1.x.y` Railway put there) → `:2`. On
  `:0.7` or `:0.8`, change it once to `:1`. See [upgrading.md](upgrading.md).
- **From a release with `.railway/railway.ts`:** Railway installs new patches of your minor line by itself. To move to a new
  minor, read its upgrade notes, take a backup, change `imageTag`, then run `railway config plan`
  and `railway config apply`. The steps are in [upgrading.md](upgrading.md).
- **From `main`:** every merge into `main` deploys automatically once the GitHub checks pass.

Database migrations run at start-up and only move forward.

Before changing `.railway/railway.ts`, always run `railway config plan`. Never remove the volume
from the file: Railway would delete it and the data with it. When the template in
`docs/railway.example.ts` changes, carry the change into your local copy by hand.

## When something is wrong

| Symptom | Cause and fix |
|---|---|
| Log: `configuration: … is required` | A secret from step 4 is missing. |
| Log: `unable to open database file` | `RAILWAY_RUN_UID=0` is missing; the volume belongs to root. |
| `502` from Railway | The app listens on another port: do not set `HTTP_ADDR`, Railway passes `PORT`. |
| The bot is silent | `getWebhookInfo` shows the error. `401` means `TELEGRAM_WEBHOOK_SECRET` changed after the webhook was set — redeploy. |
| The bot does not see group messages | Privacy mode is still on (step 1.2), or the bot was added before it was turned off — remove and add it again. |
| Login code never arrives | The user has not activated the bot, or blocked it; the log shows `login code not delivered`. |
