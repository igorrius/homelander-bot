# Railway template Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A published Railway marketplace template that installs Homelander from the release image, plus a "Deploy on Railway" button and docs that lead with it.

**Architecture:** The template lives in the owner's Railway workspace (built in the Railway UI, not in the repo). The repo gets the button, docs (EN + UK) and a release-checklist step.

**Tech Stack:** Railway template composer, ghcr.io release image, VitePress docs.

**Spec:** `docs/superpowers/specs/2026-11-30-railway-template-design.md`

## Global Constraints

- Image `ghcr.io/igorrius/homelander-bot:0.1`; never `latest`.
- Price wording only: first 30 days free, then $5 a month (Hobby), check railway.com/pricing for current prices.
- Secrets are never typed by Claude: the owner pastes the bot token in the test deploy.
- Every doc change in both `docs/` (EN) and `docs/uk/` (UK).

## Review Focus

- A deployer who skips `/setprivacy` → Disable: the overview and the variable description must say it before Deploy.
- A deployer who types the phone without `+380`: `DEFAULT_PHONE_REGION=UA` reads it; the description shows `+380…`.
- A Free-plan deployer: the service sleeps and scheduled backups stop; docs say Hobby is needed after the trial.
- A new minor release: new deployers still get `0.1` until the template's tag is changed (releasing.md step).
- Auto updates not carried by the template: the overview tells the deployer how to turn them on.

---

### Task 1: Build the template in Railway

- [ ] Open railway.com/workspace/templates in a separate Chrome window → New Template.
- [ ] Service from Docker image `ghcr.io/igorrius/homelander-bot:0.1`, named `homelander`; variables per the spec table; volume at `/data`; public HTTP networking on 8080; healthcheck `/healthz`; image auto-updates if offered.
- [ ] Icon: `web/public/icon-512.png`. Overview: English, Railway's suggested structure.
- [ ] Create the template; record its code and URL.

### Task 2: Test deploy

- [ ] Deploy from the template URL; the owner pastes a dev bot token and a phone.
- [ ] Check: deploy succeeds, `https://<domain>/healthz` → `{"status":"ok"}`, logs show `listening`, the bot answers Start, admin login works, auto-update setting state noted.
- [ ] Fix the template if anything fails; ask the owner before deleting the test project.

### Task 3: Publish

- [ ] Publish the template to the marketplace (owner's OK given in chat).

### Task 4: Repo docs

**Files:** `README.md`, `README.uk.md`, `docs/deploy-railway.md`, `docs/uk/deploy-railway.md`, `docs/upgrading.md`, `docs/uk/upgrading.md`, `docs/releasing.md`, `docs/index.md` / `docs/uk/index.md` if they list install paths.

- [ ] Button `[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/<code>?utm_medium=integration&utm_source=button&utm_campaign=homelander)` in both READMEs.
- [ ] `deploy-railway.md`: new first section "One click (template)"; existing steps become "Advanced: infrastructure as code".
- [ ] `upgrading.md`: Railway template → change the image tag in service Settings → Source.
- [ ] `releasing.md`: on a new minor, change the template's image tag.
- [ ] `npm run docs:build` (or the repo's docs build) passes; commit; open PR.
