use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::conversation;
use crate::handlers::tickets;
use crate::models::Ticket;

#[laravel::input]
#[validate(authenticated)]
pub struct NewReply {
    #[validate(required, max_length(20000))]
    pub body: String,
    #[serde(default)]
    pub internal: bool,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut ticket: Ticket,
    Valid(input): Valid<NewReply>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "support.tickets.manage").await?;

    conversation::reply(&mut ticket, &user, input.body, input.internal).await?;

    Ok(redirect!(tickets::show, &ticket))
}
