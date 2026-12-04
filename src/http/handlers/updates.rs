use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access::{self, UPDATES};

use crate::console::schema::MIN_UPGRADE_FROM;
use crate::models::User;
use crate::updates;

pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, UPDATES).await?;

    let config = updates::config();
    let status = updates::status().await?;
    let available = status.latest.as_ref().is_some_and(updates::Release::is_newer);

    Ok(inertia::render(
        "Settings/Updates",
        props! {
            running => updates::running(),
            install => updates::install(),
            image => format!("ghcr.io/{}", config.repository),
            checks_enabled => config.check,
            channel => config.channel,
            status,
            available,
            min_upgrade_from => MIN_UPGRADE_FROM,
        },
    ))
}
