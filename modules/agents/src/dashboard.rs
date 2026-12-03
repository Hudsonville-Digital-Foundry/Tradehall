//! Agents' dashboard widgets: actions waiting for a person to approve, and how runs are going.

use laravel::prelude::*;
use tradehall_core::Registry;
use tradehall_core::dashboard::{DashboardFuture, Item, List, Source, Stat, Tone, Widget};

use crate::PERMISSION;
use crate::models::{ActionStatus, AgentAction, AgentRun, RunStatus};

pub fn sources() -> Vec<Source> {
    vec![Source {
        order: 50,
        permission: Some(PERMISSION),
        load: |_user| -> DashboardFuture { Box::pin(load()) },
    }]
}

async fn load() -> laravel::Result<Vec<Widget>> {
    let registry = laravel::resolve::<Registry>().await?;
    let pending = AgentAction::query()
        .with(AgentAction::agent)
        .filter(AgentAction::status.eq(ActionStatus::Pending))
        .order_by(AgentAction::id)
        .get()
        .await?;

    let since = laravel::now().checked_sub(7.days())?.timestamp();
    let runs = AgentRun::query().filter(AgentRun::created_at.ge(since)).get().await?;
    let failed = runs.iter().filter(|run| run.status == RunStatus::Failed).count();

    let detail = match (runs.len(), failed) {
        (0, _) => "No runs in the last 7 days".to_owned(),
        (total, 0) => format!("{total} runs in the last 7 days"),
        (total, failed) => format!("{failed} of {total} runs failed this week"),
    };

    let mut widgets = vec![
        Stat::count("Agent actions to approve", pending.len() as u64)
            .detail(detail)
            .href("/agents")
            .attention_if(!pending.is_empty() || failed > 0)
            .widget(),
    ];

    if !pending.is_empty() {
        let items = pending
            .iter()
            .take(5)
            .map(|action| {
                let title = registry
                    .tool(&action.tool)
                    .map_or_else(|| action.tool.clone(), |tool| tool.title.to_owned());

                Item::new(
                    title,
                    action.agent.name.clone(),
                    format!("/agents/runs/{}", action.agent_run_id),
                )
                .badge("Needs approval", Tone::Attention)
            })
            .collect();

        widgets.push(
            List::new("Waiting for your approval", "", items)
                .href("/agents")
                .widget(),
        );
    }

    Ok(widgets)
}
