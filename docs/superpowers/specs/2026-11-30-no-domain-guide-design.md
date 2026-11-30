# Running without your own domain: guide and setup hint (design)

Short design, approved by the owner on 2026-11-30.

## Intent

Someone runs Homelander on a home server or an always-on laptop, with polling and no public
domain. Polling only removes Telegram's need to reach the server; residents and admins still open
the site: registration (`/register`), login, the admin panel, the cabinet and MCP all work through
links the bot hands out. With `PUBLIC_URL=http://localhost:8080` those links lead nowhere on a
resident's phone.

The owner first considered a "bot only" mode (registration in a Telegram Mini App or an HTML
widget, approval in the bot) and rejected it: it is a second registration path, a hosted page to
pin and check, and branches wherever the bot sends a link, all maintained forever for a rare case.
Someone who needs the system will get an address. So we tell them how, for free, and warn them
when they have not.

## Goals

- A docs page, EN and UK, "Without your own domain": how to get a stable public `https` address
  for a home server at no cost, and what to put in `PUBLIC_URL` and `TELEGRAM_UPDATES`.
- The admin panel's Overview warns when `PUBLIC_URL` points at this computer only, and links to
  that page. The same warning goes to the log at startup.

## Non-goals

- A bot-only mode: registration in the bot, Mini App, widgets, approving applications in the bot.
- A first-run wizard.
- Changing what `PUBLIC_URL` accepts.

## Anti-goals

- Recommending a setup whose address changes on restart for real use (Cloudflare Quick Tunnel):
  the bot hands out links and the webhook is registered at that address.

## Approaches

1. **Bot-only mode** (registration via a Mini App on GitHub Pages and `sendData`, or via a Telegram
   HTML widget). Rejected by the owner: too much to maintain for a rare case. A spike also showed
   `sendWidget` refused with `INPUT_MEDIA_WIDGET_NOT_ALLOWED` for the dev bot in a private chat,
   so widgets are not usable yet anyway.
2. **Docs plus a hint at setup — chosen.** No new runtime behaviour beyond a warning.
3. **Allow plain `http` on a LAN address.** Does not help: the session cookie is
   `__Host-session` with `Secure`, so browsers will not keep it on `http://192.168.…`, and
   residents are not on the LAN anyway.

## Design

### Docs page

`docs/no-domain.md` and `docs/uk/no-domain.md`, in the "Deploy" sidebar group next to Docker Compose
and Railway (both locales). Content:

- **Why an address is needed** even with polling: what in Homelander opens in a browser.
- **Tailscale Funnel — recommended.** Free (Personal plan), no open ports, stable
  `https://<machine>.<tailnet>.ts.net`. Steps: install Tailscale, enable Funnel, publish the local
  port on 443, set `PUBLIC_URL` to the ts.net address. Notes: Funnel is beta, public ports are only
  443/8443/10000, traffic has a bandwidth limit Tailscale does not publish.
- **Cloudflare Tunnel — if you already have a domain on Cloudflare.** A named tunnel to the local
  port, `PUBLIC_URL` = the hostname. Cloudflare does not give out free domains.
- **Cloudflare Quick Tunnel — only to try things.** No account, but a random `trycloudflare.com`
  address that may change when `cloudflared` restarts; Cloudflare itself calls it a testing tool.
- **Or host it**: link to the Railway page.
- **Polling or webhook**: with any public address both work; polling stays the simplest at home.

`configuration.md` (`PUBLIC_URL`, `TELEGRAM_UPDATES`), `deploy-docker.md` and `getting-started.md`
link to the page where they mention a domain or the address (both locales).

### Warning in the admin panel and the log

- "Only this computer" means the `PUBLIC_URL` host is `localhost` or `127.0.0.1` — the only hosts
  that config accepts with `http` today.
- The admin site DTO (`writeSite` in `internal/httpapi/admin.go`) gains a boolean, e.g.
  `publicUrlLocal`. The Overview page shows a yellow `Alert` like the existing setup one: "Residents
  can't open the site: its address works only on this computer", with a link to the docs page
  (EN or UK by the UI language). uk + en locale keys.
- At startup `cmd/homelander` logs one `Warn` with the same meaning and the docs link.

## Left to the builder

- Exact wording, the docs link base (the docs site URL already used elsewhere in the web app or
  `buildinfo`), field name, placement of the Alert on the Overview.
- Tests: config/DTO flag, Overview renders the Alert only when the flag is set, i18n key parity.
- Screenshots of the Overview with the warning at 1280 and 375, light and dark, per the project's
  UI rule.
