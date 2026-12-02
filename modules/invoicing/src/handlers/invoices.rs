use laravel::inertia::{self, Page, props};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::billing::{self, Draft, Line};
use crate::models::Invoice;

#[laravel::query]
pub struct CreateQuery {
    pub client: Option<i64>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewInvoice {
    #[validate(required, exists(Client::id))]
    pub client_id: i64,
    #[validate(required)]
    pub issued_on: Date,
    #[validate(required, after_or_equal(issued_on))]
    pub due_on: Date,
    pub notes: Option<String>,
    #[validate(required, max_items(100))]
    pub lines: Vec<NewLine>,
}

#[laravel::input]
pub struct NewLine {
    #[validate(required, max_length(255))]
    pub description: String,
    #[validate(required, min_value(0))]
    pub quantity: Decimal,
    #[validate(required, min_value(0))]
    pub unit_price: Decimal,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, "invoicing.invoices.view").await?;

    let invoices = Invoice::query()
        .with(Invoice::client)
        .order_by(Invoice::id.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "Invoicing/Index",
        props! {
            invoices,
            monthly_revenue => crate::recurring::monthly_revenue().await?,
            can_create => user.can("invoicing.invoices.manage").await?,
        },
    ))
}

pub async fn create(
    Authenticated(user): Authenticated<User>,
    Query(query): Query<CreateQuery>,
) -> laravel::Result<Page> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    let clients = Client::query().order_by(Client::name).get().await?;
    let today = laravel::now().date();

    Ok(inertia::render(
        "Invoicing/Create",
        props! {
            clients,
            client_id => query.client,
            issued_on => today,
            due_on => today.checked_add(30.days())?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<NewInvoice>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    let invoice = billing::issue(Draft {
        client_id: input.client_id,
        issued_on: input.issued_on,
        due_on: input.due_on,
        notes: input.notes,
        lines: input
            .lines
            .into_iter()
            .map(|line| Line {
                description: line.description,
                quantity: line.quantity,
                unit_price: line.unit_price,
                billable_item_id: None,
            })
            .collect(),
    })
    .await?;

    Ok(redirect!(show, &invoice))
}

pub async fn show(Authenticated(user): Authenticated<User>, invoice: Invoice) -> laravel::Result<Page> {
    access::authorize(&user, "invoicing.invoices.view").await?;

    let client = Client::find_or_fail(invoice.client_id).await?;
    let lines = invoice.lines().get().await?;

    Ok(inertia::render(
        "Invoicing/Show",
        props! {
            invoice,
            client,
            lines,
            can_manage => user.can("invoicing.invoices.manage").await?,
        },
    ))
}
