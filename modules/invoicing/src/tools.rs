//! Invoicing's tools for agents and MCP clients.

use laravel::numeric::Decimal;
use serde::Deserialize;
use serde_json::{Value, json};
use tradehall_core::models::Client;
use tradehall_core::tools::{self, Effect, Invocation, Tool, ToolError, not_found, output};

use crate::billing::{self, Draft, Line};
use crate::models::{Invoice, Status};
use crate::recurring;

pub fn all() -> Vec<Tool> {
    vec![
        Tool {
            name: "invoicing_list_invoices",
            module: "invoicing",
            title: "List invoices",
            description: "List invoices, newest first. Filter by client, or by status: open, paid, or overdue (open \
                          and past its due date).",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "client_id": { "type": "integer" },
                        "status": { "type": "string", "enum": ["open", "paid", "overdue"] },
                        "limit": { "type": "integer", "minimum": 1, "maximum": 100 }
                    }
                })
            },
            permission: Some("invoicing.invoices.view"),
            effect: Effect::Read,
            run: |call| Box::pin(list(call)),
        },
        Tool {
            name: "invoicing_get_invoice",
            module: "invoicing",
            title: "Get an invoice",
            description: "One invoice with its line items, by ID or by number such as INV-00012.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "invoice_id": { "type": "integer" },
                        "number": { "type": "string" }
                    }
                })
            },
            permission: Some("invoicing.invoices.view"),
            effect: Effect::Read,
            run: |call| Box::pin(get(call)),
        },
        Tool {
            name: "invoicing_summary",
            module: "invoicing",
            title: "Billing summary",
            description: "What is owed in total, how much of it is overdue, and the monthly recurring revenue from \
                          active plans.",
            input_schema: || json!({ "type": "object", "properties": {} }),
            permission: Some("invoicing.invoices.view"),
            effect: Effect::Read,
            run: |call| Box::pin(summary(call)),
        },
        Tool {
            name: "invoicing_create_invoice",
            module: "invoicing",
            title: "Issue an invoice",
            description: "Issue an invoice to a client. Issuing emails it to the client right away, so confirm the \
                          lines and amounts first. Amounts are in the account's currency, such as 45.00.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "client_id": { "type": "integer" },
                        "due_on": { "type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today." },
                        "notes": { "type": "string" },
                        "lines": {
                            "type": "array",
                            "minItems": 1,
                            "items": {
                                "type": "object",
                                "properties": {
                                    "description": { "type": "string" },
                                    "quantity": { "type": ["number", "string"] },
                                    "unit_price": { "type": ["number", "string"] }
                                },
                                "required": ["description", "quantity", "unit_price"]
                            }
                        }
                    },
                    "required": ["client_id", "lines"]
                })
            },
            permission: Some("invoicing.invoices.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(create(call)),
        },
        Tool {
            name: "invoicing_record_payment",
            module: "invoicing",
            title: "Record a payment",
            description: "Mark an invoice paid in full, for a payment received outside Tradehall such as a check. \
                          Emails the client a receipt.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": { "invoice_id": { "type": "integer" } },
                    "required": ["invoice_id"]
                })
            },
            permission: Some("invoicing.invoices.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(record_payment(call)),
        },
    ]
}

#[derive(Deserialize)]
struct Filter {
    client_id: Option<i64>,
    status: Option<String>,
    limit: Option<u64>,
}

async fn list(call: Invocation) -> Result<Value, ToolError> {
    let input: Filter = call.input()?;
    let today = laravel::now().date();
    let mut query = Invoice::query()
        .with(Invoice::client)
        .order_by(Invoice::issued_on.desc())
        .order_by(Invoice::id.desc());

    if let Some(client_id) = input.client_id {
        query = query.filter(Invoice::client_id.eq(client_id));
    }

    query = match input.status.as_deref() {
        None => query,
        Some("open") => query.filter(Invoice::status.eq(Status::Open)),
        Some("paid") => query.filter(Invoice::status.eq(Status::Paid)),
        Some("overdue") => query.filter(Invoice::status.eq(Status::Open) & Invoice::due_on.lt(today)),
        Some(other) => return Err(ToolError::InvalidInput(format!("Unknown status {other}."))),
    };

    let invoices = query.limit(input.limit.unwrap_or(25).min(100)).get().await?;

    output(json!({ "invoices": invoices }))
}

