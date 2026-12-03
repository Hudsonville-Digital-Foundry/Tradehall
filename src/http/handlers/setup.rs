use laravel::auth::Auth;
use laravel::cache;
use laravel::hash::Password;
use laravel::inertia;
use laravel::model::create;
use laravel::prelude::*;
use laravel::validation::invalid;
use tradehall_core::access::EVERYTHING;

use crate::http::handlers::{dashboard, session};
use crate::models::{Role, RolePermission, User};

const TOKEN: &str = "setup:token";

#[laravel::input]
#[validate(anyone)]
pub struct Owner {
    #[validate(required)]
    token: String,
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email)]
    email: String,
    #[validate(required, password, confirmed)]
    password: Password,
}

/// A fresh install has no accounts. Once the first one exists, setup is closed for good.
pub async fn needed() -> laravel::Result<bool> {
    Ok(!User::query().exists().await?)
}

/// The token goes to the server log, so only someone who can read the logs can claim the
/// owner account of a fresh install on a public address.
pub async fn create() -> laravel::Result<Response> {
    if !needed().await? {
        return Ok(redirect!(session::create).into_response());
    }

    let token: String = cache::remember(TOKEN, 1.day(), async || Ok(laravel::str::random(32))).await?;
    tracing::warn!("Tradehall has no accounts yet. Finish setup at /setup with token {token}");

    Ok(inertia::render("Auth/Setup", ()).into_response())
}

pub async fn store(auth: Auth<User>, Valid(form): Valid<Owner>) -> laravel::Result<Redirect> {
    if !needed().await? {
        return Ok(redirect!(session::create));
    }

    let expected: Option<String> = cache::get(TOKEN).await?;
    if expected.as_deref() != Some(form.token.as_str()) {
        invalid!(token => "That isn't the setup token from the server log.");
    }

    // ponytail: no transaction; first_or_create lets a half-finished attempt be retried.
    let role = Role::first_or_create(Role::name.eq("Owner"), create!(Role { .. })).await?;
    RolePermission::first_or_create(
        RolePermission::role_id.eq(role.id) & RolePermission::permission.eq(EVERYTHING),
        create!(RolePermission { .. }),
    )
    .await?;

    let owner = create!(User {
        name: &form.name,
        email: &form.email,
        password: &form.password,
        role_id: role.id,
    })
    .await?;

    cache::forget(TOKEN).await?;
    auth.login(&owner).await?;

    Ok(redirect!(dashboard::show))
}
