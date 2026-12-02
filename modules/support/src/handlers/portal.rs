use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::models::User;

use crate::conversation;
use crate::models::{Priority, Ticket, TicketReply};

#[laravel::input]
#[validate(authenticated)]
pub struct NewTicket {
    #[validate(required, max_length(255))]
    pub subject: String,
    #[validate(required, max_length(20000))]
    pub body: String,
    pub priority: Priority,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewReply {
    #[validate(required, max_length(20000))]
    pub body: String,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let client_id = client_of(&user)?;

    let tickets = Ticket::query()
        .filter(Ticket::client_id.eq(client_id))
        .order_by(Ticket::id.desc())
        .get()
        .await?;

    Ok(inertia::render("Support/Portal/Index", props! { tickets }))
}

pub async fn create(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    client_of(&user)?;

    Ok(inertia::render("Support/Portal/Create", ()))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<NewTicket>,
) -> laravel::Result<Redirect> {
    let client_id = client_of(&user)?;

    let ticket = conversation::open(client_id, &user, input.subject, input.body, input.priority).await?;

    Ok(redirect!(show, &ticket))
}

pub async fn show(Authenticated(user): Authenticated<User>, ticket: Ticket) -> laravel::Result<Page> {
    own(&user, &ticket)?;

    let replies = ticket
        .replies()
        .with(TicketReply::user)
        .filter(TicketReply::internal.eq(false))
        .order_by(TicketReply::id)
        .get()
        .await?;

    Ok(inertia::render("Support/Portal/Show", props! { ticket, replies }))
}

pub async fn reply(
    Authenticated(user): Authenticated<User>,
    mut ticket: Ticket,
    Valid(input): Valid<NewReply>,
) -> laravel::Result<Redirect> {
    own(&user, &ticket)?;

    conversation::reply(&mut ticket, &user, input.body, false).await?;

    Ok(redirect!(show, &ticket))
}

fn client_of(user: &User) -> laravel::Result<i64> {
    user.client_id.ok_or_else(|| laravel::abort(404))
}

fn own(user: &User, ticket: &Ticket) -> laravel::Result<()> {
    if user.belongs_to_client(ticket.client_id) {
        return Ok(());
    }

    Err(laravel::abort(404))
}