#[derive(Deserialize)]
struct Lookup {
    invoice_id: Option<i64>,
    number: Option<String>,
}

async fn get(call: Invocation) -> Result<Value, ToolError> {
    let input: Lookup = call.input()?;
    let invoice = find(input).await?;
    let lines = invoice.lines().get().await?;
    let client = Client::find(invoice.client_id).await?;

    output(json!({ "invoice": invoice, "client": client, "lines": lines }))
}

async fn find(input: Lookup) -> Result<Invoice, ToolError> {
    let invoice = match (input.invoice_id, input.number) {
        (Some(id), _) => Invoice::find(id).await?,
        (None, Some(number)) => Invoice::first_where(Invoice::number.eq(number.trim().to_uppercase())).await?,
        (None, None) => return Err(ToolError::InvalidInput("Give an invoice_id or a number.".to_owned())),
    };

    invoice.ok_or_else(|| not_found("invoice"))
}

async fn summary(_call: Invocation) -> Result<Value, ToolError> {
    let today = laravel::now().date();
    let open = Invoice::query().filter(Invoice::status.eq(Status::Open)).get().await?;
    let zero = || Decimal::from(0_isize);

    let outstanding = open.iter().fold(zero(), |sum, invoice| sum + invoice.total.clone());
    let overdue: Vec<&Invoice> = open.iter().filter(|invoice| invoice.due_on < today).collect();
    let overdue_total = overdue.iter().fold(zero(), |sum, invoice| sum + invoice.total.clone());

    output(json!({
        "open_invoices": open.len(),
        "outstanding": outstanding,
        "overdue_invoices": overdue.len(),
        "overdue": overdue_total,
        "monthly_recurring_revenue": recurring::monthly_revenue().await?,
    }))
}

#[derive(Deserialize)]
struct NewInvoice {
    client_id: i64,
    due_on: Option<String>,
    notes: Option<String>,
    lines: Vec<NewLine>,
}

#[derive(Deserialize)]
struct NewLine {
    description: String,
    quantity: Value,
    unit_price: Value,
}

async fn create(call: Invocation) -> Result<Value, ToolError> {
    let input: NewInvoice = call.input()?;

    if input.lines.is_empty() {
        return Err(ToolError::InvalidInput(
            "An invoice needs at least one line.".to_owned(),
        ));
    }

    Client::find(input.client_id)
        .await?
        .ok_or_else(|| not_found("client"))?;

    let today = laravel::now().date();
    let due_on = match tools::date(input.due_on.as_deref(), "due_on")? {
        Some(date) => date,
        None => tools::days_after(today, 30)?,
    };

    if due_on < today {
        return Err(ToolError::InvalidInput("due_on can't be in the past.".to_owned()));
    }

    let lines = input
        .lines
        .iter()
        .map(|line| {
            Ok(Line {
                description: line.description.clone(),
                quantity: tools::decimal(&line.quantity, "quantity")?,
                unit_price: tools::decimal(&line.unit_price, "unit_price")?,
                billable_item_id: None,
            })
        })
        .collect::<Result<Vec<_>, ToolError>>()?;

    let invoice = billing::issue(Draft {
        client_id: input.client_id,
        issued_on: today,
        due_on,
        notes: input.notes,
        lines,
    })
    .await?;

    output(json!({ "invoice": invoice }))
}

async fn record_payment(call: Invocation) -> Result<Value, ToolError> {
    let input: Lookup = call.input()?;
    let mut invoice = find(input).await?;

    if invoice.is_paid() {
        return Err(ToolError::Failed(format!("{} is already paid.", invoice.number)));
    }

    billing::mark_paid(&mut invoice).await?;

    output(json!({ "invoice": invoice }))
}
