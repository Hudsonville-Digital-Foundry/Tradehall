//! Telling owners about new releases, and the migration commands the container runs on start.

use app::testing::{owner, staff_with};
use app::updates::{self, Release, Status};
use laravel::http::client;
use laravel::process;
use laravel::testing::prelude::*;
use tradehall_core::settings;

fn checks_off() -> Application {
    app::testing::configure()
        .with_env("TRADEHALL_UPDATE_CHECK", "false")
        .create()
}

fn private_repository() -> Application {
    app::testing::configure()
        .with_env("TRADEHALL_UPDATE_TOKEN", "github_pat_test")
        .create()
}

fn prerelease_channel() -> Application {
    app::testing::configure()
        .with_env("TRADEHALL_UPDATE_CHANNEL", "prerelease")
        .create()
}

fn release(tag: &str, prerelease: bool) -> serde_json::Value {
    json!({
        "tag_name": tag,
        "name": format!("Tradehall {tag}"),
        "html_url": format!("https://github.com/hudsonville-digital-foundry/tradehall/releases/tag/{tag}"),
        "published_at": "2026-12-01T12:00:00Z",
        "draft": false,
        "prerelease": prerelease,
        "body": format!("What changed in {tag}."),
    })
}

/// GitHub with a draft, a release candidate, two stable releases out of order, and a tag that
/// isn't a version.
fn github() -> client::HttpFake {
    client::fake()
        .with(
            "api.github.com/repos/hudsonville-digital-foundry/tradehall/releases*",
            json!([
                { "tag_name": "v99.0.0", "draft": true, "prerelease": false },
                release("v10.1.0-rc.1", true),
                release("v9.0.0", false),
                release("v10.0.0", false),
                release("nightly", false),
            ]),
        )
        .prevent_stray_requests()
}

async fn store_latest(version: &str) -> laravel::Result<()> {
    settings::put(
        "updates.status",
        &Status {
            checked_at: Some(laravel::now().timestamp()),
            latest: Some(Release {
                version: version.to_owned(),
                name: format!("Tradehall {version}"),
                url: String::new(),
                published_at: None,
                prerelease: false,
                notes: String::new(),
            }),
            error: None,
        },
    )
    .await
}

// Checking.

#[laravel::test]
async fn the_check_stores_the_newest_stable_release(app: Application) -> laravel::Result<()> {
    let http = github();

    app.command("updates:check")
        .await
        .assert_successful()
        .assert_error_output_contains("Tradehall 10.0.0 is available.");

    let status = updates::status().await?;
    let latest = status.latest.expect("a release");
    assert_eq!(latest.version, "10.0.0");
    assert_eq!(latest.notes, "What changed in v10.0.0.");
    assert!(status.checked_at.is_some());
    assert!(status.error.is_none());

    http.assert_sent(|request| {
        request.header("user-agent") == Some(&format!("tradehall/{}", env!("CARGO_PKG_VERSION")))
            && request.header("authorization").is_none()
    });

    Ok(())
}

#[laravel::test(app = prerelease_channel)]
async fn the_prerelease_channel_hears_about_release_candidates(app: Application) -> laravel::Result<()> {
    let _http = github();

    app.command("updates:check").await.assert_successful();

    assert_eq!(
        updates::status().await?.latest.expect("a release").version,
        "10.1.0-rc.1"
    );

    Ok(())
}

#[laravel::test(app = private_repository)]
async fn a_token_is_sent_for_a_private_repository(app: Application) -> laravel::Result<()> {
    let http = github();

    app.command("updates:check").await.assert_successful();

    http.assert_sent(|request| request.header("authorization") == Some("Bearer github_pat_test"));

    Ok(())
}

#[laravel::test]
async fn the_check_runs_at_most_once_a_day(app: Application) -> laravel::Result<()> {
    let http = github();

    app.command("updates:check").await.assert_successful();
    app.command("updates:check")
        .await
        .assert_successful()
        .assert_error_output_contains("Checked for updates within the last day.");
    http.assert_sent_count(1);

    app.travel(25.hours());
    app.command("updates:check").await.assert_successful();
    http.assert_sent_count(2);

    Ok(())
}

#[laravel::test]
async fn a_failed_check_keeps_the_last_answer_and_says_why(app: Application) -> laravel::Result<()> {
    store_latest("10.0.0").await?;
    let _http = client::fake().with("api.github.com/*", 404).prevent_stray_requests();

    app.command("updates:check --force")
        .await
        .assert_successful()
        .assert_error_output_contains("GitHub answered with status 404.");

    let status = updates::status().await?;
    assert_eq!(status.latest.expect("the stored release").version, "10.0.0");
    assert_eq!(status.error.as_deref(), Some("GitHub answered with status 404."));

    Ok(())
}

