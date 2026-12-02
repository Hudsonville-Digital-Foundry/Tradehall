use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use laravel::str;
use tradehall_core::models::User;

use crate::models::{AuthorizationCode, McpClient};
use crate::{PERMISSION, oauth, tokens};

#[laravel::query]
pub struct Authorize {
    #[default]
    pub response_type: String,
    #[default]
    pub client_id: String,
    #[default]
    pub redirect_uri: String,
    #[default]
    pub state: String,
    #[default]
    pub code_challenge: String,
    #[default]
    pub code_challenge_method: String,
}

/// Asks the signed-in staff member whether the MCP client may act as them.
pub async fn show(
    Authenticated(user): Authenticated<User>,
    Query(request): Query<Authorize>,
) -> laravel::Result<Response> {
    let client = match checked_client(&request.client_id, &request.redirect_uri).await? {
        Ok(client) => client,
        Err(problem) => return Ok(refusal(problem).into_response()),
    };

    if request.response_type != "code" || request.code_challenge.is_empty() || request.code_challenge_method != "S256" {
        return Ok(Redirect::to(oauth::redirect_with(
            &request.redirect_uri,
            &[
                ("error", "invalid_request"),
                ("error_description", "Use the code flow with an S256 PKCE challenge."),
                ("state", &request.state),
            ],
        ))
        .into_response());
    }

    if !user.is_staff() || !user.can(PERMISSION).await? {
        return Ok(refusal(
            "Your account doesn't have permission to connect AI assistants. Ask an owner to add it to your role.",
        )
        .into_response());
    }

    Ok(inertia::render(
        "Mcp/Authorize",
        props! {
            client_name => client.name,
            redirect_host => host_of(&request.redirect_uri),
            request => serde_json::json!({
                "client_id": request.client_id,
                "redirect_uri": request.redirect_uri,
                "state": request.state,
                "code_challenge": request.code_challenge,
            }),
            problem => Option::<String>::None,
        },
    )
    .into_response())
}

#[laravel::input]
#[validate(authenticated)]
pub struct Decision {
    #[validate(required)]
    pub client_id: String,
    #[validate(required)]
    pub redirect_uri: String,
    #[serde(default)]
    pub state: String,
    #[validate(required)]
    pub code_challenge: String,
    #[serde(default)]
    pub approve: bool,
}

/// Sends the browser back to the client with a code, or with `access_denied`.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(decision): Valid<Decision>,
) -> laravel::Result<Response> {
    if let Err(problem) = checked_client(&decision.client_id, &decision.redirect_uri).await? {
        return Ok(refusal(problem).into_response());
    }

    if !decision.approve {
        return Ok(inertia::location(oauth::redirect_with(
            &decision.redirect_uri,
            &[("error", "access_denied"), ("state", &decision.state)],
        ))
        .into_response());
    }

    if !user.is_staff() || !user.can(PERMISSION).await? {
        return Err(laravel::abort(403));
    }

    let code = str::random(48);

    create!(AuthorizationCode {
        code_hash: tokens::hash(&code),
        client_id: decision.client_id.clone(),
        user_id: user.id,
        redirect_uri: decision.redirect_uri.clone(),
        code_challenge: decision.code_challenge.clone(),
        expires_at: laravel::now().plus(10.minutes()),
    })
    .await?;

    Ok(inertia::location(oauth::redirect_with(
        &decision.redirect_uri,
        &[("code", &code), ("state", &decision.state)],
    ))
    .into_response())
}

/// The client, if it is known and the redirect URI is one it registered. Neither problem may
/// redirect, since the redirect URI can't be trusted.
async fn checked_client(client_id: &str, redirect_uri: &str) -> laravel::Result<Result<McpClient, &'static str>> {
    let Some(client) = oauth::find_client(client_id).await? else {
        return Ok(Err("This app isn't registered with Tradehall, so it can't connect."));
    };

    if !client.redirect_uris.0.iter().any(|uri| uri == redirect_uri) {
        return Ok(Err(
            "This app asked to return to an address it didn't register, so it can't connect.",
        ));
    }

    Ok(Ok(client))
}

fn refusal(problem: &str) -> Page {
    inertia::render(
        "Mcp/Authorize",
        props! {
            client_name => "",
            redirect_host => "",
            request => serde_json::Value::Null,
            problem,
        },
    )
}

fn host_of(uri: &str) -> String {
    uri.split_once("://")
        .map(|(_, rest)| rest.split(['/', '?']).next().unwrap_or_default().to_owned())
        .unwrap_or_default()
}
