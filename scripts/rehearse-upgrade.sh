#!/usr/bin/env bash
# Rehearse an upgrade on a copy of a real database, without touching the server.
#
#   scripts/rehearse-upgrade.sh --from <backup> [--identity <key file>] [--to <ref>]
#
#   --from      a backup: homelander-*.db, homelander-*.db.age, or s3:latest / s3:<name>
#               (s3 needs the BACKUP_S3_* variables in your shell)
#   --identity  the age private key file, for an encrypted (.db.age) backup
#   --to        the version to upgrade to: a git ref, or pr:<number> for a pull request
#               (default: origin/main)
#   --from-ref  the version that opens the backup (default: origin/main)
#
# It builds both versions, restores the backup into a temporary folder, lets the
# new version migrate that copy, and compares people, apartments and votes before
# and after. Exit code 0 means nothing was lost. Needs git, go and python3.
set -euo pipefail

from="" identity="" to_ref="origin/main" from_ref="origin/main"
while [[ $# -gt 0 ]]; do
	case "$1" in
	--from) from="$2"; shift 2 ;;
	--identity) identity="$2"; shift 2 ;;
	--to) to_ref="$2"; shift 2 ;;
	--from-ref) from_ref="$2"; shift 2 ;;
	-h | --help) sed -n '2,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
	*) echo "unknown option $1 (see --help)" >&2; exit 2 ;;
	esac
done
[[ -n "$from" ]] || { echo "give the backup with --from (see --help)" >&2; exit 2; }
for tool in git go python3; do
	command -v "$tool" >/dev/null || { echo "$tool is needed" >&2; exit 2; }
done
if [[ "$from" != s3:* ]]; then
	[[ -f "$from" ]] || { echo "no such file: $from" >&2; exit 2; }
	from="$(cd "$(dirname "$from")" && pwd)/$(basename "$from")"
fi
if [[ -n "$identity" ]]; then
	[[ -f "$identity" ]] || { echo "no such key file: $identity" >&2; exit 2; }
	identity="$(cd "$(dirname "$identity")" && pwd)/$(basename "$identity")"
fi

repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
work="$(mktemp -d "${TMPDIR:-/tmp}/homelander-rehearsal.XXXXXX")"
trees=()
cleanup() {
	for t in "${trees[@]}"; do git -C "$repo" worktree remove --force "$t" 2>/dev/null || true; done
}
trap cleanup EXIT

# resolve <ref>: prints a commit; pr:<n> fetches the pull request's head.
resolve() {
	local ref="$1"
	if [[ "$ref" == pr:* ]]; then
		git -C "$repo" fetch -q origin "pull/${ref#pr:}/head"
		git -C "$repo" rev-parse FETCH_HEAD
	else
		git -C "$repo" fetch -q origin 2>/dev/null || true
		git -C "$repo" rev-parse --verify "$ref^{commit}"
	fi
}

# build <commit> <name>: builds the CLI of that commit into $work/<name>.
build() {
	local tree="$work/src-$2"
	git -C "$repo" worktree add -q --detach "$tree" "$1"
	trees+=("$tree")
	(cd "$tree" && CGO_ENABLED=0 go build -trimpath -o "$work/$2" ./cmd/homelander)
}

old_sha="$(resolve "$from_ref")"
new_sha="$(resolve "$to_ref")"
echo "Opening the backup with $from_ref (${old_sha:0:7}), upgrading to $to_ref (${new_sha:0:7})"
echo "Working folder: $work"
build "$old_sha" old
build "$new_sha" new

mkdir -p "$work/db"
db="$work/db/homelander.db"
restore_args=(restore --from "$from" --yes)
[[ -n "$identity" ]] && restore_args+=(--identity "$identity")
DATABASE_PATH="$db" BACKUP_DIR="$work/db/backups" "$work/old" "${restore_args[@]}" >/dev/null
cp "$db" "$work/before.db"

# The new version migrates the copy when it takes a local backup; no S3, no Telegram.
env -u BACKUP_S3_ENDPOINT -u BACKUP_S3_BUCKET -u BACKUP_S3_ACCESS_KEY_ID -u BACKUP_S3_SECRET_ACCESS_KEY \
	DATABASE_PATH="$db" BACKUP_DIR="$work/db/backups" "$work/new" backup >/dev/null

