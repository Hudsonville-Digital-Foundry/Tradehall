//! Billing intake: any module can hand billable work to the account's invoicing.

use laravel::model::create;
use laravel::numeric::Decimal;

use crate::models::BillableItem;

pub struct NewItem<'a> {
    pub client_id: i64,
    pub source: &'a str,
    pub description: String,
    pub quantity: Decimal,
    pub unit_price: Decimal,
}

pub async fn record(item: NewItem<'_>) -> laravel::Result<BillableItem> {
    create!(BillableItem {
        client_id: item.client_id,
        source: item.source,
        description: item.description,
        quantity: item.quantity,
        unit_price: item.unit_price,
    })
    .await
}

pub async fn unbilled(client_id: i64) -> laravel::Result<Vec<BillableItem>> {
    BillableItem::query()
        .filter(BillableItem::client_id.eq(client_id) & BillableItem::billed_at.is_null())
        .order_by(BillableItem::id)
        .get()
        .await
}

/// Marks items as billed so no other invoice picks them up again.
pub async fn mark_billed(ids: Vec<i64>, reference: &str) -> laravel::Result<()> {
    BillableItem::query()
        .filter(BillableItem::id.is_in(ids) & BillableItem::billed_at.is_null())
        .update_values(laravel::db::values! {
            "billed_at": laravel::now(),
            "billed_reference": reference,
        })
        .await?;

    Ok(())
}
