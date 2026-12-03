use laravel::event::{Event, listener};
use tradehall_core::signals::Signal;

use crate::models::{Agent, Trigger};
use crate::runner::{self, Start};

/// Starts every active agent set to act on this signal.
#[listener]
pub async fn start_agents(event: Event<Signal>) -> laravel::Result<()> {
    if !crate::claude::configured() {
        return Ok(());
    }

    let agents = Agent::query().filter(Agent::active.eq(true)).get().await?;

    for agent in agents.iter().filter(|agent| agent.listens_for(&event.key)) {
        runner::start(
            agent,
            Start {
                trigger: Trigger::Signal,
                signal_key: Some(event.key.clone()),
                client_id: event.client_id,
                started_by: None,
                input: format!("{}\n\nRecords: {}", event.summary, event.data),
            },
        )
        .await?;
    }

    Ok(())
}
