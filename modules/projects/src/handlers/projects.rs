use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::delivery;
use crate::models::{Milestone, Project, ProjectStatus, Task};

#[laravel::query]
pub struct CreateQuery {
    pub client: Option<i64>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewProject {
    #[validate(required, exists(Client::id))]
    pub client_id: i64,
    #[validate(required, max_length(255))]
    pub name: String,
    #[validate(max_length(5000))]
    pub description: Option<String>,
    pub due_on: Option<Date>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct ProjectChanges {
    #[validate(required)]
    pub status: ProjectStatus,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, "projects.projects.view").await?;

    let projects = Project::query()
        .with(Project::client)
        .order_by(Project::status)
        .order_by(Project::id.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "Projects/Index",
        props! {
            projects,
            can_manage => user.can("projects.projects.manage").await?,
        },
    ))
}

pub async fn create(
    Authenticated(user): Authenticated<User>,
    Query(query): Query<CreateQuery>,
) -> laravel::Result<Page> {
    access::authorize(&user, "projects.projects.manage").await?;

    let clients = Client::query().order_by(Client::name).get().await?;

    Ok(inertia::render(
        "Projects/Create",
        props! { clients, client_id => query.client },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<NewProject>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    let project = create!(Project {
        client_id: input.client_id,
        name: input.name,
        description: input.description,
        due_on: input.due_on,
    })
    .await?;

    Ok(redirect!(show, &project))
}

pub async fn show(Authenticated(user): Authenticated<User>, project: Project) -> laravel::Result<Page> {
    access::authorize(&user, "projects.projects.view").await?;

    let client = Client::find_or_fail(project.client_id).await?;
    let tasks = Task::query()
        .with(Task::assignee)
        .filter(Task::project_id.eq(project.id))
        .order_by(Task::id)
        .get()
        .await?;
    let milestones = Milestone::query()
        .filter(Milestone::project_id.eq(project.id))
        .order_by(Milestone::id)
        .get()
        .await?;
    let staff = User::query()
        .filter(User::client_id.is_null())
        .order_by(User::name)
        .get()
        .await?;

    Ok(inertia::render(
        "Projects/Show",
        props! {
            project,
            client,
            tasks,
            milestones,
            staff,
            today => laravel::now().date(),
            can_manage => user.can("projects.projects.manage").await?,
        },
    ))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    mut project: Project,
    Valid(input): Valid<ProjectChanges>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    delivery::set_status(&mut project, input.status).await?;

    Ok(redirect!(show, &project))
}
