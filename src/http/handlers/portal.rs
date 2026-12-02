use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::activity;

use crate::models::{Client, User};

pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let Some(client_id) = user.client_id else {
        return Err(laravel::abort(404));
    };

    let client = Client::find_or_fail(client_id).await?;

    let activities = activity::recent_for_client_view(client.id, 10).await?;

    Ok(inertia::render("Portal/Home", props! { client, activities }))
}
