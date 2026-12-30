# Backups

Everything Homelander stores is in one SQLite file (`DATABASE_PATH`): people, houses, chats,
labels, the site, pages with their files, the data space and module data. A backup
is one copy of that file, so a restore brings everything back at once.

The one exception is private files: ownership scans, project receipts, files of requests, signatures and poll answers, modules' own
files. They lie next to the database or in S3, and each is backed up once on its own. See
[Ownership documents](#ownership-documents).

Design: [database backups](https://github.com/igorrius/homelander-bot/blob/main/docs/superpowers/specs/2026-11-28-database-backups-design.md).

## How it works

- The service makes the backups itself, on a schedule set in the admin panel (**Security and maintenance →
  Backups**). It needs no cron, so it works the same on Railway, in Docker and on a small Linux box.
- Each backup is a consistent snapshot of the live database. It uses `VACUUM INTO`, SQLite's online
  copy, so the service keeps running while it is taken. The copy is checked with
  `PRAGMA integrity_check` before it gets its final name. A file named `homelander-*.db` or
  `homelander-*.db.age` is always a complete, checked backup.
- Backups go to the local folder `BACKUP_DIR`. By default that is `backups/` next to the database
  (`/data/backups` on Railway).
- With [S3 storage](#s3-storage) set up, every encrypted backup is then copied to a bucket too.
- With [Telegram](#telegram) set up, the bot sends the encrypted file to the chats and people
  with a chosen label: every backup, once a day or once a week.
- If a copy to S3 or Telegram fails, the run is marked **partly done**: the local backup is still
  there, and the next run tries again.
- History: the newest backup of each of the last 7 days, 4 weeks and 6 months is kept (you can
  change the numbers), in the folder and in the bucket alike. The newest backup is never deleted.
- Every run is listed on the Backups page and in the audit log. The Overview page warns when
  backups are off, when none was written for two periods, or when the last one reached only some
  storages.
- New installations take daily backups at 03:00 UTC, unencrypted, until an admin changes that.

## Encryption

Create the key once, on the Backups page, with **Create encryption key**:

1. Your browser makes an [age](https://age-encryption.org) key pair.
2. The private key (`AGE-SECRET-KEY-1…`) is shown **once**. Copy it or download the key file, and
   keep it outside the server, for example in a password manager.
3. Only the public key (`age1…`) goes to the server. From then on every backup is a `.db.age`
   file that only the private key can open.

The server never has the private key. A copy of a backup that leaks, or even the server itself, does
not expose the data in old backups. **Without the private key the backups cannot be restored.**
Use **Check my key** now and then to make sure the key you saved still matches; the check happens
in your browser.

Have your own age key? Choose "I have my own age key" and paste its public key. Without a browser,
`homelander backup keygen` prints a pair.

## Settings

| Where | What |
|---|---|
| Admin panel | on/off, how often (6, 12 or 24 hours), the hour (UTC), how many backups to keep, the encryption key, the Telegram label and how often files go there |
| `BACKUP_DIR` | the local folder; default `backups/` next to `DATABASE_PATH` |
| `BACKUP_DISABLED=true` | no scheduled backups whatever the panel says (e.g. a staging copy of production data). "Back up now" and the CLI still work. |
| `BACKUP_S3_*` | the S3 storage backups are copied to; see [S3 storage](#s3-storage). The panel shows it read-only, can pause it, and tests the connection. |
| `BACKUP_AGE_IDENTITY` | the private key, **only** while restoring on a host where you can set nothing but variables (Railway). Remove it right after. |

### Keep a copy off the disk

A folder on the same disk as the database survives deletions and bad updates, but not losing the
disk. Keep another copy elsewhere:

- **Any host:** set up [S3 storage](#s3-storage), or [Telegram](#telegram) if you have no bucket.
- **Docker / Linux box:** you can also mount another disk, a USB stick or a NAS share and set
  `BACKUP_DIR` to it, or copy the folder elsewhere with your usual tools (rsync, restic, …).
  Encrypted backups are safe to copy anywhere.
- **Railway:** keep Railway's own volume backups on as well (see
  [deploy-railway.md](deploy-railway.md) step 6).

## S3 storage

Any S3-compatible storage works: Cloudflare R2, Backblaze B2, AWS S3, MinIO, and others. After
each backup is written to the local folder, it is uploaded to the bucket, and old copies there are
removed by the same history rules.

**Only encrypted backups are sent.** Create the encryption key on the Backups page first. Without
a key, runs are marked partly done and nothing leaves the server.

Everything is set with variables on the server, not in the panel. A restore on a new server
then needs nothing but the same variables, and nobody with an admin session can redirect the
backups to another bucket.

| Variable | What |
|---|---|
| `BACKUP_S3_ENDPOINT` | the storage's address, without the bucket |
| `BACKUP_S3_BUCKET` | the bucket |
| `BACKUP_S3_PREFIX` | optional folder in the bucket, such as `homelander/` |
| `BACKUP_S3_REGION` | optional; by default the storage is asked |
| `BACKUP_S3_PATH_STYLE` | `auto` (default), `path` (`https://host/bucket`) or `virtual` (`https://bucket.host`) |
| `BACKUP_S3_ACCESS_KEY_ID`, `BACKUP_S3_SECRET_ACCESS_KEY` | the access key |

The endpoint, bucket and both keys are needed once any of them is set; the service does not start
with half a setup. Then open **Security and maintenance → Backups → Storage** and press **Test connection**: it
writes, lists and deletes a small file, which checks every permission backups need. The same tab
can pause the uploads.

Examples (the values in angle brackets are yours):

| Storage | `BACKUP_S3_ENDPOINT` | `BACKUP_S3_REGION` |
|---|---|---|
| Cloudflare R2 | `https://<account id>.r2.cloudflarestorage.com` | `auto` |
| Backblaze B2 | `https://s3.<region>.backblazeb2.com` | `<region>`, e.g. `eu-central-003` |
| AWS S3 | `https://s3.<region>.amazonaws.com` | `<region>` |
| MinIO | `http://<host>:9000` | leave empty; set `BACKUP_S3_PATH_STYLE=path` |

Keep the bucket **private**, and give the service a key that can reach only that bucket (R2: an
API token with "Object Read & Write" for the one bucket; B2: an application key restricted to the
bucket; AWS: a policy with `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject` and `s3:ListBucket` on
the bucket). The service deletes old copies, so the key needs delete rights. For protection against
a compromised server deleting the copies too, turn on the bucket's versioning or object lock with
a lifecycle rule; the service does not need to know about it.

## Telegram

The bot can send each encrypted backup as a file to Telegram. Nothing to set on the server: open
**Security and maintenance → Backups → Storage**, pick a label under **Send to** and how often, and save.

- The file goes to every chat, forum topic and person with that label, the same places a message to
  that label reaches. The best receiver is a separate label (say `backups`) on a private group of
  the owners, or on the owners themselves; a person gets the file only with a linked Telegram
  account.
- The label must be an ordinary one. A label the system keeps for a role or a residency status
  can't be chosen: whoever may give that role or change a residency would decide who gets the
  whole database. If such a label was saved before 1.46, no files go there and the Storage tab
  asks you to pick an ordinary label.
- **Only encrypted backups are sent.** Without an encryption key, nothing goes to Telegram and the
  run is marked partly done.
- How often: every backup, the first backup of a UTC day, or the first of a week (Monday to
  Sunday). If sending fails, the next backup of the same day or week tries again.
- Telegram takes files from bots up to **50 MB**. A bigger backup is not sent (the run says so);
  use S3 for it. A community database is usually far smaller.
- The bot does not delete old files (Telegram does not let bots delete old messages). Delete them by
  hand if the chat gets long; nothing on the server depends on them.
- The Storage tab shows how many places the label reaches now and when the last file was sent.

To restore from Telegram, download the file from the chat and use it with `homelander restore
--from <file>` like any other backup.

## Ownership documents

Private files live in one file store: the [Property](guide/property.md) module's scans of extracts,
contracts and powers of attorney, the [Projects](guide/projects.md#files) module's receipts and stage
closing photos, the files of questionnaire answers, requests and signatures, the community's [documents](guide/documents.md), and modules' own files.
They are not in the database, so the database backup stays small.

- **Where:** in [S3 storage](#s3-storage) when it is set up and on, as
  `<BACKUP_S3_PREFIX>files/<name>`; otherwise on the server's volume, in `DOCUMENTS_DIR`. By default
  that is `documents/` next to the database (`/data/documents` on Docker and Railway, the same volume).
  See [Files in S3](#files-in-s3).
- **How they are backed up:** each new file is backed up **once**, on its own, encrypted with
  the backup key:
  - to S3 when [S3 storage](#s3-storage) is set up and on, as
    `<BACKUP_S3_PREFIX>documents/homelander-file-<id>-<hash>.<ext>.age`, next to the database backups
    but not mixed with them; the history rules never remove them;
  - otherwise as a file of its own to the [Telegram](#telegram) backup label.
- **Nothing leaves the server unencrypted.** Without an encryption key, or with neither S3 nor a
  Telegram label, documents wait. When that is fixed, they go out by themselves.
- A failed copy is tried again: after 1 minute, then twice as long each time, at most every 6 hours.
- The module works without S3.
- Files from before the one file store keep the names they had (`p<id>-…`, `q<id>-…` and so on) and
  their copies keep theirs (`homelander-doc-…`, `homelander-pfile-…`, `homelander-qfile-…`,
  `homelander-rfile-…`, `homelander-sfile-…`): nothing is copied again. The block below counts every
  file, and `homelander restore documents` brings all of them back.

The **Backups** page shows a block **Ownership documents** once there is any: "N of M backed up",
and when some wait, how many and why ("set an encryption key above", "set up S3 storage or a
Telegram label below").

**Deleting a document** (by an admin, with a reason) removes the file from the server and its copy
from S3. A copy in Telegram cannot be deleted by the bot: delete it in the chat by hand. The audit
log entry `document.deleted` names the file.

### Files in S3

When the `BACKUP_S3_*` variables are set and **Use S3 for backups and stored files** is on (it is on
by default), the files live in the bucket, under `files/`, instead of on the server:

- New files go straight to S3. The files already on the server move there in the background, one by
  one: each is copied, read back and compared, and only then removed from the server. A failed move
  stops and is tried again after 10 minutes; a restart goes on where it stopped.
- Turning the switch off brings them back to the server the same way.
- `homelander restore documents` puts the files it brings back where new files go.
- Reading a file looks on the server first, then in S3, so nothing is missing while files move.
- The Backups page, **Storage** tab, shows how many files are in S3 and on the server, and how many are
  still moving.
- **One place of loss.** The files' backup copies (`documents/`) are in the same S3 storage. If the
  bucket or its keys are lost, both are lost. The page says so. Keep a [Telegram](#telegram) label as
  well, or use storage with versioning or object lock.
- The files are kept in S3 as they would be on the server: plain unless
  [document encryption](#encrypting-the-documents-on-the-server) is on. With it on, they are sealed
  with `DOCUMENTS_KEY` before they leave the server.

### Encrypting the documents on the server

The documents are files on the server's volume. Their backups are always encrypted, but on the volume
they are kept as they are, unless an admin turns on **Backups → Encryption → Documents on the server**.
Then every file (ownership papers, project receipts and photos, poll answer files) is encrypted with
`DOCUMENTS_KEY`, and so is a prepared register export while it waits for download. The panel opens them
as before: the server decrypts each one when it is shown.

**What it protects.** A copy of the volume, or a snapshot of it, that leaks without the server's
variables. It does **not** protect against someone who can open the hosting project (they see the
variables too), a broken-into server, or an admin account in the wrong hands: an admin sees the
documents by design. Against the last one, every look at a document is in the
[audit log](guide/property.md#the-audit-log).

**The key.** `DOCUMENTS_KEY` is 64 hex digits (`openssl rand -hex 32`).

- The Railway template makes one when the service is created. Copy it from the service's
  **Variables** into your safe (a password manager).
- Without one, **Make a documents key** on the page shows a new key once. The server keeps no copy.
  Save it in your safe, then add it to the service's variables as `DOCUMENTS_KEY`. Railway restarts
  the service by itself; the switch works once the server sees the key.
- A key alone changes nothing: the switch is off until an admin turns it on.

**Turning it on (or off).** New files are encrypted at once. The existing ones are encrypted in the
background, one by one, and the page shows how many are left; nothing has to wait for it, and a
restart carries on where it stopped. Turning it off decrypts them the same way. Each file says itself
whether it is encrypted and with which key, so a folder half way through is always read correctly.

**Changing the key.** Put the old key in `DOCUMENTS_KEY_PREVIOUS` and the new one in
`DOCUMENTS_KEY`. Files on the old key stay readable and move to the new one in the background. When
the page shows none left on the previous key, remove `DOCUMENTS_KEY_PREVIOUS`.

**If the key is lost.** The page and the Overview show how many files cannot be opened, and nothing
rewrites them. Put the key back from your safe. Without it, bring the documents back from their
backups: `homelander restore documents` (below) moves each unreadable file into `quarantine/` in the
documents folder (it is kept, not deleted) and restores the document from its backup, encrypted with
the new key. A document whose backup never went out (no backup key, S3 or Telegram label) cannot be
restored, so keep the backups set up.

### Bringing the documents back

The database backup knows which documents existed; the files come back separately.

- **From S3:** `homelander restore --from …` brings back the documents missing on the volume by
  itself, right after the database, when the `BACKUP_S3_*` variables are set. It uses the same
  `--identity` key.
- **From Telegram:**
  1. Save the document files from the backup chat into a folder. In Telegram Desktop: the chat's
     menu → **Export chat history** → tick **Files**. Or download them one by one.
  2. Run:

     ```bash
     homelander restore documents --from <folder> --identity <key file> --yes
     ```

- `homelander restore documents --from s3 --identity <key file> --yes` does the same from S3, for
  example after only the volume was lost.

`restore documents`:

- searches the folder and its sub-folders (a Telegram Desktop export has them);
- skips files already on the volume, and never replaces anything (a file encrypted with a lost
  documents key is moved into `quarantine/` and restored);
- checks each restored file against its SHA-256;
- lists the documents still missing and exits with an error when any is missing.

It needs `DATABASE_PATH` and `DOCUMENTS_DIR` (and `BACKUP_S3_*` for `--from s3`), and `DOCUMENTS_KEY`
when the documents are encrypted on the server. Without
`--identity` it reads the key from `BACKUP_AGE_IDENTITY`. On Docker, run it as `docker compose run
--rm homelander restore documents …` with the folder mounted, as for a [restore](#docker).

## Commands

The same binary runs them. They need only `DATABASE_PATH` (and `BACKUP_DIR`, `DOCUMENTS_DIR` and the
`BACKUP_S3_*` variables), not the service's other secrets, and they work in the distroless image, which has no
shell.

```bash
homelander backup          # one backup now with the stored settings; prints the file name
homelander backup keygen   # a new age key pair
homelander backup list     # the backups in the local folder and in S3
homelander restore --from <file | s3:<name> | s3:latest> [--identity <key file>] --yes
homelander restore documents --from <folder | s3> [--identity <key file>] --yes
```

## Restore

`homelander restore`:

1. downloads the backup first if it is in S3 (`--from s3:homelander-….db.age`, or `s3:latest`
   for the newest), using the `BACKUP_S3_*` variables;
2. decrypts the backup if it is encrypted (`--identity <file>`, or `BACKUP_AGE_IDENTITY`);
3. checks it with `PRAGMA integrity_check`, and checks that it was made by this version or an older
   one;
4. moves the current database and its `-wal`/`-shm` files to `homelander.db.before-restore-<time>`
   (nothing is deleted);
5. puts the backup in place;
6. with the `BACKUP_S3_*` variables set, brings back from S3 the
   [ownership documents](#bringing-the-documents-back) missing on the volume. Without S3 it says how
   many are missing and how to bring them back from Telegram.

On the next start the service runs migrations forward as usual. If something is wrong, stop the
service and put the `before-restore` file back.

**Stop the service first.** A running service keeps writing to the old database.

### Docker

```bash
docker compose stop homelander
docker compose run --rm homelander restore --from /data/backups/homelander-20261128T030000Z.db.age --identity /keys/homelander-backup-key.txt --yes
docker compose start homelander
```

Mount the key file read-only for that one run (for example `-v ~/homelander-backup-key.txt:/keys/homelander-backup-key.txt:ro`
with `docker run`), and do not leave it on the server.

### Linux box (systemd)

```bash
sudo systemctl stop homelander
sudo -u homelander env DATABASE_PATH=/var/lib/homelander/homelander.db homelander restore --from /var/lib/homelander/backups/homelander-20261128T030000Z.db.age --identity ~/homelander-backup-key.txt --yes
sudo systemctl start homelander
```

### Railway

The service cannot be stopped while a command runs in it, so the restore runs *as* the service for
one deploy:

1. Service → **Variables**: add `BACKUP_AGE_IDENTITY` with the contents of your key file (only for
   an encrypted backup).
2. Service → **Settings → Deploy → Custom Start Command**:
   `/homelander restore --from /data/backups/homelander-20261128T030000Z.db.age --yes`.
   The file names are on the Backups page.
3. Deploy, and wait for the log line `restored … start the service to finish`. The command then
   exits, so Railway shows the deployment as stopped or failed (no health check). That is
   expected.
4. Remove the start command and the `BACKUP_AGE_IDENTITY` variable, and deploy again. The service
   starts on the restored database.

### A new server, from S3

When the disk is gone, start from an empty data folder with the same `BACKUP_S3_*` variables and
the private key. (No S3? Download the newest file from Telegram instead and use
`--from <file>`.)

```bash
homelander backup list
homelander restore --from s3:latest --identity homelander-backup-key.txt --yes
```

Then start the service as usual. On Docker, run the two commands with `docker compose run --rm
homelander …` before `docker compose up -d`. On Railway, use the start command
`/homelander restore --from s3:latest --yes` with `BACKUP_AGE_IDENTITY`, as above.

### Checking a backup without restoring

With the [sqlite3](https://sqlite.org/cli.html) and [age](https://age-encryption.org) tools on
your computer:

```bash
age --decrypt -i homelander-backup-key.txt -o copy.db homelander-20261128T030000Z.db.age
sqlite3 copy.db "PRAGMA integrity_check; SELECT count(*) FROM users;"
```