set +e
python3 -I - "$work/before.db" "$db" <<'PY'
import sqlite3, sys
from collections import Counter

before, after = (sqlite3.connect(f"file:{p}?mode=ro", uri=True) for p in sys.argv[1:3])

def cols(c, table):
    return {r[1] for r in c.execute(f"PRAGMA table_info({table})")}

def has(c, table):
    return c.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (table,)).fetchone()

def unit_of(c, unit):
    """A poll unit as (house, number) or ('user', id), whatever the schema."""
    if unit.startswith("u"):
        return ("user", unit[1:])
    if unit.startswith("h") and "a" in unit:
        h, a = unit[1:].split("a", 1)
        return (int(h), a)
    if unit.startswith("p"):
        row = c.execute("SELECT house_id, number FROM premises WHERE id = ?", (int(unit[1:]),)).fetchone()
        return (row[0], row[1]) if row else ("missing premise", unit)
    return ("unknown", unit)

def snapshot(c):
    s = {}
    s["users"] = c.execute("SELECT count(*) FROM users").fetchone()[0]
    s["houses"] = c.execute("SELECT count(*) FROM houses").fetchone()[0]
    if "premise_id" in cols(c, "residencies"):
        rows = c.execute("""SELECT r.user_id, p.house_id, p.number, r.status_id
                            FROM residencies r JOIN premises p ON p.id = r.premise_id""").fetchall()
    else:
        rows = c.execute("SELECT user_id, house_id, CAST(apartment_number AS TEXT), status_id FROM residencies").fetchall()
    s["residencies"] = Counter(rows)
    if has(c, "poll_ballots"):
        s["ballots"] = Counter((p, unit_of(c, u), m) for p, u, m in c.execute("SELECT poll_id, unit, mask FROM poll_ballots"))
        s["changes"] = Counter((p, unit_of(c, u), f, t) for p, u, f, t in
                               c.execute("SELECT poll_id, unit, from_mask, to_mask FROM poll_changes"))
        s["ballot messages"] = Counter((p, unit_of(c, u)) for p, u in
                                       c.execute("SELECT poll_id, unit FROM poll_messages WHERE unit <> ''"))
        s["polls"] = c.execute("SELECT count(*) FROM polls").fetchone()[0]
    return s

b, a = snapshot(before), snapshot(after)
problems = []
print()
print(f"{'':18}{'before':>10}{'after':>10}")
for key in b:
    vb, va = b[key], a.get(key)
    nb = sum(vb.values()) if isinstance(vb, Counter) else vb
    na = sum(va.values()) if isinstance(va, Counter) else va
    same = vb == va
    print(f"{key:18}{nb:>10}{na:>10}  {'ok' if same else 'DIFFERENT'}")
    if not same:
        if isinstance(vb, Counter):
            lost, extra = vb - va, va - vb
            problems.append(f"{key}: {sum(lost.values())} lost, {sum(extra.values())} new; "
                            f"first lost: {list(lost)[:3]}, first new: {list(extra)[:3]}")
        else:
            problems.append(f"{key}: {vb} → {va}")

if has(after, "premises"):
    print()
    print("Housing stock after the upgrade:")
    for name, kind, total, migrated, nofloor in after.execute("""
            SELECT coalesce(h.name, '(community)'), coalesce(h.kind, ''), count(p.id),
                   sum(p.origin = 'migrated'), sum(p.floor IS NULL)
            FROM premises p LEFT JOIN houses h ON h.id = p.house_id
            GROUP BY p.house_id ORDER BY h.sort_order, h.name"""):
        print(f"  {name}: {total} premises ({migrated} from the old range, {nofloor} without a floor)")

check = after.execute("PRAGMA integrity_check").fetchone()[0]
fk = after.execute("PRAGMA foreign_key_check").fetchall()
print()
print(f"integrity check: {check}; foreign key problems: {len(fk)}")
if check != "ok":
    problems.append(f"integrity check: {check}")
if fk:
    problems.append(f"foreign key problems: {fk[:5]}")

print()
if problems:
    print("PROBLEM — the upgrade changed or lost data:")
    for p in problems:
        print("  - " + p)
    sys.exit(1)
print("OK — every person, apartment and vote is in place after the upgrade.")
PY
status=$?
echo "The migrated copy is in $work/db (delete the folder when done; it holds residents' data)."
exit $status
