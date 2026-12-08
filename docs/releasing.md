# Releases and updates

## Cutting a release

Set `Version` in `updates/updates.go` to the new version, add a `## 0.2.0` section to `changelog.md` with what owners need to know, and merge that to main. Merging is the release: nobody pushes a tag.

`.github/workflows/release.yml` runs on every push to main. When `Version` has no GitHub release yet and `changelog.md` has its section, it tags the merge commit `v0.2.0`, pushes the image to GHCR as `0.2.0`, `0.2`, and `latest` (and `2` once the major version is above 0), and creates the GitHub release. Its notes are the version's section of `changelog.md` followed by GitHub's list of merged pull requests. Owners read them under Settings > About and updates, so put anything they must do there, such as a version they must update through first or a new setting to look at. A push that leaves `Version` alone, or whose version is already released, does nothing.

A `Version` bump without its changelog section fails the run, so a release never goes out without notes. If a release fails after the tag is made, for example while pushing the image, press Run workflow on the Release workflow in GitHub's Actions tab (the GitHub mobile app has it too) to release the existing tag again. When the tagged code itself is the problem, raise `Version` to the next patch with a changelog section, and merge that instead. Pushing a `v0.2.0` tag by hand still works and is checked against `Version` the same way.

A version with a suffix, such as `0.2.0-rc.1`, publishes a prerelease. It doesn't move `latest`, and only installs with `TRADEHALL_UPDATE_CHANNEL=prerelease` hear about it.

Every push to main still publishes the edge image as `main` and `sha-<short>`.

## How installs hear about it

`updates:check` runs hourly from the scheduler and asks GitHub at most once a day (`updates/updates.go`). It stores the newest release on the install's channel under the `updates.status` setting. Staff holding `system.updates` see a banner on the dashboard and the release notes under Settings > About and updates. Servers set up by `deploy/install.sh`, and hosting platforms with a deploy hook, install it from there with one click or automatically; other installs get update steps for how they were installed. See `updating.md`.

The running version is `updates.Version`; the image workflows pass the commit and the build kind (`release` or `edge`) as build args, which the Dockerfile links into the binary with `-ldflags -X`. A binary built from a git checkout without them still reports its commit from Go's embedded build info. Anything else, including `docker compose up` from a checkout, reports itself as a custom build.

## Writing migrations that survive updates

The app container runs `migrate:safely` on every start. It holds a Postgres advisory lock while it migrates, so replicas take turns, and records the version that migrated under `system.version`. The worker and scheduler run `migrate:wait` first, so they never run new code against an old schema.

Owners may roll back one release if something goes wrong, so a migration must leave the schema usable by the previous release:

- Add before you remove. Add a column or table in one release, start using it, and drop the old one in a later release.
- New columns are nullable or have a default, so the previous release can still insert rows.
- Don't rename a column or table in place. Add the new one, copy the data, and drop the old one a release later.
- Backfills that take a while go in a queued job, not the migration, so startup stays quick.

When a release drops support for updating from very old versions (for example, it deletes a compatibility step), raise `MinUpgradeFrom` in `updates/migrations.go` and say in the release notes which version to update through first. `migrate:safely` refuses to start on a database last migrated by an older version.

## Upgrade checks

`.github/workflows/upgrade.yml` checks that an install on an older release can jump straight to this build. For each release in its list, it starts that release's published image on an empty database, which migrates and seeds the demo data. Then it starts this build on the same database and storage, as an update does. The build must migrate with `migrate:safely`, leave no migration pending, record its version under `system.version`, keep every row the old release had, and serve the main staff and portal pages to the demo accounts.

It runs a few spot checks rather than every release: the oldest release this build supports (`MinUpgradeFrom`) and the first release of the latest minor line on PostgreSQL, and the first release with SQLite on SQLite. When a new minor version ships, move the latest-minor entry along; when `MinUpgradeFrom` goes up, move the oldest one. The workflow runs on release pull requests (any change to `updates/updates.go`), nightly when main has new commits, and from Run workflow. It isn't part of the required CI ok check.

To run one locally with Docker, build an image with `docker build -t tradehall:upgrade .`, then run `tests/upgrade/check.sh 0.2.0 postgres tradehall:upgrade` (or `sqlite`).
