use laravel::model::update;
use laravel::prelude::*;
use serde_json::json;
use tradehall_core::models::User;

use super::oauth_error;
use crate::models::{AccessToken, AuthorizationCode};
use crate::{PERMISSION, oauth, tokens};

/// The token endpoint: trades a code (with its PKCE verifier) or a refresh token for tokens.
pub async fn store(request: Request) -> laravel::Result<Response> {
    let payload = request.content().or_abort(400)?;
    let params: Vec<(String, String)> = form_urlencoded::parse(payload.as_ref()).into_owned().collect();
    let param = |name: &str| {
        params
            .iter()
            .find(|(key, _)| key == name)
            .map(|(_, value)| value.as_str())
            .unwrap_or_default()
    };

    match param("grant_type") {
        "authorization_code" => {
            exchange_code(
                param("code"),
                param("client_id"),
                param("redirect_uri"),
                param("code_verifier"),
            )
            .await
        }
        "refresh_token" => refresh(param("refresh_token"), param("client_id")).await,
        _ => Ok(oauth_error(
            StatusCode::BAD_REQUEST,
            "unsupported_grant_type",
            "Use authorization_code or refresh_token.",
        )),
    }
}

async fn exchange_code(code: &str, client_id: &str, redirect_uri: &str, verifier: &str) -> laravel::Result<Response> {
    let invalid = |description: &str| Ok(oauth_error(StatusCode::BAD_REQUEST, "invalid_grant", description));

    let Some(mut grant) = AuthorizationCode::first_where(AuthorizationCode::code_hash.eq(tokens::hash(code))).await?
    else {
        return invalid("The code is unknown.");
    };

    if grant.used_at.is_some() || grant.expires_at.is_past() {
        return invalid("The code was already used or has expired.");
    }

    update!(grant {
        used_at: laravel::now()
    })
    .await?;

    if grant.client_id != client_id || grant.redirect_uri != redirect_uri {
        return invalid("The code was issued to another client or redirect URI.");
    }

    if !oauth::verify_pkce(verifier, &grant.code_challenge) {
        return invalid("The code verifier doesn't match.");
    }

    let Some(client) = oauth::find_client(client_id).await? else {
        return Ok(oauth_error(
            StatusCode::UNAUTHORIZED,
            "invalid_client",
            "The client is unknown.",
        ));
    };

    issue(grant.user_id, &client.client_id, &client.name).await
}

async fn refresh(refresh_token: &str, client_id: &str) -> laravel::Result<Response> {
    let invalid = || {
        Ok(oauth_error(
            StatusCode::BAD_REQUEST,
            "invalid_grant",
            "The refresh token isn't valid.",
        ))
    };

    let Some(mut token) = AccessToken::first_where(AccessToken::refresh_hash.eq(tokens::hash(refresh_token))).await?
    else {
        return invalid();
    };

    let expired = token.refresh_expires_at.as_ref().is_none_or(|at| at.is_past());

    if token.revoked_at.is_some() || expired || token.client_id.as_deref() != Some(client_id) {
        return invalid();
    }

    // Refresh tokens rotate: the old pair stops working as the new one is issued.
    tokens::revoke(&mut token).await?;

    let still_allowed = match User::find(token.user_id).await? {
        Some(user) => user.is_staff() && user.can(PERMISSION).await?,
        None => false,
    };

    if !still_allowed {
        return invalid();
    }

    issue(token.user_id, client_id, &token.name).await
}

async fn issue(user_id: i64, client_id: &str, client_name: &str) -> laravel::Result<Response> {
    let issued = tokens::for_client(user_id, client_id, client_name).await?;

    Ok(Json(json!({
        "access_token": issued.access_token,
        "token_type": "Bearer",
        "expires_in": tokens::ACCESS_TTL_MINUTES * 60,
        "refresh_token": issued.refresh_token,
        "scope": "tradehall",
    }))
    .into_response()
    .with_header("cache-control", "no-store"))
}