#[laravel::test(app = checks_off)]
async fn turning_checks_off_stops_asking_github(app: Application) -> laravel::Result<()> {
    let http = client::fake().prevent_stray_requests();

    app.command("updates:check --force").await.assert_successful();

    http.assert_nothing_sent();

    Ok(())
}

// Telling owners.

#[laravel::test]
async fn the_dashboard_tells_owners_about_a_newer_release(app: Application) -> laravel::Result<()> {
    store_latest("10.0.0").await?;

    app.get("/")
        .acting_as(&owner().await?)
        .await
        .assert_inertia()
        .equals("update.version", "10.0.0");

    let technician = staff_with(&["clients.view"]).await?;
    app.get("/")
        .acting_as(&technician)
        .await
        .assert_inertia()
        .equals("update", json!(null));

    Ok(())
}

#[laravel::test]
async fn the_dashboard_stays_quiet_on_the_latest_version(app: Application) -> laravel::Result<()> {
    store_latest(env!("CARGO_PKG_VERSION")).await?;

    app.get("/")
        .acting_as(&owner().await?)
        .await
        .assert_inertia()
        .equals("update", json!(null));

    Ok(())
}

#[laravel::test(app = checks_off)]
async fn the_dashboard_stays_quiet_when_checks_are_off(app: Application) -> laravel::Result<()> {
    store_latest("10.0.0").await?;

    app.get("/")
        .acting_as(&owner().await?)
        .await
        .assert_inertia()
        .equals("update", json!(null));

    Ok(())
}

#[laravel::test]
async fn the_settings_page_shows_the_running_version_and_the_release(app: Application) -> laravel::Result<()> {
    store_latest("10.0.0").await?;

    app.get("/settings/updates")
        .acting_as(&owner().await?)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Settings/Updates")
        .equals("running.version", env!("CARGO_PKG_VERSION"))
        .equals("available", true)
        .equals("status.latest.version", "10.0.0")
        .equals("image", "ghcr.io/hudsonville-digital-foundry/tradehall")
        .equals("checks_enabled", true);

    Ok(())
}

#[laravel::test]
async fn staff_without_the_permission_cant_open_it(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view"]).await?;

    app.get("/settings/updates").acting_as(&user).await.assert_forbidden();
    app.post("/settings/updates/check")
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn owners_can_check_now(app: Application) -> laravel::Result<()> {
    let http = github();

    app.post("/settings/updates/check")
        .acting_as(&owner().await?)
        .await
        .assert_redirect_to("/settings/updates");

    http.assert_sent_count(1);
    assert_eq!(updates::status().await?.latest.expect("a release").version, "10.0.0");

    Ok(())
}

// Migrating on start.

#[laravel::test]
async fn migrate_safely_runs_migrate_and_records_the_version(app: Application) -> laravel::Result<()> {
    let processes = process::fake().with("* migrate --force", "No pending migrations found.\n");

    app.command("migrate:safely")
        .await
        .assert_successful()
        .assert_output_contains("No pending migrations found.");

    processes.assert_ran_where(|process| {
        process.program() == std::env::current_exe().unwrap().as_os_str()
            && process.arguments() == ["migrate", "--force"]
    });
    assert_eq!(
        settings::get::<String>("system.version").await?.as_deref(),
        Some(env!("CARGO_PKG_VERSION"))
    );

    Ok(())
}

#[laravel::test]
async fn migrate_safely_fails_when_migrate_fails(app: Application) -> laravel::Result<()> {
    let _processes = process::fake().with(
        "* migrate --force",
        process::result().error_output("relation already exists\n").exit_code(1),
    );

    app.command("migrate:safely").await.assert_failed();

    assert!(settings::get::<String>("system.version").await?.is_none());

    Ok(())
}

#[laravel::test]
async fn migrate_safely_refuses_a_database_too_old_to_update(app: Application) -> laravel::Result<()> {
    let processes = process::fake();
    settings::put("system.version", &"0.0.1").await?;

    app.command("migrate:safely").await.assert_failed();

    processes.assert_nothing_ran();

    Ok(())
}

#[laravel::test]
async fn migrate_wait_returns_once_nothing_is_pending(app: Application) -> laravel::Result<()> {
    assert!(app::console::schema::pending().await?.is_empty());

    app.command("migrate:wait --timeout 5").await.assert_successful();

    Ok(())
}
