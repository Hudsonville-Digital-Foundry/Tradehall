use laravel::model::{BelongsTo, model};
use laravel::numeric::Decimal;
use laravel::time::Timestamp;

use crate::models::Client;

/// Work another module wants billed, waiting for invoicing to pick it up.
#[model]
pub struct BillableItem {
    pub id: i64,
    pub client_id: i64,
    pub source: String,
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
    pub billed_at: Option<Timestamp>,
    pub billed_reference: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Client>,
}

impl BillableItem {
    pub fn amount(&self) -> Decimal {
        self.quantity.clone() * self.unit_price.clone()
    }
}
