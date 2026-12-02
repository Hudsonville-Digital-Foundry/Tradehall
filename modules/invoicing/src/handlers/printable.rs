use laravel::prelude::*;
use laravel::view::View;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::models::Invoice;

/// A standalone page for printing or saving as PDF, for staff and the invoice's own client.
pub async fn show(Authenticated(user): Authenticated<User>, invoice: Invoice) -> laravel::Result<View> {
    if user.is_staff() {
        access::authorize(&user, "invoicing.invoices.view").await?;
    } else if !user.belongs_to_client(invoice.client_id) {
        return Err(laravel::abort(404));
    }

    let client = Client::find_or_fail(invoice.client_id).await?;
    let lines = invoice.lines().get().await?;

    Ok(view(
        "invoicing::print",
        data! {
            business => laravel::config().app.name.clone(),
            paid => invoice.is_paid(),
            invoice,
            client,
            lines,
        },
    ))
}
