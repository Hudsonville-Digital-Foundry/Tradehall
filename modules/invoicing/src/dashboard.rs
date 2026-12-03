//! Invoicing's dashboard widgets: what's owed, what came in this month, and what's overdue.

use laravel::numeric::Decimal;
use tradehall_core::dashboard::{DashboardFuture, Item, List, Source, Stat, Tone, Widget};

use crate::models::{Invoice, Status};
use crate::recurring;

pub fn sources() -> Vec<Source> {
    vec![Source {
        order: 20,
        permission: Some("invoicing.invoices.view"),
        load: |_user| -> DashboardFuture { Box::pin(load()) },
    }]
}

async fn load() -> laravel::Result<Vec<Widget>> {
    let now = laravel::now();
    let today = now.date();
    let month_start = now.first_of_month()?.start_of_day()?.timestamp();
    let zero = || Decimal::from(0_isize);

    let open = Invoice::query()
        .with(Invoice::client)
        .filter(Invoice::status.eq(Status::Open))
        .order_by(Invoice::due_on)
        .get()
        .await?;
    let outstanding = open.iter().fold(zero(), |sum, invoice| sum + invoice.total.clone());
    let overdue: Vec<&Invoice> = open.iter().filter(|invoice| invoice.due_on < today).collect();
    let overdue_total = overdue.iter().fold(zero(), |sum, invoice| sum + invoice.total.clone());

    let paid = Invoice::query()
        .filter(Invoice::status.eq(Status::Paid) & Invoice::paid_at.ge(month_start))
        .get()
        .await?;
    let collected = paid.iter().fold(zero(), |sum, invoice| sum + invoice.total.clone());
    let monthly = recurring::monthly_revenue().await?;

    let outstanding_detail = if overdue.is_empty() {
        plural(open.len(), "open invoice")
    } else {
        format!("{} overdue", money(&overdue_total))
    };

    let items = overdue
        .iter()
        .take(5)
        .map(|invoice| {
            let days = (today - invoice.due_on).get_days();

            Item::new(
                format!("{} · {}", invoice.number, money(&invoice.total)),
                invoice.client.name.clone(),
                format!("/invoices/{}", invoice.id),
            )
            .badge(format!("{}d late", days), Tone::Attention)
        })
        .collect();

    Ok(vec![
        Stat::money("Outstanding", &outstanding)
            .detail(outstanding_detail)
            .href("/invoices")
            .attention_if(!overdue.is_empty())
            .widget(),
        Stat::money("Collected this month", &collected)
            .detail(format!("{} a month recurring", money(&monthly)))
            .href("/invoices")
            .widget(),
        List::new("Overdue invoices", "Every invoice is paid or not yet due.", items)
            .href("/invoices")
            .widget(),
    ])
}

fn money(amount: &Decimal) -> String {
    format!("${}", amount.round(2))
}

fn plural(count: usize, noun: &str) -> String {
    if count == 1 {
        format!("1 {noun}")
    } else {
        format!("{count} {noun}s")
    }
}
