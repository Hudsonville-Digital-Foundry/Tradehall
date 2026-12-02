use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("recurring_invoices", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.string("interval");
            table.date("starts_on");
            table.integer("issued_count").default(0);
            table.date("next_on");
            table.date("ends_on").nullable();
            table.integer("due_days").default(30);
            table.text("notes").nullable();
            table.boolean("active").default(true);
            table.timestamps();

            table.index(["active", "next_on"]);
        })
        .await?;

    tx.schema()
        .create("recurring_invoice_lines", |table| {
            table.id();
            table.foreign_id("recurring_invoice_id").constrained().cascade_on_delete();
            table.string("description");
            table.decimal("quantity", 10, 2);
            table.decimal("unit_price", 12, 2);
            table.timestamps();
        })
        .await?;

    tx.schema()
        .alter("invoices", |table| {
            table.foreign_id("recurring_invoice_id").nullable().constrained().null_on_delete();
        })
        .await
}
