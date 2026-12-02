use laravel::model::model;
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

/// The Stripe customer that holds a client's saved cards.
#[model]
pub struct StripeCustomer {
    pub id: i64,
    pub client_id: i64,
    pub customer_id: String,
    #[default]
    pub autopay: bool,
    pub autopay_enabled_at: Option<Timestamp>,
    pub autopay_enabled_by: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum PaymentKind {
    /// The client paid on Stripe's hosted Checkout page.
    Checkout,
    /// Tradehall charged the client's saved card.
    Autopay,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum PaymentStatus {
    Pending,
    Succeeded,
    Failed,
}

/// One attempt to collect an invoice through Stripe: a Checkout Session or a PaymentIntent.
#[model]
pub struct StripePayment {
    pub id: i64,
    pub invoice_id: i64,
    pub kind: PaymentKind,
    pub stripe_id: String,
    pub amount: Decimal,
    #[default]
    pub status: PaymentStatus,
    pub failure_message: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
