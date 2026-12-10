# Restore drill

A backup only counts once you've restored it. Run this drill every quarter, and after any change to backups, the database, or the server, so you know how long a restore takes and that nothing is missing afterwards. It restores onto a scratch database, so production keeps running.

## What you need

- A recent backup: the newest from `tradehall backup:list`, or one downloaded from **Settings > Backups**.
- The server's `APP_KEY`. Integration keys, two-factor secrets, and storage keys are encrypted with it, so a restore with another key loses them. Keep it in your password manager, apart from the server.
- An empty PostgreSQL database the same major version as production, or newer.

## Steps

1. Note the time, then fingerprint every table on the source. Save this as `fingerprint.sql`:

   ```sql
   create or replace function pg_temp.fp(t text) returns text language plpgsql as $$
   declare r text;
   begin
     execute format('select count(*)::text || '':'' || coalesce(md5(string_agg(md5(x::text), '''' order by md5(x::text))), '''') from %I x', t) into r;
     return r;
   end $$;
   select tablename || ' ' || pg_temp.fp(tablename) from pg_tables where schemaname = 'public' order by tablename;
   ```

   Run `tradehall backup:run`, then right away `psql "$SOURCE_URL" -At -f fingerprint.sql > before.txt`, so the two match. On a busy server, stop the worker and scheduler for the minute this takes.

2. Point a second copy of Tradehall at the scratch database, with the same `APP_KEY` and `DATABASE_URL` set to the scratch database, and run `tradehall migrate --force` to create the tables, as a new server's first start does.

3. Restore and time it:

   ```sh
   time tradehall backup:restore --file tradehall-....dump --force
   tradehall migrate --force
   ```

4. Compare: `psql "$SCRATCH_URL" -At -f fingerprint.sql > after.txt && diff before.txt after.txt`. Only `backup_runs` may differ, since it records the backup itself.

5. Start that copy (`tradehall serve --port 8123`), sign in, and open Clients, Tickets, Invoices, Settings > Integrations, and Settings > Backups. Integrations should show their saved keys as set, not as needing setup.

6. Drop the scratch database and write the results below.

## Results

| Date | Version | Database | Backup | Restore onto a new database | Restore in place | Tables match | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 2026-12-10 | 0.8.3 (main) | 126 MB, 129 tables, about 210,000 rows (demo data plus generated history) | 3.4 s, 22.4 MB dump | 0.9 s migrate + 3.6 s restore (including the before-restore copy) | 6.6 s | Yes, all 129 except `backup_runs` | Local PostgreSQL 16. Signed in and opened every page above on the restored copy. Bucket download not part of this run. |

On these numbers the database is never the slow part. Restoring onto a new server is mostly provisioning it: plan on 15 to 30 minutes (an estimate; that path hasn't been timed yet), nearly all of it creating the droplet, pointing DNS, and running `install.sh`, as [Onto a new server](backups-and-storage.md#onto-a-new-server) describes.
