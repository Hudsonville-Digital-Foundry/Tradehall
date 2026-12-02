//! Opening tickets and replying to them, from either side of the counter.

use laravel::db;
use laravel::model::{create, update};
use tradehall_core::models::User;

use crate::events::{TicketOpened, TicketReplied};
use crate::models::{Priority, Status, Ticket, TicketReply};

pub async fn open(
    client_id: i64,
    author: &User,
    subject: String,
    body: String,
    priority: Priority,
) -> laravel::Result<Ticket> {
    db::transaction(async |_| {
        let mut ticket = create!(Ticket {
            client_id,
            user_id: author.id,
            subject: subject.clone(),
            priority,
        })
        .await?;

        add_reply(&mut ticket, author, body.clone(), false).await?;

        TicketOpened {
            ticket: ticket.clone(),
            author: author.clone(),
            body: body.clone(),
        }
        .dispatch()
        .await?;

        Ok(ticket)
    })
    .await
}

/// Adds a reply and moves the ticket to whoever needs to act next.
///
/// Internal notes stay with staff and leave the status alone.
pub async fn reply(ticket: &mut Ticket, author: &User, body: String, internal: bool) -> laravel::Result<TicketReply> {
    let reply = add_reply(ticket, author, body, internal).await?;

    if !reply.internal {
        TicketReplied {
            ticket: ticket.clone(),
            reply: reply.clone(),
            author: author.clone(),
        }
        .dispatch()
        .await?;
    }

    Ok(reply)
}

async fn add_reply(ticket: &mut Ticket, author: &User, body: String, internal: bool) -> laravel::Result<TicketReply> {
    let internal = internal && author.is_staff();

    let reply = create!(TicketReply {
        ticket_id: ticket.id,
        user_id: author.id,
        body,
        internal,
    })
    .await?;

    if !internal {
        let status = if author.is_staff() {
            Status::Waiting
        } else {
            Status::Open
        };

        update!(ticket {
            status,
            last_reply_at: laravel::now(),
        })
        .await?;
    }

    Ok(reply)
}
