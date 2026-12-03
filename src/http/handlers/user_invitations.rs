use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access::{self, USERS};

use crate::http::handlers::{invitations, users};
use crate::models::User;

/// Sends a new invitation, which also works as a password reset an admin starts.
pub async fn store(Authenticated(user): Authenticated<User>, account: User) -> laravel::Result<Redirect> {
    access::authorize(&user, USERS).await?;
    users::ensure_manageable(&user, &account).await?;

    if !account.is_active() {
        inertia::flash("toast", "Reactivate the account first.")?;
        return Ok(Redirect::back());
    }

    invitations::send(&account, &user).await?;

    inertia::flash("toast", format!("Sent {} a link to choose a password.", account.email))?;

    Ok(Redirect::back())
}
