use laravel::auth::Passwords;
use laravel::inertia::{self, Page};
use laravel::prelude::*;

use crate::models::User;

#[laravel::input]
#[validate(anyone)]
pub struct ForgotPassword {
    #[transform(lowercase)]
    #[validate(required, email)]
    email: String,
}

pub async fn create() -> Page {
    inertia::render("Auth/ForgotPassword", ())
}

/// Deactivated and service accounts get no link, and the response is the same either way so it
/// never reveals which addresses have accounts.
pub async fn store(passwords: Passwords<User>, Valid(form): Valid<ForgotPassword>) -> laravel::Result<Redirect> {
    let usable = User::query()
        .filter(User::email.eq(&form.email))
        .first()
        .await?
        .is_some_and(|user| user.is_active() && !user.is_service_account());

    if usable {
        passwords.send_reset_link(&form.email).await?;
    }

    inertia::flash("toast", "If that email has an account, we've sent it a reset link.")?;

    Ok(redirect!(create))
}
