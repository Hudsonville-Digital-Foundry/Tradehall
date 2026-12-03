//! A small client for the Claude Messages API. Rust has no official Anthropic SDK, so this goes
//! through Laravel's HTTP client, which also lets tests fake Claude with `client::fake()`.

use laravel::http::client;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::AgentsConfig;

const URL: &str = "https://api.anthropic.com/v1/messages";
const VERSION: &str = "2026-10-21";
const FALLBACK_BETA: &str = "server-side-fallback-2026-07-01";

/// Models that accept `fallbacks: "default"`, which re-runs a declined request on a model the API
/// picks instead of failing the run.
const FALLBACK_MODELS: [&str; 5] = [
    "claude-opus-5-5",
    "claude-opus-5",
    "claude-sonnet-5-5",
    "claude-fable-5-2",
    "claude-fable-5-1",
];

pub const DEFAULT_MODEL: &str = "claude-opus-5-5";
pub const MODELS: [&str; 3] = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"];
pub const EFFORTS: [&str; 3] = ["low", "medium", "high"];

pub struct Request<'a> {
    pub model: &'a str,
    pub effort: &'a str,
    pub system: &'a str,
    pub tools: &'a [Value],
    pub messages: &'a [Value],
}

pub fn configured() -> bool {
    !laravel::config().section::<AgentsConfig>().api_key.is_empty()
}

/// Sends one turn. A refusal from the API is an `Err` with its message, so the run can record it.
pub async fn create(request: Request<'_>) -> laravel::Result<Result<Value, String>> {
    let api_key = laravel::config().section::<AgentsConfig>().api_key.clone();

    if api_key.is_empty() {
        return Ok(Err("ANTHROPIC_API_KEY isn't set, so agents can't run.".to_owned()));
    }

    let mut body = json!({
        "model": request.model,
        "max_tokens": 16000,
        "system": request.system,
        "tools": request.tools,
        "messages": request.messages,
        "output_config": { "effort": request.effort },
        "cache_control": { "type": "ephemeral" },
    });

    let mut http = client::post(URL)
        .header("x-api-key", api_key)
        .header("anthropic-version", VERSION)
        .timeout(5.minutes());

    if FALLBACK_MODELS.contains(&request.model) {
        body["fallbacks"] = json!("default");
        http = http.header("anthropic-beta", FALLBACK_BETA);
    }

    let response = match http.json(body).await {
        Ok(response) => response,
        Err(error) => return Ok(Err(format!("Couldn't reach the Claude API: {error}"))),
    };

    let status = response.status().as_u16();
    let body: Value = response.json().unwrap_or(Value::Null);

    if (200..300).contains(&status) {
        return Ok(Ok(body));
    }

    Ok(Err(format!(
        "The Claude API answered {status}: {}",
        body["error"]["message"].as_str().unwrap_or("no details")
    )))
}

/// The tool definitions Claude receives for a set of Tradehall tools.
pub fn tool_definition(tool: &tradehall_core::Tool) -> Value {
    json!({
        "name": tool.name,
        "description": tool.description,
        "input_schema": (tool.input_schema)(),
    })
}

pub fn text_of(message: &Value) -> String {
    message["content"]
        .as_array()
        .map(|blocks| {
            blocks
                .iter()
                .filter(|block| block["type"] == "text")
                .filter_map(|block| block["text"].as_str())
                .collect::<Vec<_>>()
                .join("\n\n")
        })
        .unwrap_or_default()
}
