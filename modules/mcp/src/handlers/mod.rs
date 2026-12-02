pub mod authorization;
pub mod connections;
pub mod endpoint;
pub mod metadata;
pub mod registration;
pub mod tokens;

use laravel::prelude::*;
use serde_json::json;

/// An OAuth error response, such as `{"error": "invalid_grant"}`.
pub fn oauth_error(status: StatusCode, error: &str, description: &str) -> Response {
    (
        status,
        Json(json!({ "error": error, "error_description": description })),
    )
        .into_response()
}
