# Getting started

From nothing to a working community in about half an hour.

## What you need

- **A Telegram bot.** Create it in [@BotFather](https://t.me/BotFather) with `/newbot`, then turn
  privacy mode off (`/setprivacy` → **Disable**) so the bot sees group messages.
- **A place to run it.** Any 64-bit Linux machine with Docker (a VPS, a home server, a Raspberry Pi
  4/5), or a Railway account for the one-click install.
- **A public HTTPS address.** Residents open login and registration links from Telegram. A reverse
  proxy such as Caddy, or a tunnel for a machine behind NAT, gives you one; with no domain of your
  own, see [Without your own domain](no-domain.md).
- **Your phone with Telegram.** Its number becomes the first admin.

## Choose how to run it

| | [Docker Compose](deploy-docker.md) | [Railway, one click](deploy-railway.md#one-click) |
|---|---|---|
| Where | Your own server or a Raspberry Pi | Railway's cloud |
| HTTPS | You put Caddy or a tunnel in front | Railway gives a domain |
| Updates | `docker compose pull && docker compose up -d` | Patches install by themselves |
| Cost | Your hardware | 30 days free, then $5 a month ([details](deploy-railway.md#cost)) |

Each [release](https://github.com/igorrius/homelander-bot/releases) also has a single binary for
Linux (`amd64`, `arm64`) and macOS (`arm64`), with the web app built in. See
[Without Docker](deploy-docker.md#without-docker).

## The short version (Docker)

```bash
mkdir ~/homelander && cd ~/homelander
# download compose.yaml and env.example from the newest release into this folder
cp env.example .env && chmod 600 .env
# fill in APP_SECRET, PUBLIC_URL, TELEGRAM_BOT_TOKEN, BOOTSTRAP_ADMIN_PHONE, TRUST_PROXY
docker compose up -d
```

Then:

1. Open your bot in Telegram, press **Start** and **Share my phone number** from the phone in
   `BOOTSTRAP_ADMIN_PHONE`. You are now the first admin.
2. Open `https://<your address>/login`, enter the phone; the code arrives in the bot.
3. Follow [First steps](guide/index.md) in the admin guide: name the community, add the houses,
   connect the chats, and pin the registration link.

Every variable is explained in [Configuration](configuration.md).

## After that

- Turn on encrypted [backups](backups.md) and keep a copy off the machine.
- Watch releases on GitHub (**Watch → Custom → Releases**) and read [Upgrading](upgrading.md).
- Optionally, connect an [AI agent](mcp.md) to design the home page.

## Something is wrong?

- `https://<your address>/healthz` should answer `{"status":"ok"}`.
- The log line `listening … version=v0.x.y` shows the app started and its version.
- The bot is silent in groups: privacy mode is still on, or the bot joined before you turned it off.
  Remove it from the group and add it again. See [Telegram bot setup](telegram-bot-setup.md).
- More symptoms and fixes: [Railway → When something is wrong](deploy-railway.md#when-something-is-wrong).
