//! Recurring invoices: plans that issue an invoice every month, quarter, or year.

use laravel::console::{Console, command};
use laravel::db;
use laravel::model::{create, update};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::civil::Date;

use crate::billing::{self, Draft, Line};
use crate::models::{Interval, Invoice, RecurringInvoice, RecurringInvoiceLine};

pub struct Plan {
    pub client_id: i64,
    pub interval: Interval,
    pub starts_on: Date,
    pub ends_on: Option<Date>,
    pub due_days: i32,
    pub notes: Option<String>,
    pub lines: Vec<PlanLine>,
}

pub struct PlanLine {
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
}

pub async fn start(plan: Plan) -> laravel::Result<RecurringInvoice> {
    db::transaction(async |_| {
        let recurring = create!(RecurringInvoice {
            client_id: plan.client_id,
            interval: plan.interval,
            starts_on: plan.starts_on,
            next_on: plan.starts_on,
            ends_on: plan.ends_on,
            due_days: plan.due_days,
            notes: plan.notes.clone(),
        })
        .await?;

        for line in &plan.lines {
            create!(RecurringInvoiceLine {
                recurring_invoice_id: recurring.id,
                description: line.description.clone(),
                quantity: line.quantity.clone(),
                unit_price: line.unit_price.clone(),
            })
            .await?;
        }

        Ok(recurring)
    })
    .await
}

pub async fn stop(recurring: &mut RecurringInvoice) -> laravel::Result<()> {
    update!(recurring { active: false }).await
}

/// Issues every invoice that came due on or before `today`, catching up on missed periods, and
/// moves each plan to its next date.
pub async fn issue_due(today: Date) -> laravel::Result<Vec<Invoice>> {
    let due = RecurringInvoice::query()
        .filter(RecurringInvoice::active.eq(true) & RecurringInvoice::next_on.le(today))
        .order_by(RecurringInvoice::id)
        .get()
        .await?;

    let mut issued = Vec::new();

    for mut recurring in due {
        let lines = recurring.lines().get().await?;

        while recurring.active && recurring.next_on <= today {
            issued.push(issue_next(&mut recurring, &lines).await?);
        }
    }

    Ok(issued)
}

async fn issue_next(recurring: &mut RecurringInvoice, lines: &[RecurringInvoiceLine]) -> laravel::Result<Invoice> {
    let issued_on = recurring.next_on;
    let issued_count = recurring.issued_count + 1;
    // Count from the start date so a plan starting on the 31st returns to the 31st after February.
    let next_on = recurring
        .starts_on
        .checked_add((recurring.interval.months() * i64::from(issued_count)).months())?;
    let active = recurring.ends_on.is_none_or(|ends_on| next_on <= ends_on);

    db::transaction(async |_| {
        let mut invoice = billing::issue(Draft {
            client_id: recurring.client_id,
            issued_on,
            due_on: issued_on.checked_add(i64::from(recurring.due_days).days())?,
            notes: recurring.notes.clone(),
            lines: lines
                .iter()
                .map(|line| Line {
                    description: line.description.clone(),
                    quantity: line.quantity.clone(),
                    unit_price: line.unit_price.clone(),
                    billable_item_id: None,
                })
                .collect(),
        })
        .await?;

        update!(invoice {
            recurring_invoice_id: recurring.id
        })
        .await?;

        update!(recurring {
            next_on,
            issued_count,
            active,
        })
        .await?;

        Ok(invoice)
    })
    .await
}

/// What the active plans bring in each month, spreading quarterly and yearly plans evenly.
pub async fn monthly_revenue() -> laravel::Result<Decimal> {
    let plans = RecurringInvoice::query()
        .filter(RecurringInvoice::active.eq(true))
        .get()
        .await?;

    let mut total = Decimal::from(0_isize);

    for plan in plans {
        let amount = plan
            .lines()
            .get()
            .await?
            .iter()
            .fold(Decimal::from(0_isize), |sum, line| sum + line.amount());

        total += amount / Decimal::from(plan.interval.months() as isize);
    }

    Ok(total.round(2))
}

/// Issue every recurring invoice that is due today.
#[command("invoicing:recur")]
pub async fn recur(console: &mut Console) -> laravel::Result<()> {
    let issued = issue_due(laravel::now().date()).await?;

    console.info(format!("Issued {} recurring invoice(s).", issued.len()));

    Ok(())
}
