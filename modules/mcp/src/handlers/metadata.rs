use laravel::prelude::*;
use serde_json::{Value, json};

use crate::oauth;

/// Protected resource metadata (RFC 9728), which points MCP clients at the authorization server.
pub async fn protected_resource() -> Json<Value> {
    Json(json!({
        "resource": oauth::resource(),
        "authorization_servers": [oauth::issuer()],
        "bearer_methods_supported": ["header"],
        "scopes_supported": ["tradehall"],
        "resource_name": laravel::config().app.name.clone(),
    }))
}

/// Authorization server metadata (RFC 8414).
pub async fn authorization_server() -> Json<Value> {
    let issuer = oauth::issuer();

    Json(json!({
        "issuer": issuer,
        "authorization_endpoint": format!("{issuer}/oauth/authorize"),
        "token_endpoint": format!("{issuer}/oauth/token"),
        "registration_endpoint": format!("{issuer}/oauth/register"),
        "response_types_supported": ["code"],
        "grant_types_supported": ["authorization_code", "refresh_token"],
        "code_challenge_methods_supported": ["S256"],
        "token_endpoint_auth_methods_supported": ["none"],
        "scopes_supported": ["tradehall"],
        "client_id_metadata_document_supported": true,
    }))
}
