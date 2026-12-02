use laravel::inertia::{self, HttpResponse};
use laravel::prelude::*;
use tradehall_core::models::User;
use tradehall_invoicing::models::Invoice;

use crate::api::{self, param};
use crate::payments;

#[laravel::query]
pub struct Returned {
    pub session_id: Option<String>,
}

/// Sends the client to Stripe's hosted Checkout page for the invoice.
pub async fn store(Authenticated(user): Authenticated<User>, invoice: Invoice) -> laravel::Result<HttpResponse> {
    if !user.belongs_to_client(invoice.client_id) {
        return Err(laravel::abort(404));
    }

    if invoice.is_paid() {
        inertia::flash("toast", "This invoice is already paid.")?;
        return inertia::location(format!("/portal/invoices/{}", invoice.id));
    }

    inertia::location(payments::start_checkout(&invoice).await?)
}

/// Where Stripe sends the client back after paying. It settles the payment right away instead of
/// waiting for the webhook, which settles it too if this page is never reached.
pub async fn show(
    Authenticated(user): Authenticated<User>,
    invoice: Invoice,
    Query(returned): Query<Returned>,
) -> laravel::Result<Redirect> {
    if !user.belongs_to_client(invoice.client_id) {
        return Err(laravel::abort(404));
    }

    if let Some(session_id) = returned.session_id.filter(|id| id.starts_with("cs_")) {
        let session = api::get_ok(
            &format!("/checkout/sessions/{session_id}"),
            vec![param("expand[]", "payment_intent")],
        )
        .await?;

        if session["metadata"]["tradehall_invoice_id"].as_str() == Some(invoice.id.to_string().as_str())
            && payments::settle_checkout(&session).await?.is_some()
        {
            inertia::flash("toast", "Thank you. Your payment went through.")?;
        }
    }

    Ok(Redirect::to(format!("/portal/invoices/{}", invoice.id)))
}
