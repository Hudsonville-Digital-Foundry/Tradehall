use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("clients", |table| {
            table.id();
            table.string("name");
            table.string("email").nullable();
            table.string("phone").nullable();
            table.text("notes").nullable();
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("roles", |table| {
            table.id();
            table.string("name").unique();
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("role_permissions", |table| {
            table.id();
            table.foreign_id("role_id").constrained().cascade_on_delete();
            table.string("permission");
            table.timestamps();

            table.unique(["role_id", "permission"]);
        })
        .await?;

    tx.schema()
        .alter("users", |table| {
            table.foreign_id("client_id").nullable().constrained().null_on_delete();
            table.foreign_id("role_id").nullable().constrained().null_on_delete();
        })
        .await?;

    tx.schema()
        .create("billable_items", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.string("source");
            table.string("description");
            table.decimal("quantity", 10, 2);
            table.decimal("unit_price", 12, 2);
            table.timestamp("billed_at").nullable();
            table.string("billed_reference").nullable();
            table.timestamps();

            table.index(["client_id", "billed_at"]);
        })
        .await
}
