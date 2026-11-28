# Multi-platform Dockerfile Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One Dockerfile that cross-compiles for `linux/amd64` and `linux/arm64`. Railway's
`main` build keeps working unchanged, and CI builds both platforms on every PR.

**Architecture:** The `web` and `go` stages run on the build machine (`--platform=$BUILDPLATFORM`),
and Go cross-compiles with `GOOS=$TARGETOS GOARCH=$TARGETARCH`. Only the final distroless stage is
per-platform, and it has no `RUN`, so no emulation (QEMU) is needed.

**Tech Stack:** Docker BuildKit and buildx, GitHub Actions (`docker/build-push-action@v7`), Go 1.27
without CGO.

**Spec:** `docs/superpowers/specs/2026-11-28-releases-and-distribution-design.md`. This is stage 1
of "Left to the builder → Order", following "Rolling out the Dockerfile change" and "Release
workflow → Dockerfile changes / `ci.yml`".

## Global Constraints

- **One Dockerfile** for both Railway's `main` build and the future release build.
- **`ARG TARGETOS` and `ARG TARGETARCH` are declared without defaults.** A default would override
  BuildKit's per-platform value: an arm64 image built that way got an x86-64 binary, as the first
  try showed. If they are empty, Go builds for the machine it runs on.
- **`ci.yml`'s `docker` job builds `linux/amd64,linux/arm64` without pushing.** Nothing else in
  `ci.yml` changes in this stage. `workflow_call` comes with the release workflow (stage 2).
- **Out of scope:** `VERSION` and `COMMIT` build args. `internal/buildinfo` does not exist yet
  (#63), so they come with #63 or stage 2.
- **Railway check:** the owner watches the first Railway deploy after merge (`/healthz`, deploy
  logs) and reverts the PR if the build fails.

## Review Focus

- **Railway without buildx platform args.** A plain BuildKit build with no `--platform` must still
  produce an amd64 binary. Pinned by Step 3's `docker build`. The legacy (non-BuildKit) builder
  can't parse `--platform=$BUILDPLATFORM`; Railway builds with BuildKit, and the post-merge deploy
  check covers it.
- **An arm64 image built on amd64.** It must contain an aarch64 binary, not an amd64 one. Pinned
  by checking `file` output in Step 3.
- **The arm64 final stage needing emulation.** Any `RUN` in the final stage would break the
  QEMU-less CI build. Pinned by the CI multi-platform build in Step 4.
- **Behaviour on amd64 staying the same.** The same `ENTRYPOINT`, `USER`, `/data` ownership and
  `DATABASE_PATH`. Pinned by inspecting the amd64 image config in Step 3.

---

### Task 1: Cross-compiling Dockerfile and two-platform CI build

**Files:**
- Modify: `Dockerfile` (the `web` and `go` stages)
- Modify: `.github/workflows/ci.yml` (the `docker` job)

- [ ] **Step 1: Change the Dockerfile**

  - `FROM --platform=$BUILDPLATFORM node:26-alpine AS web`
  - `FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go`
  - In the `go` stage, add `ARG TARGETOS` and `ARG TARGETARCH`, with no defaults. The build line
    becomes `CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build …`, keeping the flags.
  - Add a comment on why the stages run on the build platform.
  - The final stage stays as it is.

- [ ] **Step 2: Change `ci.yml`**

  The `docker` job's `build-push-action` gains `platforms: linux/amd64,linux/arm64`. It keeps
  `push: false` and drops `tags` (nothing is loaded). `setup-buildx-action` is already there.

- [ ] **Step 3: Verify locally**

  Run:

  ```bash
  docker buildx build --platform linux/arm64 --target go -o type=local,dest=$SCRATCH/arm64 . && file $SCRATCH/arm64/out/homelander
  ```

  Expected: `ELF 64-bit LSB executable, ARM aarch64, … statically linked`.

  Run:

  ```bash
  DOCKER_BUILDKIT=1 docker build -t homelander:local . && docker image inspect homelander:local --format '{{.Architecture}} {{.Config.User}} {{json .Config.Entrypoint}} {{json .Config.Env}}'
  ```

  Expected: `amd64 nonroot ["/homelander"]`, and the environment includes
  `DATABASE_PATH=/data/homelander.db`.

  Run:

  ```bash
  docker run --rm homelander:local
  ```

  Expected: it exits with `configuration: … is required`. That proves the binary runs.

- [ ] **Step 4: Verify in CI**

  Push and open the PR. Expected: the `docker` job passes for both platforms.

- [ ] **Step 5: Commit**

  ```bash
  git add Dockerfile .github/workflows/ci.yml
  git commit -m "build: cross-compile the image for amd64 and arm64"
  ```
