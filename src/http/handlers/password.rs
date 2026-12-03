use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Page};
use laravel::prelude::*;

use crate::models::User;

#[laravel::input]
#[validate(authenticated)]
pub struct PasswordForm {
    #[validate(required, current_password)]
    current_password: Password,
    #[validate(required, password, confirmed)]
    password: Password,
}

pub async fn edit(Authenticated(_user): Authenticated<User>) -> Page {
    inertia::render("Settings/Password", ())
}

/// Changing the password also signs the user out everywhere else.
pub async fn update(auth: Auth<User>, Valid(form): Valid<PasswordForm>) -> laravel::Result<Redirect> {
    auth.update_password(&form.password).await?;

    inertia::flash("toast", "Password changed. Your other devices are signed out.")?;

    Ok(redirect!(edit))
}
