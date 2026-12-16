# Configuration

Homelander is configured only with environment variables. There is no config file: on Docker they
come from `.env` next to `compose.yaml`, on Railway from the service's **Variables**, locally from
`.env` (read by `make run`).

The full, commented list is [`.env.example`](https://github.com/igorrius/homelander-bot/blob/main/.env.example)
in the repository (each release ships it as `env.example`). A test keeps that file in step with the
code, so it is always complete. Everything else (the community name, houses, modules, backup
schedule, notifications) is set in the admin panel and kept in the database.

Module settings live there too. For example, the currency of the [Projects](guide/projects.md)
module is set under **Projects → Settings** (a three-letter code, `UAH` by default); there is no
environment variable for it.

::: warning Secrets
`APP_SECRET`, `TELEGRAM_BOT_TOKEN`, `TELEGRAM_WEBHOOK_SECRET`, the `BACKUP_S3_*` keys and
`BACKUP_AGE_IDENTITY` are secrets. Never commit them, paste them into a chat or an issue, or put them
into a file in the repository.
:::

## Required

| Variable | What it is |
|---|---|
| `APP_SECRET` | HMAC key for login codes and tokens, at least 32 bytes. Generate it with `openssl rand -hex 32`. The example value from `.env.example` is refused: the file is public. Changing it later breaks links already sent and moves the Telegram webhook path. |
| `PUBLIC_URL` | The base address people open, e.g. `https://homes.example.com`. Must be `https`; plain `http` is allowed only for `localhost`. On Railway it follows the generated domain. No domain of your own? See [Without your own domain](no-domain.md). |
| `TELEGRAM_BOT_TOKEN` | The bot token from @BotFather. Use a separate bot for development. |

## The first admin

| Variable | Default | What it is |
|---|---|---|
| `BOOTSTRAP_ADMIN_PHONE` | — | Your phone in international format (`+380…`). The person who shares this number with the bot becomes the first admin. Used only while no admin exists; you can remove it afterwards. |

## Telegram

| Variable | Default | What it is |
|---|---|---|
| `TELEGRAM_UPDATES` | `polling` | How the bot receives updates. `polling` needs no inbound connection (home servers, development). `webhook` is what Railway uses. |
| `TELEGRAM_WEBHOOK_SECRET` | — | Required with `webhook`. Telegram sends it back with every update. Only `A-Z a-z 0-9 _ -`; `openssl rand -hex 32` fits. |

## Network

| Variable | Default | What it is |
|---|---|---|
| `HTTP_ADDR` | `:8080` | Listen address. Leave it unset on Railway: the app then listens on `$PORT`. |
| `PORT` | — | Set by the platform (Railway), not by you. |
| `METRICS_ADDR` | off | Serves Prometheus [`/metrics`](#metrics) on a listener of its own, e.g. `:9090`. For your own Prometheus, VictoriaMetrics or OTel Collector on the internal network only: never publish this port. Must differ from the main port. |
| `TRUST_PROXY` | `false` | `true` when a reverse proxy or tunnel sits in front (Caddy, Cloudflare Tunnel, Railway): the client IP is taken from `X-Forwarded-For`. Without it every visitor looks like the proxy, and rate limits are shared by everyone. |

## Storage and backups

| Variable | Default | What it is |
|---|---|---|
| `DATABASE_PATH` | `./data/homelander.db` | The SQLite file; its folder is created on start. The Docker image sets `/data/homelander.db` (the volume), so leave it unset there. |
| `BACKUP_DIR` | `backups/` next to the database | Local folder for backups. |
| `DOCUMENTS_DIR` | `documents/` next to the database | Folder for the scans of the [Property](guide/property.md) module. Keep it on the same volume as the database (`/data/documents` on Docker and Railway). Each file is backed up once on its own, encrypted; the database backup does not contain them. See [Ownership documents](backups.md#ownership-documents). |
| `DOCUMENTS_KEY` | — | 64 hex digits (`openssl rand -hex 32`). Encrypts the stored documents on the volume once an admin turns that on (**Backups → Encryption**). Keep a copy in your safe. See [Encrypting the documents on the server](backups.md#encrypting-the-documents-on-the-server). |
| `DOCUMENTS_KEY_PREVIOUS` | — | The key before a change: files still encrypted with it stay readable and move to `DOCUMENTS_KEY`. Remove it once none are left. |
| `BACKUP_DISABLED` | `false` | `true`: no scheduled backups whatever the panel says (e.g. a staging copy of production data). Manual backups still work. |
| `BACKUP_S3_ENDPOINT`, `BACKUP_S3_BUCKET`, `BACKUP_S3_ACCESS_KEY_ID`, `BACKUP_S3_SECRET_ACCESS_KEY` | — | An S3-compatible bucket every encrypted backup is copied to. All four are needed once any is set. |
| `BACKUP_S3_PREFIX` | bucket root | Folder inside the bucket, such as `homelander/`. |
| `BACKUP_S3_REGION` | asked from the storage | `auto` for Cloudflare R2. |
| `BACKUP_S3_PATH_STYLE` | `auto` | `path` (`https://host/bucket`, MinIO) or `virtual` (`https://bucket.host`). |
| `BACKUP_AGE_IDENTITY` | — | The backup private key, **only** while restoring on a host where you can set nothing but variables (Railway). Remove it right after. |

The schedule, history and encryption key are set in the panel. See [Backups and restore](backups.md).

## People and sessions

| Variable | Default | What it is |
|---|---|---|
| `DEFAULT_LOCALE` | `uk` | `uk` or `en`: the language used until an admin picks the site's default language in the panel (**Site**). Each person can switch among the [languages the community uses](guide/site.md#languages). |
| `DEFAULT_PHONE_REGION` | `UA` | Region used to read phone numbers typed without a country code. |
| `KEP_TRUST_LIST_URL` | Ukraine's trusted list, `https://czo.gov.ua/download/tl/TL-UA-DSTU.xml` | Where [qualified signature checks](guide/signatures.md#check) download the trusted list of qualified providers. |
| `SESSION_IDLE_TTL` | `168h` | A session ends after this long without activity. |
| `SESSION_MAX_TTL` | `168h` | A session ends after this long whatever happens. |
| `TZ` | the server's, UTC in Docker | The time zone the bot writes dates in, such as the end of a [poll](guide/polls.md): `Europe/Kyiv`. A standard variable read by the Go runtime (time zones are built into the binary), so it is not in `.env.example`. |

## AI agents and updates

| Variable | Default | What it is |
|---|---|---|
| `MCP_REDIRECT_URIS` | Claude, ChatGPT and loopback | Comma-separated redirect URIs that AI agents may register. See [AI agents (MCP)](mcp.md#other-agents). |
| `UPDATE_CHECK_DISABLED` | `false` | `true`: never ask GitHub for a newer release. A release build checks once a day, anonymously, and shows "vX.Y.Z available" to admins. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |

## Command line

The same binary runs the service and a few maintenance commands. In the container they are
`/homelander <command>` (`docker compose run --rm homelander <command>`).

| Command | What it does |
|---|---|
| `homelander` | Runs the service. |
| `homelander backup` | Takes one backup now with the stored settings. |
| `homelander backup keygen` | Prints a new age key pair for backup encryption. |
| `homelander backup list` | Lists backups in the local folder and in S3. |
| `homelander restore --from <file \| s3:<name> \| s3:latest> [--identity <key file>] --yes` | Restores a backup. Stop the service first. With S3 set up, also brings back the ownership documents missing on the volume. |
| `homelander restore documents --from <folder \| s3> [--identity <key file>] --yes` | Brings back the [ownership documents](backups.md#bringing-the-documents-back) missing in `DOCUMENTS_DIR`: from a folder of files saved from the Telegram backup chat, or from S3. |

The maintenance commands need only `DATABASE_PATH`, `BACKUP_DIR`, `DOCUMENTS_DIR`, `DOCUMENTS_KEY` (when the documents are encrypted) and the `BACKUP_S3_*` variables.

## Endpoints

| Path | What it is |
|---|---|
| `/` | The community's home page |
| `/login`, `/register` | Sign in with a code from Telegram; apply to join |
| `/admin` | The admin panel |
| `/my` | The resident cabinet (installable as an app) |
| `/p/<slug>` | Simple pages, such as the house rules |
| `/projects`, `/projects/<id>` | The default pages of the [Projects](guide/projects.md#on-the-site) module |
| `/mcp` | The MCP server for AI agents |
| `/healthz` | Health check: `{"status":"ok"}` |
| `/api/v1/admin/metrics/` | The live metrics dashboard, for admins (the panel's **Metrics**) |

## Metrics {#metrics}

Homelander measures itself: HTTP requests by route and status, Telegram updates, the outbox (deliveries,
pending messages, the oldest one's age), the event bus, MCP tool calls, SQLite transactions and waits
for the database, the Go runtime and the process. The numbers live in memory: nothing is stored and they
start from zero after a restart. There are three ways to look at them, none public:

- **The panel:** **Metrics** in the admin menu opens a live dashboard ([PromTop](https://github.com/igorrius/promtop))
  with the last ~25 minutes, behind the admin sign-in.
- **The bot:** an admin sends `/metrics` in a private chat and gets the dashboard as a picture.
- **AI agents:** the MCP tool [`system_health`](mcp.md#what-the-agent-can-do) gives a short summary
  of what stands out.

For history and alerts, run your own Prometheus (or VictoriaMetrics, or an OTel Collector) and set
`METRICS_ADDR`: Homelander then serves `GET /metrics` on that address, in the Prometheus text format.
It is **for the internal network only**, and the main port never serves it:

- **Railway:** set `METRICS_ADDR=[::]:9090` and scrape `http://<service>.railway.internal:9090/metrics`
  from a service in the same project over the private network. Do not give port 9090 a public domain.
- **Docker Compose:** set `METRICS_ADDR=:9090` and let a Prometheus container in the same Compose
  network scrape `http://homelander:9090/metrics`. Do not add `9090` to `ports:`.
- **Your own server:** bind a private address, e.g. `METRICS_ADDR=10.0.0.5:9090` or `127.0.0.1:9090`.
