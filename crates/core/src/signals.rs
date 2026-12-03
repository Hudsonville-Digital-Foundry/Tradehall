//! Signals: moments a module announces so agents can act on them.
//!
//! A module lists the signals it sends in [`Module::signals`](crate::Module::signals) and sends
//! them with [`send`]. Agents subscribe by key, such as `support.ticket_opened`, without
//! depending on the module that sends it.

use laravel::event::Event;
use serde::Serialize;
use serde_json::Value;

#[derive(Clone, Debug, Serialize)]
pub struct SignalKind {
    pub key: &'static str,
    pub label: &'static str,
}

#[derive(Event)]
pub struct Signal {
    pub key: String,
    pub client_id: Option<i64>,
    /// A plain-language account of what happened, handed to an agent as its task.
    pub summary: String,
    /// Records the agent can look up with tools, such as `{ "ticket_id": 4 }`.
    pub data: Value,
}

pub async fn send(key: &str, client_id: Option<i64>, summary: String, data: Value) -> laravel::Result<()> {
    Signal {
        key: key.to_owned(),
        client_id,
        summary,
        data,
    }
    .dispatch()
    .await
}
