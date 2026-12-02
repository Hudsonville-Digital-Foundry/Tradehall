use laravel::inertia::{self, props};
use laravel::prelude::*;
use tradehall_core::Registry;

use crate::http::handlers::portal;
use crate::models::{Client, User};

#[laravel::auth::page(home)]
pub async fn show(Authenticated(user): Authenticated<User>, registry: Inject<Registry>) -> laravel::Result<Response> {
    if !user.is_staff() {
        return Ok(redirect!(portal::show).into_response());
    }

    let clients = Client::query().count().await?;

    Ok(inertia::render(
        "Dashboard",
        props! {
            clients,
            modules => registry.manifests(),
        },
    )
    .into_response())
}
