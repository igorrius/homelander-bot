# Backups

Everything Homelander stores is in one SQLite file (`DATABASE_PATH`): people, houses, chats,
labels, the site and its picture, pages with their files, the data space and module data. A backup
is one copy of that file, so a restore brings everything back at once.

Design: [database backups](superpowers/specs/2026-11-28-database-backups-design.md).

## How it works

- The service makes the backups itself, on a schedule set in the admin panel (**Settings →
  Backups**). It needs no cron, so it works the same on Railway, in Docker and on a small Linux box.
- Each backup is a consistent snapshot of the live database. It uses `VACUUM INTO`, SQLite's online
  copy, so the service keeps running while it is taken. The copy is checked with
  `PRAGMA integrity_check` before it gets its final name. A file named `homelander-*.db` or
  `homelander-*.db.age` is always a complete, checked backup.
- Backups go to the local folder `BACKUP_DIR`. By default that is `backups/` next to the database
  (`/data/backups` on Railway).
- History: the newest backup of each of the last 7 days, 4 weeks and 6 months is kept (you can
  change the numbers). The newest backup is never deleted.
- Every run is listed on the Backups page and in the audit log. The Overview page warns when
  backups are off or none has succeeded for two periods.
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
| Admin panel | on/off, how often (6, 12 or 24 hours), the hour (UTC), how many backups to keep, the encryption key |
| `BACKUP_DIR` | the local folder; default `backups/` next to `DATABASE_PATH` |
| `BACKUP_DISABLED=true` | no scheduled backups whatever the panel says (e.g. a staging copy of production data). "Back up now" and the CLI still work. |
| `BACKUP_AGE_IDENTITY` | the private key, **only** while restoring on a host where you can set nothing but variables (Railway). Remove it right after. |

### Keep a copy off the disk

A folder on the same disk as the database survives deletions and bad updates, but not losing the
disk. Until S3 and Telegram destinations arrive (the next phases of issue #26):

- **Docker / Linux box:** mount another disk, a USB stick or a NAS share and set `BACKUP_DIR` to
  it, or copy the folder elsewhere with your usual tools (rsync, restic, …). Encrypted backups are
  safe to copy anywhere.
- **Railway:** keep Railway's own volume backups on as well (see
  [deploy-railway.md](deploy-railway.md) step 6).

## Commands

The same binary runs them. They need only `DATABASE_PATH` (and `BACKUP_DIR`), not the service's
secrets, and they work in the distroless image, which has no shell.

```bash
homelander backup          # one backup now with the stored settings; prints the file name
homelander backup keygen   # a new age key pair
homelander restore --from <file> [--identity <key file>] --yes
```

## Restore

`homelander restore`:

1. decrypts the backup if it is encrypted (`--identity <file>`, or `BACKUP_AGE_IDENTITY`);
2. checks it with `PRAGMA integrity_check`, and checks that it was made by this version or an older
   one;
3. moves the current database and its `-wal`/`-shm` files to `homelander.db.before-restore-<time>`
   (nothing is deleted);
4. puts the backup in place.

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

### Checking a backup without restoring

With the [sqlite3](https://sqlite.org/cli.html) and [age](https://age-encryption.org) tools on
your computer:

```bash
age --decrypt -i homelander-backup-key.txt -o copy.db homelander-20261128T030000Z.db.age
sqlite3 copy.db "PRAGMA integrity_check; SELECT count(*) FROM users;"
```
