use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("stripe_customers", |table| {
            table.id();
            table.foreign_id("client_id").unique().constrained().cascade_on_delete();
            table.string("customer_id").unique();
            table.boolean("autopay").default(false);
            table.timestamp("autopay_enabled_at").nullable();
            table.foreign_id("autopay_enabled_by").nullable().references("users").null_on_delete();
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("stripe_payments", |table| {
            table.id();
            table.foreign_id("invoice_id").constrained().cascade_on_delete();
            table.string("kind");
            table.string("stripe_id").unique();
            table.decimal("amount", 12, 2);
            table.string("status").default("pending");
            table.string("failure_message").nullable();
            table.timestamps();

            table.index(["invoice_id", "status"]);
        })
        .await
}
