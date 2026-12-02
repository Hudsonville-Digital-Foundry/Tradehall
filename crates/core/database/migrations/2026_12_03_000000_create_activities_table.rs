use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("activities", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.foreign_id("user_id").nullable().constrained().null_on_delete();
            table.string("module");
            table.string("description");
            table.string("url").nullable();
            table.boolean("visible_to_client").default(false);
            table.timestamps();

            table.index(["client_id", "created_at"]);
        })
        .await
}
