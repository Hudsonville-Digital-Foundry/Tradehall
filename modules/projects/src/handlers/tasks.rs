use laravel::model::create;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::delivery;
use crate::handlers::projects;
use crate::models::{Project, Task, TaskStatus};

#[laravel::input]
#[validate(authenticated)]
pub struct NewTask {
    #[validate(required, max_length(255))]
    pub title: String,
    #[validate(exists(User::id))]
    pub assignee_id: Option<i64>,
    pub due_on: Option<Date>,
    #[serde(default)]
    pub internal: bool,
}

#[laravel::input]
#[validate(authenticated)]
pub struct TaskChanges {
    #[validate(required)]
    pub status: TaskStatus,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    project: Project,
    Valid(input): Valid<NewTask>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    create!(Task {
        project_id: project.id,
        title: input.title,
        assignee_id: input.assignee_id,
        due_on: input.due_on,
        visible_to_client: !input.internal,
    })
    .await?;

    Ok(redirect!(projects::show, &project))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    mut task: Task,
    Valid(input): Valid<TaskChanges>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    delivery::move_task(&mut task, input.status).await?;
    let project = Project::find_or_fail(task.project_id).await?;

    Ok(redirect!(projects::show, &project))
}
