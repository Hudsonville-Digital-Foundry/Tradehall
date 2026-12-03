//! Invitations let a new staff member or client contact choose their own password. The link
//! lasts a week, longer than a password reset's hour, because people don't always open a welcome
//! email right away.

use laravel::auth::Auth;
use laravel::cache;
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::mail::{self, Mailable};
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::Serialize;
use tradehall_core::branding;

use crate::http::handlers::dashboard;
use crate::models::User;

#[derive(Mailable, Serialize)]
#[mail(subject = "You're invited to {business}", view = "mail.invitation")]
pub struct InvitationMail {
    pub name: String,
    pub business: String,
    pub invited_by: String,
    pub url: String,
}

#[laravel::input]
#[validate(anyone)]
pub struct AcceptInvitation {
    #[validate(required)]
    token: String,
    #[validate(required, password, confirmed)]
    password: Password,
}

/// Emails the user a fresh link, which replaces any earlier one.
pub async fn send(user: &User, invited_by: &User) -> laravel::Result<()> {
    let token = laravel::str::random(48);

    if let Some(previous) = cache::pull::<String>(&latest_key(user.id)).await? {
        cache::forget(&token_key(&previous)).await?;
    }

    cache::put(&token_key(&token), user.id, 7.days()).await?;
    cache::put(&latest_key(user.id), &token, 7.days()).await?;

    mail::to(user)
        .queue(InvitationMail {
            name: user.name.clone(),
            business: branding::current().await?.name,
            invited_by: invited_by.name.clone(),
            url: laravel::url::to(&format!("/invitations/{token}")),
        })
        .await
}

pub async fn show(Params(token): Params<String>) -> laravel::Result<Page> {
    let invitee = invitee(&token).await?;

    Ok(inertia::render(
        "Auth/AcceptInvitation",
        props! {
            token,
            invitee => invitee.map(|user| serde_json::json!({ "name": user.name, "email": user.email })),
        },
    ))
}

pub async fn store(auth: Auth<User>, Valid(form): Valid<AcceptInvitation>) -> laravel::Result<Redirect> {
    let Some(mut user) = invitee(&form.token).await? else {
        invalid!(token => "This invitation has expired. Ask for a new one.");
    };

    update!(user {
        password: &form.password,
        email_verified_at: laravel::now(),
    })
    .await?;

    cache::forget(&token_key(&form.token)).await?;
    cache::forget(&latest_key(user.id)).await?;
    auth.login(&user).await?;

    Ok(redirect!(dashboard::show))
}

async fn invitee(token: &str) -> laravel::Result<Option<User>> {
    let Some(user_id) = cache::get::<i64>(&token_key(token)).await? else {
        return Ok(None);
    };

    Ok(User::find(user_id).await?.filter(User::is_active))
}

fn token_key(token: &str) -> String {
    format!("invitation:{token}")
}

fn latest_key(user_id: i64) -> String {
    format!("invitation:user:{user_id}")
}
