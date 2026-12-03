use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use tradehall_core::models::User;

/// An MCP client that registered itself or identified itself by a metadata document URL.
#[model(table = "mcp_clients")]
pub struct McpClient {
    pub id: i64,
    pub client_id: String,
    pub name: String,
    pub redirect_uris: laravel::db::Json<Vec<String>>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[model(table = "mcp_authorization_codes")]
pub struct AuthorizationCode {
    pub id: i64,
    #[serde(skip)]
    pub code_hash: String,
    pub client_id: String,
    pub user_id: i64,
    pub redirect_uri: String,
    pub code_challenge: String,
    pub expires_at: Timestamp,
    pub used_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// A credential for the MCP endpoint: a personal token a staff member made, or one an MCP client
/// got through OAuth. Only hashes are stored.
#[model(table = "mcp_tokens")]
pub struct AccessToken {
    pub id: i64,
    pub user_id: i64,
    pub name: String,
    pub client_id: Option<String>,
    #[serde(skip)]
    pub token_hash: String,
    #[serde(skip)]
    pub refresh_hash: Option<String>,
    pub expires_at: Option<Timestamp>,
    pub refresh_expires_at: Option<Timestamp>,
    pub last_used_at: Option<Timestamp>,
    pub revoked_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
}

impl AccessToken {
    pub fn is_usable(&self) -> bool {
        self.revoked_at.is_none() && !self.expires_at.as_ref().is_some_and(|at| at.is_past())
    }
}
