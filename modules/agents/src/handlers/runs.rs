use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::models::{Agent, AgentAction, AgentRun, Trigger};
use crate::runner::{self, Start};
use crate::{PERMISSION, claude};

#[laravel::input]
#[validate(authenticated)]
pub struct NewRun {
    #[validate(required, max_length(20000))]
    pub input: String,
}

/// Starts an agent by hand with a task.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    agent: Agent,
    Valid(task): Valid<NewRun>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, PERMISSION).await?;

    if !claude::configured() {
        laravel::validation::invalid!(input => "Set ANTHROPIC_API_KEY before running agents.");
    }

    let run = runner::start(
        &agent,
        Start {
            trigger: Trigger::Manual,
            signal_key: None,
            client_id: None,
            started_by: Some(user.id),
            input: task.input,
        },
    )
    .await?;

    Ok(Redirect::to(format!("/agents/runs/{}", run.id)))
}

pub async fn show(Authenticated(user): Authenticated<User>, Params(id): Params<i64>) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    let run = AgentRun::query()
        .with(AgentRun::agent)
        .with(AgentRun::client)
        .find(id)
        .await?
        .or_abort(404)?;
    let actions = AgentAction::query()
        .filter(AgentAction::agent_run_id.eq(run.id))
        .order_by(AgentAction::id)
        .get()
        .await?;

    Ok(inertia::render("Agents/Run", props! { run, actions }))
}
