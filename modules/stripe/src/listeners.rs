use laravel::event::{Event, listener};
use laravel::queue::{Queueable, job};
use tradehall_invoicing::events::InvoiceIssued;
use tradehall_invoicing::models::Invoice;

use crate::models::StripeCustomer;
use crate::payments;

/// Charges a new invoice to the saved card of a client with autopay on.
#[listener]
pub async fn queue_autopay(event: Event<InvoiceIssued>) -> laravel::Result<()> {
    let invoice = &event.invoice;
    let autopay = StripeCustomer::first_where(StripeCustomer::client_id.eq(invoice.client_id))
        .await?
        .is_some_and(|customer| customer.autopay);

    if autopay {
        ChargeInvoice { invoice_id: invoice.id }.dispatch().await?;
    }

    Ok(())
}

#[derive(Queueable)]
pub struct ChargeInvoice {
    pub invoice_id: i64,
}

#[job(tries = 1)]
impl ChargeInvoice {
    async fn handle(self) -> laravel::Result<()> {
        let invoice = Invoice::find_or_fail(self.invoice_id).await?;

        payments::autopay(&invoice).await
    }
}
