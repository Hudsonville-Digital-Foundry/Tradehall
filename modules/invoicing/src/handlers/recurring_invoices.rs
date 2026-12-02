use laravel::inertia::{self, Page, props};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::handlers::{client_invoices, invoices::NewLine};
use crate::models::{Interval, RecurringInvoice};
use crate::recurring::{self, Plan, PlanLine};

#[laravel::input]
#[validate(authenticated)]
pub struct NewPlan {
    #[validate(required)]
    pub interval: Interval,
    #[validate(required)]
    pub starts_on: Date,
    #[validate(after(starts_on))]
    pub ends_on: Option<Date>,
    #[validate(required, min_value(0), max_value(365))]
    pub due_days: i32,
    pub notes: Option<String>,
    #[validate(required, max_items(100))]
    pub lines: Vec<NewLine>,
}

pub async fn create(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    Ok(inertia::render(
        "Invoicing/Recurring/Create",
        props! { client, starts_on => laravel::now().date() },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    client: Client,
    Valid(input): Valid<NewPlan>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    recurring::start(Plan {
        client_id: client.id,
        interval: input.interval,
        starts_on: input.starts_on,
        ends_on: input.ends_on,
        due_days: input.due_days,
        notes: input.notes,
        lines: input
            .lines
            .into_iter()
            .map(|line| PlanLine {
                description: line.description,
                quantity: line.quantity,
                unit_price: line.unit_price,
            })
            .collect(),
    })
    .await?;

    inertia::flash("toast", "Recurring invoice scheduled.")?;

    Ok(redirect!(client_invoices::index, &client))
}

/// Stops a plan. Invoices it already issued stay as they are.
pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    mut recurring_invoice: RecurringInvoice,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    recurring::stop(&mut recurring_invoice).await?;
    let client = Client::find_or_fail(recurring_invoice.client_id).await?;

    inertia::flash("toast", "Recurring invoice stopped.")?;

    Ok(redirect!(client_invoices::index, &client))
}

#[derive(serde::Serialize)]
pub struct PlanSummary {
    pub id: i64,
    pub interval: Interval,
    pub next_on: Date,
    pub ends_on: Option<Date>,
    pub description: String,
    pub amount: Decimal,
}

pub async fn summaries(client_id: i64) -> laravel::Result<Vec<PlanSummary>> {
    let plans = RecurringInvoice::query()
        .filter(RecurringInvoice::client_id.eq(client_id) & RecurringInvoice::active.eq(true))
        .order_by(RecurringInvoice::next_on)
        .get()
        .await?;

    let mut summaries = Vec::with_capacity(plans.len());

    for plan in plans {
        let lines = plan.lines().get().await?;

        summaries.push(PlanSummary {
            id: plan.id,
            interval: plan.interval,
            next_on: plan.next_on,
            ends_on: plan.ends_on,
            description: lines
                .iter()
                .map(|line| line.description.as_str())
                .collect::<Vec<_>>()
                .join(", "),
            amount: lines
                .iter()
                .fold(Decimal::from(0_isize), |sum, line| sum + line.amount()),
        });
    }

    Ok(summaries)
}
