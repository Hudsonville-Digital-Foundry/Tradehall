use laravel::inertia::{self, HttpResponse};
use laravel::prelude::*;
use tradehall_core::models::User;

use crate::handlers::client_of;
use crate::payments;

/// Opens Stripe's customer portal so the client can add, remove, or update cards.
pub async fn store(Authenticated(user): Authenticated<User>) -> laravel::Result<HttpResponse> {
    let client_id = client_of(&user)?;

    inertia::location(payments::manage_cards_url(client_id).await?)
}
