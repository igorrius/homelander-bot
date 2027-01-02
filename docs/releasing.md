# Cutting a release

Releases are for communities other than the one that deploys `main`. The owner decides on each
one: merging its pull request publishes it.
Design: [releases and distribution](https://github.com/igorrius/homelander-bot/blob/main/docs/superpowers/specs/2026-11-28-releases-and-distribution-design.md).

## Version numbers

`vX.Y.Z`, semver. The Railway template follows the major tag `X`, so every minor and patch
installs itself on one-click communities:

- **Raise X** (`v1.4.2` → `v2.0.0`) for anything that is not compatible or that an admin must do
  before the new version works: a new required variable, a removed feature, a data change worth a
  backup.
- **Raise Y** (`v1.3.4` → `v1.4.0`) for new features that work without anything from an admin.
  A decision a feature wants from an admin goes on the admin panel's **Overview**, not only in the
  notes (as "Name the personal data controller" does).
- **Raise Z** (`v1.3.4` → `v1.3.5`) for fixes only.
- **Pre-releases** are `vX.Y.Z-rc.N` (by hand: with **Set as a pre-release** ticked). They publish only their
  exact image tag, never `X`, `X.Y` or `latest`.
- **A number is never reused.** Not even after a failed release whose tag was deleted, because its
  image tag may already be in GHCR.

## Steps

1. `main` is green and has been running on your own community without trouble.
   The latest [Security workflow](https://github.com/igorrius/homelander-bot/actions/workflows/security.yml) run
   on `main` is green too: it checks Go and npm dependencies for known vulnerabilities every day.
2. Open a pull request that adds one file, `releases/vX.Y.Z.md`, named after the new tag, and label it
   `skip-changelog`. Its checks refuse a number that is taken or not above the last release. A pull
   request with only this file and docs skips the long CI jobs.
3. The file's text goes on top of the list GitHub generates. End it with:

   ```markdown
   ## Upgrade notes

   - Nothing to do. / New variable `FOO` (required): … / Back up before upgrading: this release changes …

   See docs/upgrading.md.
   ```

   If the release has a section on [What's new](whats-new.md), link to it from the top.

4. **Merge the pull request.** The [Publish release workflow](https://github.com/igorrius/homelander-bot/blob/main/.github/workflows/publish-release.yml)
   creates the tag and the release (a name such as `vX.Y.Z-rc.N` makes a pre-release). If it fails before the release
   exists, fix the cause and re-run the job. By hand instead: **Releases → Draft a new release**, a new tag on `main`,
   **Generate release notes**, **Publish release**.

   Then the [Release workflow](https://github.com/igorrius/homelander-bot/blob/main/.github/workflows/release.yml) runs these jobs:
   1. **guard:** the tag is `vX.Y.Z` and on `main`;
   2. **checks:** CI on the tagged commit, skipped when that commit has exactly the files of a merged
      pull request whose last CI run passed (the usual case: a pull request must be up to date with
      `main` before it merges, so CI has already checked these files);
   3. **image:** amd64 + arm64 to `ghcr.io/igorrius/homelander-bot:X.Y.Z`, signed, with provenance;
   4. **files:** binaries, `compose.yaml` pinned to `X.Y` (a pre-release: its exact version), `env.example`, `SHA256SUMS` and its
      signature, attached to the release;
   5. **promote:** `X`, `X.Y` and `latest` move to the new image. Pre-releases skip this job.
5. Check the release page shows the files, and that the image has a tag for the new version.
6. **A new major only** (`v1.x` → `v2.0.0`): move the Railway template to it, so new communities
   start on the newest line. [railway.com/workspace/templates](https://railway.com/workspace/templates)
   → **Homelander** → **Edit** → service `homelander` → **Settings → Source**: change the image tag
   (`:1` → `:2`), apply, and update the major line mentioned in the template's overview
   (**Marketplace** tab). Communities already running keep their tag until they change it
   themselves. Minor and patch releases need nothing here: the template follows the moving `X` tag.

## The "What's new" page

[whats-new.md](whats-new.md) and its Ukrainian copy tell admins and residents what a feature is for and how to start
using it. Not every release gets a section, only one with a new feature or a changed one people will notice.

- The feature's own pull request adds the section, headed with the next version (`## 1.54: … {#v1-54}`), so the
  release needs no separate docs pull request.
- Say what it is for, how people use it and what an admin turns on, then link to the guide. The details live in the
  guide only.
- No names, addresses or other details of a real community.

## If the workflow fails

Before **promote**, nothing that communities follow (`X`, `X.Y`, `latest`) has moved.

1. Read the failed job's log.
2. Delete the GitHub release, then its tag. The tag ruleset lets only admins do that.
3. Fix the problem on `main` through a PR.
4. Cut the **next** patch number.

If **promote** itself failed, re-run that job from the workflow run page.

## Sorting the release notes

[.github/release.yml](https://github.com/igorrius/homelander-bot/blob/main/.github/release.yml) sorts the generated list by PR label:

- **Features:** `type:feature`, `enhancement`;
- **Fixes:** `type:bug`, `bug`;
- **Docs:** `type:docs`, `documentation`;
- **Other:** everything else.

A PR labelled `skip-changelog` is left out.

## One-time setup

1. **Before the first release**, create the label:

   ```bash
   gh label create skip-changelog --description "Leave out of release notes" --color ededed
   ```

2. **Before the first release**, add a tag ruleset: **Settings → Rules → Rulesets → New tag
   ruleset**, named `protect-release-tags`.
   - **Target:** `v*`.
   - **Restrict creations, updates and deletions**, with **Repository admin** in the bypass list.
3. **After the first release**, check the image is public. Open the
   [package](https://github.com/users/igorrius/packages/container/package/homelander-bot): a
   package of a public repository is created public, and the image's
   `org.opencontainers.image.source` label links it to the repository. If it says private, use
   **Package settings → Change visibility → Public**.
4. Try the whole path once with a pre-release, `v0.1.0-rc.1`, before `v0.1.0`.

5. So that merging a pull request can publish, give the Publish release workflow your own token. Only an admin may
   create `v*` tags, and a release made with the workflow's built-in token would not start the Release workflow.
   - [New fine-grained token](https://github.com/settings/personal-access-tokens/new): **Only select repositories** →
     this one; **Repository permissions → Contents: Read and write**; nothing else.
   - **Settings → Environments → New environment** `release`: **Deployment branches and tags → Selected branches** →
     `main`; **Environment secrets → Add** `RELEASE_TOKEN` with the token.
   - When the token expires, the workflow fails: make a new one, replace the secret and re-run the job.

## Checking a release

[upgrading.md](upgrading.md#checking-that-an-image-is-genuine-optional) has the `cosign` and
`gh attestation` commands.
