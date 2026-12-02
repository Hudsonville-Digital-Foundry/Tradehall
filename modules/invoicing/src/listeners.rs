use laravel::event::{Event, listener};
use laravel::{mail, url};
use tradehall_core::activity::{self, Entry};
use tradehall_core::models::Client;

use crate::events::{InvoiceIssued, InvoicePaid};
use crate::mail::{InvoiceIssuedMail, ReceiptMail};
use crate::models::Invoice;

#[listener]
pub async fn record_issued(event: Event<InvoiceIssued>) -> laravel::Result<()> {
    let invoice = &event.invoice;

    activity::record(Entry {
        client_id: invoice.client_id,
        user_id: None,
        module: "invoicing",
        description: format!("Invoice {} issued for ${}", invoice.number, invoice.total),
        url: Some(format!("/invoices/{}", invoice.id)),
        visible_to_client: true,
    })
    .await?;

    Ok(())
}

#[listener]
pub async fn email_issued(event: Event<InvoiceIssued>) -> laravel::Result<()> {
    let invoice = &event.invoice;
    let recipients = Client::recipients(invoice.client_id).await?;

    if recipients.is_empty() {
        return Ok(());
    }

    mail::to(recipients)
        .queue(InvoiceIssuedMail {
            business: business_name(),
            number: invoice.number.clone(),
            total: invoice.total.to_string(),
            due_on: invoice.due_on.to_string(),
            url: portal_url(invoice),
        })
        .await?;

    Ok(())
}

#[listener]
pub async fn record_paid(event: Event<InvoicePaid>) -> laravel::Result<()> {
    let invoice = &event.invoice;

    activity::record(Entry {
        client_id: invoice.client_id,
        user_id: None,
        module: "invoicing",
        description: format!("Payment of ${} received for {}", invoice.total, invoice.number),
        url: Some(format!("/invoices/{}", invoice.id)),
        visible_to_client: true,
    })
    .await?;

    Ok(())
}

#[listener]
pub async fn email_receipt(event: Event<InvoicePaid>) -> laravel::Result<()> {
    let invoice = &event.invoice;
    let recipients = Client::recipients(invoice.client_id).await?;

    if recipients.is_empty() {
        return Ok(());
    }

    mail::to(recipients)
        .queue(ReceiptMail {
            business: business_name(),
            number: invoice.number.clone(),
            total: invoice.total.to_string(),
            url: portal_url(invoice),
        })
        .await?;

    Ok(())
}

fn business_name() -> String {
    laravel::config().app.name.clone()
}

fn portal_url(invoice: &Invoice) -> String {
    url::to(&format!("/portal/invoices/{}", invoice.id))
}
