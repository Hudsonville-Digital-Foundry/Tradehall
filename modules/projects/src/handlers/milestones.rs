use laravel::model::create;
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::handlers::projects;
use crate::models::{Milestone, Project};

#[laravel::input]
#[validate(authenticated)]
pub struct NewMilestone {
    #[validate(required, max_length(255))]
    pub name: String,
    #[validate(required, decimal(0, 2), min_value(0))]
    pub amount: Decimal,
    pub due_on: Option<Date>,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    project: Project,
    Valid(input): Valid<NewMilestone>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "projects.projects.manage").await?;

    create!(Milestone {
        project_id: project.id,
        name: input.name,
        amount: input.amount,
        due_on: input.due_on,
    })
    .await?;

    Ok(redirect!(projects::show, &project))
}
