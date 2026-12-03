use laravel::prelude::*;
use serde_json::{Value, json};

use crate::{oauth, protocol, tokens};

/// The MCP endpoint. Every request carries a bearer token from OAuth or a personal token.
pub async fn store(request: Request) -> laravel::Result<Response> {
    let user = match request.bearer_token() {
        Some(bearer) => tokens::authenticate(bearer).await?,
        None => None,
    };

    let Some(user) = user else {
        return Ok(unauthorized());
    };

    let payload = request.content().or_abort(400)?;

    let Ok(message) = serde_json::from_slice::<Value>(payload.as_ref()) else {
        return Ok((StatusCode::BAD_REQUEST, Json(protocol::parse_error())).into_response());
    };

    let response = match message {
        Value::Array(messages) => {
            let mut responses = Vec::new();

            for message in messages {
                responses.extend(protocol::handle(&user, message).await?);
            }

            (!responses.is_empty()).then(|| Value::Array(responses))
        }
        message => protocol::handle(&user, message).await?,
    };

    Ok(match response {
        Some(body) => Json(body).into_response(),
        None => StatusCode::ACCEPTED.into_response(),
    })
}

/// The server never opens a stream, so there is nothing to `GET`, and no session to `DELETE`.
pub async fn unsupported() -> Response {
    (StatusCode::METHOD_NOT_ALLOWED, "Send MCP messages with POST.")
        .into_response()
        .with_header("allow", "POST")
}

fn unauthorized() -> Response {
    (
        StatusCode::UNAUTHORIZED,
        Json(json!({ "error": "invalid_token", "error_description": "Connect with OAuth or a personal token." })),
    )
        .into_response()
        .with_header(
            "www-authenticate",
            format!(r#"Bearer resource_metadata="{}""#, oauth::resource_metadata_url()),
        )
}
