//! How the installation presents itself: its name, logo, and colour, on staff pages, the client
//! portal, and the login page.
//!
//! This is the start of white labelling. Everything a client sees should read its name and look
//! from here rather than from `APP_NAME` or hard-coded copy.

use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use serde::{Deserialize, Serialize};

use crate::settings;

const PROFILE: &str = "branding.profile";
const LOGO: &str = "branding.logo";

/// The accent colour when none is set: Tailwind's amber-700, the colour Tradehall shipped with.
pub const DEFAULT_COLOR: &str = "#b45309";

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Profile {
    /// The business name. Empty means the app's configured name.
    pub name: String,
    pub color: Option<String>,
    pub support_email: Option<String>,
    pub support_phone: Option<String>,
    pub portal_welcome: Option<String>,
    pub hide_powered_by: bool,
    /// Changes with each upload, so browsers fetch a replaced logo instead of a cached one.
    pub logo_version: Option<String>,
}

/// The branding pages and emails use, with defaults filled in.
#[derive(Clone, Debug, Serialize)]
pub struct Brand {
    pub name: String,
    pub color: String,
    pub logo_url: Option<String>,
    pub support_email: Option<String>,
    pub support_phone: Option<String>,
    pub portal_welcome: Option<String>,
    pub powered_by: bool,
}

pub async fn profile() -> laravel::Result<Profile> {
    Ok(settings::get(PROFILE).await?.unwrap_or_default())
}

pub async fn save(profile: &Profile) -> laravel::Result<()> {
    settings::put(PROFILE, profile).await
}

pub async fn current() -> laravel::Result<Brand> {
    let profile = profile().await?;
    let name = match profile.name.trim() {
        "" => laravel::config().app.name.clone(),
        name => name.to_owned(),
    };

    Ok(Brand {
        name,
        color: profile.color.unwrap_or_else(|| DEFAULT_COLOR.to_owned()),
        logo_url: profile
            .logo_version
            .map(|version| format!("/branding/logo?v={version}")),
        support_email: profile.support_email,
        support_phone: profile.support_phone,
        portal_welcome: profile.portal_welcome,
        powered_by: !profile.hide_powered_by,
    })
}

#[derive(Serialize, Deserialize)]
struct StoredLogo {
    content_type: String,
    data: String,
}

/// Logos live in the database rather than on disk, so a container without a persistent volume
/// keeps them across restarts...
pub async fn store_logo(content_type: &str, bytes: &[u8]) -> laravel::Result<()> {
    settings::put(
        LOGO,
        &StoredLogo {
            content_type: content_type.to_owned(),
            data: STANDARD.encode(bytes),
        },
    )
    .await?;

    let mut profile = profile().await?;
    profile.logo_version = Some(laravel::str::random(8).to_lowercase());

    save(&profile).await
}

pub async fn logo() -> laravel::Result<Option<(String, Vec<u8>)>> {
    let Some(logo) = settings::get::<StoredLogo>(LOGO).await? else {
        return Ok(None);
    };

    Ok(STANDARD.decode(logo.data).ok().map(|bytes| (logo.content_type, bytes)))
}

pub async fn remove_logo() -> laravel::Result<()> {
    settings::forget(LOGO).await?;

    let mut profile = profile().await?;
    profile.logo_version = None;

    save(&profile).await
}
