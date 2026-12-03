//! Issuing and checking MCP credentials.

use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str;
use sha2::{Digest, Sha256};
use tradehall_core::models::User;

use crate::models::AccessToken;

/// How long an OAuth access token lasts. Clients refresh it without asking the user again.
pub const ACCESS_TTL_MINUTES: i64 = 60;
pub const REFRESH_TTL_DAYS: i64 = 30;

pub fn hash(secret: &str) -> String {
    hex::encode(Sha256::digest(secret.as_bytes()))
}

fn secret(prefix: &str) -> String {
    format!("{prefix}_{}", str::random(48))
}

pub struct Issued {
    pub token: AccessToken,
    pub access_token: String,
    pub refresh_token: Option<String>,
}

/// A long-lived token a staff member pastes into an MCP client that takes a header, such as
/// Claude Code.
pub async fn personal(user: &User, name: String) -> laravel::Result<Issued> {
    let access_token = secret("thp");

    let token = create!(AccessToken {
        user_id: user.id,
        name,
        token_hash: hash(&access_token),
    })
    .await?;

    Ok(Issued {
        token,
        access_token,
        refresh_token: None,
    })
}

/// A short-lived access token with a refresh token, for a client that connected through OAuth.
pub async fn for_client(user_id: i64, client_id: &str, client_name: &str) -> laravel::Result<Issued> {
    let access_token = secret("tha");
    let refresh_token = secret("thr");

    let token = create!(AccessToken {
        user_id,
        name: client_name.to_owned(),
        client_id: client_id.to_owned(),
        token_hash: hash(&access_token),
        refresh_hash: hash(&refresh_token),
        expires_at: laravel::now().plus(ACCESS_TTL_MINUTES.minutes()),
        refresh_expires_at: laravel::now().plus(REFRESH_TTL_DAYS.days()),
    })
    .await?;

    Ok(Issued {
        token,
        access_token,
        refresh_token: Some(refresh_token),
    })
}

/// The staff member a bearer token belongs to, if it is live and they still may connect.
pub async fn authenticate(bearer: &str) -> laravel::Result<Option<User>> {
    let Some(mut token) = AccessToken::first_where(AccessToken::token_hash.eq(hash(bearer))).await? else {
        return Ok(None);
    };

    if !token.is_usable() {
        return Ok(None);
    }

    let Some(user) = User::find(token.user_id).await? else {
        return Ok(None);
    };

    if !user.is_staff() || !user.can(crate::PERMISSION).await? {
        return Ok(None);
    }

    update!(token {
        last_used_at: laravel::now()
    })
    .await?;

    Ok(Some(user))
}

pub async fn revoke(token: &mut AccessToken) -> laravel::Result<()> {
    update!(token {
        revoked_at: laravel::now()
    })
    .await
}
