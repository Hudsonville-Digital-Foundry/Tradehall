use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::billing;
use crate::handlers::invoices;
use crate::models::Invoice;

/// Records that an invoice was paid in full outside Tradehall, such as by check.
pub async fn store(Authenticated(user): Authenticated<User>, mut invoice: Invoice) -> laravel::Result<Redirect> {
    access::authorize(&user, "invoicing.invoices.manage").await?;

    if !invoice.is_paid() {
        billing::mark_paid(&mut invoice).await?;
    }

    inertia::flash("toast", format!("{} marked paid.", invoice.number))?;

    Ok(redirect!(invoices::show, &invoice))
}
