# Releases and updates

## Cutting a release

1. Set `version` in the root `Cargo.toml` to the new version and merge that to main.
2. Tag the merge commit and push the tag: `git tag v0.2.0 && git push origin v0.2.0`.

`.github/workflows/release.yml` checks the tag matches `Cargo.toml`, pushes the image to GHCR as `0.2.0`, `0.2`, and `latest` (and `2` once the major version is above 0), and creates the GitHub release with generated notes. Edit the release afterwards to add anything owners need to know, such as a version they must update through first.

A tag with a suffix, such as `v0.2.0-rc.1`, publishes a prerelease. It doesn't move `latest`, and only installs with `TRADEHALL_UPDATE_CHANNEL=prerelease` hear about it.

Every push to main still publishes the edge image as `main` and `sha-<short>`.

## How installs hear about it

`updates:check` runs hourly from the scheduler and asks GitHub at most once a day (`src/updates.rs`). It stores the newest release on the install's channel under the `updates.status` setting. Staff holding `system.updates` see a banner on the dashboard and the release notes under Settings > About and updates, with update steps for how that copy was installed. Nothing is downloaded or installed automatically.

The running version comes from `Cargo.toml`; the image workflows pass the commit and the build kind (`release` or `edge`) as build args, which `build.rs` bakes in. Anything else, including `docker compose up` from a checkout, reports itself as a custom build.

## Writing migrations that survive updates

The app container runs `migrate:safely` on every start. It holds a Postgres advisory lock while it migrates, so replicas take turns, and records the version that migrated under `system.version`. The worker and scheduler run `migrate:wait` first, so they never run new code against an old schema.

Owners may roll back one release if something goes wrong, so a migration must leave the schema usable by the previous release:

- Add before you remove. Add a column or table in one release, start using it, and drop the old one in a later release.
- New columns are nullable or have a default, so the previous release can still insert rows.
- Don't rename a column or table in place. Add the new one, copy the data, and drop the old one a release later.
- Backfills that take a while go in a queued job, not the migration, so startup stays quick.

When a release drops support for updating from very old versions (for example, it deletes a compatibility step), raise `MIN_UPGRADE_FROM` in `src/console/schema.rs` and say in the release notes which version to update through first. `migrate:safely` refuses to start on a database last migrated by an older version.
