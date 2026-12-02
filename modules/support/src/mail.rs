use laravel::mail::Mailable;
use serde::Serialize;

/// Tells staff a client opened a ticket or answered one.
#[derive(Mailable, Serialize)]
#[mail(subject = "[#{ticket_id}] {subject}", view = "support::mail.staff-update")]
pub struct StaffUpdateMail {
    pub ticket_id: i64,
    pub subject: String,
    pub client: String,
    pub author: String,
    pub body: String,
    pub opened: bool,
    pub url: String,
}

/// Tells the client staff answered their ticket.
#[derive(Mailable, Serialize)]
#[mail(subject = "Re: {subject} [#{ticket_id}]", view = "support::mail.client-reply")]
pub struct ClientReplyMail {
    pub ticket_id: i64,
    pub subject: String,
    pub author: String,
    pub body: String,
    pub url: String,
}
