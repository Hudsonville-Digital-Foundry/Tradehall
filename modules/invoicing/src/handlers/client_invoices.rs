use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::models::{Client, User};
use tradehall_core::{access, billing as intake};

use crate::billing;
use crate::handlers::{invoices, recurring_invoices};
use crate::models::Invoice;

/// The Invoices tab on a client's page.
pub async fn index(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "invoicing.invoices.view").await?;

    let invoices = Invoice::query()
        .filter(Invoice::client_id.eq(client.id))
        .order_by(Invoice::id.desc())
        .get()
        .await?;
    let unbilled = intake::unbilled(client.id).await?;
    let recurring = recurring_invoices::summaries(client.id).await?;

    Ok(inertia::render(
        "Invoicing/ClientTab",
        props! {
            client,
            invoices,
            unbilled,
            recurring,
            can_manage => user.can("invoicing.invoices.manage").await?,
        },
    ))
}

/// Invoices the client's unbilled work.
pub async fn store(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Redirect> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    match billing::invoice_unbilled(client.id, laravel::now().date()).await? {
        Some(invoice) => Ok(redirect!(invoices::show, &invoice)),
        None => {
            inertia::flash("toast", "Nothing to invoice yet.")?;
            Ok(redirect!(index, &client))
        }
    }
}
