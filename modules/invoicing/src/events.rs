//! Events other modules can listen for by depending on this crate.

use laravel::event::Event;

use crate::models::Invoice;

#[derive(Event)]
pub struct InvoiceIssued {
    pub invoice: Invoice,
}

#[derive(Event)]
pub struct InvoicePaid {
    pub invoice: Invoice,
}
