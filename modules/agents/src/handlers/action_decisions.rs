use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::PERMISSION;
use crate::models::{ActionStatus, AgentAction};
use crate::runner;

#[laravel::input]
#[validate(authenticated)]
pub struct Decision {
    #[serde(default)]
    pub approve: bool,
}

/// A person approves an agent's queued action, which then runs as the agent, or rejects it.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    Params(id): Params<i64>,
    Valid(decision): Valid<Decision>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, PERMISSION).await?;

    let mut action = AgentAction::find(id).await?.or_abort(404)?;

    if decision.approve {
        runner::approve(&mut action, &user).await?;
    } else {
        runner::reject(&mut action, &user).await?;
    }

    inertia::flash(
        "toast",
        match action.status {
            ActionStatus::Done => "Approved and done.",
            ActionStatus::Failed => "Approved, but the action failed. See its result.",
            _ => "Rejected.",
        },
    )?;

    Ok(Redirect::back())
}
