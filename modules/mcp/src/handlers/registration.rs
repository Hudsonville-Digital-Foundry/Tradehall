use laravel::prelude::*;
use laravel::str;
use serde_json::{Value, json};

use super::oauth_error;
use crate::oauth;

/// Dynamic client registration (RFC 7591) for public clients, which prove themselves with PKCE.
pub async fn store(request: Request) -> laravel::Result<Response> {
    let payload = request.content().or_abort(400)?;

    let Ok(metadata) = serde_json::from_slice::<Value>(payload.as_ref()) else {
        return Ok(oauth_error(
            StatusCode::BAD_REQUEST,
            "invalid_client_metadata",
            "Send JSON.",
        ));
    };

    let redirect_uris = oauth::redirect_uris(&metadata["redirect_uris"]);
    let requested = metadata["redirect_uris"].as_array().map_or(0, Vec::len);

    if redirect_uris.is_empty() || redirect_uris.len() != requested {
        return Ok(oauth_error(
            StatusCode::BAD_REQUEST,
            "invalid_redirect_uri",
            "Redirect URIs must use HTTPS, or HTTP on localhost.",
        ));
    }

    let name = metadata["client_name"]
        .as_str()
        .map(|name| name.chars().take(100).collect::<String>())
        .filter(|name| !name.trim().is_empty())
        .unwrap_or_else(|| "MCP client".to_owned());

    let client = oauth::register(format!("mcp_{}", str::random(32)), name, redirect_uris).await?;

    Ok((
        StatusCode::CREATED,
        Json(json!({
            "client_id": client.client_id,
            "client_id_issued_at": client.created_at.as_second(),
            "client_name": client.name,
            "redirect_uris": client.redirect_uris.0,
            "token_endpoint_auth_method": "none",
            "grant_types": ["authorization_code", "refresh_token"],
            "response_types": ["code"],
        })),
    )
        .into_response())
}
