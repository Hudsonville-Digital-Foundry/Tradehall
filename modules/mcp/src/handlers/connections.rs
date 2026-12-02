use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access;
use tradehall_core::models::User;

use crate::models::AccessToken;
use crate::{PERMISSION, oauth, tokens};

/// The staff member's AI connections: the MCP address, apps connected through OAuth, and
/// personal tokens.
pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    let connections = AccessToken::query()
        .filter(AccessToken::user_id.eq(user.id) & AccessToken::revoked_at.is_null())
        .order_by(AccessToken::id.desc())
        .get()
        .await?
        .into_iter()
        .filter(|token| token.client_id.is_none() || !token.refresh_expires_at.as_ref().is_some_and(|at| at.is_past()))
        .collect::<Vec<_>>();

    Ok(inertia::render(
        "Mcp/Connections",
        props! {
            endpoint => oauth::resource(),
            connections,
        },
    ))
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewToken {
    #[validate(required, max_length(100))]
    pub name: String,
}

/// Makes a personal token and shows it once.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<NewToken>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, PERMISSION).await?;

    let issued = tokens::personal(&user, input.name).await?;

    inertia::flash("token", issued.access_token)?;

    Ok(Redirect::to("/settings/connections"))
}

/// Disconnects an app or revokes a personal token. Revoking one OAuth token ends the app's
/// connection, since its refresh token stops working too.
pub async fn destroy(Authenticated(user): Authenticated<User>, Params(id): Params<i64>) -> laravel::Result<Redirect> {
    let mut token = AccessToken::find(id).await?.or_abort(404)?;

    if token.user_id != user.id {
        return Err(laravel::abort(404));
    }

    if let Some(client_id) = token.client_id.clone() {
        let others = AccessToken::query()
            .filter(
                AccessToken::user_id.eq(user.id)
                    & AccessToken::client_id.eq(client_id)
                    & AccessToken::revoked_at.is_null(),
            )
            .get()
            .await?;

        for mut other in others {
            tokens::revoke(&mut other).await?;
        }
    }

    tokens::revoke(&mut token).await?;

    inertia::flash("toast", "Disconnected.")?;

    Ok(Redirect::to("/settings/connections"))
}
