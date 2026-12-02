use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Agent, Trigger};
use crate::runner::{self, Start};

/// The public intake endpoint a website form posts to. Each submission becomes a run of the agent
/// that owns the key. It takes JSON or a form post with name, email, phone, company, and message.
pub async fn store(Params(key): Params<String>, request: Request) -> laravel::Result<Response> {
    let Some(agent) = Agent::first_where(Agent::intake_key.eq(key)).await? else {
        return Err(laravel::abort(404));
    };

    if !agent.active || !crate::claude::configured() {
        return Err(laravel::abort(503));
    }

    let payload = request.content().or_abort(400)?;
    let fields = parse(payload.as_ref());
    let field = |name: &str| {
        fields[name]
            .as_str()
            .map(|value| value.trim().chars().take(5000).collect::<String>())
            .unwrap_or_default()
    };

    let message = field("message");

    if message.is_empty() || (field("email").is_empty() && field("phone").is_empty()) {
        return Ok((
            StatusCode::UNPROCESSABLE_ENTITY,
            Json(json!({ "error": "Send a message and an email or phone number." })),
        )
            .into_response());
    }

    runner::start(
        &agent,
        Start {
            trigger: Trigger::Intake,
            signal_key: None,
            client_id: None,
            started_by: None,
            input: format!(
                "A new inquiry came in through the website intake form.\n\n\
                 Name: {}\nEmail: {}\nPhone: {}\nCompany: {}\n\nMessage:\n{}",
                field("name"),
                field("email"),
                field("phone"),
                field("company"),
                message
            ),
        },
    )
    .await?;

    Ok((StatusCode::ACCEPTED, Json(json!({ "received": true }))).into_response())
}

fn parse(payload: &[u8]) -> Value {
    if let Ok(value @ Value::Object(_)) = serde_json::from_slice(payload) {
        return value;
    }

    Value::Object(
        form_urlencoded::parse(payload)
            .into_owned()
            .map(|(key, value)| (key, Value::String(value)))
            .collect(),
    )
}
