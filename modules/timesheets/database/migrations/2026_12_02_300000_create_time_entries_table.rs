use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("time_entries", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.date("worked_on");
            table.decimal("hours", 6, 2);
            table.string("description");
            table.foreign_id("billable_item_id").nullable().constrained().null_on_delete();
            table.timestamps();

            table.index(["client_id", "worked_on"]);
        })
        .await
}
