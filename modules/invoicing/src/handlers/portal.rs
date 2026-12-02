use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::Registry;
use tradehall_core::models::User;

use crate::models::Invoice;

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let Some(client_id) = user.client_id else {
        return Err(laravel::abort(404));
    };

    let invoices = Invoice::query()
        .filter(Invoice::client_id.eq(client_id))
        .order_by(Invoice::id.desc())
        .get()
        .await?;

    Ok(inertia::render("Invoicing/Portal/Index", props! { invoices }))
}

pub async fn show(Authenticated(user): Authenticated<User>, invoice: Invoice) -> laravel::Result<Page> {
    if !user.belongs_to_client(invoice.client_id) {
        return Err(laravel::abort(404));
    }

    let lines = invoice.lines().get().await?;
    let actions = if invoice.is_paid() {
        Vec::new()
    } else {
        laravel::resolve::<Registry>().await?.invoice_actions_for(invoice.id)
    };

    Ok(inertia::render(
        "Invoicing/Portal/Show",
        props! { invoice, lines, actions },
    ))
}
