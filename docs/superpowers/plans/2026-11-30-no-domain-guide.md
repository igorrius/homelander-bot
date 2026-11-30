# Without your own domain: guide and setup warning — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tell people who run Homelander at home without a domain how to get a free stable `https`
address, and warn them in the admin panel and the log while `PUBLIC_URL` works only on this computer.

**Architecture:** One config method decides "local only" (`localhost` / `127.0.0.1` host). Startup
logs a warning from it; the admin site DTO carries it as `publicUrlLocal`; the Overview page shows a
yellow Alert linking to a new docs page (EN + UK).

**Tech Stack:** Go (stdlib `log/slog`), React + Mantine + react-i18next + vitest, VitePress docs.

**Spec:** `docs/superpowers/specs/2026-11-30-no-domain-guide-design.md`

## Global Constraints

- "Local only" = `PUBLIC_URL` host is exactly `localhost` or `127.0.0.1` (the hosts config already
  accepts with `http`). Nothing else changes in what `PUBLIC_URL` accepts.
- Docs page URLs: `https://igorrius.github.io/homelander-bot/no-domain` (EN) and
  `https://igorrius.github.io/homelander-bot/uk/no-domain` (UK).
- Every UI string in both `web/src/locales/en.json` and `uk.json` (CI checks parity).
- Docs in EN and UK (project rule: docs with every feature; README too).
- Never recommend Cloudflare Quick Tunnel for real use: random address that may change on restart.
- Branch `docs/no-domain-guide`, PR into `main` (main is PR-only).

## Review Focus

- `PUBLIC_URL=http://127.0.0.1:8080` → warning shown, same as `localhost` (Task 1 test).
- `PUBLIC_URL=https://localhost:8443` (https but still this computer) → warning shown (Task 1 test).
- `PUBLIC_URL=https://homes.example.com` or a `*.ts.net` address → no warning (Task 1 and 2 tests).
- UI in English → the Alert links to the EN page, in Ukrainian → `/uk/` page (Task 2 test).
- Alert coexists with the setup checklist on a fresh install (both rendered; Task 2 test).

---

### Task 1: "Local only" in config, warning at startup

**Files:**
- Modify: `internal/config/config.go` (method next to `parsePublicURL`)
- Modify: `cmd/homelander/main.go` (after config load, near the other startup `log.Warn`s)
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces: `func (c Config) PublicURLLocal() bool`; `const config.NoDomainDocsURL = "https://igorrius.github.io/homelander-bot/no-domain"`.

- [ ] **Step 1: Write the failing test** `TestPublicURLLocal` (table): `http://localhost:8080` → true,
  `http://127.0.0.1:8080` → true, `https://localhost:8443` → true, `https://homes.example.com` →
  false, `https://box.tail1234.ts.net` → false. Build each via the existing `mustLoad(t, required(...))`.
- [ ] **Step 2:** `go test ./internal/config -run TestPublicURLLocal` → FAIL (undefined method).
- [ ] **Step 3: Implement** `PublicURLLocal` (nil-safe: false when `PublicURL` is nil) and the const;
  have `parsePublicURL` reuse the same host check so the two never drift.
- [ ] **Step 4:** `go test ./internal/config` → PASS.
- [ ] **Step 5:** In `main.go`, when `cfg.PublicURLLocal()`:
  `log.Warn("PUBLIC_URL works only on this computer: residents cannot open registration and login links", "public_url", cfg.PublicURL.String(), "help", config.NoDomainDocsURL)`.
  Run `go build ./... && go vet ./...` → no output.
- [ ] **Step 6: Commit** `Config: warn at startup when PUBLIC_URL works only on this computer`.

### Task 2: Warning on the admin Overview

**Files:**
- Modify: `internal/httpapi/admin.go` (`writeSite`: add `"publicUrlLocal": h.api.Cfg.PublicURLLocal()`)
- Test: `internal/httpapi/pages_test.go` (or the file holding admin site tests)
- Modify: `web/src/api/types.ts` (`Site.publicUrlLocal?: boolean` — optional, the public `/site` DTO lacks it)
- Modify: `web/src/test/fixtures.ts` (`site.publicUrlLocal: false`)
- Modify: `web/src/pages/admin/OverviewPage.tsx` (new `LocalAddressAlert`, rendered above `SetupChecklist`)
- Modify: `web/src/locales/en.json`, `web/src/locales/uk.json` (`admin.overview.localUrl.{title,text,link}`)
- Test: `web/src/pages/admin/OverviewPage.test.tsx`

**Interfaces:**
- Consumes: `Config.PublicURLLocal()` from Task 1.
- Produces: JSON field `publicUrlLocal` on `GET /api/v1/admin/site`.

- [ ] **Step 1: Go test** `TestAdminSitePublicURLLocal`: the test env's `PUBLIC_URL` (check what
  `newAPIEnv` sets) → `json()["publicUrlLocal"]` equals the expected bool; if the env allows, flip it
  to `http://localhost:8080` and expect `true`.
