use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::{Client, User};

use crate::models::{Priority, Status, Ticket, TicketReply};

#[laravel::query]
pub struct Filters {
    pub status: Option<Status>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct TicketChanges {
    pub status: Status,
    pub priority: Priority,
    pub assignee_id: Option<i64>,
}

pub async fn index(Authenticated(user): Authenticated<User>, Query(filters): Query<Filters>) -> laravel::Result<Page> {
    access::authorize(&user, "support.tickets.view").await?;

    let status = filters.status.unwrap_or(Status::Open);
    let tickets = Ticket::query()
        .with(Ticket::client)
        .filter(Ticket::status.eq(status))
        .order_by(Ticket::updated_at.desc())
        .order_by(Ticket::id.desc())
        .get()
        .await?;

    Ok(inertia::render("Support/Index", props! { tickets, status }))
}

pub async fn show(Authenticated(user): Authenticated<User>, ticket: Ticket) -> laravel::Result<Page> {
    access::authorize(&user, "support.tickets.view").await?;

    let client = Client::find_or_fail(ticket.client_id).await?;
    let replies = ticket
        .replies()
        .with(TicketReply::user)
        .order_by(TicketReply::id)
        .get()
        .await?;
    let staff = User::query()
        .filter(User::client_id.is_null())
        .order_by(User::name)
        .get()
        .await?;

    Ok(inertia::render(
        "Support/Show",
        props! {
            ticket,
            client,
            replies,
            staff,
            can_manage => user.can("support.tickets.manage").await?,
        },
    ))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    mut ticket: Ticket,
    Valid(changes): Valid<TicketChanges>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "support.tickets.manage").await?;

    if let Some(assignee_id) = changes.assignee_id {
        let assignee = User::find_or_fail(assignee_id).await?;

        if !assignee.is_staff() {
            laravel::validation::invalid!(assignee_id => "Tickets can only be assigned to staff.");
        }
    }

    update!(ticket {
        status: changes.status,
        priority: changes.priority,
        assignee_id: changes.assignee_id,
    })
    .await?;

    inertia::flash("toast", "Ticket updated.")?;

    Ok(redirect!(show, &ticket))
}
