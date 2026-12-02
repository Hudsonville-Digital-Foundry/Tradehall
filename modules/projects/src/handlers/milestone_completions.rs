use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::delivery;
use crate::handlers::projects;
use crate::models::{Milestone, Project};

/// Completing a milestone sends its fee to the client's unbilled work.
pub async fn store(Authenticated(user): Authenticated<User>, mut milestone: Milestone) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    delivery::complete_milestone(&mut milestone, &user).await?;
    let project = Project::find_or_fail(milestone.project_id).await?;

    if milestone.billable_item_id.is_some() {
        inertia::flash("toast", "Milestone completed and sent to billing.")?;
    }

    Ok(redirect!(projects::show, &project))
}
