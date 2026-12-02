use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use tradehall_core::models::{Client, User};

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Status {
    /// Waiting on staff.
    Open,
    /// Waiting on the client.
    Waiting,
    Closed,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Priority {
    Low,
    Normal,
    High,
    Urgent,
}

#[model]
pub struct Ticket {
    pub id: i64,
    pub client_id: i64,
    pub user_id: i64,
    pub assignee_id: Option<i64>,
    pub subject: String,
    #[default]
    pub status: Status,
    #[default]
    pub priority: Priority,
    pub last_reply_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Client>,
    #[belongs_to]
    pub user: BelongsTo<User>,
    #[has_many]
    pub replies: HasMany<TicketReply>,
}

#[model]
pub struct TicketReply {
    pub id: i64,
    pub ticket_id: i64,
    pub user_id: i64,
    pub body: String,
    #[default]
    pub internal: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
}
