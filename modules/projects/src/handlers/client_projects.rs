use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::models::Project;

/// The Projects tab on a client's page.
pub async fn index(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "projects.projects.view").await?;

    let projects = Project::query()
        .filter(Project::client_id.eq(client.id))
        .order_by(Project::id.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "Projects/ClientTab",
        props! {
            client,
            projects,
            can_manage => user.can("projects.projects.manage").await?,
        },
    ))
}
