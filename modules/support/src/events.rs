//! Events other modules can listen for by depending on this crate.

use laravel::event::Event;
use tradehall_core::models::User;

use crate::models::{Ticket, TicketReply};

#[derive(Event)]
pub struct TicketOpened {
    pub ticket: Ticket,
    pub author: User,
    pub body: String,
}

/// A reply both sides can see. Internal notes don't fire it.
#[derive(Event)]
pub struct TicketReplied {
    pub ticket: Ticket,
    pub reply: TicketReply,
    pub author: User,
}
