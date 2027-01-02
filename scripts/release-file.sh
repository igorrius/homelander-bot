#!/usr/bin/env bash
# Finds the release that the last commit adds (releases/vX.Y.Z.md) and prints "tag=vX.Y.Z" for
# .github/workflows/publish-release.yml, or an empty tag when it adds none. Fails when the name is not a
# version, the number is taken or not above the released ones, or the notes are empty.
set -euo pipefail

fail() { echo "::error::$1" >&2; exit 1; }

# The first parent is main before the merge, on a pull request's test merge as well.
added=$(git diff --diff-filter=A --no-renames --name-only HEAD^1 HEAD -- releases/ ':!releases/README.md')
if [[ -z "$added" ]]; then echo "tag="; exit 0; fi
[[ $(wc -l <<<"$added") == 1 ]] || fail "one release at a time, this adds: ${added//$'\n'/, }"

tag=$(basename "$added" .md)
[[ "$added" == "releases/$tag.md" && "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] ||
  fail "$added is not releases/vX.Y.Z.md or releases/vX.Y.Z-pre.md"
grep -q '[^[:space:]]' "$added" || fail "$added is empty"
[[ -z $(git tag -l "$tag") ]] || fail "$tag is already released; a number is never reused"

# A pre-release counts by the version it leads to: v2.0.0-rc.1 after v1.68.0, not after v2.0.0.
newest=$(git tag -l 'v*' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1 || true)
base=${tag%%-*}
if [[ -n "$newest" ]]; then
  [[ "$base" != "$newest" && $(printf '%s\n' "$newest" "$base" | sort -V | tail -1) == "$base" ]] ||
    fail "$tag is not above the last release $newest"
fi
echo "tag=$tag"
