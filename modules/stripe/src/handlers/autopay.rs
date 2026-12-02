use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::models::User;

use crate::handlers::client_of;
use crate::payments;

#[laravel::input]
#[validate(authenticated)]
pub struct AutopayChange {
    pub enabled: bool,
}

/// Turns autopay on or off. Turning it on is the client's consent to charge their saved card
/// for each new invoice, so the time and the contact who agreed are kept.
pub async fn update(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<AutopayChange>,
) -> laravel::Result<Redirect> {
    let client_id = client_of(&user)?;

    payments::set_autopay(client_id, input.enabled, &user).await?;

    inertia::flash(
        "toast",
        if input.enabled {
            "Autopay is on. New invoices will be charged to your saved card."
        } else {
            "Autopay is off."
        },
    )?;

    Ok(Redirect::to("/portal/billing"))
}
