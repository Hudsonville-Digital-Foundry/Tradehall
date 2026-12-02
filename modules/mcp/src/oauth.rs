//! OAuth 2.1 for MCP clients: authorization code with PKCE, dynamic client registration, and
//! client ID metadata documents, as the MCP authorization spec asks of a server.
//!
//! Tradehall is both the authorization server and the protected resource, so the issuer is the
//! application's own URL.

use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use laravel::http::client;
use laravel::model::create;
use laravel::prelude::*;
use serde_json::Value;
use sha2::{Digest, Sha256};

use crate::models::McpClient;

pub fn issuer() -> String {
    laravel::url::to("/").trim_end_matches('/').to_owned()
}

pub fn resource() -> String {
    format!("{}/mcp", issuer())
}

pub fn resource_metadata_url() -> String {
    format!("{}/.well-known/oauth-protected-resource", issuer())
}

/// Whether the verifier hashes to the challenge (`S256`, the only method offered).
pub fn verify_pkce(verifier: &str, challenge: &str) -> bool {
    !verifier.is_empty() && pkce_challenge(verifier) == challenge
}

pub fn pkce_challenge(verifier: &str) -> String {
    URL_SAFE_NO_PAD.encode(Sha256::digest(verifier.as_bytes()))
}

/// Redirect URIs must use HTTPS, except on the local machine where desktop clients listen.
pub fn acceptable_redirect(uri: &str) -> bool {
    let Some((scheme, rest)) = uri.split_once("://") else {
        return false;
    };
    let host = rest.split(['/', '?', '#']).next().unwrap_or_default();
    let host = host.rsplit_once(':').map_or(host, |(host, _)| host);

    !uri.contains('#')
        && match scheme {
            "https" => !host.is_empty(),
            "http" => matches!(host, "localhost" | "127.0.0.1" | "[::1]"),
            _ => false,
        }
}

/// The client behind a `client_id`: one that registered here, or one whose ID is the HTTPS URL of
/// its metadata document, which is fetched and remembered.
pub async fn find_client(client_id: &str) -> laravel::Result<Option<McpClient>> {
    if let Some(client) = McpClient::first_where(McpClient::client_id.eq(client_id)).await? {
        return Ok(Some(client));
    }

    if !client_id.starts_with("https://") {
        return Ok(None);
    }

    let Ok(response) = client::get(client_id).timeout(5.seconds()).await else {
        return Ok(None);
    };

    if !response.status().is_success() {
        return Ok(None);
    }

    let Ok(document) = response.json::<Value>() else {
        return Ok(None);
    };

    if document["client_id"].as_str() != Some(client_id) {
        return Ok(None);
    }

    let redirect_uris = redirect_uris(&document["redirect_uris"]);

    if redirect_uris.is_empty() {
        return Ok(None);
    }

    let name = document["client_name"].as_str().unwrap_or(client_id).to_owned();

    Ok(Some(register(client_id.to_owned(), name, redirect_uris).await?))
}

pub fn redirect_uris(value: &Value) -> Vec<String> {
    value
        .as_array()
        .map(|uris| {
            uris.iter()
                .filter_map(Value::as_str)
                .filter(|uri| acceptable_redirect(uri))
                .map(str::to_owned)
                .collect()
        })
        .unwrap_or_default()
}

pub async fn register(client_id: String, name: String, redirect_uris: Vec<String>) -> laravel::Result<McpClient> {
    let redirect_uris = laravel::db::Json(redirect_uris);

    create!(McpClient {
        client_id,
        name,
        redirect_uris,
    })
    .await
}

/// Adds the code (or error) and state to the client's redirect URI.
pub fn redirect_with(redirect_uri: &str, params: &[(&str, &str)]) -> String {
    let mut query = form_urlencoded::Serializer::new(String::new());

    for (key, value) in params {
        if !value.is_empty() {
            query.append_pair(key, value);
        }
    }

    let separator = if redirect_uri.contains('?') { '&' } else { '?' };

    format!("{redirect_uri}{separator}{}", query.finish())
}
