use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::models::Ticket;

/// The Tickets tab on a client's page.
pub async fn index(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "support.tickets.view").await?;

    let tickets = Ticket::query()
        .filter(Ticket::client_id.eq(client.id))
        .order_by(Ticket::id.desc())
        .get()
        .await?;

    Ok(inertia::render("Support/ClientTab", props! { client, tickets }))
}
