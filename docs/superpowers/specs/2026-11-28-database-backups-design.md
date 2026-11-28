# Database backups — design

Issue #26. Replaces the "backups are out of scope" note in the
[M0/M1 design](2026-11-27-m0-m1-foundation-and-identity-design.md) §5.9.

## Intent

Homelander must not depend on one host. One community runs it on Railway, another in Docker on a
small server, another on a Raspberry Pi at home. Each of them needs backups that work there, set up
from the admin panel, without cron, shell access or a cloud console.

Backups hold residents' personal data: names, phones, apartments. A copy that leaves the server must
be useless to anyone who finds it.

## What is backed up

Everything is in **one SQLite file** (`DATABASE_PATH`): people, houses, chats, labels, site
settings and the site picture (BLOB), pages with their files (BLOB), the data space, and module
data. The service writes nothing else to disk. So a backup is **one consistent snapshot of the
database**, and a restore is one file put back. There are no per-part backups. Exporting one page
or one data table is a separate feature (export/import), not a backup.

## Goals

- A consistent snapshot of the live database, taken without stopping the service.
- Works the same on Railway, Docker and a bare Linux box: the schedule runs inside the process.
- Configured in the admin panel: on/off, schedule, retention, destinations, encryption key.
- Destinations: a local folder, S3-compatible storage, Telegram. Several at once.
- Copies that leave the server are always encrypted, with a key the server cannot decrypt with.
- A restore with the same binary (works in the distroless image), documented per platform.
- Admins see whether backups are healthy: last success, last failure, a warning when stale.

## Non-goals

- **Restore from the admin panel.** A stolen or misused session must not be able to overwrite the
  database in one click. Restore is an operator action with the service stopped.
- Point-in-time recovery or continuous WAL shipping (Litestream-style). Snapshots are enough for one
  community; it can come later as another destination.
- Encrypting the live database. Anyone who gets the server's disk has the data either way; this
  design protects the copies that leave it.
- Backing up host configuration (env variables, `.railway/railway.ts`). It is the operator's.

## Anti-goals

- A storage secret (S3 key) inside the database: it would then sit inside the backup it protects.
- An unencrypted copy of personal data outside the server.
- A half-written file that looks like a good backup.
- Backups that silently stopped months ago.

## Approaches

- **In-process scheduler, settings in the database, secrets in env, age encryption, pluggable
  destinations — chosen.** Runs everywhere the binary runs; the owner configures it in the panel.
- *Dropped:* external cron only (`homelander backup` from the host). Railway has no cron for a
  volume-bound service, and a Pi owner should not have to write crontabs. The subcommand stays,
  as an extra.
- *Dropped:* rely on the host's volume backups (Railway volume backups, ZFS snapshots). Not every
  host has them, they live in the same provider, and they snapshot a file mid-write. Still
  recommended in the docs as a second layer.
- *Dropped:* storing S3 keys in the settings table encrypted with `APP_SECRET`. The ciphertext
  ends up in the backup, and anyone with `APP_SECRET` and the backup has the key. Env is simpler and
  honest.
- *Dropped:* symmetric encryption with a passphrase. The server would hold the passphrase, so a
  compromised server could read every old backup. With a public key it cannot.

## Design

### Snapshot

`VACUUM INTO '<tmp>'` on the live database: SQLite's online copy. It reads inside one read
transaction (WAL mode), so the copy is consistent while the service keeps writing, and it is
compacted. Then:

1. `PRAGMA integrity_check` on the temporary file (opened read-only);
2. encrypt, if a key is set (below);
3. rename to the final name (`homelander-20261128T030000Z.db` or `….db.age`), mode `0600`.

A file with a final name is always complete and checked. Leftover `.tmp` files are removed on the
next run.

### Encryption (age)

