//! Migrations that are safe to run on every start.
//!
//! The container entrypoint runs `migrate:safely` before serving and `migrate:wait` before the
//! queue worker and scheduler, so several replicas can start together and none of them runs new
//! code against an old schema.

use std::collections::BTreeSet;
use std::time::Duration;

use laravel::console::{Console, command};
use laravel::db;
use laravel::prelude::*;
use laravel::process::Process;
use semver::Version;
use tradehall_core::settings;

use crate::updates;

/// Any number works as long as nothing else in the database takes the same advisory lock.
const LOCK_KEY: i64 = 0x7472_6164_6568_616c; // "tradehal"
const VERSION_KEY: &str = "system.version";

/// The oldest version this build can migrate from. A release that drops a step older installs
/// rely on raises it, and its notes name the release to update through first.
pub const MIN_UPGRADE_FROM: &str = "0.1.0";

/// Run pending migrations while holding a database lock, so two app replicas never migrate at once.
#[command("migrate:safely")]
pub async fn migrate_safely(console: &mut Console) -> laravel::Result<()> {
    let current = updates::running().version;

    if let Some(previous) = installed_version().await {
        refuse_skipped_versions(&previous, current)?;

        if newer(&previous, current) {
            console.warn(format!(
                "This database was last migrated by Tradehall {previous}, which is newer than this build ({current}). \
                 Starting anyway; roll forward again if anything misbehaves."
            ));
        }
    }

    // The transaction keeps one connection, and so the lock, until the migrations finish. They
    // run in a child process because every query in this task would otherwise join the transaction.
    db::transaction(async |tx| {
        db::query!(tx, "SELECT pg_advisory_xact_lock({LOCK_KEY})")
            .select()
            .await?;

        let exe = std::env::current_exe()?;
        let result = Process::new([exe.to_string_lossy().into_owned(), "migrate".into(), "--force".into()])
            .forever()
            .run()
            .await?;

        console.line(result.output().trim_end());
        if !result.error_output().trim().is_empty() {
            console.line(result.error_output().trim_end());
        }
        result.ensure_successful()?;

        Ok(())
    })
    .await?;

    settings::put(VERSION_KEY, &current).await?;

    Ok(())
}

/// Wait until every migration this build knows about has run, for the worker and scheduler.
#[command("migrate:wait")]
pub async fn migrate_wait(
    /// Give up after this many seconds.
    #[arg(long, default_value_t = 600)]
    timeout: i64,
    console: &mut Console,
) -> laravel::Result<()> {
    let deadline = laravel::now().plus(timeout.seconds());
    let mut said_waiting = false;

    loop {
        match pending().await {
            Ok(pending) if pending.is_empty() => return Ok(()),
            Ok(pending) if !said_waiting => {
                console.info(format!("Waiting for {} migration(s) to run first...", pending.len()));
                said_waiting = true;
            }
            Err(error) if !said_waiting => {
                console.info(format!("Waiting for the database: {error}"));
                said_waiting = true;
            }
            _ => {}
        }

        if deadline.is_past() {
            return Err(laravel::abort_with(
                503,
                format!("Migrations still pending after {timeout} seconds; is the app container running?"),
            ));
        }

        tokio::time::sleep(Duration::from_secs(2)).await;
    }
}

/// Migrations this build ships that the database hasn't recorded yet.
pub async fn pending() -> laravel::Result<Vec<String>> {
    let migrations = laravel::resolve::<db::Migrations>().await?;
    let known: Vec<&'static str> = migrations.by_name().into_keys().collect();

    let has_table = db::query!("SELECT to_regclass('migrations') IS NOT NULL")
        .scalar::<bool>()
        .await?
        .unwrap_or(false);

    let mut ran = BTreeSet::new();
    if has_table {
        for row in db::query!("SELECT migration FROM migrations").select().await? {
            ran.insert(row.try_get::<String>("migration")?);
        }
    }

    Ok(known
        .into_iter()
        .filter(|name| !ran.contains(*name))
        .map(str::to_owned)
        .collect())
}

/// The version that last migrated this database. A new database, or one migrated before
/// Tradehall recorded versions, has none.
async fn installed_version() -> Option<String> {
    settings::get::<String>(VERSION_KEY).await.ok().flatten()
}

fn refuse_skipped_versions(previous: &str, current: &str) -> laravel::Result<()> {
    if newer(MIN_UPGRADE_FROM, previous) {
        return Err(laravel::abort_with(
            500,
            format!(
                "This database was last migrated by Tradehall {previous}. Tradehall {current} can only \
                 update from {MIN_UPGRADE_FROM} or later, so update to {MIN_UPGRADE_FROM} first."
            ),
        ));
    }

    Ok(())
}

/// Whether `a` is a newer version than `b`. Versions that don't parse compare as equal.
fn newer(a: &str, b: &str) -> bool {
    matches!((Version::parse(a), Version::parse(b)), (Ok(a), Ok(b)) if a > b)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn compares_versions() {
        assert!(newer("0.2.0", "0.1.9"));
        assert!(newer("1.0.0", "1.0.0-rc.1"));
        assert!(!newer("0.1.0", "0.1.0"));
        assert!(!newer("garbage", "0.1.0"));
    }

    #[test]
    fn refuses_versions_older_than_the_minimum() {
        assert!(refuse_skipped_versions(MIN_UPGRADE_FROM, "9.9.9").is_ok());
        assert!(refuse_skipped_versions("0.0.1", "9.9.9").is_err());
    }
}
