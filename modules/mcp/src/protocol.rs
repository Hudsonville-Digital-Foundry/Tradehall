//! The Model Context Protocol over Streamable HTTP, answering each request with plain JSON.
//!
//! Tradehall offers tools only, so the server needs no session and never streams: every message
//! is a JSON-RPC request answered in the same response, or a notification answered with `202`.

use serde_json::{Value, json};
use tradehall_core::models::User;
use tradehall_core::{Effect, Registry, Tool, ToolError};

/// Newest first. A client asking for one of these gets it back; any other gets the newest.
pub const PROTOCOL_VERSIONS: [&str; 3] = ["2025-11-25", "2025-06-18", "2025-03-26"];

const PARSE_ERROR: i64 = -32700;
const INVALID_REQUEST: i64 = -32600;
const METHOD_NOT_FOUND: i64 = -32601;
const INVALID_PARAMS: i64 = -32602;

/// Answers one JSON-RPC message, or `None` for a notification.
pub async fn handle(user: &User, message: Value) -> laravel::Result<Option<Value>> {
    let Some(method) = message.get("method").and_then(Value::as_str) else {
        // A response to a server request, which this server never makes.
        if message.get("result").is_some() || message.get("error").is_some() {
            return Ok(None);
        }

        return Ok(Some(error(
            Value::Null,
            INVALID_REQUEST,
            "Expected a JSON-RPC request.",
        )));
    };

    let Some(id) = message.get("id").cloned() else {
        return Ok(None);
    };

    let params = message.get("params").cloned().unwrap_or(Value::Null);

    let response = match method {
        "initialize" => result(id, initialize(user, &params)),
        "ping" => result(id, json!({})),
        "tools/list" => result(id, list_tools(user).await?),
        "tools/call" => match call_tool(user, &params).await? {
            Ok(value) => result(id, value),
            Err(message) => error(id, INVALID_PARAMS, &message),
        },
        _ => error(id, METHOD_NOT_FOUND, &format!("Method not found: {method}")),
    };

    Ok(Some(response))
}

pub fn parse_error() -> Value {
    error(Value::Null, PARSE_ERROR, "The body isn't valid JSON.")
}

fn result(id: Value, result: Value) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "result": result })
}

fn error(id: Value, code: i64, message: &str) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "error": { "code": code, "message": message } })
}

fn initialize(user: &User, params: &Value) -> Value {
    let requested = params.get("protocolVersion").and_then(Value::as_str);
    let version = requested
        .filter(|version| PROTOCOL_VERSIONS.contains(version))
        .unwrap_or(PROTOCOL_VERSIONS[0]);
    let app = laravel::config().app.name.clone();

    json!({
        "protocolVersion": version,
        "capabilities": { "tools": { "listChanged": false } },
        "serverInfo": {
            "name": "tradehall",
            "title": app,
            "version": env!("CARGO_PKG_VERSION"),
        },
        "instructions": format!(
            "You are connected to {app}, a service business's portal for clients, invoices, support tickets, and \
             projects, signed in as {}. Tools act with that person's permissions. Look records up before \
             changing them, and confirm with the user before issuing invoices or replying to clients, since \
             those email the client.",
            user.name
        ),
    })
}

async fn list_tools(user: &User) -> laravel::Result<Value> {
    let registry = laravel::resolve::<Registry>().await?;
    let tools: Vec<Value> = registry.tools_for(user).await?.iter().map(describe).collect();

    Ok(json!({ "tools": tools }))
}

pub fn describe(tool: &Tool) -> Value {
    json!({
        "name": tool.name,
        "title": tool.title,
        "description": tool.description,
        "inputSchema": (tool.input_schema)(),
        "annotations": {
            "title": tool.title,
            "readOnlyHint": tool.effect == Effect::Read,
            "destructiveHint": false,
            "openWorldHint": false,
        },
    })
}

/// A tool's own failure comes back as a result with `isError`, so the model can read it and try
/// again. Only a malformed call is a protocol error.
async fn call_tool(user: &User, params: &Value) -> laravel::Result<Result<Value, String>> {
    let Some(name) = params.get("name").and_then(Value::as_str) else {
        return Ok(Err("tools/call needs a tool name.".to_owned()));
    };

    let arguments = params.get("arguments").cloned().unwrap_or_else(|| json!({}));
    let registry = laravel::resolve::<Registry>().await?;

    let outcome = registry.call(user, name, arguments).await;

    Ok(match outcome {
        Err(ToolError::UnknownTool(name)) => Err(format!("Unknown tool: {name}")),
        Ok(value) => Ok(json!({
            "content": [{ "type": "text", "text": value.to_string() }],
            "structuredContent": value,
            "isError": false,
        })),
        Err(failure) => Ok(json!({
            "content": [{ "type": "text", "text": failure.to_string() }],
            "isError": true,
        })),
    })
}
