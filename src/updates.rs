//! Which version of Tradehall is running, and whether a newer release is out.
//!
//! The `updates:check` command reads the release list from GitHub at most once a day and stores
//! what it found under the `updates.status` setting. Nothing is downloaded or installed: the
//! settings page and dashboard tell owners a release exists and how to update their kind of
//! install.

use laravel::config::Section;
use laravel::console::{Console, command};
use laravel::http::client;
use laravel::prelude::*;
use laravel::time::Timestamp;
use semver::Version;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use tradehall_core::settings;

const STATUS_KEY: &str = "updates.status";
const CHECK_EVERY_HOURS: i64 = 24;
const NOTES_LIMIT: usize = 20_000;

#[derive(Debug, Clone, Section)]
pub struct UpdatesConfig {
    /// Set to false to stop asking GitHub for new releases.
    #[env("TRADEHALL_UPDATE_CHECK", default = true)]
    pub check: bool,
    #[env("TRADEHALL_UPDATE_REPOSITORY", default = "hudsonville-digital-foundry/tradehall")]
    pub repository: String,
    /// `stable`, or `prerelease` to hear about release candidates too.
    #[env("TRADEHALL_UPDATE_CHANNEL", default = "stable")]
    pub channel: String,
    /// A GitHub token, needed only while the repository is private.
    #[env("TRADEHALL_UPDATE_TOKEN", default = "")]
    pub token: String,
    /// `compose`, `kubernetes`, or `other`. Left empty, Tradehall works it out.
    #[env("TRADEHALL_INSTALL", default = "")]
    pub install: String,
}

/// The build that is running.
#[derive(Debug, Clone, Serialize)]
pub struct Running {
    pub version: &'static str,
    pub commit: &'static str,
    /// `release` for a tagged release image, `edge` for an image built from main, and `custom`
    /// for anything else, such as an image with extra modules compiled in.
    pub build: &'static str,
}

pub fn running() -> Running {
    Running {
        version: env!("CARGO_PKG_VERSION"),
        commit: env!("TRADEHALL_COMMIT"),
        build: match env!("TRADEHALL_BUILD") {
            "release" => "release",
            "edge" => "edge",
            _ => "custom",
        },
    }
}

/// What the last check found.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct Status {
    pub checked_at: Option<Timestamp>,
    pub latest: Option<Release>,
    pub error: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct Release {
    pub version: String,
    pub name: String,
    pub url: String,
    pub published_at: Option<String>,
    pub prerelease: bool,
    pub notes: String,
}

impl Release {
    /// Whether this release is newer than the running build.
    pub fn is_newer(&self) -> bool {
        match (Version::parse(&self.version), Version::parse(running().version)) {
            (Ok(latest), Ok(current)) => latest > current,
            _ => false,
        }
    }
}

pub async fn status() -> laravel::Result<Status> {
    Ok(settings::get(STATUS_KEY).await?.unwrap_or_default())
}

/// The newer release owners should hear about, if there is one.
pub async fn available() -> laravel::Result<Option<Release>> {
    if !config().check {
        return Ok(None);
    }

    Ok(status().await?.latest.filter(Release::is_newer))
}

/// Ask GitHub for the newest release on the configured channel and store the answer. A failed
/// request is stored too, so the settings page can say why it has no answer.
pub async fn check() -> laravel::Result<Status> {
    let mut status = status().await?;
    status.checked_at = Some(laravel::now().timestamp());

    match newest_release().await {
        Ok(latest) => {
            status.latest = latest;
            status.error = None;
        }
        Err(error) => {
            tracing::warn!(%error, "update check failed");
            status.error = Some(error);
        }
    }

    settings::put(STATUS_KEY, &status).await?;

    Ok(status)
}

async fn newest_release() -> Result<Option<Release>, String> {
    let config = config();
    let mut request = client::get(format!(
        "https://api.github.com/repos/{}/releases?per_page=30",
        config.repository
    ))
    .header("Accept", "application/vnd.github+json")
    .header("User-Agent", format!("tradehall/{}", running().version));

    if !config.token.is_empty() {
        request = request.token(config.token.clone());
    }

    let response = request.await.map_err(|error| error.to_string())?;
    let status = response.status().as_u16();

    if status != 200 {
        return Err(format!("GitHub answered with status {status}."));
    }

    let releases: Vec<Value> = response
        .json()
        .map_err(|_| "GitHub sent a release list Tradehall couldn't read.".to_owned())?;
    let include_prereleases = config.channel == "prerelease";

    Ok(releases
        .iter()
        .filter_map(release_from)
        .filter(|(_, release)| include_prereleases || !release.prerelease)
        .max_by(|(a, _), (b, _)| a.cmp(b))
        .map(|(_, release)| release))
}

fn release_from(release: &Value) -> Option<(Version, Release)> {
    if release["draft"].as_bool().unwrap_or(false) {
        return None;
    }

    let tag = release["tag_name"].as_str()?;
    let version = Version::parse(tag.trim_start_matches('v')).ok()?;
    let notes: String = release["body"]
        .as_str()
        .unwrap_or_default()
        .chars()
        .take(NOTES_LIMIT)
        .collect();

    Some((
        version.clone(),
        Release {
            version: version.to_string(),
            name: release["name"]
                .as_str()
                .filter(|name| !name.is_empty())
                .unwrap_or(tag)
                .to_owned(),
            url: release["html_url"].as_str().unwrap_or_default().to_owned(),
            published_at: release["published_at"].as_str().map(str::to_owned),
            prerelease: release["prerelease"].as_bool().unwrap_or(false) || !version.pre.is_empty(),
            notes,
        },
    ))
}

/// How this copy of Tradehall was installed, which decides the update steps owners see.
pub fn install() -> &'static str {
    match config().install.as_str() {
        "compose" | "docker" => "compose",
        "kubernetes" => "kubernetes",
        "other" => "other",
        _ if std::env::var_os("KUBERNETES_SERVICE_HOST").is_some() => "kubernetes",
        _ if std::path::Path::new("/.dockerenv").exists() => "compose",
        _ => "other",
    }
}

pub fn config() -> UpdatesConfig {
    laravel::config().section::<UpdatesConfig>().clone()
}

/// Check for a new Tradehall release when the last check is a day old. The scheduler runs this hourly, so
/// a new install hears about releases within the hour instead of the next day.
#[command("updates:check")]
pub async fn check_command(
    /// Check even if the last check was less than a day ago.
    #[arg(long)]
    force: bool,
    console: &mut Console,
) -> laravel::Result<()> {
    if !config().check {
        console.info("Update checks are turned off (TRADEHALL_UPDATE_CHECK=false).");
        return Ok(());
    }

    if !force && checked_recently().await? {
        console.info("Checked for updates within the last day.");
        return Ok(());
    }

    let status = check().await?;

    match (
        &status.error,
        status.latest.as_ref().filter(|release| release.is_newer()),
    ) {
        (Some(error), _) => console.warn(format!("Couldn't check for updates: {error}")),
        (None, Some(release)) => console.info(format!("Tradehall {} is available.", release.version)),
        (None, None) => console.info("Tradehall is up to date."),
    }

    Ok(())
}

async fn checked_recently() -> laravel::Result<bool> {
    let Some(checked_at) = status().await?.checked_at else {
        return Ok(false);
    };

    Ok(checked_at.plus(CHECK_EVERY_HOURS.hours()).is_future())
}
