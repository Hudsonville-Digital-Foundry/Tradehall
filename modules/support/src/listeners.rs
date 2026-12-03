use laravel::event::{Event, listener};
use laravel::{mail, url};
use tradehall_core::activity::{self, Entry};
use tradehall_core::models::{Client, User};

use crate::SupportConfig;
use crate::events::{TicketOpened, TicketReplied};
use crate::mail::{ClientReplyMail, StaffUpdateMail};
use crate::models::Ticket;

#[listener]
pub async fn record_opened(event: Event<TicketOpened>) -> laravel::Result<()> {
    let ticket = &event.ticket;

    activity::record(Entry {
        client_id: ticket.client_id,
        user_id: Some(event.author.id),
        module: "support",
        description: format!("{} opened ticket #{}: {}", event.author.name, ticket.id, ticket.subject),
        url: Some(format!("/tickets/{}", ticket.id)),
        visible_to_client: true,
    })
    .await?;

    Ok(())
}

#[listener]
pub async fn email_staff_on_open(event: Event<TicketOpened>) -> laravel::Result<()> {
    email_staff(&event.ticket, &event.author, &event.body, true).await
}

#[listener]
pub async fn record_reply(event: Event<TicketReplied>) -> laravel::Result<()> {
    let ticket = &event.ticket;

    activity::record(Entry {
        client_id: ticket.client_id,
        user_id: Some(event.author.id),
        module: "support",
        description: format!("{} replied to ticket #{}", event.author.name, ticket.id),
        url: Some(format!("/tickets/{}", ticket.id)),
        visible_to_client: true,
    })
    .await?;

    Ok(())
}

#[listener]
pub async fn email_other_side(event: Event<TicketReplied>) -> laravel::Result<()> {
    let ticket = &event.ticket;

    if !event.author.is_staff() {
        return email_staff(ticket, &event.author, &event.reply.body, false).await;
    }

    let recipients = match User::query().find(ticket.user_id).await? {
        Some(opener) if opener.belongs_to_client(ticket.client_id) => vec![(opener.email, opener.name)],
        _ => Client::recipients(ticket.client_id).await?,
    };

    if recipients.is_empty() {
        return Ok(());
    }

    mail::to(recipients)
        .queue(ClientReplyMail {
            ticket_id: ticket.id,
            subject: ticket.subject.clone(),
            author: event.author.name.clone(),
            body: event.reply.body.clone(),
            url: url::to(&format!("/portal/tickets/{}", ticket.id)),
        })
        .await?;

    Ok(())
}

/// The assignee hears about client activity; unassigned tickets go to `SUPPORT_NOTIFY_ADDRESS`.
async fn email_staff(ticket: &Ticket, author: &User, body: &str, opened: bool) -> laravel::Result<()> {
    let recipient = match ticket.assignee_id {
        Some(id) => User::query().find(id).await?.map(|user| user.email),
        None => None,
    }
    .or_else(|| {
        let address = laravel::config().section::<SupportConfig>().notify_address.clone();
        (!address.is_empty()).then_some(address)
    });

    let Some(recipient) = recipient else {
        return Ok(());
    };

    let client = Client::find_or_fail(ticket.client_id).await?;

    mail::to(recipient)
        .queue(StaffUpdateMail {
            ticket_id: ticket.id,
            subject: ticket.subject.clone(),
            client: client.name,
            author: author.name.clone(),
            body: body.to_owned(),
            opened,
            url: url::to(&format!("/tickets/{}", ticket.id)),
        })
        .await?;

    Ok(())
}

/// Tells agents a client opened a ticket. Tickets staff or agents open don't signal, so an agent
/// never triggers itself.
#[listener]
pub async fn signal_opened(event: Event<TicketOpened>) -> laravel::Result<()> {
    let ticket = &event.ticket;

    if event.author.is_staff() {
        return Ok(());
    }

    tradehall_core::signals::send(
        "support.ticket_opened",
        Some(ticket.client_id),
        format!(
            "{} opened support ticket #{} (\"{}\", {:?} priority):\n\n{}",
            event.author.name, ticket.id, ticket.subject, ticket.priority, event.body
        ),
        serde_json::json!({ "ticket_id": ticket.id, "client_id": ticket.client_id }),
    )
    .await
}

#[listener]
pub async fn signal_client_reply(event: Event<TicketReplied>) -> laravel::Result<()> {
    let ticket = &event.ticket;

    if event.author.is_staff() {
        return Ok(());
    }

    tradehall_core::signals::send(
        "support.client_replied",
        Some(ticket.client_id),
        format!(
            "{} replied to support ticket #{} (\"{}\"):\n\n{}",
            event.author.name, ticket.id, ticket.subject, event.reply.body
        ),
        serde_json::json!({ "ticket_id": ticket.id, "client_id": ticket.client_id }),
    )
    .await
}
