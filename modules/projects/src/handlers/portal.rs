use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::models::User;

use crate::models::{Milestone, Project, Task};

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let Some(client_id) = user.client_id else {
        return Err(laravel::abort(404));
    };

    let projects = Project::query()
        .filter(Project::client_id.eq(client_id))
        .order_by(Project::status)
        .order_by(Project::id.desc())
        .get()
        .await?;

    Ok(inertia::render("Projects/Portal/Index", props! { projects }))
}

/// What the client sees of a project: its visible tasks and its milestones.
pub async fn show(Authenticated(user): Authenticated<User>, project: Project) -> laravel::Result<Page> {
    if !user.belongs_to_client(project.client_id) {
        return Err(laravel::abort(404));
    }

    let tasks = Task::query()
        .filter(Task::project_id.eq(project.id) & Task::visible_to_client.eq(true))
        .order_by(Task::id)
        .get()
        .await?;
    let milestones = Milestone::query()
        .filter(Milestone::project_id.eq(project.id))
        .order_by(Milestone::id)
        .get()
        .await?;

    Ok(inertia::render(
        "Projects/Portal/Show",
        props! { project, tasks, milestones },
    ))
}