[age](https://age-encryption.org) with an X25519 **public key** (`age1…`), via `filippo.io/age`
(pure Go, no CGO).

- **The key pair is made in the admin's browser**, with no console step. The first time backups are
  set up, the panel shows "Create encryption key". The browser generates the pair (the
  `age-encryption` npm package, the reference TypeScript implementation of age), then:
  1. shows the private key (`AGE-SECRET-KEY-1…`) **once**, with "Copy" and "Download
     `homelander-backup-key.txt`", and tells the admin to keep it in a password manager;
  2. asks the admin to tick "I saved the private key" before going on;
  3. sends **only the public key** (`age1…`) to the server. The public key is not a secret, so it
     lives in the settings.

  The private key never reaches the server, not even in memory, so it cannot end up in logs, the
  database or a backup. After the page is closed nobody can show it again, the server included.
- "Check my key": the admin pastes the private key, and the browser checks that it matches the
  stored public key. The key is not sent anywhere. This lets the owner test the saved key before
  they need it.
- "Replace key": makes a new pair the same way. Old backups still need the old private key; the
  panel says so. Advanced users may paste their own public key (`age-keygen`) instead.
- `homelander backup keygen` prints a pair for operators without a browser at hand.
- With a key set, **every** stored copy is encrypted, local ones included: one kind of file, one
  restore path.
- S3 and Telegram cannot be turned on without a key. The local folder may stay unencrypted (a Pi
  with a USB disk at home), and the panel says so.
- The panel shows the key's fingerprint and warns: "Without the private key the backups cannot be
  restored. Keep it outside this server."

### Destinations

One interface; each destination stores a finished file and, where it can, removes old ones:

```go
type Destination interface {
	Name() string                                   // "local", "s3", "telegram"
	Put(ctx context.Context, name string, r io.Reader, size int64) error
	List(ctx context.Context) ([]Stored, error)     // for retention; nil if it cannot list
	Delete(ctx context.Context, name string) error
}
```

| Destination | Settings (panel) | Secrets (env) | Retention | Notes |
|---|---|---|---|---|
| Local folder | — (shown read-only) | `BACKUP_DIR` (default `backups/` next to the database) | yes | Always the first step; on the same disk it does not survive losing the disk. On a Pi it can be a USB disk or a NAS mount. |
| S3-compatible | on/off only; the connection is shown read-only | `BACKUP_S3_ENDPOINT`, `_BUCKET`, `_PREFIX`, `_REGION`, `_PATH_STYLE`, `_ACCESS_KEY_ID`, `_SECRET_ACCESS_KEY` | yes, same rules as local | R2, B2, MinIO, AWS. Requires a key. The panel shows "keys set" and a "Test connection" button. |
| Telegram | a label and how often (every backup, daily, weekly) | — (the bot token) | no | Requires a key. The file goes to every chat, topic and person the label reaches. Bot API upload limit 50 MB: over it, the run reports the destination as failed. Old files are not deleted. |

A run writes the snapshot once (to the local folder), then copies it to each other destination.
One failed destination does not fail the others; the run records each result. A run whose local
copy was written but another destination failed is `partial`: it counts as a written backup (it
can be restored), and the panel and the Overview page show it in orange.

**S3 decisions (phase 2).** The whole S3 connection lives in env, not only the keys: after losing
the disk the database with the panel settings is gone too, so a restore on a new host must work
from the environment alone, and an admin session should not be able to redirect copies (the
same reason as `BACKUP_DIR`). The local folder stays required: one code path, and a quick restore
without the network. The client is `minio-go`.

**Telegram decisions (phase 3).** Recipients are a label, so the file reaches the label's chats,
topics and people, like any message to a label. How often is the admin's choice: every backup, the
first of a UTC day, or the first of an ISO week; a failed send is tried again by the next backup of
that period. Files over 50 MB are not sent (no splitting). Files are sent directly, not through the
outbox, so a backup never ends up in the database it backs up.

### Schedule and retention

- Frequency: every 6, 12 or 24 hours (default 24), at a chosen hour (default 03:00 UTC).
- On start, if the last successful run is older than one period, a run starts right away. A
  service that redeploys more often than the period still gets backups.
- One run at a time; "Back up now" in the panel queues a run if none is going.
- Retention per destination that can list: keep the newest **7 daily, 4 weekly and 6 monthly**
  (all three configurable). The newest successful copy is never deleted.

### Settings and state

- Settings: one JSON value `backup` in the existing `settings` table (no secrets there by its own
  rule): enabled, frequency, hour, retention, age public key, destination on/off switches.
- The local folder is set by the operator (`BACKUP_DIR`), not in the panel: where the process may
  write is host configuration (a mounted disk), and an admin session should not pick paths on the
  server.
- New table `backup_runs`: id, started_at, finished_at, status (`ok`, `partial`, `failed`), file
  name, size, encrypted, per-destination results (JSON), error text. Old rows are trimmed with the
  hourly cleanup (keep 90 days).
- Env stays for what must not be in the database or must work before it opens:
  the `BACKUP_S3_*` connection and keys. Optional `BACKUP_DISABLED=true` stops
  the scheduler whatever the panel says (for a staging copy of production data).

### Admin panel

A **Backups** page under Settings:

- status at the top: last success, last failure with its error, next run;
- "Back up now";
- schedule and retention;
- encryption key: paste, fingerprint, warning;
- destinations: one card each, with an on/off switch, its settings, "keys set: yes/no" for S3, and
  "Test" (writes and deletes a tiny file);
- the last runs with per-destination results.

Changing the settings and each manual run go to the audit log. Scheduled runs are written by the
system actor, or by a backup service account once module service accounts exist. The Overview page
shows a warning when there is no successful backup within two periods, or when backups are off.

The Settings group in the side menu is already too long for one column. That is solved separately
(issue to open), not in this design. This page only needs one more item in that group.

### Command line

The same binary, so it works in the distroless image without a shell:

- `homelander backup` — one run with the stored settings, then exit (for an external cron).
- `homelander backup keygen` — prints a new age key pair (the private key goes to the owner only).
- `homelander backup list` — the backups in the local folder and in S3.
- `homelander restore --from <file | s3:<name> | s3:latest> [--identity <file>] [--yes]`:
  1. fetch the file, decrypt with the identity (from the file, or from `BACKUP_AGE_IDENTITY` for
     hosts where only env can be set);
  2. `PRAGMA integrity_check`, and check that its migration version is not newer than the binary's;
  3. move the current database and its `-wal`/`-shm` aside to `homelander.db.before-restore-<ts>`;
  4. put the backup in place; exit. The next normal start runs migrations forward as usual.

  It refuses without `--yes`, and it is meant to run with the service stopped.

`docs/backups.md` gives the restore recipe for each platform:

- Docker: `docker compose stop`, then `docker run --rm -v …:/data … restore`.
- Linux box: stop the systemd unit, run the binary, start it again.
- Railway: deploy once with the start command `homelander restore …` and `BACKUP_AGE_IDENTITY` set,
  then revert both and remove the variable.

### Security notes

- Backup files have mode `0600`, the folder `0700`.
- Logs carry no keys and no S3 credentials, only destination names and file names.
- An S3 bucket should be private, with a key limited to that bucket (the docs say how for R2 and
  B2). Pair it with bucket lifecycle rules if you want extra protection against deletion.
- An admin can point S3 at a bucket they control, but the copy is encrypted to the configured
  public key. Changing that key is audited (the entry carries the new public key).

## Phases

Each phase is one PR.

1. **Core.** Snapshot, the local folder, age encryption, retention, the scheduler, `backup_runs`,
   the Backups page (status, now, schedule, key creation in the browser, local folder), the
   Overview warning, the CLI
   (`backup`, `keygen`, `restore` from a file), `docs/backups.md`, `.env.example`.
2. **S3.** The S3 destination configured in env, "Test", `backup list`, `restore --from s3:…`.
3. **Telegram.** Sending documents to a label's places, how often, the 50 MB limit.

## Testing

- Snapshot of a database under concurrent writes: the copy opens, passes `integrity_check`, and has
  the committed rows.
- A failed check or a failed encryption leaves no file with a final name.
- Encrypt → decrypt with a test key pair → identical content; no key → plain file.
- Retention: given file times, exactly the expected ones are kept; the newest is never removed.
- The scheduler with a fake clock: due on start when stale, not due when fresh, one run at a time.
- Destinations: local against a temp folder; S3 against an in-process fake (no network in tests);
  Telegram against the fake messenger.
- Restore: from a backup into a temp folder; the old file is moved aside; a newer migration version
  is refused.
- Web: the Backups page states (no key, key set, failure shown), "keys set" without values.

## Left to the builder

- How the hour relates to the community's time zone, if the site gets one.
- Field names in the API and the exact texts.

## Open questions

None left: phases 2 and 3 settled them (see the S3 and Telegram decisions above).
