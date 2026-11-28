# Releases and distribution — design

Design for issue #68. It builds on the
[version footer and credit design](2026-11-28-version-footer-and-credit-design.md) (#63). That
design reads the version from build-time ldflags: a `VERSION` tag (optional), then the commit, then
`dev`. This design sets `VERSION` from a release tag, so the footers show the tag without further
changes.

## Intent

Homelander is open source, and other communities should be able to run it without building it
themselves. Today every merge to `main` deploys a commit to the owner's Railway project. Nothing is
tagged, there are no release notes and no published images. This design adds:

- releases that the owner cuts by hand;
- a signed, multi-platform image and binaries for each release;
- a way for a community's admins to learn about a new release and upgrade to it.

## Goals

- The owner cuts a release from the GitHub UI: a tag `vX.Y.Z`, with notes that GitHub generates and
  the owner edits.
- Publishing a release triggers a workflow. It builds and publishes:
  - a container image to GHCR for `linux/amd64` and `linux/arm64`;
  - binaries for `linux/amd64`, `linux/arm64` and `darwin/arm64`;
  - `compose.yaml`, `.env.example` and `SHA256SUMS` as release files.

  The image is signed, and the checksums file is signed too.
- A release build shows its tag in the footers (#63).
- Admins see in the admin panel when a newer release exists, with a link to its notes. A community
  can turn the check off.
- A community can run Homelander with Docker Compose on its own server (including a Raspberry Pi),
  or on Railway from the published image.
- `.env.example` is the single, documented list of every environment variable. CI keeps it in sync
  with the code.

## Non-goals

- **Changing how the owner's community deploys.** The owner's Railway project keeps building from
  `main` on every merge (owner's decision). Its footer shows the commit, not a tag, and it gets no
  update hint.
- Automatic upgrades, whether pulled by the app or done by Watchtower-style tools. Upgrading stays
  an admin's deliberate step.
- Rolling back to an older version without restoring the database. Migrations only move forward.
- Windows binaries, Homebrew, apt and other package managers.
- Images built from `main` (`edge`, `nightly`).
- Release automation such as release-please, conventional-commit enforcement or a committed
  `CHANGELOG.md`.

## Anti-goals

- A community picking up untested code because `latest` follows `main`. `latest` is the newest
  release only.
- A minor-line tag (`0.3`) jumping to a version that needs admin action. Anything that needs admin
  action raises the minor version.
- The update check sending anything about the community to GitHub. It sends an anonymous request,
  with no community name, domain or user data.
- Secrets in the repository or the workflow. Signing is keyless, and the registry uses the
  workflow's own token.
- A release published from a commit that is not on `main` or whose checks fail.

## Constraints

- `main` is protected, and only the owner merges. The owner is also the only person who cuts
  releases.
- The repository is public. No real addresses, phones, domains or tokens go into examples, docs or
  release files.
- The binary is a single static Go binary (`CGO_ENABLED=0`) with the web app embedded. The image is
  distroless `static-debian12:nonroot`, which is multi-arch.
- SQLite with one writer means one instance per community, and migrations only move forward.
- Backups (#26, merged in #69) exist: `BACKUP_*` variables, the `homelander backup`/`restore`
  commands, and `docs/backups.md`.

## Approaches

**Whose deployment follows releases** (owner's choice of two)

- **The owner's `main` deploys as today; releases are for other communities — chosen.** It keeps
  what works. The owner's community stays the first to see every change.
- *Dropped:* everyone, the owner included, deploys only released images. Every change would wait
  for a release.

**How a release is cut** (owner's choice of two)

- **By hand in the GitHub UI, with generated notes — chosen.** The owner already merges every PR,
  so one more button now and then costs little. It needs no change to how PR titles are written.
- *Dropped:* release-please. It needs strict `feat:`/`fix:` PR titles; today's titles are mixed,
  and a wrong title yields a wrong version and wrong notes. It also adds a bot and a committed
  changelog.

**How admins learn about a release** (owner's choice of two)

- **A hint in the admin panel, next to the #63 version footer, with a switch to turn it off —
  chosen.** Community admins rarely watch GitHub.
- *Dropped:* documentation only ("watch releases on GitHub"). Most admins would never see a
  release.

**Where other communities run it** (owner's choice of two)

- **Railway from the image, plus Docker Compose on their own server — chosen.** Compose is the most
  likely path for another community, and it is what makes the arm64 image useful.
- *Dropped:* Railway from the image only.

**My calls, presented to the owner without objection:**

- GHCR as the registry rather than Docker Hub. It is free for public repositories, sits next to
  the code, and the workflow pushes with `GITHUB_TOKEN`.
- Cosign keyless signing rather than a stored key. There is no secret to keep or rotate.
- Cross-compiling in the Dockerfile rather than QEMU emulation. It is faster, and Go needs no
  emulation without CGO.

## Design

### Versioning

- Semver tags with a `v` prefix: `v0.1.0`, `v0.1.1`, `v0.2.0`. The image tags have no `v`.
- **While the major version is 0:**
  - **Minor** goes up for new features, or for anything an admin must act on: a new required
    variable, a changed default, a removed feature, a data change worth a backup.
  - **Patch** is for fixes only. Upgrading within a minor line never needs admin action.
- `v1.0.0` is a separate decision for the owner later.
- The first release is `v0.1.0`, cut once this design and #63 are built.
- **Pre-releases** (`v0.4.0-rc.1`) are allowed: the owner ticks "Set as a pre-release". They
  publish only their exact image tag, never `latest` or `0.4`, and the update check ignores them.

### Cutting a release (owner's checklist, `docs/releasing.md`)

1. Make sure `main` is green and deployed on the owner's own community, and that nothing urgent is
   open.
2. Go to **Releases → Draft a new release**.
   - **Tag:** new, `vX.Y.Z`. **Target:** `main`.
   - Press **Generate release notes**.
3. Edit the notes.
   - Put an **Upgrade notes** section at the top: new or changed variables, anything an admin must
     do, and "back up first" when the release migrates data.
   - Leave the generated PR list below it.
4. **Publish.** The release workflow does the rest.

**If the workflow fails:**

- Delete the GitHub release and, as an admin bypass, its tag.
- Fix the problem, then cut the **next patch** (`v0.3.2`). A version number is never reused, even
  when its tag is deleted, because its exact image tag may already be in GHCR.
- The moving tags (`0.3`, `latest`) are pushed only after everything else succeeds (see the
  promote job), so a failed release never reaches Compose users.

**One-time setup** (also in `docs/releasing.md`):

- After the first release, make the GHCR package public (**Package settings → Change visibility**)
  and confirm it is linked to the repository.
- Add a tag ruleset `protect-release-tags` for `v*`: only admins may create tags, and nobody may
  update or delete them. A failed release that needs its tag deleted is the exception: the owner
  deletes it as an admin bypass.

**Grouping the notes.** `.github/release.yml` (GitHub's notes configuration) sorts the generated PR
list into **Features**, **Fixes**, **Docs** and **Other** by PR label. My call: use the existing
`type:feature`/`enhancement`, `type:bug`/`bug` and `type:docs`/`documentation` labels, plus a new
`skip-changelog` label for PRs to leave out. This
only sorts the list, and an unlabelled PR lands in **Other**.

### Release workflow (`.github/workflows/release.yml`)

- **Trigger:** `release: types: [published]`.
- **Permissions:** `contents: write` (release files), `packages: write` (GHCR), `id-token: write`
  (keyless signing), `attestations: write`.

**Jobs, in order:**

1. **guard**
   - Checks that the tag matches `^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`.
   - Checks that the tagged commit is an ancestor of `origin/main` (`git merge-base --is-ancestor`).
   - Fails otherwise. It does not delete anything; the owner fixes it by hand.
2. **checks**
   - Calls `ci.yml` as a reusable workflow. `ci.yml` gains a `workflow_call` trigger and changes
     nothing else.
   - The tagged commit has already passed CI on `main`. This re-run guards against a tag on an old
     commit or on a broken toolchain update.
3. **image** (needs guard and checks)
   - `docker/metadata-action` computes only the exact tag (`type=semver,pattern={{version}}`, e.g.
     `0.3.1`). The moving tags come later, in the promote job.
   - It also sets the OCI labels, including `org.opencontainers.image.source`, which links the
     GHCR package to the repository.
   - `docker/build-push-action` builds `linux/amd64,linux/arm64` and pushes to
     `ghcr.io/igorrius/homelander-bot`. My call: the image name follows `github.repository`, so a
     fork publishes to its own namespace.
     - Build args: `VERSION=<tag>` and `COMMIT=<sha>`.
     - `provenance: mode=max` and `sbom: true`.
   - `cosign sign --yes ghcr.io/igorrius/homelander-bot@<digest>`, signed by digest, keyless
     through GitHub OIDC.
4. **files** (needs guard and checks)
   - Builds the web app once, then `go build` for `linux/amd64`, `linux/arm64` and `darwin/arm64`
     with the same ldflags as the image.
   - Each binary is packed as `homelander_<version>_<os>_<arch>.tar.gz` with `LICENSE` and
     `README.md`.
   - `compose.yaml` is rendered from `deploy/compose.yaml`, with the image pinned to the release's
     minor line (see Docker Compose). `.env.example` is copied as is.
   - `SHA256SUMS` covers every file above.
   - `cosign sign-blob --yes --bundle SHA256SUMS.sigstore.json SHA256SUMS`.
   - Everything is uploaded to the release with `gh release upload`.
5. **promote** (needs image and files)
   - My call, so that a half-failed release never moves a tag users follow.
   - Points the moving tags at the signed digest: `{{major}}.{{minor}}` (e.g. `0.3`) and `latest`,
     for example with `docker buildx imagetools create`.
   - Skipped for pre-releases (see Versioning). `{{major}}` alone (`0`) is not published while the
     major version is 0.
   - The signature is on the digest, so the moving tags verify without signing again.

**Dockerfile changes** (one Dockerfile for both Railway's `main` build and the release):

- The `web` and `go` stages run on `--platform=$BUILDPLATFORM`. The `go` stage builds with
  `GOOS=$TARGETOS GOARCH=$TARGETARCH`. Only the final distroless stage is per-platform.
- The version arguments:
  - `ARG VERSION` and `ARG COMMIT`, both empty by default.
  - #63's design already adds `ARG VERSION` and `ARG RAILWAY_GIT_COMMIT_SHA`. My call: the ldflags
    take `COMMIT`, falling back to `RAILWAY_GIT_COMMIT_SHA`, so Railway keeps working unchanged.
  - Whichever of #63 and this design is built second reconciles them. The result must be: a
    Railway build gets the commit and no tag, and a release build gets both.

**Rolling out the Dockerfile change.** Every merge to `main` deploys to the owner's live
community, and there is no staging environment. My call:

- The Dockerfile change goes in its own first PR. BuildKit, which Railway's builder uses, fills in
  `BUILDPLATFORM`, `TARGETOS` and `TARGETARCH`. The `ARG`s are declared **without** defaults: a
  default overrides BuildKit's value and puts an amd64 binary into the arm64 image. If they are
  empty, Go builds for the machine it runs on, which is the safe default.
- The owner watches that one Railway deploy, checks `/healthz` and the footer commit, and reverts
  the PR if the build fails.

**`ci.yml`:**

- Gains `workflow_call:`.
- The `docker` job builds both platforms without pushing, so a change that breaks arm64 is caught
  in the PR, not at release time.

**Verifying a release** (documented in `docs/releasing.md` and the deploy docs):

```bash
cosign verify ghcr.io/igorrius/homelander-bot:0.3.1 \
  --certificate-identity-regexp '^https://github.com/igorrius/homelander-bot/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

`gh attestation verify` covers the provenance. `cosign verify-blob` with the bundle checks
`SHA256SUMS`, and `sha256sum -c SHA256SUMS` checks the files.

### Update hint in the admin panel

- **When it runs:**
  - only when the running build has a release tag (`buildinfo.Version` parses as semver without a
    pre-release part);
  - and only when `RepoURL` is a `https://github.com/<owner>/<repo>` URL.

  The owner's `main` build has no tag, so it never checks.
- **Switch:** `UPDATE_CHECK_DISABLED=true` turns it off. It follows the `BACKUP_DISABLED` pattern
  and defaults to `false`, so the check is on.
- **What it does:**
  - Calls `GET https://api.github.com/repos/<owner>/<repo>/releases/latest` once shortly after
    start, then every 24 hours. That endpoint skips drafts and pre-releases.
    - The request is unauthenticated, with a 10 s timeout.
    - The `User-Agent` is `homelander/<version>`, and nothing else is sent.
  - Keeps the newest `tag_name` and `html_url` in memory, with nothing in the database.
  - Failures are logged at debug level and keep the last good answer. The hint simply doesn't
    show.
- **What admins see:**
  - The newest release is exposed only to admins, as `update: { version, url }` or `null`. My
    call: put it on an admin-only endpoint rather than on the public `GET /api/v1/site`; the
    builder picks the shape.
  - When the latest version is newer than the running one, the admin footer from #63 adds
    `· v0.4.0 available` (translated, uk/en), linking to the release page in a new tab.
  - Residents and guests never see it.
- **Not in scope:** notifying admins in Telegram about new releases. A later issue can add it
  through the notification labels if the owner wants.

### `.env.example` as the reference

- It stays at the repository root, as today, and remains the one documented list: every variable
  the binary reads, with comments on purpose, format, default and whether it is required. It
  contains placeholders only.
- **It must work as a starting `.env` for Compose** as well as for local development. My call:
  - `DATABASE_PATH` becomes a commented line. The code's default (`./data/homelander.db`) and the
    image's `ENV DATABASE_PATH=/data/homelander.db` then each apply where they should, instead of
    the image depending on its working directory being `/`.
  - The other values stay as they are; `make run` keeps working.
  - `PUBLIC_URL` and the bot token are placeholders that must be replaced, and the header says
    so.
- **New entries:**
  - `UPDATE_CHECK_DISABLED`;
  - a short header that says the file serves both local development and production (Compose
    copies it to `.env`);
  - a line per variable on whether it is required, where that is not already stated.
- **The sync test.** A Go test in `internal/config` fails when the code and the file disagree:
  - a variable the binary reads is missing from `.env.example` (commented `# NAME=` and
    uncommented `NAME=` lines count the same);
  - or the file lists a variable the binary doesn't read.

  "The binary" includes variables read outside `internal/config`, such as `BACKUP_AGE_IDENTITY`
  in the restore command. `PORT` (set by the platform) is listed too, with a note.

  My call: `config` exports the list of known names. The loader uses it, and code outside
  `config` that reads a variable directly takes the name from the same list, so no reading code
  has to change shape. How the test enforces that is left to the builder; a grep over `os.Getenv`
  / `LookupEnv` call sites is acceptable.
- The file is attached to every release as is.

### Docker Compose (`deploy/compose.yaml`, `docs/deploy-docker.md`)

- **`deploy/compose.yaml`:**
  - one service, `homelander`;
  - `image: ghcr.io/igorrius/homelander-bot:0.3` (the release workflow writes the minor line into
    the attached copy; the file in the repository says `latest`);
  - `env_file: .env`;
  - a named volume `homelander-data` mounted at `/data`. A new named volume takes the image's
    `nonroot` ownership, so no `RUN_UID` trick is needed;
  - `ports: "8080:8080"` and `restart: unless-stopped`.

  It has no healthcheck, because the distroless image has no shell or curl. My call: leave it out
  rather than add a `healthcheck` subcommand. The builder may add one if it is trivial.
- **`docs/deploy-docker.md`**, for a Linux server or a Raspberry Pi:
  - download `compose.yaml` and `.env.example` from the release, then `cp .env.example .env` and
    fill it in;
  - **HTTPS.** `PUBLIC_URL` must be https except for localhost. The doc says this plainly and
    shows a reverse proxy (Caddy) or a tunnel in a few lines, without recommending a provider.
    Polling mode needs no inbound webhook. `TRUST_PROXY=true` goes behind a proxy;
  - the bot setup steps link to `telegram-bot-setup.md`, and the first-admin steps link to the
    existing Railway doc's steps 8–9 (or those steps move to a shared page; the builder picks);
  - backups link to `docs/backups.md`;
  - the image is verified with `cosign verify` (optional).
- **Binaries without Docker:** a short section in the same doc. Unpack, put a `.env` next to the
  binary, and run it (or use systemd, which `docs/backups.md` already sketches).

### Railway from the image

- `docs/railway.example.ts` offers two sources, chosen by one constant:
  - `source: "github"`: builds `main` from the repository. This is the owner's setup, and the
    default stays as today so the owner's local copy keeps its meaning.
  - `source: "image"`: runs `ghcr.io/igorrius/homelander-bot:<tag>` with an `imageTag` constant
    (for example `"0.3"`).
- How the Railway SDK expresses an image source, and whether Railway's own image auto-update
  feature should be used, is left to the builder. If auto-update is used, it may follow only the
  minor line, never `latest`.
- **`docs/deploy-railway.md`:**
  - opens with the choice: "from a release (recommended for a new community)" or "from `main`
    (follows development)";
  - its **Updating** section splits the same way. For an image source: read the release's upgrade
    notes, take a backup, change `imageTag`, then `railway config plan` and `railway config
    apply`.

### Upgrading (one section, linked from both deploy docs and the release notes template)

1. Read the upgrade notes of every release between yours and the new one.
2. Take a backup (`docs/backups.md`).
3. **Within a minor line:** `docker compose pull && docker compose up -d` (Compose), or redeploy
   (Railway).
   **To a new minor:** change the tag first, then do the same.
4. Check `/healthz` and the admin footer's version.
5. **Going back** means restoring the backup taken in step 2, then running the older image.
   Starting an older image on a migrated database is not supported.

### README

A short **Run it** section points to `deploy-docker.md`, `deploy-railway.md` and the Releases page.

## Left to the builder

- **Order** (my call):
  1. The Dockerfile change (its own PR, see above).
  2. The release workflow, Compose, the Railway image source, docs and the `.env.example` sync.
     These need only the `VERSION`/`COMMIT` build args, not #63.
  3. The update hint, **after #63 is merged**, because it lives in #63's admin footer and uses
     its `buildinfo`.
  4. The first release `v0.1.0`, after all of the above (with `v0.1.0-rc.1` before it).
- The exact YAML of the workflows and the action versions (pinned to the majors that `ci.yml`
  already uses where they overlap).
- The shape of the admin endpoint that carries `update`, and the footer markup within the text
  above.
- How `config` exposes its variable list for the sync test.
- Railway SDK syntax for an image source.
- Whether the Railway first-admin steps move to a shared page.
- Tests:
  - the version comparison (newer, equal, older, pre-release ignored, no tag means no check);
  - the update checker against a fake GitHub server (success, error keeps the old value, disabled);
  - the admin-only exposure;
  - the `.env.example` sync test.

  The release workflow is checked by cutting `v0.1.0-rc.1` as a pre-release before `v0.1.0`.
