# Railway template: one-click install

## Why

The minimal setup is ready to show to neighbouring buildings. Today a Railway install takes nine
steps with the CLI and `railway.ts`, which a neighbour's admin will not do. A published Railway
template turns it into a "Deploy on Railway" button in the README: paste the bot token and a phone,
press Deploy. The coming Ukrainian presentation points to that button. Publishing the template on
the marketplace also returns part of the hosting cost through Railway's template kickbacks.

## Goals

- A published Railway marketplace template "Homelander" that installs a working community with two
  inputs: `TELEGRAM_BOT_TOKEN` and `BOOTSTRAP_ADMIN_PHONE`.
- A "Deploy on Railway" button in `README.md` and `README.uk.md`.
- Docs (EN + UK) lead with the template; the `railway.ts` path stays as the advanced option.

## Non-goals

- Automating template updates from the release workflow.
- Any change to how the owner's own community deploys (it keeps building `main`).

## Anti-goals

- Neighbours running unreleased code from `main`.
- Quoting prices we do not control as facts: docs say "first 30 days free, then $5 a month (the
  Hobby plan), check railway.com/pricing for current prices", and nothing more precise.

## Approaches

- **Release image `ghcr.io/igorrius/homelander-bot:0.1` — chosen.** No build, starts in seconds,
  no GitHub connection needed. Railway's image auto-updates support ghcr.io; on the floating minor
  tag `0.1` Railway redeploys when the release workflow moves the tag, so patches arrive by
  themselves. A new minor is a deliberate change of the tag in the service settings.
- *Dropped:* a release branch built by Railway. Needs a build per house and GitHub access, and
  every push would reach every house at once, minor releases included.
- *Dropped:* `latest`. It jumps minors, which may need action (the releases design forbids it).

## The template

One service `homelander`, source image `ghcr.io/igorrius/homelander-bot:0.1`:

- volume mounted at `/data`;
- public HTTP domain on port 8080 (Railway-generated `*.up.railway.app`);
- healthcheck `/healthz`, one replica;
- image auto-updates on, night window, if the template keeps that setting; otherwise the overview
  tells the deployer to turn it on.

Variables:

| Variable | Value |
|---|---|
| `TELEGRAM_BOT_TOKEN` | deployer fills in; description points to @BotFather and `/setprivacy` → Disable |
| `BOOTSTRAP_ADMIN_PHONE` | deployer fills in; the first admin's phone, `+380…` |
| `APP_SECRET` | `${{secret(64, "abcdef0123456789")}}` |
| `TELEGRAM_WEBHOOK_SECRET` | `${{secret(64, "abcdef0123456789")}}` |
| `PUBLIC_URL` | `https://${{RAILWAY_PUBLIC_DOMAIN}}` |
| `TELEGRAM_UPDATES` | `webhook` |
| `TRUST_PROXY` | `true` |
| `RAILWAY_RUN_UID` | `0` (Railway volumes belong to root) |
| `DATABASE_PATH` | `/data/homelander.db` |
| `DEFAULT_LOCALE` | `uk` |
| `DEFAULT_PHONE_REGION` | `UA` |

Icon: the project logo, square, transparent. Overview (English, marketplace audience) follows
Railway's suggested structure and links to the docs' first steps.

## Repository changes

- `README.md`, `README.uk.md`: the button and a one-line price note.
- `docs/deploy-railway.md`, `docs/uk/deploy-railway.md`: a new first section "One click (template)":
  BotFather, Deploy, first admin, backups; the current steps become "Advanced: infrastructure as
  code".
- `docs/upgrading.md` (+ UK): Railway from the template moves to a new minor by changing the image
  tag in the service settings.
- `docs/releasing.md`: on a new minor release, change the template's image tag.

## Verification

A test deploy from the template in the owner's account with a dev bot (the owner types the token):
the service starts, `/healthz` answers, the bot answers Start, the first admin logs in. Then the
test project is removed (with the owner's OK) and the template is published.

## Left to the builder

The overview wording, the icon rendering, the exact docs layout.
