//! Turning work into invoices.

use laravel::db;
use laravel::model::{create, update};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::civil::Date;
use tradehall_core::billing;

use crate::events::{InvoiceIssued, InvoicePaid};
use crate::models::{Invoice, InvoiceLine, Status};

pub struct Line {
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
    pub billable_item_id: Option<i64>,
}

pub struct Draft {
    pub client_id: i64,
    pub issued_on: Date,
    pub due_on: Date,
    pub notes: Option<String>,
    pub lines: Vec<Line>,
}

pub async fn issue(draft: Draft) -> laravel::Result<Invoice> {
    db::transaction(async |_| {
        let mut invoice = create!(Invoice {
            client_id: draft.client_id,
            number: next_number().await?,
            issued_on: draft.issued_on,
            due_on: draft.due_on,
            notes: draft.notes.clone(),
        })
        .await?;

        let mut total = Decimal::from(0_isize);

        for line in &draft.lines {
            let amount = line.quantity.clone() * line.unit_price.clone();
            total += amount.clone();

            create!(InvoiceLine {
                invoice_id: invoice.id,
                description: line.description.clone(),
                quantity: line.quantity.clone(),
                unit_price: line.unit_price.clone(),
                amount,
                billable_item_id: line.billable_item_id,
            })
            .await?;
        }

        update!(invoice { total }).await?;

        InvoiceIssued {
            invoice: invoice.clone(),
        }
        .dispatch()
        .await?;

        Ok(invoice)
    })
    .await
}

/// Invoices every unbilled item another module recorded for the client.
pub async fn invoice_unbilled(client_id: i64, issued_on: Date) -> laravel::Result<Option<Invoice>> {
    let items = billing::unbilled(client_id).await?;

    if items.is_empty() {
        return Ok(None);
    }

    db::transaction(async |_| {
        let invoice = issue(Draft {
            client_id,
            issued_on,
            due_on: issued_on.checked_add(30.days())?,
            notes: None,
            lines: items
                .iter()
                .map(|item| Line {
                    description: item.description.clone(),
                    quantity: item.quantity.clone(),
                    unit_price: item.unit_price.clone(),
                    billable_item_id: Some(item.id),
                })
                .collect(),
        })
        .await?;

        billing::mark_billed(items.iter().map(|item| item.id).collect(), &invoice.number).await?;

        Ok(Some(invoice))
    })
    .await
}

/// Records that the invoice is paid. Paying an invoice twice changes nothing, so payment providers
/// may call this from both their return page and their webhook.
pub async fn mark_paid(invoice: &mut Invoice) -> laravel::Result<()> {
    if invoice.is_paid() {
        return Ok(());
    }

    update!(invoice {
        status: Status::Paid,
        paid_at: laravel::now(),
    })
    .await?;

    InvoicePaid {
        invoice: invoice.clone(),
    }
    .dispatch()
    .await
}

async fn next_number() -> laravel::Result<String> {
    let issued = Invoice::query().count().await?;

    Ok(format!("INV-{:05}", issued + 1))
}
