//! Core's own tools: finding, reading, and adding clients.

use laravel::model::create;
use serde::Deserialize;
use serde_json::{Value, json};

use crate::activity;
use crate::models::{Client, User};
use crate::tools::{Effect, Invocation, Tool, ToolError, not_found, output};

pub fn all() -> Vec<Tool> {
    vec![
        Tool {
            name: "clients_search",
            module: "core",
            title: "Search clients",
            description: "Find clients by part of their name, email, or phone. Returns up to 25 matches with their \
                          IDs. Leave the query out to list clients alphabetically.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "query": { "type": "string", "description": "Part of a name, email address, or phone number." },
                        "limit": { "type": "integer", "minimum": 1, "maximum": 100 }
                    }
                })
            },
            permission: Some("clients.view"),
            effect: Effect::Read,
            run: |call| Box::pin(search(call)),
        },
        Tool {
            name: "clients_get",
            module: "core",
            title: "Get a client",
            description: "A client's details, their portal contacts, and their 20 most recent activities from every \
                          module.",
            input_schema: || client_id_schema(),
            permission: Some("clients.view"),
            effect: Effect::Read,
            run: |call| Box::pin(get(call)),
        },
        Tool {
            name: "clients_create",
            module: "core",
            title: "Add a client",
            description: "Add a new client business. Search first so you don't add one that already exists.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "name": { "type": "string" },
                        "email": { "type": "string" },
                        "phone": { "type": "string" },
                        "notes": { "type": "string" }
                    },
                    "required": ["name"]
                })
            },
            permission: Some("clients.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(add(call)),
        },
    ]
}

pub fn client_id_schema() -> Value {
    json!({
        "type": "object",
        "properties": { "client_id": { "type": "integer" } },
        "required": ["client_id"]
    })
}

#[derive(Deserialize)]
struct Search {
    query: Option<String>,
    limit: Option<u64>,
}

async fn search(call: Invocation) -> Result<Value, ToolError> {
    let input: Search = call.input()?;
    let mut query = Client::query().order_by(Client::name);

    if let Some(term) = input.query.filter(|term| !term.trim().is_empty()) {
        let term = term.trim();
        query = query.filter(Client::name.contains(term) | Client::email.contains(term) | Client::phone.contains(term));
    }

    let clients = query.limit(input.limit.unwrap_or(25).min(100)).get().await?;

    output(json!({ "clients": clients }))
}

#[derive(Deserialize)]
pub struct ClientId {
    pub client_id: i64,
}

async fn get(call: Invocation) -> Result<Value, ToolError> {
    let input: ClientId = call.input()?;
    let client = Client::find(input.client_id)
        .await?
        .ok_or_else(|| not_found("client"))?;
    let contacts = User::query()
        .filter(User::client_id.eq(client.id))
        .order_by(User::name)
        .get()
        .await?;
    let activities = activity::recent(client.id, 20).await?;

    output(json!({ "client": client, "contacts": contacts, "recent_activity": activities }))
}

#[derive(Deserialize)]
struct NewClient {
    name: String,
    email: Option<String>,
    phone: Option<String>,
    notes: Option<String>,
}

async fn add(call: Invocation) -> Result<Value, ToolError> {
    let input: NewClient = call.input()?;

    if input.name.trim().is_empty() {
        return Err(ToolError::InvalidInput("A client needs a name.".to_owned()));
    }

    let client = create!(Client {
        name: input.name.trim().to_owned(),
        email: input.email,
        phone: input.phone,
        notes: input.notes,
    })
    .await?;

    output(json!({ "client": client }))
}
