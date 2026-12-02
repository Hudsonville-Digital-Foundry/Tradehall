use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("invoices", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.string("number").unique();
            table.string("status").default("open");
            table.date("issued_on");
            table.date("due_on");
            table.text("notes").nullable();
            table.decimal("total", 12, 2).default(0);
            table.timestamp("paid_at").nullable();
            table.timestamps();

            table.index(["client_id", "status"]);
        })
        .await?;

    tx.schema()
        .create("invoice_lines", |table| {
            table.id();
            table.foreign_id("invoice_id").constrained().cascade_on_delete();
            table.string("description");
            table.decimal("quantity", 10, 2);
            table.decimal("unit_price", 12, 2);
            table.decimal("amount", 12, 2);
            table.foreign_id("billable_item_id").nullable().constrained().null_on_delete();
            table.timestamps();
        })
        .await
}
