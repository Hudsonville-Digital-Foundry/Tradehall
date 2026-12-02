use laravel::event::{Event, listener};
use tradehall_invoicing::events::InvoicePaid;

use crate::delivery;

/// A milestone's fee reaches the client on an invoice; when that invoice is paid, so is the
/// milestone.
#[listener]
pub async fn mark_milestones_paid(event: Event<InvoicePaid>) -> laravel::Result<()> {
    delivery::mark_paid(&event.invoice.number).await
}
