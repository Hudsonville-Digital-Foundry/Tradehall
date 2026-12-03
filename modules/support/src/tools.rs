//! Support's tools for agents and MCP clients.

use laravel::model::update;
use serde::Deserialize;
use serde_json::{Value, json};
use tradehall_core::models::{Client, User};
use tradehall_core::tools::{Effect, Invocation, Tool, ToolError, not_found, output};

use crate::conversation;
use crate::models::{Priority, Status, Ticket, TicketReply};

pub fn all() -> Vec<Tool> {
    vec![
        Tool {
            name: "support_list_tickets",
            module: "support",
            title: "List tickets",
            description: "List support tickets, most recently active first. Filter by status (open means waiting \
                          on staff, waiting means waiting on the client), by client, or to tickets assigned to you.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "status": { "type": "string", "enum": ["open", "waiting", "closed"] },
                        "client_id": { "type": "integer" },
                        "assigned_to_me": { "type": "boolean" },
                        "limit": { "type": "integer", "minimum": 1, "maximum": 100 }
                    }
                })
            },
            permission: Some("support.tickets.view"),
            effect: Effect::Read,
            run: |call| Box::pin(list(call)),
        },
        Tool {
            name: "support_get_ticket",
            module: "support",
            title: "Read a ticket",
            description: "A ticket with its full conversation, including internal notes the client can't see.",
            input_schema: ticket_id_schema,
            permission: Some("support.tickets.view"),
            effect: Effect::Read,
            run: |call| Box::pin(get(call)),
        },
        Tool {
            name: "support_reply",
            module: "support",
            title: "Reply to a ticket",
            description: "Reply on a ticket. A reply is emailed to the client and moves the ticket to waiting on \
                          the client. Set internal to true for a note only staff see.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "ticket_id": { "type": "integer" },
                        "body": { "type": "string" },
                        "internal": { "type": "boolean", "default": false }
                    },
                    "required": ["ticket_id", "body"]
                })
            },
            permission: Some("support.tickets.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(reply(call)),
        },
        Tool {
            name: "support_open_ticket",
            module: "support",
            title: "Open a ticket",
            description: "Open a ticket for a client, such as for a request that came in by phone or email.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "client_id": { "type": "integer" },
                        "subject": { "type": "string" },
                        "body": { "type": "string", "description": "The request, in the client's words where possible." },
                        "priority": { "type": "string", "enum": ["low", "normal", "high", "urgent"] }
                    },
                    "required": ["client_id", "subject", "body"]
                })
            },
            permission: Some("support.tickets.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(open(call)),
        },
        Tool {
            name: "support_update_ticket",
            module: "support",
            title: "Update a ticket",
            description: "Change a ticket's status, priority, or assignee. Leave out what shouldn't change. Assign \
                          only to staff; use clients_get or support_get_ticket to find their user IDs.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "ticket_id": { "type": "integer" },
                        "status": { "type": "string", "enum": ["open", "waiting", "closed"] },
                        "priority": { "type": "string", "enum": ["low", "normal", "high", "urgent"] },
                        "assignee_id": { "type": ["integer", "null"] }
                    },
                    "required": ["ticket_id"]
                })
            },
            permission: Some("support.tickets.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(change(call)),
        },
    ]
}

fn ticket_id_schema() -> Value {
    json!({
        "type": "object",
        "properties": { "ticket_id": { "type": "integer" } },
        "required": ["ticket_id"]
    })
}

#[derive(Deserialize)]
struct Filter {
    status: Option<Status>,
    client_id: Option<i64>,
    #[serde(default)]
    assigned_to_me: bool,
    limit: Option<u64>,
}

async fn list(call: Invocation) -> Result<Value, ToolError> {
    let input: Filter = call.input()?;
    let mut query = Ticket::query().with(Ticket::client).order_by(Ticket::updated_at.desc());

    if let Some(status) = input.status {
        query = query.filter(Ticket::status.eq(status));
    }

    if let Some(client_id) = input.client_id {
        query = query.filter(Ticket::client_id.eq(client_id));
    }

    if input.assigned_to_me {
        query = query.filter(Ticket::assignee_id.eq(call.user.id));
    }

    let tickets = query.limit(input.limit.unwrap_or(25).min(100)).get().await?;

    output(json!({ "tickets": tickets }))
}

#[derive(Deserialize)]
struct TicketId {
    ticket_id: i64,
}

async fn find(ticket_id: i64) -> Result<Ticket, ToolError> {
    Ticket::find(ticket_id).await?.ok_or_else(|| not_found("ticket"))
}

async fn get(call: Invocation) -> Result<Value, ToolError> {
    let input: TicketId = call.input()?;
    let ticket = find(input.ticket_id).await?;
    let client = Client::find(ticket.client_id).await?;
    let replies = TicketReply::query()
        .with(TicketReply::user)
        .filter(TicketReply::ticket_id.eq(ticket.id))
        .order_by(TicketReply::id)
        .get()
        .await?;

    output(json!({ "ticket": ticket, "client": client, "replies": replies }))
}

#[derive(Deserialize)]
struct Reply {
    ticket_id: i64,
    body: String,
    #[serde(default)]
    internal: bool,
}

async fn reply(call: Invocation) -> Result<Value, ToolError> {
    let input: Reply = call.input()?;
    let mut ticket = find(input.ticket_id).await?;

    if input.body.trim().is_empty() {
        return Err(ToolError::InvalidInput("The reply is empty.".to_owned()));
    }

    let reply = conversation::reply(&mut ticket, &call.user, input.body, input.internal).await?;

    output(json!({ "ticket": ticket, "reply": reply }))
}

#[derive(Deserialize)]
struct NewTicket {
    client_id: i64,
    subject: String,
    body: String,
    priority: Option<Priority>,
}

async fn open(call: Invocation) -> Result<Value, ToolError> {
    let input: NewTicket = call.input()?;

    Client::find(input.client_id)
        .await?
        .ok_or_else(|| not_found("client"))?;

    let ticket = conversation::open(
        input.client_id,
        &call.user,
        input.subject,
        input.body,
        input.priority.unwrap_or(Priority::Normal),
    )
    .await?;

    output(json!({ "ticket": ticket }))
}

#[derive(Deserialize)]
struct Change {
    ticket_id: i64,
    status: Option<Status>,
    priority: Option<Priority>,
    #[serde(default, deserialize_with = "present")]
    assignee_id: Option<Option<i64>>,
}

/// Tells a missing `assignee_id` (leave it) apart from `null` (unassign).
fn present<'de, D: serde::Deserializer<'de>>(deserializer: D) -> Result<Option<Option<i64>>, D::Error> {
    Option::<i64>::deserialize(deserializer).map(Some)
}

async fn change(call: Invocation) -> Result<Value, ToolError> {
    let input: Change = call.input()?;
    let mut ticket = find(input.ticket_id).await?;

    if let Some(Some(assignee_id)) = input.assignee_id {
        let assignee = User::find(assignee_id).await?.ok_or_else(|| not_found("user"))?;

        if !assignee.is_staff() {
            return Err(ToolError::InvalidInput(
                "Tickets can only be assigned to staff.".to_owned(),
            ));
        }
    }

    let status = input.status.unwrap_or(ticket.status);
    let priority = input.priority.unwrap_or(ticket.priority);
    let assignee_id = input.assignee_id.unwrap_or(ticket.assignee_id);

    update!(ticket {
        status,
        priority,
        assignee_id,
    })
    .await?;

    output(json!({ "ticket": ticket }))
}
