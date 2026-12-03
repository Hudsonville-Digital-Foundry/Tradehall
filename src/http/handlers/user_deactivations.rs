use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;
use tradehall_core::access::{self, USERS};

use crate::http::handlers::{invitations, users};
use crate::models::User;

/// Deactivates an account. Replacing the password signs it out of every session and "remember
/// me" cookie at once, and the login form turns it away from then on.
pub async fn store(Authenticated(user): Authenticated<User>, mut account: User) -> laravel::Result<Redirect> {
    access::authorize(&user, USERS).await?;
    users::ensure_manageable(&user, &account).await?;

    if account.id == user.id {
        inertia::flash("toast", "You can't deactivate your own account.")?;
        return Ok(Redirect::back());
    }

    update!(account {
        deactivated_at: laravel::now(),
        password: laravel::str::random(48),
    })
    .await?;

    inertia::flash("toast", format!("{} can no longer sign in.", account.name))?;

    Ok(Redirect::back())
}

/// Reactivates an account and emails a fresh invitation, since its old password is gone.
pub async fn destroy(Authenticated(user): Authenticated<User>, mut account: User) -> laravel::Result<Redirect> {
    access::authorize(&user, USERS).await?;
    users::ensure_manageable(&user, &account).await?;

    update!(account {
        deactivated_at: None::<laravel::time::Timestamp>,
    })
    .await?;

    invitations::send(&account, &user).await?;

    inertia::flash(
        "toast",
        format!(
            "{} is active again. We emailed them a link to choose a password.",
            account.name
        ),
    )?;

    Ok(Redirect::back())
}
