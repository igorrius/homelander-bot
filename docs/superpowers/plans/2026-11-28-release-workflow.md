# Release workflow, Compose and docs Implementation Plan (stage 2)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Publishing a GitHub release builds, signs and publishes the image and release files.
Communities can run Homelander with Compose or on Railway from the image. `.env.example` is
checked against the code.

**Architecture:**

- A minimal `internal/buildinfo` (the "Build info" part of #63's design) receives `VERSION` and
  `COMMIT` through ldflags from the Dockerfile, the Makefile and the release workflow.
- A new `release.yml` runs these jobs: guard → checks (`ci.yml` reused) → image + files → promote.
- The docs and the Compose file use only the published artifacts.

**Tech Stack:** Go 1.27, GitHub Actions (`docker/*` v7-era actions, `sigstore/cosign-installer`),
GHCR, the Railway IaC SDK (`image()` with `autoUpdates`).

**Spec:** `docs/superpowers/specs/2026-11-28-releases-and-distribution-design.md`, stage 2 of
"Left to the builder → Order". The #63 design
(`2026-11-28-version-footer-and-credit-design.md`) covers `buildinfo`.

## Global Constraints

- **Image:** `ghcr.io/${{ github.repository }}`. The release adds the tags `X.Y.Z`, then `X.Y` and
  `latest` (promote job only, not for pre-releases). Never a tag `X` while the major version is
  0.
- **Release tag pattern:** `^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`. The tagged commit must be an
  ancestor of `origin/main`.
- **Platforms:** the image is built for `linux/amd64,linux/arm64`. Binaries are built for
  `linux/amd64`, `linux/arm64` and `darwin/arm64`, named
  `homelander_<version-without-v>_<os>_<arch>.tar.gz`, each containing `homelander`, `LICENSE` and
  `README.md`.
- **Release files:** `compose.yaml` (image pinned to `X.Y`), `.env.example`, `SHA256SUMS` and
  `SHA256SUMS.sigstore.json`.
- **Signing:** keyless cosign on the image digest, and `cosign sign-blob --bundle` for
  `SHA256SUMS`. `provenance: mode=max` and `sbom: true`.
- **ldflags:**
  - `-X github.com/igorrius/homelander-bot/internal/buildinfo.Version=<tag>`;
  - `-X github.com/igorrius/homelander-bot/internal/buildinfo.Commit=<sha>`;
  - the Dockerfile takes `COMMIT`, falling back to `RAILWAY_GIT_COMMIT_SHA`.
- **Nothing real in the repository:** no addresses, phones, domains or tokens. Placeholders only.
- **Out of scope:**
  - `UPDATE_CHECK_DISABLED` comes in stage 3, with the code that reads it, so the sync test stays
    true.
  - The footers and the `/site` `build` field belong to #63.

## Review Focus

- **The Railway `main` build.** It has `RAILWAY_GIT_COMMIT_SHA` and no `VERSION`, so the startup
  log must show the short commit, not `dev`. Pinned by the `buildinfo` test (commit only → short
  SHA) and a local `docker build --build-arg RAILWAY_GIT_COMMIT_SHA=…` check.
- **`go build` without ldflags in a git checkout (`go run`, tests).** It must fall back to
  `vcs.revision`, never panic. Pinned by the fallback test using an injected read function.
- **A variable added to `config` but not to `.env.example`, or the reverse.** The test must fail
  and name the variable. Pinned by the sync test.
- **A pre-release (`v0.1.0-rc.1`).** It must publish only its exact tag. Pinned by the promote
  job's `if` and checked by cutting the rc after merge.
- **`.env.example` copied verbatim into Compose.** The container must use `/data/homelander.db`.
  Pinned by commenting `DATABASE_PATH` and a local `docker compose config` check.

---

### Task 1: Build info, version in the build, startup log

**Files:**
- Create: `internal/buildinfo/buildinfo.go`, `internal/buildinfo/buildinfo_test.go`
- Modify: `Dockerfile` (args and ldflags), `Makefile` (`build` ldflags), `cmd/homelander/main.go`
  (log the version)

**Interfaces:**
- Produces: `var Version, Commit string` (ldflags targets), `const DefaultRepoURL`, `var RepoURL`,
  `func Display() string`, and `func FullCommit() string` (the commit, with the `vcs.revision`
  fallback).

- [ ] **Test** `TestDisplay`, table-driven over `(version, commit, vcs)`:
  - `("v0.3.1", "abc…", "")` gives `"v0.3.1"`;
  - `("", "0123456789abcdef", "")` gives `"0123456"`;
  - `("", "", "fedcba9876543")` gives `"fedcba9"`;
  - `("", "", "")` gives `"dev"`.

  The `vcs` value is injected through an unexported `readRevision func() string`.
- [ ] **Implement it.** `Display` and `FullCommit` use `readRevision` when `Commit` is empty.
  `readRevision` uses `debug.ReadBuildInfo` and the `vcs.revision` setting.
- [ ] **Log the version.** In `main.go`, the `listening` line gains `"version", buildinfo.Display()`.
- [ ] **Dockerfile.** In the `go` stage, right before the build, add `ARG VERSION`, `ARG COMMIT`
  and `ARG RAILWAY_GIT_COMMIT_SHA`. The ldflags become
  `-s -w -X …Version=${VERSION} -X …Commit=${COMMIT:-$RAILWAY_GIT_COMMIT_SHA}`.
- [ ] **Makefile.** The `build` target gets `VERSION ?= $(shell git describe --tags --exact-match
  2>/dev/null)` and `COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null)` in its ldflags.
- [ ] **Verify.**
  - `go test ./internal/buildinfo/` passes.
  - `docker build --build-arg RAILWAY_GIT_COMMIT_SHA=0123456789abcdef -t hl:t .` succeeds, and
    `go version -m` on the extracted binary shows the `-X` flags.
- [ ] **Commit.**

### Task 2: `.env.example` as the reference, checked by a test

**Files:**
- Modify: `.env.example`, `internal/config/config.go`, `cmd/homelander/commands.go`
- Create: `internal/config/envexample_test.go`

**Interfaces:**
- Produces: `const config.BackupAgeIdentityVar = "BACKUP_AGE_IDENTITY"`, which `commands.go` uses
  instead of the literal.

- [ ] **Test** `TestEnvExampleMatchesCode`.
  - **Collect what the code reads:**
    - run `Load` twice with a recording `getenv`. The first run uses polling mode with
      `HTTP_ADDR` set. The second uses webhook mode with no `HTTP_ADDR`, which reaches
      `TELEGRAM_WEBHOOK_SECRET` and `PORT`;
    - add every `getenv("NAME")` / `Getenv("NAME")` string literal found in non-test `.go` files
      under `../../cmd` and `../../internal`;
    - add `BackupAgeIdentityVar`.
  - **Collect what the file lists:** parse `../../.env.example` lines matching
    `^#?\s?([A-Z][A-Z0-9_]+)=`.
  - **Assert:** both sets are equal. The failure message lists the names missing on each side.
- [ ] **Run it.** It fails on `PORT` (not in the file yet).
- [ ] **Edit `.env.example`.**
  - **Header:** the file serves local development and Compose (`cp .env.example .env`). Replace
    `PUBLIC_URL` and the bot token before production. Placeholders only.
  - Comment out `DATABASE_PATH` (the code's default is the same; the image sets
    `/data/homelander.db`).
  - Add `# PORT=`, with a note that the platform sets it.
  - Mark each variable as required or optional where that is not already said.
- [ ] **Change `commands.go`** to use `config.BackupAgeIdentityVar`.
- [ ] **Run** `go test ./internal/config/ ./cmd/...`. It passes.
- [ ] **Commit.**

### Task 3: Release workflow, CI reuse, notes config

**Files:**
- Create: `.github/workflows/release.yml`, `.github/release.yml`
- Modify: `.github/workflows/ci.yml` (adds `workflow_call:`), `.gitignore` (adds `dist/`), and
  `deploy/compose.yaml` (created in Task 4, but the files job reads it)

**The jobs of `release.yml`:**

- **Trigger:** `on: release: types: [published]`.
- **Top-level permissions:** `contents: read`. Each job widens only what it needs.

1. **guard**
   - Checks out with `fetch-depth: 0`.
   - The tag regex check, then `git merge-base --is-ancestor $GITHUB_SHA origin/main`.
   - Outputs:
     - `version`: the tag without `v`;
     - `minor`: `X.Y`;
     - `prerelease`: `${{ github.event.release.prerelease }}`.
2. **checks:** `uses: ./.github/workflows/ci.yml`.
3. **image** (needs guard and checks)
   - Permissions: `contents: read`, `packages: write`, `id-token: write`, `attestations: write`.
   - Steps: `setup-buildx`, then `docker/login-action` to `ghcr.io` with `GITHUB_TOKEN`, then
     `docker/metadata-action` with only `type=semver,pattern={{version}}`.
   - `build-push-action` uses:
     - both platforms;
     - `build-args: VERSION=${{ github.ref_name }}` and `COMMIT=${{ github.sha }}`;
     - `provenance: mode=max` and `sbom: true`;
     - `push: true`.
   - Then `cosign-installer` and `cosign sign --yes <image>@<digest>`.
   - Outputs `digest`.
4. **files** (needs guard and checks)
   - Permissions: `contents: write` and `id-token: write`.
   - setup-node 26, then `npm ci && npm run build` in `web`; setup-go from `go.mod`.
   - A loop over the three targets with `CGO_ENABLED=0 GOOS GOARCH go build -trimpath` and the
     ldflags, packing each into `dist/`.
   - `sed` writes the `X.Y` image tag over `latest` in `deploy/compose.yaml` and outputs
     `dist/compose.yaml`. `.env.example` is copied.
   - `cd dist && sha256sum * > SHA256SUMS`, then `cosign sign-blob --yes --bundle
     SHA256SUMS.sigstore.json SHA256SUMS`.
   - `gh release upload "$TAG" dist/* --clobber`.
5. **promote** (needs guard, image and files)
   - Runs only `if: needs.guard.outputs.prerelease != 'true'`.
   - Permissions: `packages: write`.
   - Logs in, then `docker buildx imagetools create -t <img>:<minor> -t <img>:latest
     <img>@<digest>`.

**`.github/release.yml`:** categories Features (`type:feature`, `enhancement`), Fixes (`type:bug`,
`bug`), Docs (`type:docs`, `documentation`) and Other (`*`); excludes the `skip-changelog` label.

- [ ] Write both files and add `workflow_call:` to `ci.yml`.
- [ ] **Verify:**
  - `actionlint` on both workflows (run it with `go run` if it is not installed) shows no errors;
  - the tag regex and the `sed` of the compose file work when run in a shell by hand.
- [ ] **Commit.**

### Task 4: Compose, Railway image source, docs

**Files:**
- Create:
  - `deploy/compose.yaml`;
  - `docs/deploy-docker.md`;
  - `docs/releasing.md`;
  - `docs/upgrading.md` (the one upgrade section that both deploy docs link to).
- Modify: `docs/railway.example.ts`, `docs/deploy-railway.md`, `README.md`.

- [ ] **`deploy/compose.yaml`**, as the spec describes:
  - `image: ghcr.io/igorrius/homelander-bot:latest` (the release rewrites it);
  - `env_file: .env`, the named volume `homelander-data:/data`, `8080:8080`,
    `restart: unless-stopped`.

  Verify with `docker compose -f deploy/compose.yaml config`, after creating a `.env` from the
  example in a scratch directory.
- [ ] **`docs/railway.example.ts`:**
  - `const source: "github" | "image" = "github"` and `const imageTag = "0.1.0"`;
  - the service source becomes `github(...)` (as today, with the Dockerfile build), or
    `image("ghcr.io/igorrius/homelander-bot:" + imageTag, { autoUpdates: { type: "patch", tagMode: "semver" } })`
    with no `build` block.

  Verify with `npx tsc --noEmit` against the SDK types, or with node's type stripping if `tsc` is
  not around.
- [ ] **The docs:**
  - **`deploy-railway.md`** opens with the choice between the release image (recommended for a new
    community) and `main`. Its **Updating** section splits the same way and links to
    `upgrading.md`.
  - **`deploy-docker.md`** covers:
    - where to get the two files;
    - `.env`;
    - an HTTPS note (a Caddy snippet with an `example.com` placeholder);
    - polling, then the first admin (it links to the Railway doc's steps 8–9);
    - backups;
    - running the binary without Docker;
    - `cosign verify`.
  - **`releasing.md`:**
    - the cut checklist;
    - a failed release means the next patch;
    - one-time setup: GHCR public, the tag ruleset, the `skip-changelog` label;
    - the verify commands.
  - **`upgrading.md`:** the five steps from the spec.
  - **`README.md`:** a **Run it** section.
- [ ] **Commit.**

### Task 5: Verify and open the PR

- [ ] Run `go test ./...`, `go vet ./...` and `golangci-lint run`. All are green.
- [ ] Run `docker build` (amd64) with `RAILWAY_GIT_COMMIT_SHA`. The startup log line includes
  `version=<short sha>`.
- [ ] Push, then open the PR. Its body says that the workflow is proven by cutting
  `v0.1.0-rc.1` after merge, and lists the one-time setup for the owner.
