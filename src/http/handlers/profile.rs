use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::models::User;

#[laravel::input]
#[validate(authenticated)]
pub struct ProfileForm {
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email, max_length(255), unique(User::email, ignore = user))]
    email: String,
    /// Only needed when the email changes, since the email is how the account logs in.
    current_password: Option<Password>,
}

pub async fn edit(Authenticated(user): Authenticated<User>) -> Page {
    inertia::render(
        "Settings/Profile",
        props! {
            profile => serde_json::json!({ "name": user.name, "email": user.email }),
        },
    )
}

pub async fn update(
    auth: laravel::auth::Auth<User>,
    Authenticated(mut user): Authenticated<User>,
    Valid(form): Valid<ProfileForm>,
) -> laravel::Result<Redirect> {
    if form.email != user.email {
        let confirmed = match &form.current_password {
            Some(password) => auth.validate(&user.email, password).await?.is_some(),
            None => false,
        };

        if !confirmed {
            invalid!(current_password => "Enter your current password to change your email.");
        }
    }

    update!(user {
        name: form.name,
        email: form.email,
    })
    .await?;

    inertia::flash("toast", "Profile saved.")?;

    Ok(redirect!(edit))
}