- [ ] **Step 2:** `go test ./internal/httpapi -run TestAdminSitePublicURLLocal` → FAIL; add the field; → PASS.
- [ ] **Step 3: Web tests** in `OverviewPage.test.tsx`:
  - `'warns when the address works only on this computer'`: `mockApi({ ...adminRoutes, 'GET /admin/site': { body: { ...site, publicUrlLocal: true } } })`, render `/admin`;
    expect text `uk.admin.overview.localUrl.title` and a link named `uk.admin.overview.localUrl.link`
    with `href` `https://igorrius.github.io/homelander-bot/uk/no-domain`.
  - same with `i18n.changeLanguage('en')` → href `https://igorrius.github.io/homelander-bot/no-domain`.
  - `'no address warning for a public address'`: default fixture → `queryByText(uk.admin.overview.localUrl.title)` is null.
  - `'address warning and setup list together'`: `publicUrlLocal: true` and `'GET /admin/houses': { body: [] }` → both titles present.
- [ ] **Step 4:** `cd web && npx vitest run src/pages/admin/OverviewPage.test.tsx` → FAIL.
- [ ] **Step 5: Implement** `LocalAddressAlert` with `useSite()`: when `site.data?.publicUrlLocal`,
  a Mantine `Alert color="yellow" variant="light"` with title, one-paragraph text, and an external
  `Anchor` (`target="_blank"`, `rel="noreferrer"`) to the docs page; UK page when
  `i18n.language` starts with `uk`. Copy:
  - en: title "Residents can't open the site", text "PUBLIC_URL points to this computer, so registration and login links from the bot don't open on residents' phones. Get a free public address, for example with Tailscale Funnel.", link "How to get an address without a domain".
  - uk: title "Мешканці не відкриють сайт", text "PUBLIC_URL вказує на цей комп'ютер, тож посилання на реєстрацію та вхід із бота не відкриються на телефонах мешканців. Отримайте безкоштовну публічну адресу, наприклад через Tailscale Funnel.", link "Як отримати адресу без домену".
- [ ] **Step 6:** `npx vitest run`, `npm run typecheck`, `npm run lint` in `web/` → all pass; `go test ./...` → pass.
- [ ] **Step 7: Screenshots** of `/admin` with the warning at 1280 and 375 wide, light and dark
  (run the app with `PUBLIC_URL=http://localhost:8080`); check nothing overflows.
- [ ] **Step 8: Commit** `Web: Overview warns when PUBLIC_URL works only on this computer`.

### Task 3: Docs page "Without your own domain" (EN + UK) and links

**Files:**
- Create: `docs/no-domain.md`, `docs/uk/no-domain.md`
- Modify: `docs/.vitepress/config.mts` (both sidebars, "Install and run" group, after Railway: EN "Without your own domain", UK "Без власного домену")
- Modify: `docs/configuration.md`, `docs/uk/configuration.md` (`PUBLIC_URL` row: link to the page)
- Modify: `docs/deploy-docker.md`, `docs/uk/deploy-docker.md` ("What you need" and the "A tunnel" bullet in HTTPS: link)
- Modify: `docs/getting-started.md`, `docs/uk/getting-started.md` (HTTPS row: link)
- Modify: `README.md` (deploy table: a row "At home, no domain" → the page)

- [ ] **Step 1: Write `docs/no-domain.md`** with sections (content fixed by the spec):
  1. *Why an address is needed even with polling* — registration, login, admin panel, cabinet and
     MCP open in a browser from links the bot sends; `localhost` links don't open on a phone; the
     Overview warning.
  2. *Tailscale Funnel (recommended)* — free on the Personal plan, no open ports, stable
     `https://<machine>.<tailnet>.ts.net`; steps: install, log in, enable HTTPS and Funnel for the
     tailnet, `tailscale funnel --bg 8080`; set `PUBLIC_URL` to the shown address, `TRUST_PROXY=true`;
     notes: beta, public ports only 443/8443/10000, undisclosed bandwidth limit. Verify the exact CLI
     against https://tailscale.com/kb/1223/funnel before writing.
  3. *Cloudflare Tunnel (if you already have a domain on Cloudflare)* — named tunnel to
     `http://localhost:8080`, `PUBLIC_URL` = the hostname, `TRUST_PROXY=true`; Cloudflare does not give free domains.
  4. *Cloudflare Quick Tunnel — only to try things* — no account, random `trycloudflare.com`
     address that may change on restart; Cloudflare calls it a testing tool; don't use it for residents.
  5. *Or host it* — link to Railway.
  6. *Polling or webhook* — both work with a public address; polling stays simplest at home.
  Sources linked at the end (Tailscale Funnel docs, Cloudflare TryCloudflare docs).
- [ ] **Step 2: Write `docs/uk/no-domain.md`** — same content in Ukrainian, same anchors.
- [ ] **Step 3: Sidebar and links** as listed under Files.
- [ ] **Step 4:** `cd docs && npx vitepress build` (or the script in `.github/workflows/docs.yml`) → builds with no dead-link errors.
- [ ] **Step 5: Commit** `Docs: running without your own domain (Tailscale Funnel, Cloudflare), EN and UK`.
