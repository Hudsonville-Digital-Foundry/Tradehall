use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access::{self, UPDATES};

use crate::http::handlers::updates as update_settings;
use crate::models::User;
use crate::updates;

/// Check for a new release now instead of waiting for the daily check.
pub async fn store(Authenticated(user): Authenticated<User>) -> laravel::Result<Redirect> {
    access::authorize(&user, UPDATES).await?;

    if !updates::config().check {
        return Err(laravel::abort_with(409, "Update checks are turned off."));
    }

    let status = updates::check().await?;
    let message = match (
        &status.error,
        status.latest.as_ref().filter(|release| release.is_newer()),
    ) {
        (Some(_), _) => "Couldn't reach GitHub. The reason is below.".to_owned(),
        (None, Some(release)) => format!("Tradehall {} is available.", release.version),
        (None, None) => "You're on the latest version.".to_owned(),
    };

    inertia::flash("toast", message)?;

    Ok(redirect!(update_settings::show))
}
