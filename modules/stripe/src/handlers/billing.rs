use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::models::User;

use crate::handlers::client_of;
use crate::models::StripeCustomer;
use crate::payments;

/// The portal's billing page: saved cards and the autopay setting.
pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let client_id = client_of(&user)?;
    let configured = crate::configured();
    let customer = StripeCustomer::first_where(StripeCustomer::client_id.eq(client_id)).await?;

    let cards = match (&customer, configured) {
        (Some(customer), true) => payments::cards(customer).await?,
        _ => Vec::new(),
    };

    Ok(inertia::render(
        "Stripe/Billing",
        props! {
            configured,
            cards,
            autopay => customer.as_ref().is_some_and(|customer| customer.autopay),
        },
    ))
}
