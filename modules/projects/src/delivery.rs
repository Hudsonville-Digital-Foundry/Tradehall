//! Moving work forward: finishing tasks and milestones, and billing milestones through core.

use laravel::db;
use laravel::model::update;
use laravel::numeric::Decimal;
use tradehall_core::activity::{self, Entry};
use tradehall_core::billing::{self, NewItem};
use tradehall_core::models::{BillableItem, User};

use crate::models::{Milestone, Project, ProjectStatus, Task, TaskStatus};

pub async fn move_task(task: &mut Task, status: TaskStatus) -> laravel::Result<()> {
    update!(task { status }).await
}

/// Marks the milestone complete and, when it carries a fee, hands that fee to invoicing.
pub async fn complete_milestone(milestone: &mut Milestone, by: &User) -> laravel::Result<()> {
    if milestone.completed_at.is_some() {
        return Ok(());
    }

    let project = Project::find_or_fail(milestone.project_id).await?;

    db::transaction(async |_| {
        let billable_item_id = if milestone.amount > Decimal::from(0_isize) {
            let item = billing::record(NewItem {
                client_id: project.client_id,
                source: "projects",
                description: format!("{}: {}", project.name, milestone.name),
                quantity: Decimal::from(1_isize),
                unit_price: milestone.amount.clone(),
            })
            .await?;

            Some(item.id)
        } else {
            None
        };

        update!(milestone {
            completed_at: laravel::now(),
            billable_item_id,
        })
        .await?;

        activity::record(Entry {
            client_id: project.client_id,
            user_id: Some(by.id),
            module: "projects",
            description: format!("Milestone \"{}\" completed on {}", milestone.name, project.name),
            url: Some(format!("/projects/{}", project.id)),
            visible_to_client: true,
        })
        .await?;

        Ok(())
    })
    .await
}

pub async fn set_status(project: &mut Project, status: ProjectStatus) -> laravel::Result<()> {
    update!(project { status }).await
}

/// Marks milestones billed on this invoice as paid.
pub async fn mark_paid(invoice_number: &str) -> laravel::Result<()> {
    let items: Vec<i64> = BillableItem::query()
        .filter(BillableItem::billed_reference.eq(invoice_number))
        .get()
        .await?
        .into_iter()
        .map(|item| item.id)
        .collect();

    if items.is_empty() {
        return Ok(());
    }

    Milestone::query()
        .filter(Milestone::billable_item_id.is_in(items) & Milestone::paid_at.is_null())
        .update_values(laravel::db::values! { "paid_at": laravel::now() })
        .await?;

    Ok(())
}
