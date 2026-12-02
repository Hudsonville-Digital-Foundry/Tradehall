use laravel::model::{BelongsTo, HasMany, model};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};
use tradehall_core::models::Client;

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Status {
    Open,
    Paid,
}

#[model]
pub struct Invoice {
    pub id: i64,
    pub client_id: i64,
    pub number: String,
    #[default]
    pub status: Status,
    pub issued_on: Date,
    pub due_on: Date,
    pub notes: Option<String>,
    #[default]
    pub total: Decimal,
    pub paid_at: Option<Timestamp>,
    pub recurring_invoice_id: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Client>,
    #[has_many]
    pub lines: HasMany<InvoiceLine>,
}

impl Invoice {
    pub fn is_paid(&self) -> bool {
        self.status == Status::Paid
    }
}

#[model]
pub struct InvoiceLine {
    pub id: i64,
    pub invoice_id: i64,
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
    pub amount: Decimal,
    pub billable_item_id: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Interval {
    Monthly,
    Quarterly,
    Yearly,
}

impl Interval {
    pub fn months(self) -> i64 {
        match self {
            Interval::Monthly => 1,
            Interval::Quarterly => 3,
            Interval::Yearly => 12,
        }
    }
}

/// A plan that issues the same invoice every interval, such as a monthly managed services fee.
#[model]
pub struct RecurringInvoice {
    pub id: i64,
    pub client_id: i64,
    pub interval: Interval,
    pub starts_on: Date,
    #[default]
    pub issued_count: i32,
    pub next_on: Date,
    pub ends_on: Option<Date>,
    #[default]
    pub due_days: i32,
    pub notes: Option<String>,
    #[default]
    pub active: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Client>,
    #[has_many]
    pub lines: HasMany<RecurringInvoiceLine>,
}

#[model]
pub struct RecurringInvoiceLine {
    pub id: i64,
    pub recurring_invoice_id: i64,
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl RecurringInvoiceLine {
    pub fn amount(&self) -> Decimal {
        self.quantity.clone() * self.unit_price.clone()
    }
}
